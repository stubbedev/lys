package imaptest

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapserver"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapserver/imapmemserver"
)

const (
	firstModSeq      = 1
	condStoreParam   = "CONDSTORE"
	qresyncParam     = "QRESYNC"
	modSeqItem       = "MODSEQ"
	highestModSeq    = "HIGHESTMODSEQ"
	changedSinceItem = "CHANGEDSINCE"
)

type condStore struct {
	user     *imapmemserver.User
	qresync  bool
	changing sync.RWMutex
	mu       sync.Mutex
	boxes    map[string]*modSeqs
}

type modSeqs struct {
	validity uint32
	highest  uint64
	flags    map[imap.UID]string
	of       map[imap.UID]uint64
	gone     map[imap.UID]uint64
}

func newCondStore(u *imapmemserver.User) *condStore {
	return &condStore{user: u, boxes: map[string]*modSeqs{}}
}

func newQResync(u *imapmemserver.User) *condStore {
	return &condStore{user: u, qresync: true, boxes: map[string]*modSeqs{}}
}

func (cs *condStore) offered() []string {
	if cs.qresync {
		return []string{condStoreParam, qresyncParam}
	}
	return []string{condStoreParam}
}

func (cs *condStore) connection() extension { return &condStoreConn{store: cs} }

func (m *modSeqs) apply(now map[imap.UID]string) {
	next := m.highest + 1
	changed := false
	for uid, flags := range now {
		if old, ok := m.flags[uid]; ok && old == flags {
			continue
		}
		m.flags[uid], m.of[uid], changed = flags, next, true
	}
	for uid := range m.flags {
		if _, ok := now[uid]; !ok {
			delete(m.flags, uid)
			delete(m.of, uid)
			m.gone[uid] = next
			changed = true
		}
	}
	if changed {
		m.highest = next
	}
}

func (cs *condStore) refresh(name string) error {
	validity, flags, err := snapshot(cs.user, name)
	if err != nil {
		return fmt.Errorf("read the flags of %q to number its changes: %w", name, err)
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	m := cs.boxes[name]
	if m == nil || m.validity != validity {
		m = &modSeqs{validity: validity, highest: firstModSeq, flags: map[imap.UID]string{}, of: map[imap.UID]uint64{}, gone: map[imap.UID]uint64{}}
		cs.boxes[name] = m
	}
	m.apply(flags)
	return nil
}

func (cs *condStore) highest(name string) (uint64, error) {
	if err := cs.refresh(name); err != nil {
		return 0, err
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.boxes[name].highest, nil
}

func (cs *condStore) modSeq(name string, uid imap.UID) (uint64, error) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	m := cs.boxes[name]
	if m == nil {
		return 0, fmt.Errorf("no modification sequences for %q", name)
	}
	seq, ok := m.of[uid]
	if !ok {
		return 0, fmt.Errorf("no modification sequence for uid %d of %q", uid, name)
	}
	return seq, nil
}

func (cs *condStore) changedSince(name string, uids []imap.UID, since uint64) (imap.UIDSet, error) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	m := cs.boxes[name]
	if m == nil {
		return nil, fmt.Errorf("no modification sequences for %q", name)
	}
	var changed imap.UIDSet
	for _, uid := range uids {
		if m.of[uid] > since {
			changed.AddNum(uid)
		}
	}
	return changed, nil
}

func (cs *condStore) resync(name string, q *imap.SelectQResync) []byte {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	m := cs.boxes[name]
	if m == nil || m.validity != q.UIDValidity {
		return nil
	}
	var vanished imap.UIDSet
	for uid, at := range m.gone {
		if at > q.ModSeq && (len(q.KnownUIDs) == 0 || q.KnownUIDs.Contains(uid)) {
			vanished.AddNum(uid)
		}
	}
	var out []byte
	if len(vanished) > 0 {
		out = fmt.Appendf(out, "* VANISHED (EARLIER) %s\r\n", vanished)
	}
	present := slices.Sorted(maps.Keys(m.flags))
	for i, uid := range present {
		if m.of[uid] > q.ModSeq {
			out = fmt.Appendf(out, "* %d FETCH (UID %d FLAGS (%s) %s (%d))\r\n", i+1, uid, strings.TrimSpace(m.flags[uid]), modSeqItem, m.of[uid])
		}
	}
	return out
}

func snapshot(u *imapmemserver.User, name string) (uint32, map[imap.UID]string, error) {
	sess := imapmemserver.NewUserSession(u)
	defer func() { _ = sess.Close() }()
	sel, err := sess.Select(name, &imap.SelectOptions{ReadOnly: true})
	if err != nil {
		return 0, nil, err
	}
	all, err := searchUIDs(sess, &imap.SearchCriteria{})
	if err != nil {
		return 0, nil, err
	}
	flags := make(map[imap.UID]string, len(all))
	for _, uid := range all {
		flags[uid] = ""
	}
	for _, f := range sel.Flags {
		with, err := searchUIDs(sess, &imap.SearchCriteria{Flag: []imap.Flag{f}})
		if err != nil {
			return 0, nil, err
		}
		for _, uid := range with {
			flags[uid] += string(f) + " "
		}
	}
	return sel.UIDValidity, flags, nil
}

func searchUIDs(sess imapserver.Session, criteria *imap.SearchCriteria) ([]imap.UID, error) {
	data, err := sess.Search(imapserver.NumKindUID, criteria, &imap.SearchOptions{})
	if err != nil {
		return nil, err
	}
	return data.AllUIDs(), nil
}

type condStoreConn struct {
	store *condStore

	mu       sync.Mutex
	enabled  bool
	selected string
	running  command
	since    uint64
	status   bool
	enable   []string
	highest  uint64
	resync   *imap.SelectQResync
	resynced []byte
}

func (c *condStoreConn) session(s imapserver.SessionIMAP4rev2) imapserver.SessionIMAP4rev2 {
	return &condStoreSession{SessionIMAP4rev2: s, conn: c}
}

func (c *condStoreConn) rewrite(cmd command, final []byte) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.running, c.since, c.status, c.enable, c.highest, c.resync, c.resynced = cmd, 0, false, nil, 0, nil, nil
	line := bytes.TrimSuffix(final, crlf)
	var out []byte
	enabling := false
	switch cmd.name {
	case "SELECT", "EXAMINE":
		out, c.resync, enabling = withoutSelectParams(line, c.store.qresync)
	case "STATUS":
		out, c.status = withoutStatusItem(line)
		enabling = c.status
	case "FETCH", "UID FETCH":
		out, c.since, enabling = withoutFetchModSeq(line, cmd)
	case "ENABLE":
		out, c.enable = withoutEnable(line, c.store.offered())
		enabling = len(c.enable) > 0
	default:
		return final
	}
	c.enabled = c.enabled || enabling
	return append(out, crlf...)
}

func trailingList(line []byte) (int, []string, bool) {
	if !bytes.HasSuffix(line, []byte(")")) {
		return 0, nil, false
	}
	depth := 0
	for i, ch := range slices.Backward(line) {
		switch ch {
		case ')':
			depth++
		case '(':
			depth--
			if depth == 0 {
				return i, strings.Fields(string(line[i+1 : len(line)-1])), true
			}
		}
	}
	return 0, nil, false
}

func withoutSelectParams(line []byte, qresync bool) ([]byte, *imap.SelectQResync, bool) {
	open, params, ok := trailingList(line)
	switch {
	case ok && len(params) == 1 && strings.EqualFold(params[0], condStoreParam):
		return bytes.Clone(bytes.TrimRight(line[:open], " ")), nil, true
	case ok && qresync && len(params) > 0 && strings.EqualFold(params[0], qresyncParam):
		q, valid := qresyncParams(strings.Join(params[1:], " "))
		if !valid {
			return bytes.Clone(line), nil, false
		}
		return bytes.Clone(bytes.TrimRight(line[:open], " ")), q, true
	}
	return bytes.Clone(line), nil, false
}

func qresyncParams(list string) (*imap.SelectQResync, bool) {
	if !strings.HasPrefix(list, "(") || !strings.HasSuffix(list, ")") {
		return nil, false
	}
	fields := strings.Fields(list[1 : len(list)-1])
	if len(fields) < 2 || len(fields) > 3 {
		return nil, false
	}
	validity, err := strconv.ParseUint(fields[0], 10, 32)
	if err != nil {
		return nil, false
	}
	modSeq, err := strconv.ParseUint(fields[1], 10, 63)
	if err != nil {
		return nil, false
	}
	q := &imap.SelectQResync{UIDValidity: uint32(validity), ModSeq: modSeq}
	if len(fields) == 3 {
		known, ok := uidSet(fields[2])
		if !ok {
			return nil, false
		}
		q.KnownUIDs = known
	}
	return q, true
}

func withoutStatusItem(line []byte) ([]byte, bool) {
	open, items, ok := trailingList(line)
	if !ok {
		return bytes.Clone(line), false
	}
	asked := len(items)
	items = slices.DeleteFunc(items, func(item string) bool { return strings.EqualFold(item, highestModSeq) })
	if len(items) == asked {
		return bytes.Clone(line), false
	}
	out := slices.Concat(line[:open], []byte("("+strings.Join(items, " ")+")"))
	return out, true
}

func uidSet(text string) (imap.UIDSet, bool) {
	var set imap.UIDSet
	for part := range strings.SplitSeq(text, ",") {
		lo, hi, isRange := strings.Cut(part, ":")
		start, err := strconv.ParseUint(lo, 10, 32)
		if err != nil || start == 0 {
			return nil, false
		}
		stop := start
		if isRange {
			if stop, err = strconv.ParseUint(hi, 10, 32); err != nil || stop == 0 {
				return nil, false
			}
		}
		set.AddRange(imap.UID(min(start, stop)), imap.UID(max(start, stop)))
	}
	return set, true
}

func withoutEnable(line []byte, offered []string) ([]byte, []string) {
	fields := strings.Fields(string(line))
	if len(fields) < 2 {
		return bytes.Clone(line), nil
	}
	var ours []string
	caps := slices.DeleteFunc(slices.Clone(fields[2:]), func(c string) bool {
		at := slices.IndexFunc(offered, func(o string) bool { return strings.EqualFold(o, c) })
		if at >= 0 {
			ours = append(ours, offered[at])
		}
		return at >= 0
	})
	if len(ours) == 0 {
		return bytes.Clone(line), nil
	}
	return []byte(strings.Join(append(fields[:2:2], caps...), " ")), ours
}

func withoutFetchModSeq(line []byte, cmd command) ([]byte, uint64, bool) {
	toks := tokenize(line)
	at := 2 + len(strings.Fields(cmd.name))
	if len(toks) < at+1 || len(toks) > at+2 {
		return bytes.Clone(line), 0, false
	}
	atts := toks[at]
	att, asked := withoutModSeqItem(string(line[atts.start:atts.end]))
	rest := line[atts.end:]
	var since uint64
	if len(toks) == at+2 {
		mods := toks[at+1]
		if n, ok := changedSince(string(line[mods.start:mods.end])); ok {
			since, rest = n, nil
		}
	}
	return slices.Concat(line[:atts.start], []byte(att), rest), since, asked || since > 0
}

func withoutModSeqItem(att string) (string, bool) {
	list := strings.HasPrefix(att, "(") && strings.HasSuffix(att, ")")
	var items []string
	if list {
		inner := att[1 : len(att)-1]
		for _, t := range tokenize([]byte(inner)) {
			items = append(items, inner[t.start:t.end])
		}
	} else {
		items = []string{att}
	}
	asked := len(items)
	items = slices.DeleteFunc(items, func(item string) bool { return strings.EqualFold(item, modSeqItem) })
	switch {
	case len(items) == asked:
		return att, false
	case len(items) == 0:
		items = []string{"UID"}
	}
	if list {
		return "(" + strings.Join(items, " ") + ")", true
	}
	return items[0], true
}

func changedSince(mods string) (uint64, bool) {
	if !strings.HasPrefix(mods, "(") || !strings.HasSuffix(mods, ")") {
		return 0, false
	}
	fields := strings.Fields(mods[1 : len(mods)-1])
	if len(fields) != 2 || !strings.EqualFold(fields[0], changedSinceItem) {
		return 0, false
	}
	n, err := strconv.ParseUint(fields[1], 10, 63)
	if err != nil || n == 0 {
		return 0, false
	}
	return n, true
}

type span struct{ start, end int }

func tokenize(line []byte) []span {
	var out []span
	for i := 0; i < len(line); {
		if line[i] == ' ' {
			i++
			continue
		}
		start, depth := i, 0
		for ; i < len(line) && (depth > 0 || line[i] != ' '); i++ {
			switch line[i] {
			case '"':
				i = closingQuote(line, i)
			case '(', '[':
				depth++
			case ')', ']':
				depth--
			}
		}
		out = append(out, span{start, i})
	}
	return out
}

func closingQuote(line []byte, open int) int {
	for i := open + 1; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '"':
			return i
		}
	}
	return len(line) - 1
}

var (
	fetchHead   = regexp.MustCompile(`^\* \d+ FETCH `)
	fetchUID    = regexp.MustCompile(`^\* \d+ FETCH \(UID (\d+)`)
	statusHead  = []byte("* STATUS ")
	enabledHead = regexp.MustCompile(`^\* ENABLED( |\r\n)`)
	okAfterTag  = regexp.MustCompile(`^\S+ OK`)
	capsCode    = regexp.MustCompile(`\[CAPABILITY [^\]]*`)
	capsData    = regexp.MustCompile(`^\* CAPABILITY .*`)
)

func withOffered(line []byte, offered []string) []byte {
	at := capsCode.FindIndex(line)
	if at == nil {
		at = capsData.FindIndex(bytes.TrimSuffix(line, crlf))
	}
	if at == nil {
		return line
	}
	return slices.Concat(line[:at[1]], []byte(" "+strings.Join(offered, " ")), line[at[1]:])
}

func (c *condStoreConn) respond(seg segment) ([]byte, error) {
	c.mu.Lock()
	enabled, selected, running, status, enable, highest, resynced := c.enabled, c.selected, c.running, c.status, c.enable, c.highest, c.resynced
	c.mu.Unlock()
	if seg.first {
		seg.line = withOffered(seg.line, c.store.offered())
	}
	switch {
	case seg.kind == untagged && seg.first && enabled && fetchHead.Match(seg.line):
		return c.withModSeq(seg.line, selected)
	case seg.kind == untagged && seg.final && status && bytes.HasPrefix(seg.head, statusHead):
		return withStatusModSeq(seg.line, highest)
	case seg.kind == untagged && len(enable) > 0 && enabledHead.Match(seg.line):
		return slices.Concat(bytes.TrimSuffix(seg.line, crlf), []byte(" "+strings.Join(enable, " ")), crlf), nil
	case seg.kind == completion && (running.name == "SELECT" || running.name == "EXAMINE") && highest > 0 && okAfterTag.Match(seg.line):
		return slices.Concat(fmt.Appendf(nil, "* OK [%s %d] Highest\r\n", highestModSeq, highest), resynced, seg.line), nil
	}
	return seg.line, nil
}

func (c *condStoreConn) withModSeq(line []byte, mailbox string) ([]byte, error) {
	m := fetchUID.FindSubmatchIndex(line)
	if m == nil {
		return nil, fmt.Errorf("a FETCH response without its UID first: %q", line)
	}
	uid, err := strconv.ParseUint(string(line[m[2]:m[3]]), 10, 32)
	if err != nil {
		return nil, fmt.Errorf("the UID of %q: %w", line, err)
	}
	seq, err := c.store.modSeq(mailbox, imap.UID(uid))
	if err != nil {
		return nil, err
	}
	return slices.Concat(line[:m[1]], fmt.Appendf(nil, " %s (%d)", modSeqItem, seq), line[m[1]:]), nil
}

func withStatusModSeq(line []byte, highest uint64) ([]byte, error) {
	body := bytes.TrimSuffix(line, crlf)
	if !bytes.HasSuffix(body, []byte(")")) {
		return nil, fmt.Errorf("a STATUS response without its item list last: %q", line)
	}
	sep := " "
	if bytes.HasSuffix(body, []byte("()")) {
		sep = ""
	}
	return slices.Concat(body[:len(body)-1], fmt.Appendf(nil, "%s%s %d)", sep, highestModSeq, highest), crlf), nil
}

func (c *condStoreConn) mailbox() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.selected
}

func (c *condStoreConn) entered(name string, highest uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.selected, c.highest = name, highest
	if name != "" && c.resync != nil {
		c.resynced = c.store.resync(name, c.resync)
	}
}

func (c *condStoreConn) asksStatusModSeq() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

func (c *condStoreConn) answerStatus(highest uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.highest = highest
}

func (c *condStoreConn) changedSinceAsked() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.since
}

type condStoreSession struct {
	imapserver.SessionIMAP4rev2
	conn *condStoreConn
}

func (s *condStoreSession) Select(name string, options *imap.SelectOptions) (*imap.SelectData, error) {
	st := s.conn.store
	st.changing.RLock()
	defer st.changing.RUnlock()
	s.conn.entered("", 0)
	data, err := s.SessionIMAP4rev2.Select(name, options)
	if err != nil {
		return nil, err
	}
	highest, err := st.highest(name)
	if err != nil {
		return nil, err
	}
	data.HighestModSeq = highest
	s.conn.entered(name, highest)
	return data, nil
}

func (s *condStoreSession) Unselect() error {
	s.conn.entered("", 0)
	return s.SessionIMAP4rev2.Unselect()
}

func (s *condStoreSession) Status(name string, options *imap.StatusOptions) (*imap.StatusData, error) {
	st := s.conn.store
	st.changing.RLock()
	defer st.changing.RUnlock()
	data, err := s.SessionIMAP4rev2.Status(name, options)
	if err != nil || !s.conn.asksStatusModSeq() {
		return data, err
	}
	highest, err := st.highest(name)
	if err != nil {
		return nil, err
	}
	data.HighestModSeq = highest
	s.conn.answerStatus(highest)
	return data, nil
}

func (s *condStoreSession) Poll(w *imapserver.UpdateWriter, allowExpunge bool) error {
	st := s.conn.store
	st.changing.RLock()
	defer st.changing.RUnlock()
	return s.SessionIMAP4rev2.Poll(w, allowExpunge)
}

func (s *condStoreSession) Append(mailbox string, r imap.LiteralReader, options *imap.AppendOptions) (*imap.AppendData, error) {
	st := s.conn.store
	st.changing.Lock()
	defer st.changing.Unlock()
	data, err := s.SessionIMAP4rev2.Append(mailbox, r, options)
	if err != nil {
		return nil, err
	}
	return data, st.refresh(mailbox)
}

func (s *condStoreSession) Expunge(w *imapserver.ExpungeWriter, uids *imap.UIDSet) error {
	st := s.conn.store
	st.changing.Lock()
	defer st.changing.Unlock()
	if err := s.SessionIMAP4rev2.Expunge(w, uids); err != nil {
		return err
	}
	return st.refresh(s.conn.mailbox())
}

func (s *condStoreSession) Copy(numSet imap.NumSet, dest string) (*imap.CopyData, error) {
	st := s.conn.store
	st.changing.Lock()
	defer st.changing.Unlock()
	data, err := s.SessionIMAP4rev2.Copy(numSet, dest)
	if err != nil {
		return nil, err
	}
	return data, st.refresh(dest)
}

func (s *condStoreSession) Move(w *imapserver.MoveWriter, numSet imap.NumSet, dest string) error {
	st := s.conn.store
	st.changing.Lock()
	defer st.changing.Unlock()
	if err := s.SessionIMAP4rev2.Move(w, numSet, dest); err != nil {
		return err
	}
	return errors.Join(st.refresh(s.conn.mailbox()), st.refresh(dest))
}

func (s *condStoreSession) Store(w *imapserver.FetchWriter, numSet imap.NumSet, flags *imap.StoreFlags, options *imap.StoreOptions) error {
	st := s.conn.store
	st.changing.Lock()
	defer st.changing.Unlock()
	silent := *flags
	silent.Silent = true
	if err := s.SessionIMAP4rev2.Store(w, numSet, &silent, options); err != nil {
		return err
	}
	if err := st.refresh(s.conn.mailbox()); err != nil {
		return err
	}
	if flags.Silent {
		return nil
	}
	return s.SessionIMAP4rev2.Fetch(w, numSet, &imap.FetchOptions{UID: true, Flags: true})
}

func (s *condStoreSession) Fetch(w *imapserver.FetchWriter, numSet imap.NumSet, options *imap.FetchOptions) error {
	st := s.conn.store
	if slices.ContainsFunc(options.BodySection, func(bs *imap.FetchItemBodySection) bool { return !bs.Peek }) {
		st.changing.Lock()
		defer st.changing.Unlock()
		seen := &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagSeen}}
		if err := s.SessionIMAP4rev2.Store(w, numSet, seen, &imap.StoreOptions{}); err != nil {
			return err
		}
		if err := st.refresh(s.conn.mailbox()); err != nil {
			return err
		}
		withFlags := *options
		withFlags.Flags = true
		return s.fetchChanged(w, numSet, &withFlags)
	}
	st.changing.RLock()
	defer st.changing.RUnlock()
	return s.fetchChanged(w, numSet, options)
}

func (s *condStoreSession) fetchChanged(w *imapserver.FetchWriter, numSet imap.NumSet, options *imap.FetchOptions) error {
	since := s.conn.changedSinceAsked()
	if since == 0 {
		return s.SessionIMAP4rev2.Fetch(w, numSet, options)
	}
	var criteria imap.SearchCriteria
	switch set := numSet.(type) {
	case imap.SeqSet:
		criteria.SeqNum = []imap.SeqSet{set}
	case imap.UIDSet:
		criteria.UID = []imap.UIDSet{set}
	default:
		return fmt.Errorf("fetch the messages %v changed since %d: an unknown kind of set", numSet, since)
	}
	uids, err := searchUIDs(s.SessionIMAP4rev2, &criteria)
	if err != nil {
		return err
	}
	changed, err := s.conn.store.changedSince(s.conn.mailbox(), uids, since)
	if err != nil || len(changed) == 0 {
		return err
	}
	return s.SessionIMAP4rev2.Fetch(w, changed, options)
}
