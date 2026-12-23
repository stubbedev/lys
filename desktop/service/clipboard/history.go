// Package clipboard is the session's clipboard history: what gets
// remembered, what it is,
// what is refused, and the service that keeps it current from the
// Wayland selection over lys-ui's data-control device.
//
// An entry is bytes plus the mime type they arrived under, not a
// string. A file manager puts text/uri-list on the clipboard, an
// image editor image/png, a terminal text/plain;charset=utf-8 —
// remembering only the last of those would make the history useless
// for exactly the things that are most annoying to copy twice.
//
// The bytes live off the Go heap and are shared by reference count:
// the history holds each entry, and so does every Snapshot listing it
// and every paste serving it. An entry the history drops is freed when
// the last of those lets go, never while one can still read it.
package clipboard

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/offheap"
	"github.com/stubbedev/lys/desktop/service/clipboard/historybudget"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/ui/transfer"
)

// DefaultCapacity is how many entries are kept before the oldest is
// dropped.
const DefaultCapacity = 200

// URIListMime is the mime type a file manager copies files under.
const URIListMime = mediatype.URIList

// SensitiveMimes are the mime types lys-shell will not remember, however
// they are offered. Password managers mark a selection with one of
// these to ask clipboard managers not to keep it, and honouring that
// is the difference between a convenience and a credential leak.
// x-kde-passwordManagerHint carries the value "secret"; the others
// are presence-only conventions.
var SensitiveMimes = []string{
	"x-kde-passwordManagerHint",
	"org.kde.passwordManagerHint",
	"password",
	"x-lys-shell-no-history",
}

// SecretContent is text offered as a password manager offers it: the
// text under every text mime, marked with x-kde-passwordManagerHint so
// a clipboard history (this one included) does not keep it.
func SecretContent(text string) transfer.Content {
	hint := SensitiveMimes[0]
	return transfer.Merge(transfer.Text(text), transfer.Payloads([]string{hint}, map[string][]byte{hint: []byte("secret")}))
}

// Kind is what a remembered selection is, for a caller to label it
// and choose its icon by.
type Kind uint8

const (
	// KindText is plain text.
	KindText Kind = iota
	// KindFiles is one or more file:// URIs — what copying in a file
	// manager puts down.
	KindFiles
	// KindImage is an image, in whatever encoding the mime names.
	KindImage
	// KindOther is anything else, kept verbatim and offered back
	// under its own mime.
	KindOther
)

// payload is one entry's bytes, off the Go heap and shared by
// reference count: freed, with its pages handed back, when the last
// holder releases it. Only a holder may hold it again.
type payload struct {
	mem  *memory.Shared
	data memory.Slice[byte]
	refs atomic.Int64
}

// newPayload takes buf, which mem holds, held once by the caller.
func newPayload(mem *memory.Shared, buf memory.Slice[byte]) *payload {
	p := &payload{mem: mem, data: buf}
	p.refs.Store(1)
	return p
}

// bytes are the payload, valid while the caller holds it.
func (p *payload) bytes() []byte { return p.data.Elems() }

// hold takes another reference; the caller already holds one.
func (p *payload) hold() {
	if p.refs.Add(1) <= 1 {
		panic("clipboard: an entry was held after it was freed")
	}
}

// release drops one reference, freeing the bytes with the last.
func (p *payload) release() {
	switch n := p.refs.Add(-1); {
	case n > 0:
		return
	case n < 0:
		panic("clipboard: an entry was released more often than it was held")
	}
	if err := offheap.Free(p.mem, p.data); err != nil {
		log.Printf("clipboard: freeing an entry: %v", err)
	}
}

// Snapshot is the history as it stood, each entry held until Release
// so the history may drop it meanwhile without the listing losing its
// bytes. Release it exactly once, as soon as it has been read: reading
// an entry afterwards panics.
type Snapshot struct {
	entries  []Entry
	released atomic.Bool
}

// Entries are the snapshot's entries, most recent first.
func (s *Snapshot) Entries() []Entry { return s.entries }

// Release lets go of every entry. A second Release panics.
func (s *Snapshot) Release() {
	if s.released.Swap(true) {
		panic("clipboard: a snapshot was released twice")
	}
	for _, e := range s.entries {
		if e.p != nil {
			e.p.release()
		}
	}
}

// Entry is one remembered selection, as a Snapshot lists it.
type Entry struct {
	// ID is stable for the life of the entry, so a row the launcher
	// drew still names the same selection once something new arrives
	// at the front.
	ID uint64
	// Mime is the type the bytes are in, and the one they are offered
	// back under.
	Mime string
	// Pinned entries are listed first, survive restarts and are never
	// evicted.
	Pinned bool

	size int
	// p is nil while the bytes are still only on disk, and head what is
	// known of them then.
	p    *payload
	head Head
	snap *Snapshot
}

// content is as much of the entry as a listing reads, under its mime: its
// bytes while its snapshot holds them, its head while they are only on
// disk.
func (e Entry) content() content {
	if e.snap.released.Load() {
		panic(fmt.Sprintf("clipboard: entry %d read after its snapshot was released", e.ID))
	}
	if e.p == nil {
		return content{mime: e.Mime, data: []byte(e.head.text)}
	}
	return content{mime: e.Mime, data: e.p.bytes()}
}

// Kind reports what the entry is, from its mime type.
func (e Entry) Kind() Kind { return kindOf(e.Mime) }

// Size is how many bytes the entry holds.
func (e Entry) Size() int { return e.size }

// Paths returns the decoded paths in a text/uri-list entry.
func (e Entry) Paths() []string { return e.content().paths() }

// Line is a text entry folded onto one line, at most maxChars
// characters and never more than LineMax; false for any other kind, which
// a caller labels from its Kind, Mime, Size and Paths in its own language.
func (e Entry) Line(maxChars int) (string, bool) { return e.content().line(min(maxChars, LineMax)) }

// Preview is what the entry holds on one line, at most maxChars characters
// and never more than LineMax: a text folded, or the paths of files. It is
// empty for any other kind.
func (e Entry) Preview(maxChars int) string {
	maxChars = min(maxChars, LineMax)
	if e.Kind() == KindFiles {
		return foldLine([]byte(strings.Join(e.Paths(), ", ")), maxChars)
	}
	line, _ := e.Line(maxChars)
	return line
}

// Text is a text entry as it was copied, false for any other kind and for
// a text past HeadBytes, which only Read has whole.
func (e Entry) Text() (string, bool) {
	if e.Kind() != KindText || e.size > HeadBytes {
		return "", false
	}
	return string(e.content().data), true
}

// LineMax is the longest line of a text a listing has, in characters, and
// HeadBytes the longest text and list of files it has whole. A line past
// headLineBytes, whose characters are long sequences, is too much to keep
// beside a stored entry.
const (
	LineMax       = 4096
	HeadBytes     = 4096
	headLineBytes = 4 * LineMax
)

// Head is what a listing reads of an entry, kept beside a stored one so
// listing it leaves its bytes on disk: a text or a list of files whole up
// to HeadBytes, a longer text as its line. Of anything else the mime and
// the size say all. It is not known of a longer list of files, of a line
// past headLineBytes, nor of an entry stored without one: those are read to
// be listed.
type Head struct {
	text  string
	known bool
}

// headOf is the head of a selection of data under mime.
func headOf(mime string, data []byte) Head {
	switch kind := kindOf(mime); {
	case kind != KindText && kind != KindFiles:
		return Head{known: true}
	case len(data) <= HeadBytes:
		return Head{text: string(data), known: true}
	case kind == KindFiles:
		return Head{}
	}
	line, _ := content{mime: mime, data: data}.line(LineMax)
	if len(line) > headLineBytes {
		return Head{}
	}
	return Head{text: line, known: true}
}

// content is a selection's bytes under its mime, which is all reading
// it needs.
type content struct {
	mime string
	data []byte
}

// kindOf reports what a selection of this mime is.
func kindOf(mime string) Kind {
	switch {
	case mime == URIListMime:
		return KindFiles
	case strings.HasPrefix(mime, "image/"):
		return KindImage
	case IsTextMime(mime):
		return KindText
	}
	return KindOther
}

// paths returns the local paths a text/uri-list selection names, by
// [transfer.FilePaths]: comment lines are part of the format (RFC 2483)
// and are not paths, and a URI that is not a local file has no path to
// give.
func (c content) paths() []string {
	if kindOf(c.mime) != KindFiles || !utf8.Valid(c.data) {
		return nil
	}
	return transfer.FilePaths(transfer.ParseURIList(c.data))
}

// line is a text selection folded onto one line, at most maxChars
// characters; false when it is not text. Runs of whitespace, newlines
// included, collapse to one space, so a copied paragraph is one
// readable row rather than something that breaks a list's geometry.
func (c content) line(maxChars int) (string, bool) {
	if kindOf(c.mime) != KindText {
		return "", false
	}
	if !utf8.Valid(c.data) {
		return "", true
	}
	return foldLine(c.data, maxChars), true
}

// foldLine is data with its runs of whitespace as one space each, cut to
// maxChars characters. It reads no further than the characters it needs,
// so a line of a long text costs what one of a short text does.
func foldLine(data []byte, maxChars int) string {
	if maxChars < 1 {
		return ""
	}
	var line strings.Builder
	line.Grow(min(len(data), maxChars+1))
	runes, space := 0, false
	// A character is one rune or more, so as many runes as characters
	// wanted, and one, are enough or else twice as many are tried.
	for want := maxChars + 1; ; want *= 2 {
		for runes < want && len(data) > 0 {
			r, size := utf8.DecodeRune(data)
			if unicode.IsSpace(r) {
				space = line.Len() > 0
			} else {
				if space {
					line.WriteByte(' ')
					runes, space = runes+1, false
				}
				line.Write(data[:size])
				runes++
			}
			data = data[size:]
		}
		if cut := text.Ellipsize(line.String(), maxChars); len(data) == 0 || cut != line.String() {
			return cut
		}
	}
}

// IsTextMime reports whether a mime type names plain text.
func IsTextMime(mime string) bool {
	return transfer.IsTextMime(mime) || strings.HasPrefix(mime, "text/")
}

// IsSensitive reports whether a selection offering these mimes must
// not be remembered.
func IsSensitive(mimes []string) bool {
	return slices.ContainsFunc(mimes, func(m string) bool { return slices.Contains(SensitiveMimes, m) })
}

// BestMime picks the mime worth remembering out of everything the
// owner offered. Files beat images beat text: a file manager also
// offers the file's name as text/plain, and remembering that instead
// would put a bare filename on the clipboard where a file was copied.
// Within text, the order of [transfer.TextMimes] wins so the entry is UTF-8
// wherever the owner can provide it. Anything else is still worth
// being able to paste back, byte for byte, so the first offered mime
// is the last resort; false only when nothing was offered.
func BestMime(mimes []string) (string, bool) {
	if slices.Contains(mimes, URIListMime) {
		return URIListMime, true
	}
	if i := slices.IndexFunc(mimes, func(m string) bool { return strings.HasPrefix(m, "image/") }); i >= 0 {
		return mimes[i], true
	}
	for _, text := range transfer.TextMimes() {
		if slices.Contains(mimes, text) {
			return text, true
		}
	}
	if i := slices.IndexFunc(mimes, func(m string) bool { return strings.HasPrefix(m, "text/") }); i >= 0 {
		return mimes[i], true
	}
	if len(mimes) > 0 {
		return mimes[0], true
	}
	return "", false
}

// offerMimes are the mime types an entry of this mime is offered back
// under. Text goes out under every flavour of text a receiver might
// ask for, since they are all the same bytes and an application that
// only knows STRING would otherwise see an empty clipboard; the
// entry's own mime leads and is never offered twice. Everything else
// is offered under exactly what it came in as: a PNG is not also a
// text/plain.
func offerMimes(mime string) []string {
	if kindOf(mime) != KindText {
		return []string{mime}
	}
	flavours := transfer.TextMimes()
	mimes := make([]string, 0, len(flavours)+1)
	mimes = append(mimes, mime)
	for _, m := range flavours {
		if m != mime {
			mimes = append(mimes, m)
		}
	}
	return mimes
}

// History is the clipboard history: pinned entries first, then the
// rest, each most recent first. The unpinned entries are bounded by
// entry count and by total bytes, the oldest making way for a new one;
// pinned entries are never evicted, and their own byte budget refuses a
// pin rather than dropping one. An entry restored from a Store holds no
// bytes until it is filled. It is plain bookkeeping and not safe for
// concurrent use; the Clipboard service guards it.
type History struct {
	mem           memory.Shared
	entries       []stored
	capacity      int
	maxEntryBytes int
	budget        int
	pinnedBudget  int
	// size and count are the unpinned entries' bytes and number,
	// pinnedSize the pinned entries' bytes.
	size       int
	count      int
	pinnedSize int
	nextID     uint64
	closed     bool
}

// stored is one entry the history holds. p is nil while a restored
// entry's bytes are still only on disk; digest and head are set once
// summed.
type stored struct {
	id     uint64
	mime   string
	size   int
	p      *payload
	digest Digest
	summed bool
	pinned bool
	// copies is how many times the entry was copied and not taken back.
	copies int
	// head is what a listing reads of the entry while p is nil, and seen
	// whether one listed it.
	head Head
	seen bool
}

// NewHistory builds an empty history keeping at most capacity unpinned
// entries of at most maxEntryBytes each, budget bytes in all, and
// pinned entries of pinnedBudget bytes in all. A zero capacity or entry
// size remembers nothing. A negative bound is an error, and so is a
// budget smaller than the largest entry: that entry would be accepted
// only to evict everything, itself included.
func NewHistory(capacity, maxEntryBytes, budget, pinnedBudget int) (*History, error) {
	if capacity < 0 || maxEntryBytes < 0 {
		return nil, fmt.Errorf("clipboard: history bounds must not be negative (capacity %d, max entry %d)", capacity, maxEntryBytes)
	}
	if err := checkBudget(maxEntryBytes, budget); err != nil {
		return nil, err
	}
	if err := checkBudget(maxEntryBytes, pinnedBudget); err != nil {
		return nil, err
	}
	return &History{capacity: capacity, maxEntryBytes: maxEntryBytes, budget: budget, pinnedBudget: pinnedBudget, nextID: 1}, nil
}

// DefaultHistory is the history the shell runs with: DefaultCapacity
// entries of up to MaxEntryBytes, budget in all, and pinned entries of
// pinned in all.
func DefaultHistory(budget, pinned historybudget.Budget) (*History, error) {
	return NewHistory(DefaultCapacity, historybudget.MaxEntryBytes, budget.Bytes(), pinned.Bytes())
}

// checkBudget refuses a budget that cannot hold the largest entry.
func checkBudget(maxEntryBytes, budget int) error {
	if budget < maxEntryBytes {
		return fmt.Errorf("clipboard: a history budget of %d bytes cannot hold an entry of %d", budget, maxEntryBytes)
	}
	return nil
}

// errClosed reports a push to a history that was closed.
var errClosed = errors.New("clipboard: the history is closed")

// Push records a selection and returns the id it is stored under.
// Re-copying something already remembered moves it to the front and
// keeps its id (and its pin) rather than adding a second copy: the
// clipboard is a stack of what you have, and the same bytes twice is
// one thing. The same bytes under another mime are another entry —
// pasting a PNG back as text/plain would hand the receiver bytes it
// cannot use. The oldest unpinned entries make way until the history is
// within its capacity and budget again.
//
// False when the selection is not worth remembering: empty,
// oversized, whitespace-only text, or a zero-capacity history. An
// error when the history is closed or the bytes cannot be held.
func (h *History) Push(mime string, data []byte) (uint64, bool, error) {
	v := h.judge(mime, data)
	if v.settled {
		return v.id, v.kept, v.err
	}
	buf, err := offheap.Clone(&h.mem, data)
	if err != nil {
		return 0, false, fmt.Errorf("clipboard: %w", err)
	}
	return h.place(mime, buf, v), true, nil
}

// pushOwned is Push of bytes already off the heap in the history's
// memory, taking buf: it becomes the entry, or is freed.
func (h *History) pushOwned(mime string, buf memory.Slice[byte]) (uint64, bool, error) {
	v := h.judge(mime, buf.Elems())
	if v.settled {
		if err := offheap.Free(&h.mem, buf); err != nil {
			v.err = errors.Join(v.err, fmt.Errorf("clipboard: freeing a selection not kept: %w", err))
		}
		return v.id, v.kept, v.err
	}
	return h.place(mime, buf, v), true, nil
}

// place stores buf: as the bytes of the restored entry judge matched and
// moved to the front, or as a new entry.
func (h *History) place(mime string, buf memory.Slice[byte], v verdict) uint64 {
	if v.fill {
		h.entries[0].take(newPayload(&h.mem, buf))
		return v.id
	}
	return h.insert(mime, buf)
}

// verdict is what Push makes of a selection before it needs its own
// bytes: settled when it is refused, already held, or cannot be
// recorded at all. fill is a restored entry, matched by digest and moved
// to the front, that takes the selection's bytes as its own.
type verdict struct {
	settled bool
	fill    bool
	id      uint64
	kept    bool
	err     error
}

// judge settles a selection that needs no new entry: refused, or
// already held under mime, which it moves to the front. An entry whose
// bytes are still on disk is matched by digest, summed only when one of
// that mime and size is waiting.
func (h *History) judge(mime string, data []byte) verdict {
	if h.closed {
		return verdict{settled: true, err: errClosed}
	}
	if len(data) == 0 || len(data) > h.maxEntryBytes || h.capacity == 0 {
		return verdict{settled: true}
	}
	if IsTextMime(mime) && utf8.Valid(data) && len(bytes.TrimSpace(data)) == 0 {
		return verdict{settled: true}
	}
	var sum Digest
	summed := false
	i := slices.IndexFunc(h.entries, func(e stored) bool {
		if e.mime != mime || e.size != len(data) {
			return false
		}
		if e.p != nil {
			return bytes.Equal(e.p.bytes(), data)
		}
		if !summed {
			sum, summed = DigestOf(data), true
		}
		return e.digest == sum
	})
	if i < 0 {
		return verdict{}
	}
	entry := h.entries[i]
	entry.copies++
	copy(h.entries[1:i+1], h.entries[:i])
	h.entries[0] = entry
	if entry.p == nil {
		return verdict{fill: true, id: entry.id}
	}
	return verdict{settled: true, id: entry.id, kept: true}
}

// insert adds buf as the newest entry and returns its id.
func (h *History) insert(mime string, buf memory.Slice[byte]) uint64 {
	id := h.nextID
	h.nextID++
	h.entries = slices.Insert(h.entries, 0, stored{id: id, mime: mime, size: buf.Len(), copies: 1, p: newPayload(&h.mem, buf)})
	h.account(h.entries[0], 1)
	h.evict()
	return id
}

// account adds (sign 1) or removes (sign -1) an entry's bytes from the
// total of its kind.
func (h *History) account(e stored, sign int) {
	if e.pinned {
		h.pinnedSize += sign * e.size
		return
	}
	h.size += sign * e.size
	h.count += sign
}

// evict drops the oldest unpinned entries until the history is within
// its capacity and budget. The newest always stays: it is no larger
// than maxEntryBytes, which the budget holds.
func (h *History) evict() {
	for h.count > h.capacity || h.size > h.budget {
		last := len(h.entries) - 1
		for h.entries[last].pinned {
			last--
		}
		h.removeAt(last)
	}
}

// removeAt lets go of the entry at i.
func (h *History) removeAt(i int) {
	e := h.entries[i]
	h.account(e, -1)
	if e.p != nil {
		e.p.release()
	}
	h.entries = slices.Delete(h.entries, i, i+1)
}

// SetBudget bounds the unpinned entries to budget bytes from now on,
// evicting the oldest past it.
func (h *History) SetBudget(budget int) error {
	if err := checkBudget(h.maxEntryBytes, budget); err != nil {
		return err
	}
	h.budget = budget
	h.evict()
	return nil
}

// SetPinnedBudget bounds the pinned entries to budget bytes for pins
// from now on. Entries already pinned stay: a pin is never undone
// behind the user's back.
func (h *History) SetPinnedBudget(budget int) error {
	if err := checkBudget(h.maxEntryBytes, budget); err != nil {
		return err
	}
	h.pinnedBudget = budget
	return nil
}

// Entries returns every entry whose bytes or head are in memory, pinned
// first, each most recent first, each held until the snapshot is released.
func (h *History) Entries() *Snapshot {
	s := &Snapshot{entries: make([]Entry, 0, len(h.entries))}
	for _, on := range shelves {
		for i := range h.entries {
			if e := &h.entries[i]; e.shelf() == on && e.listable() {
				s.add(e)
			}
		}
	}
	return s
}

// Newest is Entries most recent first, the pinned among the others, and at
// most limit of them. How old an entry restored from disk is against one
// of the other store is not known: the pinned come first of those.
func (h *History) Newest(limit int) *Snapshot {
	s := &Snapshot{entries: make([]Entry, 0, min(limit, len(h.entries)))}
	for i := range h.entries {
		if len(s.entries) == limit {
			break
		}
		if e := &h.entries[i]; e.listable() {
			s.add(e)
		}
	}
	return s
}

// add lists e, holding its bytes when they are in memory.
func (s *Snapshot) add(e *stored) {
	if e.p != nil {
		e.p.hold()
	}
	e.seen = true
	s.entries = append(s.entries, Entry{ID: e.id, Mime: e.mime, Pinned: e.pinned, size: e.size, p: e.p, head: e.head, snap: s})
}

func (h *History) index(id uint64) int {
	return slices.IndexFunc(h.entries, func(e stored) bool { return e.id == id })
}

// hold returns the entry with this id, held for the caller to release:
// ErrEntryGone once it aged out or was removed, errNotInMemory while its
// bytes are only on disk.
func (h *History) hold(id uint64) (string, *payload, error) {
	i := h.index(id)
	switch {
	case i < 0:
		return "", nil, ErrEntryGone
	case h.entries[i].p == nil:
		return "", nil, errNotInMemory
	}
	e := h.entries[i]
	e.p.hold()
	return e.mime, e.p, nil
}

// Remove forgets one entry, pinned or not, reporting whether it was
// there.
func (h *History) Remove(id uint64) bool {
	i := h.index(id)
	if i < 0 {
		return false
	}
	h.removeAt(i)
	return true
}

// takeBack takes one copy of an entry back, and with the last of them
// forgets it, pinned or not, reporting whether it did.
func (h *History) takeBack(id uint64) bool {
	i := h.index(id)
	if i < 0 {
		return false
	}
	h.entries[i].copies--
	if h.entries[i].copies > 0 {
		return false
	}
	h.removeAt(i)
	return true
}

// pinned reports whether the entry with this id is pinned.
func (h *History) pinned(id uint64) bool {
	i := h.index(id)
	return i >= 0 && h.entries[i].pinned
}

// ClearUnpinned forgets every entry that is not pinned.
func (h *History) ClearUnpinned() {
	h.entries = slices.DeleteFunc(h.entries, func(e stored) bool {
		if e.pinned {
			return false
		}
		h.account(e, -1)
		if e.p != nil {
			e.p.release()
		}
		return true
	})
}

// Close lets go of every entry's bytes for good: a later Push is an
// error. What a Store holds stays listed, as after a restart, so that a
// copy taken back later can still leave it.
func (h *History) Close() {
	h.entries = slices.DeleteFunc(h.entries, func(e stored) bool {
		if e.p != nil {
			e.p.release()
		}
		if !e.summed {
			h.account(e, -1)
		}
		return !e.summed
	})
	for i := range h.entries {
		h.entries[i].p = nil
	}
	h.closed = true
}

// ErrPinnedFull is a pin past the pinned entries' byte budget.
var ErrPinnedFull = errors.New("clipboard: the pinned entries' budget is full")

// errNotInMemory is a use of an entry whose bytes were not read yet.
var errNotInMemory = errors.New("clipboard: the entry's bytes are not in memory")

// Pin keeps the entry with this id for good: listed first, never
// evicted, and refused past the pinned budget.
func (h *History) Pin(id uint64) error {
	i := h.index(id)
	if i < 0 {
		return ErrEntryGone
	}
	e := &h.entries[i]
	switch {
	case e.pinned:
		return nil
	case e.p == nil:
		return errNotInMemory
	case h.pinnedSize+e.size > h.pinnedBudget:
		return fmt.Errorf("%w: %d of %d bytes pinned, the entry is %d bytes", ErrPinnedFull, h.pinnedSize, h.pinnedBudget, e.size)
	}
	h.account(*e, -1)
	e.pinned = true
	h.account(*e, 1)
	return nil
}

// Unpin returns the entry with this id to the rest of the history,
// where the budget may evict it. One that is not pinned stays as it is.
func (h *History) Unpin(id uint64) error {
	i := h.index(id)
	if i < 0 {
		return ErrEntryGone
	}
	if !h.entries[i].pinned {
		return nil
	}
	e := &h.entries[i]
	h.account(*e, -1)
	e.pinned = false
	h.account(*e, 1)
	h.evict()
	return nil
}

// shelf is where an entry stands: in the history, or with the pinned
// entries, each kept in a Store of its own.
type shelf uint8

const (
	historyShelf shelf = iota
	pinnedShelf
)

// shelves are both, in the order a snapshot lists them.
var shelves = [...]shelf{pinnedShelf, historyShelf}

func (e stored) shelf() shelf {
	if e.pinned {
		return pinnedShelf
	}
	return historyShelf
}

// restore adds entries the Store of on holds, oldest last, without
// their bytes.
func (h *History) restore(records []Record, on shelf) {
	for _, r := range records {
		e := stored{id: h.nextID, mime: r.Mime, size: r.Size, digest: r.Digest, summed: true, copies: 1, pinned: on == pinnedShelf, head: r.Head}
		h.nextID++
		h.entries = append(h.entries, e)
		h.account(e, 1)
	}
	h.evict()
}

// onDisk is an entry whose bytes are still only in a Store.
type onDisk struct {
	id  uint64
	on  shelf
	rec Record
}

// take gives a restored entry its bytes, reporting whether they told its
// head.
func (e *stored) take(p *payload) (learned bool) {
	e.p = p
	if e.head.known {
		return false
	}
	e.head = headOf(e.mime, p.bytes())
	return e.head.known
}

// listable reports that a listing can show the entry.
func (e *stored) listable() bool { return e.p != nil || e.head.known }

// unloaded lists the entries wanted whose bytes are still only on disk.
func (h *History) unloaded(wanted func(*stored) bool) []onDisk {
	var out []onDisk
	for i := range h.entries {
		if e := &h.entries[i]; e.p == nil && wanted(e) {
			out = append(out, onDisk{id: e.id, on: e.shelf(), rec: Record{Digest: e.digest, Mime: e.mime, Size: e.size, Head: e.head}})
		}
	}
	return out
}

// fill gives a restored entry its bytes, taking buf; false, buf not
// taken, when the entry left or was filled meanwhile, or the history
// closed.
func (h *History) fill(id uint64, buf memory.Slice[byte]) (filled, learned bool) {
	i := h.index(id)
	if i < 0 || h.entries[i].p != nil || h.closed {
		return false, false
	}
	return true, h.entries[i].take(newPayload(&h.mem, buf))
}

// heldEntry is an entry handed out for storing, its bytes (when in
// memory) held until released.
type heldEntry struct {
	id     uint64
	mime   string
	size   int
	p      *payload
	digest Digest
	head   Head
	summed bool
}

// held lists the entries on one shelf in order, holding the bytes of
// those in memory.
func (h *History) held(on shelf) []heldEntry {
	var out []heldEntry
	for _, e := range h.entries {
		if e.shelf() != on {
			continue
		}
		if e.p != nil {
			e.p.hold()
		}
		out = append(out, heldEntry{id: e.id, mime: e.mime, size: e.size, p: e.p, digest: e.digest, head: e.head, summed: e.summed})
	}
	return out
}

// setSummed remembers an entry's digest and head once summed.
func (h *History) setSummed(id uint64, d Digest, head Head) {
	if i := h.index(id); i >= 0 {
		e := &h.entries[i]
		e.digest, e.head, e.summed = d, head, true
	}
}

// Len reports how many entries are held.
func (h *History) Len() int { return len(h.entries) }

// ErrEntryGone is an entry that left the history since a row was drawn
// for it.
var ErrEntryGone = errors.New("clipboard: the entry is no longer in the history")

// Read copies out the bytes of the entry with this id.
func (h *History) Read(id uint64) ([]byte, error) {
	_, p, err := h.hold(id)
	if err != nil {
		return nil, err
	}
	defer p.release()
	return slices.Clone(p.bytes()), nil
}

// dropUnloaded forgets the unpinned entries whose bytes are still only
// on disk.
func (h *History) dropUnloaded() {
	h.entries = slices.DeleteFunc(h.entries, func(e stored) bool {
		if e.pinned || e.p != nil {
			return false
		}
		h.account(e, -1)
		return true
	})
}
