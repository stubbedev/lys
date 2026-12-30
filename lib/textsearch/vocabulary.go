package textsearch

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/sqlitedb"
)

const (
	// renewed is how old the words of an index may be when a search begins
	// before they are read again if it changed, while the old ones do.
	renewed = 10 * time.Second
	// kept is how long they are held after the last search that may need them.
	kept = time.Minute
)

const vocabularySuffix = "_vocabulary"

// KeepVocabulary is the SQL that has the words of an FTS5 table be asked for,
// by a Vocabulary.
func KeepVocabulary(table string) string {
	return fmt.Sprintf(`
	CREATE VIRTUAL TABLE %s USING fts5vocab(%s, row);`, table+vocabularySuffix, table)
}

// Vocabulary is the words of an FTS5 table that KeepVocabulary was run for,
// with how many texts have each. It reads them all, about a megabyte of a
// hundred thousand, in the background as soon as a search is a letter short of
// needing them, and forgets them when there is none for a while. SQLite goes
// through the whole index for them, so they are not read again as long as
// nothing was written to it.
type Vocabulary struct {
	db                    *sql.DB
	table                 string
	allSQL, someSQL, asks string
	stateSQL              string
	renewed               time.Duration

	life  context.Context
	stop  context.CancelFunc
	reads sync.WaitGroup

	mu     sync.Mutex
	latest *reading
	idle   *time.Timer
}

// reading is all words of an index as they are read. before is the one it is
// to replace.
type reading struct {
	done   chan struct{}
	began  time.Time
	before *reading
	// state is what the index was at when words were read or before.
	state []byte
	words lexicon
	err   error
}

// NewVocabulary is the words of an FTS5 table of db.
func NewVocabulary(db *sql.DB, table string) *Vocabulary {
	from := ` FROM ` + table + vocabularySuffix
	const within = ` WHERE term >= ? AND term < ?`
	v := &Vocabulary{
		db: db, table: table, renewed: renewed,
		allSQL:  `SELECT term, doc` + from,
		someSQL: `SELECT term, doc` + from + within,
		asks:    `SELECT EXISTS (SELECT 1` + from + within + `)`,
		// FTS5 keeps what its index is made of in this row, and writes it with
		// each change.
		stateSQL: `SELECT block FROM ` + table + `_data WHERE id = 10`,
	}
	v.life, v.stop = context.WithCancel(context.Background())
	return v
}

// Close waits until nothing is read any more.
func (v *Vocabulary) Close() {
	v.stop()
	v.mu.Lock()
	if v.idle != nil {
		v.idle.Stop()
	}
	v.mu.Unlock()
	v.reads.Wait()
}

func (r *reading) finished() bool {
	select {
	case <-r.done:
		return true
	default:
		return false
	}
}

// prepare has all words be read, unless they are or were lately.
func (v *Vocabulary) prepare() *reading {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.idle == nil {
		v.idle = time.AfterFunc(kept, v.forget)
	} else {
		v.idle.Reset(kept)
	}
	was := v.latest
	if was != nil && (!was.finished() || was.err == nil && time.Since(was.began) < v.renewed) {
		return was
	}
	r := &reading{done: make(chan struct{}), began: time.Now()}
	if was != nil && was.err == nil {
		r.before = was
	}
	v.latest = r
	before := r.before
	v.reads.Go(func() {
		state, words, err := v.readSince(before)
		v.mu.Lock()
		defer v.mu.Unlock()
		r.state, r.words, r.err, r.before = state, words, err, nil
		close(r.done)
	})
	return r
}

// readSince are all words, those of before as long as the index is as it was
// then, and what it is at.
func (v *Vocabulary) readSince(before *reading) (state []byte, words lexicon, err error) {
	if err := v.db.QueryRowContext(v.life, v.stateSQL).Scan(&state); err != nil {
		return nil, lexicon{}, fmt.Errorf("read whether %s changed: %w", v.table, err)
	}
	if before != nil && bytes.Equal(before.state, state) {
		return state, before.words, nil
	}
	words, err = v.read(v.life, v.allSQL)
	return state, words, err
}

func (v *Vocabulary) forget() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.latest = nil
}

// held is the reading of all words that is done or will be first.
func (v *Vocabulary) held() *reading {
	r := v.prepare()
	v.mu.Lock()
	defer v.mu.Unlock()
	if r.before != nil {
		return r.before
	}
	return r
}

// words are all words, as they are or were a little ago.
func (v *Vocabulary) words(ctx context.Context) (lexicon, error) {
	r := v.held()
	select {
	case <-r.done:
		return r.words, r.err
	case <-ctx.Done():
		return lexicon{}, ctx.Err()
	}
}

func (v *Vocabulary) read(ctx context.Context, query string, args ...any) (lexicon, error) {
	var out lexicon
	var text strings.Builder
	var term sql.RawBytes
	if err := sqlitedb.Each(ctx, v.db, func(rows *sql.Rows) error {
		var texts uint32
		err := rows.Scan(&term, &texts)
		out.starts, out.texts = append(out.starts, uint32(text.Len())), append(out.texts, texts) //nolint:gosec // an index of four gigabytes of different words does not exist
		text.Write(term)
		text.WriteByte(endOfWord)
		return err
	}, query, args...); err != nil {
		return lexicon{}, fmt.Errorf("read the words of %s: %w", v.table, err)
	}
	out.text = text.String()
	return out, nil
}

// has reports whether a text has the word of t, or one that it begins.
func (v *Vocabulary) has(ctx context.Context, t term) (found bool, err error) {
	from := t.words[0]
	to := from + "\x00"
	if t.begins {
		to = from + string(unicode.MaxRune)
	}
	if err := v.db.QueryRowContext(ctx, v.asks, from, to).Scan(&found); err != nil {
		return false, fmt.Errorf("look for a word in %s: %w", v.table, err)
	}
	return found, nil
}

// meant is the word most likely meant by one that no text has, "" for none.
// Its first letter counts as right as long as there is such a word.
func (v *Vocabulary) meant(ctx context.Context, word string) (string, error) {
	some, err := v.beginning(ctx, word)
	if err != nil {
		return "", err
	}
	if out := some.nearest(word); out != "" {
		return out, nil
	}
	all, err := v.words(ctx)
	if err != nil {
		return "", err
	}
	return all.nearest(word), nil
}

// beginning are the words with the first letter of word. They are read by
// themselves as long as not all are, which takes far longer.
func (v *Vocabulary) beginning(ctx context.Context, word string) (lexicon, error) {
	first, _ := utf8.DecodeRuneInString(word)
	from, to := string(first), string(first+1)
	if r := v.held(); r.finished() && r.err == nil {
		return r.words.between(from, to), nil
	}
	return v.read(ctx, v.someSQL, from, to)
}

const endOfWord = '\n'

// lexicon is words with how many texts have each: one after the other in text,
// each before an endOfWord and from a start on.
type lexicon struct {
	text          string
	starts, texts []uint32
}

func (l lexicon) word(i int) string {
	end := len(l.text)
	if i+1 < len(l.starts) {
		end = int(l.starts[i+1])
	}
	return l.text[l.starts[i] : end-1]
}

// between are the words from one on and before another.
func (l lexicon) between(from, to string) lexicon {
	at := func(word string) int {
		return sort.Search(len(l.starts), func(i int) bool { return l.word(i) >= word })
	}
	first, end := at(from), at(to)
	text := l.text
	if end < len(l.starts) {
		text = text[:l.starts[end]]
	}
	return lexicon{text: text, starts: l.starts[first:end], texts: l.texts[first:end]}
}

// nearest is the word with the fewest errors to have been typed as word, and of
// those the one that most texts have. "" is that each has too many.
func (l lexicon) nearest(word string) string {
	typed := letters(word)
	best, most := -1, allowed(len(typed))
	for i := range l.starts {
		n := typed.mistakes(l.word(i), most)
		if n < most || n == most && (best < 0 || l.texts[i] > l.texts[best]) {
			best, most = i, n
		}
	}
	if best < 0 {
		return ""
	}
	return l.word(best)
}

// holding are the words that the one of t is within and that t does not find
// itself: those that most texts have, and no more than most.
func (l lexicon) holding(t term, most int) []string {
	part := t.words[0]
	var out []int
	for at := 0; ; {
		next := strings.Index(l.text[at:], part)
		if next < 0 {
			break
		}
		i, exact := slices.BinarySearch(l.starts, uint32(at+next)) //nolint:gosec // as starts are
		if !exact {
			i--
		}
		word := l.word(i)
		if !strings.HasPrefix(word, part) || !t.begins && word != part {
			out = append(out, i)
		}
		at = int(l.starts[i]) + len(word) + 1
	}
	slices.SortFunc(out, func(a, b int) int {
		if l.texts[a] != l.texts[b] {
			return int(l.texts[b]) - int(l.texts[a])
		}
		return a - b
	})
	words := make([]string, 0, min(len(out), most))
	for _, i := range out[:cap(words)] {
		words = append(words, l.word(i))
	}
	return words
}
