package spell

import (
	"hash/maphash"
	"iter"
)

// wordsPerBucket is how many words share a bucket on average, which is
// about how many a lookup compares with.
const wordsPerBucket = 4

// wordList is a dictionary's words and their flags in a handful of
// arrays, however many there are: the words end to end, bucket by
// bucket, those of a bucket in the order they were added.
type wordList struct {
	seed  maphash.Seed
	text  []byte
	words runs
	// flagged is, by word, its flags' run among flags.
	flagged []uint32
	// buckets are runs of words.
	buckets runs
	flags   flagSet
	sets    runs
}

// runs are consecutive stretches of an array: where each begins, and
// where the last one ends.
type runs []uint32

func (r runs) of(i uint32) (from, to uint32) { return r[i], r[i+1] }

// flagsOf are the flags of w, once for each time the dictionary lists it.
func (l *wordList) flagsOf(w string) iter.Seq[flagSet] {
	return func(yield func(flagSet) bool) {
		first, end := l.buckets.of(l.bucketOf(w))
		for i := first; i < end; i++ {
			if from, to := l.words.of(i); string(l.text[from:to]) != w {
				continue
			}
			from, to := l.sets.of(l.flagged[i])
			if !yield(l.flags[from:to]) {
				return
			}
		}
	}
}

func (l *wordList) bucketOf(w string) uint32 {
	return uint32(maphash.String(l.seed, w) % uint64(len(l.buckets)-1)) //nolint:gosec // below a count of uint32s
}

// wordListBuilder collects words in the order they are read. A
// dictionary is at most dicMaxBytes, so uint32 numbers its words and
// their bytes.
type wordListBuilder struct {
	text    []byte
	words   runs
	flagged []uint32
	flags   flagSet
	sets    runs
	// setAt is the run of flags a field names, an empty field's empty.
	setAt map[string]uint32
}

// newWordListBuilder makes room for words words of size bytes together.
func newWordListBuilder(words, size int) *wordListBuilder {
	return &wordListBuilder{
		text:    make([]byte, 0, size),
		words:   append(make(runs, 0, words+1), 0),
		flagged: make([]uint32, 0, words),
		sets:    runs{0, 0},
		setAt:   map[string]uint32{"": 0},
	}
}

// add adds word with the flags field names, which read reads the first
// time.
func (b *wordListBuilder) add(word, field string, read func(field string) (flagSet, error)) error {
	set, ok := b.setAt[field]
	if !ok {
		flags, err := read(field)
		if err != nil {
			return err
		}
		set = uint32(len(b.setAt)) //nolint:gosec // see wordListBuilder
		b.setAt[field] = set
		b.flags = append(b.flags, flags...)
		b.sets = append(b.sets, uint32(len(b.flags))) //nolint:gosec // see wordListBuilder
	}
	b.text = append(b.text, word...)
	b.words = append(b.words, uint32(len(b.text))) //nolint:gosec // see wordListBuilder
	b.flagged = append(b.flagged, set)
	return nil
}

// list is the words added, sorted into their buckets.
func (b *wordListBuilder) list() wordList {
	count := len(b.flagged)
	l := wordList{
		seed:    maphash.MakeSeed(),
		text:    make([]byte, 0, len(b.text)),
		words:   append(make(runs, 0, count+1), 0),
		flagged: make([]uint32, 0, count),
		buckets: make(runs, count/wordsPerBucket+2),
		flags:   append(make(flagSet, 0, len(b.flags)), b.flags...),
		sets:    append(make(runs, 0, len(b.sets)), b.sets...),
	}
	bucket := make([]uint32, count)
	for i := range bucket {
		from, to := b.words.of(uint32(i))
		bucket[i] = l.bucketOf(string(b.text[from:to]))
		l.buckets[bucket[i]+1]++
	}
	for i := 1; i < len(l.buckets); i++ {
		l.buckets[i] += l.buckets[i-1]
	}
	next := append(runs(nil), l.buckets...)
	order := make([]uint32, count)
	for i, at := range bucket {
		order[next[at]] = uint32(i)
		next[at]++
	}
	for _, i := range order {
		from, to := b.words.of(i)
		l.text = append(l.text, b.text[from:to]...)
		l.words = append(l.words, uint32(len(l.text))) //nolint:gosec // see wordListBuilder
		l.flagged = append(l.flagged, b.flagged[i])
	}
	return l
}
