package search

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"slices"
	"unicode/utf16"
)

// Chromium's session file (components/sessions/core): a header of the
// signature and a version, then commands, each a little-endian uint16 of
// its size counting the id byte, the id, and its payload.
const (
	snssSignature = "SNSS"
	// snssVersion and snssVersionMarker are the unencrypted versions a
	// session is written in.
	snssVersion       = 1
	snssVersionMarker = 3
)

// The session commands a tab list is read from
// (session_service_commands.cc); the rest are passed over.
const (
	snssSetTabWindow                     = 0
	snssSetTabIndexInWindow              = 2
	snssUpdateTabNavigation              = 6
	snssSetSelectedNavigationIndex       = 7
	snssSetSelectedTabInIndex            = 8
	snssTabNavigationPathPrunedFromFront = 11
	snssTabClosed                        = 16
	snssWindowClosed                     = 17
	snssTabNavigationPathPruned          = 24
)

var errSessionCorrupt = errors.New("corrupt Chromium session command")

// snssTab is a tab as the commands leave it.
type snssTab struct {
	window, index, current int32
	navigations            map[int32]browserPage
}

// snssSession is the windows and tabs the commands leave open.
type snssSession struct {
	tabs     map[int32]*snssTab
	selected map[int32]int32
	closed   map[int32]bool
}

func (s *snssSession) tab(id int32) *snssTab {
	t := s.tabs[id]
	if t == nil {
		t = &snssTab{navigations: map[int32]browserPage{}}
		s.tabs[id] = t
	}
	return t
}

// parseChromiumSession is the open tabs of a Chromium session file, by
// window and then their place in it, each at its current page.
func parseChromiumSession(raw []byte) ([]browserTab, error) {
	if len(raw) < 8 || string(raw[:4]) != snssSignature {
		return nil, errors.New("not a Chromium session file")
	}
	if v := binary.LittleEndian.Uint32(raw[4:8]); v != snssVersion && v != snssVersionMarker {
		return nil, fmt.Errorf("a Chromium session file of version %d", v)
	}
	s := &snssSession{tabs: map[int32]*snssTab{}, selected: map[int32]int32{}, closed: map[int32]bool{}}
	for rest := raw[8:]; len(rest) > 0; {
		if len(rest) < 2 {
			return nil, errSessionCorrupt
		}
		size := int(binary.LittleEndian.Uint16(rest))
		if size < 1 || len(rest)-2 < size {
			return nil, errSessionCorrupt
		}
		if err := s.apply(rest[2], rest[3:2+size]); err != nil {
			return nil, err
		}
		rest = rest[2+size:]
	}
	return s.open(), nil
}

// apply reads one command into s.
func (s *snssSession) apply(id byte, payload []byte) error {
	ints, ok := readInt32s(payload, snssPayloadInts[id])
	if !ok {
		return fmt.Errorf("%w: command %d of %d bytes", errSessionCorrupt, id, len(payload))
	}
	switch id {
	case snssSetTabWindow:
		s.tab(ints[1]).window = ints[0]
	case snssSetTabIndexInWindow:
		s.tab(ints[0]).index = ints[1]
	case snssSetSelectedNavigationIndex:
		s.tab(ints[0]).current = ints[1]
	case snssSetSelectedTabInIndex:
		s.selected[ints[0]] = ints[1]
	case snssTabClosed:
		delete(s.tabs, ints[0])
	case snssWindowClosed:
		s.closed[ints[0]] = true
	case snssTabNavigationPathPrunedFromFront:
		s.tab(ints[0]).prune(0, ints[1])
	case snssTabNavigationPathPruned:
		s.tab(ints[0]).prune(ints[1], ints[2])
	case snssUpdateTabNavigation:
		return s.navigation(payload)
	}
	return nil
}

// snssPayloadInts is how many int32s lead each command's payload: the
// session id first. A closed tab's or window's close time follows its id.
var snssPayloadInts = map[byte]int{
	snssSetTabWindow: 2, snssSetTabIndexInWindow: 2, snssSetSelectedNavigationIndex: 2, snssSetSelectedTabInIndex: 2,
	snssTabClosed: 1, snssWindowClosed: 1, snssTabNavigationPathPrunedFromFront: 2, snssTabNavigationPathPruned: 3,
}

// readInt32s is the first n native-endian int32s of payload.
func readInt32s(payload []byte, n int) ([3]int32, bool) {
	var out [3]int32
	if len(payload) < 4*n {
		return out, false
	}
	for i := range n {
		out[i] = int32(binary.LittleEndian.Uint32(payload[4*i:])) //nolint:gosec // a session id is an int32 as written
	}
	return out, true
}

// navigation reads an UpdateTabNavigation: a pickle of the tab's id, the
// entry's index, its URL and its title (serialized_navigation_entry.cc).
func (s *snssSession) navigation(payload []byte) error {
	p := pickle{data: payload}
	if _, ok := p.uint32(); !ok {
		return errSessionCorrupt
	}
	tab, ok1 := p.int32()
	index, ok2 := p.int32()
	url, ok3 := p.string()
	title, ok4 := p.string16()
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return fmt.Errorf("%w: a navigation", errSessionCorrupt)
	}
	s.tab(tab).navigations[index] = browserPage{url: url, title: title}
	return nil
}

// prune drops count navigations from index on, as the tab's history was
// cut, moving those after it down and the current one with them.
func (t *snssTab) prune(index, count int32) {
	if index < 0 || count <= 0 {
		return
	}
	kept := make(map[int32]browserPage, len(t.navigations))
	for i, nav := range t.navigations {
		switch {
		case i < index:
			kept[i] = nav
		case i >= index+count:
			kept[i-count] = nav
		}
	}
	t.navigations = kept
	switch {
	case t.current >= index+count:
		t.current -= count
	case t.current >= index:
		t.current = max(index-1, 0)
	}
}

// open is the tabs of the windows still open, at their current pages,
// ordered by window and place.
func (s *snssSession) open() []browserTab {
	ids := slices.SortedFunc(maps.Keys(s.tabs), func(a, b int32) int {
		ta, tb := s.tabs[a], s.tabs[b]
		return cmp.Or(cmp.Compare(ta.window, tb.window), cmp.Compare(ta.index, tb.index), cmp.Compare(a, b))
	})
	var out []browserTab
	for _, id := range ids {
		t := s.tabs[id]
		nav, ok := t.navigations[t.current]
		if !ok || s.closed[t.window] {
			continue
		}
		out = append(out, browserTab{page: nav, window: int(t.window), selected: s.selected[t.window] == t.index})
	}
	return out
}

// pickle reads Chromium's base::Pickle: a uint32 payload size, then
// values each padded to four bytes, a string as its int32 byte length
// and bytes, a UTF-16 string as its int32 length in code units and
// theirs.
type pickle struct {
	data []byte
	at   int
}

// take is the next n bytes, the read moved past their padding.
func (p *pickle) take(n int) ([]byte, bool) {
	if n < 0 || n > len(p.data)-p.at {
		return nil, false
	}
	out := p.data[p.at : p.at+n]
	p.at = min(p.at+(n+3)&^3, len(p.data))
	return out, true
}

func (p *pickle) uint32() (uint32, bool) {
	b, ok := p.take(4)
	if !ok {
		return 0, false
	}
	return binary.LittleEndian.Uint32(b), true
}

func (p *pickle) int32() (int32, bool) {
	v, ok := p.uint32()
	return int32(v), ok //nolint:gosec // an int32 as written
}

func (p *pickle) string() (string, bool) {
	n, ok := p.int32()
	if !ok {
		return "", false
	}
	b, ok := p.take(int(n))
	return string(b), ok
}

func (p *pickle) string16() (string, bool) {
	n, ok := p.int32()
	if !ok || n < 0 {
		return "", false
	}
	b, ok := p.take(2 * int(n))
	if !ok {
		return "", false
	}
	units := make([]uint16, n)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(units)), true
}
