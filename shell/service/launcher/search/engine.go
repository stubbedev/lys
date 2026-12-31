package search

import (
	"cmp"
	"context"
	"log"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/launchermatch"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
)

// Row is one line of the list: a section heading (Header set) or an
// entry. It points at its entry rather than copying it, and a row of the
// list is 80 bytes, so a frame costs little whatever an entry holds.
type Row struct {
	// Header is a heading's text; "" for an entry.
	Header string
	// Entry is the row; nil for a heading. It is never written after its
	// provider published it.
	Entry *Entry

	prov Provider
	// matched is a row whose title the query is matched against; an
	// answer's text is the answer rather than a match.
	matched bool
	// quick is the hint saying the row's quick key, "" for none.
	quick string
}

// QuickHint says the row's quick key: the shortest start of a query
// that picks it on its own, learned from what it was picked for; "" for
// none.
func (r Row) QuickHint() string { return r.quick }

// Mark is the row as marked, to act on with others (a Marker's), and
// whether it can be.
func (r Row) Mark() (Mark, bool) {
	m, ok := markerOf(r.prov)
	if !ok || r.Entry == nil || !m.Markable(*r.Entry) {
		return Mark{}, false
	}
	return Mark{prov: r.prov, marker: m, entry: *r.Entry}, true
}

// is reports whether r is prov's row entry.
func (r Row) is(prov Provider, entry *Entry) bool {
	return r.prov == prov && r.Entry.ID == entry.ID
}

// Marks reports whether mark is this row's, across queries.
func (r Row) Marks(mark Mark) bool {
	return r.Entry != nil && r.prov == mark.prov && r.Entry.ID == mark.entry.ID
}

// Section is the title of the section the row's provider fills.
func (r Row) Section() string { return r.prov.Spec().Section.Title() }

// Actions lists the row's actions, the default first.
func (r Row) Actions() []Action {
	if r.prov == nil {
		return nil
	}
	return r.prov.Actions(*r.Entry)
}

// RowID is r's ID at a level with scopes: its source and entry ID.
func (r Row) RowID(level *Level) (rowid.ID, bool) {
	if level == nil || r.Entry == nil || r.Entry.ID == "" {
		return "", false
	}
	for _, sc := range level.Scopes {
		if slices.Contains(sc.Providers, r.prov) {
			return rowid.New(sc.Source, r.Entry.ID), true
		}
	}
	return "", false
}

// TakesQuery reports whether Tab hands the row the query typed, as an
// argument it takes.
func (r Row) TakesQuery() bool {
	t, ok := providerAs[QueryTaker](r.prov)
	return ok && r.Entry != nil && t.TakesQuery(*r.Entry)
}

// AppendHighlights appends the positions in the title, counted in
// grapheme clusters, of the characters q matched. It is computed when
// asked, so only rows on screen pay for it, on the reader's own q and
// buffer.
func (r Row) AppendHighlights(dst []int, q *launchermatch.FuzzyQuery) []int {
	if !r.matched {
		return dst
	}
	return q.AppendTitle(dst, r.Entry.Title, r.Entry.Subtitle, r.Entry.SubtitleFit)
}

// Beside is what r's row says beside its title for q: its subtitle, and the
// keywords that q matched where nothing it shows has them, which unseen
// collects.
func (r Row) Beside(unseen []string, q *launchermatch.FuzzyQuery) (text string, grown []string) {
	if !r.matched {
		return r.Entry.Subtitle, unseen
	}
	unseen = q.AppendUnseen(unseen, r.Entry.Keywords, r.Entry.Title, r.Entry.Alert, r.Entry.Subtitle)
	if len(unseen) == 0 {
		return r.Entry.Subtitle, unseen
	}
	return i18n.Detail(r.Entry.Subtitle, strings.Join(unseen, " ")), unseen
}

// AppendBeside is AppendHighlights of text, which Beside has the row say: the
// words q found there and not in the title.
func (r Row) AppendBeside(dst []int, text string, q *launchermatch.FuzzyQuery) []int {
	if !r.matched {
		return dst
	}
	return q.AppendBeside(dst, r.Entry.Title, text, r.Entry.SubtitleFit)
}

// Frame is everything the panel shows for one state of the search.
type Frame struct {
	// Depth is how many levels sit under this one; 0 is the root.
	Depth int
	// Title, Placeholder, Message, Mask and SubmitTitle are the level's.
	Title, Placeholder, Message string
	Mask                        bool
	SubmitTitle                 string
	// Scope is the chip naming the source the search is narrowed to, ""
	// while it searches them all.
	Scope string
	// CanSubmit is Enter accepting the typed text with no row selected.
	CanSubmit bool
	// Query is the text these rows answer.
	Query string
	// QuerySeq is the last edit of the field the engine had seen. A panel
	// that has sent a later one keeps its text: what was typed since must
	// not be overwritten by a frame that predates it.
	QuerySeq uint64
	// SetField asks the panel to put Field in the search field: a level
	// was entered or left, or an action set the query.
	SetField bool
	Field    string
	// Late marks rows that arrived while the query stood still: the
	// selection stays on the row it is on.
	Late bool
	// Rows are the list. They stay the receiver's until it hands them
	// back with Engine.Recycle.
	Rows []Row
	// QuickAI reports whether Tab asks AI the typed query.
	QuickAI bool
	// Chat is the conversation the level shows, nil for one of rows.
	Chat Chat
}

// Sink receives the engine's results; both run through deliver, on the
// UI loop.
type Sink interface {
	// Results is a new list.
	Results(Frame)
	// Finish ends the session with o.
	Finish(o Ending)
	// Notice says something in the footer without changing the list.
	Notice(message string)
}

// KeptSink hears an action that left the panel open.
type KeptSink interface {
	ActionKept()
}

// cmdKind is a panel -> engine command's kind.
type cmdKind uint8

const (
	cmdQuery cmdKind = iota + 1
	cmdActivate
	cmdSubmit
	cmdActions
	cmdBack
	cmdPublish
	cmdMarkedActions
	cmdScope
	cmdPassQuery
	cmdAskAI
	cmdChat
	cmdChatActions
	cmdAttach
	cmdChoosePicture
)

// engineCmd is one command, a plain value, so sending one per keystroke
// boxes nothing.
type engineCmd struct {
	kind cmdKind
	// text is a query or a submission; id a row.
	text, id string
	seq      uint64
	action   int
	state    *levelState
	load     uint64
	ask      uint64
	corpus   *corpus
	entries  []Entry
	marks    []Mark
	target   conversation.Target
	pictures []PictureSource
}

// levelState is one level on the stack, with the query it was left at.
type levelState struct {
	ctx      context.Context
	level    *Level
	corpora  []*corpus
	query    string
	sections []Section
	// scope is the source the search is narrowed to, nil for all.
	scope  *Scope
	cancel context.CancelFunc
	load   uint64
	// learned is the score each key's history added as the level last
	// loaded, so a use of it with the panel open moves no row under the
	// selection.
	learned map[string]int
	// actions marks a row's actions panel.
	actions bool
}

// frameBox is a pooled frame with its delivery bound once, so delivering
// one allocates no closure.
type frameBox struct {
	frame Frame
	run   func()
}

// Engine is one session's search, on its own goroutine: providers load
// beside it and publish into it, queries are answered in order, and a
// query already overtaken by a newer one is skipped, so typing fast
// costs one answer rather than one per key. Answering a query reuses its
// memory: only what a provider's answer or the query's own text needs is
// allocated.
type Engine struct {
	sink    Sink
	deliver func(func())
	freq    *Frecency

	mu    sync.Mutex
	queue []engineCmd
	head  int
	// freeRows and freeBoxes come back from the UI loop.
	freeRows  [][]Row
	freeBoxes []*frameBox

	wake   chan struct{}
	cancel context.CancelFunc
	done   chan struct{}

	// load runs a Loader: follow, or list for a search asked once.
	load func(ctx context.Context, l Loader, publish func([]Entry))

	stack []*levelState
	rows  []Row
	// seq is the last edit of the search field answered.
	seq uint64

	// What one query's answer works in, reused.
	matcher
	sections  []sectionRows
	secBuf    [sectionCount][]ranked
	boosts    map[string]int
	emptyCand []ranked
	// suggestBuf is one Suggester's rows an empty query suggests.
	suggestBuf []ranked
	// favs are the favourites an empty query listed, so nothing lists
	// them twice.
	favs []Row
	// learned is the score each key's history adds and quick the quick
	// keys learned, by key, read as the session opened; hints say the
	// quick keys of the rows shown so far.
	learned map[string]int
	quick   map[string]string
	hints   map[string]string
}

// EngineDeps is what an engine runs over and through: Spawn starts the
// goroutine it works on, which ends once the engine and its providers
// have all returned; Root is the level it answers, and Then, nil for
// nothing, what it does once the root's first frame is out (what a row
// RunRow ran asks of the panel); OpenFrecency runs on that goroutine,
// as it reads the disk, and nil learns nothing; Sink takes its frames,
// which Deliver hops onto the UI loop.
type EngineDeps struct {
	Spawn        func(func())
	Root         *Level
	Then         Outcome
	OpenFrecency func() (*Frecency, error)
	Sink         Sink
	Deliver      func(func())
}

// Start runs the engine d describes.
func Start(d EngineDeps) *Engine {
	ctx, cancel := context.WithCancel(context.Background())
	e := newEngine()
	e.sink, e.deliver, e.cancel = d.Sink, d.Deliver, cancel
	d.Spawn(func() { e.run(ctx, d.Root, d.Then, d.OpenFrecency) })
	return e
}

func newEngine() *Engine {
	return &Engine{load: follow, wake: make(chan struct{}, 1), done: make(chan struct{}), boosts: map[string]int{}, hints: map[string]string{}}
}

// learn reads what f learned; nil learned nothing.
func (e *Engine) learn(f *Frecency) {
	e.freq = f
	if f != nil {
		e.learned, e.quick = f.Boosts(), f.QuickKeys()
	}
}

func (e *Engine) send(c engineCmd) {
	e.mu.Lock()
	e.queue = append(e.queue, c)
	e.mu.Unlock()
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

// SetQuery answers text; seq numbers the edit, so a frame can say which
// edits it has seen.
func (e *Engine) SetQuery(text string, seq uint64) {
	e.send(engineCmd{kind: cmdQuery, text: text, seq: seq})
}

// Activate runs action number action of the row with this id.
func (e *Engine) Activate(id string, action int) {
	e.send(engineCmd{kind: cmdActivate, id: id, action: action})
}

// Submit is Enter with no row: the level's Submit gets the text.
func (e *Engine) Submit(text string) { e.send(engineCmd{kind: cmdSubmit, text: text}) }

// ShowActions enters the actions panel of the row with this id.
func (e *Engine) ShowActions(id string) { e.send(engineCmd{kind: cmdActions, id: id}) }

// ShowMarkedActions enters the actions panel of the rows marked, in
// the order they were.
func (e *Engine) ShowMarkedActions(marks []Mark) {
	e.send(engineCmd{kind: cmdMarkedActions, marks: slices.Clone(marks)})
}

// Narrow keeps the root's search to its n-th (1-based) scope, as Ctrl+n
// does; a number past its scopes changes nothing.
func (e *Engine) Narrow(n int) { e.send(engineCmd{kind: cmdScope, action: n}) }

// Widen lets the root's search reach every source again.
func (e *Engine) Widen() { e.send(engineCmd{kind: cmdScope}) }

// PassQuery hands the query typed to the row with this id, one that takes
// an argument, as Tab does.
func (e *Engine) PassQuery(id string) { e.send(engineCmd{kind: cmdPassQuery, id: id}) }

// AskAI asks the level's Quick AI the query typed.
func (e *Engine) AskAI() { e.send(engineCmd{kind: cmdAskAI}) }

// ActOnChat runs action number action of what the level's chat offers for
// t.
func (e *Engine) ActOnChat(t conversation.Target, action int) {
	e.send(engineCmd{kind: cmdChat, target: t, action: action})
}

// AttachToChat attaches the pictures from holds to the next message of the
// level's chat; what is sent after it waits for them.
func (e *Engine) AttachToChat(from []PictureSource) {
	e.send(engineCmd{kind: cmdAttach, pictures: from})
}

// ChoosePicture enters the level a picture to attach is picked in.
func (e *Engine) ChoosePicture() { e.send(engineCmd{kind: cmdChoosePicture}) }

// ShowChatActions enters the actions panel of t in the level's chat.
func (e *Engine) ShowChatActions(t conversation.Target) {
	e.send(engineCmd{kind: cmdChatActions, target: t})
}

// Back leaves the current level; at the root it finishes with Cancel.
func (e *Engine) Back() { e.send(engineCmd{kind: cmdBack}) }

// Recycle hands a frame's rows back once nothing reads them.
func (e *Engine) Recycle(rows []Row) {
	if cap(rows) == 0 {
		return
	}
	clear(rows)
	e.mu.Lock()
	e.freeRows = append(e.freeRows, rows[:0])
	e.mu.Unlock()
}

// Stop ends the engine and every provider it started. It does not wait:
// the UI loop calls it, and an action in flight may still be finishing.
func (e *Engine) Stop() { e.cancel() }

// Done closes once the engine and its providers have all returned.
func (e *Engine) Done() <-chan struct{} { return e.done }

// next takes the next command, dropping a query a later one overtook
// and a publish a later one for the same corpus replaced. The queue's
// memory is reused once it drains.
func (e *Engine) next(ctx context.Context) (engineCmd, bool) {
	for {
		e.mu.Lock()
		for e.head < len(e.queue) {
			c := e.queue[e.head]
			e.queue[e.head] = engineCmd{}
			e.head++
			rest := e.queue[e.head:]
			if e.head == len(e.queue) {
				e.queue, e.head = e.queue[:0], 0
			}
			if overtaken(&c, rest) {
				continue
			}
			e.mu.Unlock()
			return c, true
		}
		e.mu.Unlock()
		select {
		case <-ctx.Done():
			return engineCmd{}, false
		case <-e.wake:
		}
	}
}

// overtaken reports whether a command still queued makes c moot.
func overtaken(c *engineCmd, rest []engineCmd) bool {
	if o := cmdKinds[c.kind].overtaken; o != nil {
		return o(c, rest)
	}
	return false
}

// cmdKindOf is what the engine does with a command of one kind, and
// what overtakes it (nil: nothing does).
type cmdKindOf struct {
	run       func(e *Engine, ctx context.Context, c *engineCmd, loads *sync.WaitGroup)
	overtaken func(c *engineCmd, rest []engineCmd) bool
}

// cmdKinds holds a cmdKindOf for every cmdKind.
var cmdKinds = [...]cmdKindOf{
	cmdQuery: {
		run: func(e *Engine, _ context.Context, c *engineCmd, loads *sync.WaitGroup) {
			e.seq = c.seq
			st := e.top()
			shortened := st.setQuery(c.text)
			e.ask(st, loads)
			e.frame(frameOpts{setField: shortened})
		},
		// Only an adjacent query: anything between (an accept) must see
		// the text it was typed after.
		overtaken: func(_ *engineCmd, rest []engineCmd) bool { return len(rest) > 0 && rest[0].kind == cmdQuery },
	},
	cmdActivate: {run: func(e *Engine, ctx context.Context, c *engineCmd, loads *sync.WaitGroup) { e.activate(ctx, c, loads) }},
	cmdSubmit: {run: func(e *Engine, ctx context.Context, c *engineCmd, loads *sync.WaitGroup) {
		if s := e.top().level.Submit; s != nil {
			e.applyAction(ctx, s(ctx, c.text), loads)
		}
	}},
	cmdActions: {run: func(e *Engine, ctx context.Context, c *engineCmd, loads *sync.WaitGroup) {
		e.pushActions(ctx, c.id, loads)
	}},
	cmdMarkedActions: {run: func(e *Engine, ctx context.Context, c *engineCmd, loads *sync.WaitGroup) {
		e.pushMarkedActions(ctx, c.marks, loads)
	}},
	cmdBack: {run: func(e *Engine, _ context.Context, _ *engineCmd, _ *sync.WaitGroup) { e.back() }},
	cmdScope: {run: func(e *Engine, _ context.Context, c *engineCmd, loads *sync.WaitGroup) {
		st := e.top()
		sc := numberedScope(st.level.Scopes, c.action)
		if sc == nil && c.action != 0 || sc == st.scope {
			return
		}
		st.narrow(sc)
		e.ask(st, loads)
		e.frame(frameOpts{})
	}},
	cmdPassQuery: {run: func(e *Engine, ctx context.Context, c *engineCmd, loads *sync.WaitGroup) {
		row, ok := e.rowByID(c.id)
		if !ok {
			return
		}
		taker, ok := providerAs[QueryTaker](row.prov)
		if !ok || !taker.TakesQuery(*row.Entry) {
			return
		}
		e.record(row.Entry.Learn, e.top().query)
		e.applyAction(ctx, taker.PassQuery(ctx, *row.Entry, e.top().query), loads)
	}},
	cmdAskAI: {run: func(e *Engine, ctx context.Context, _ *engineCmd, loads *sync.WaitGroup) {
		st := e.top()
		if st.level.QuickAI == nil {
			return
		}
		query := strings.TrimSpace(st.query)
		if query == "" {
			return
		}
		e.applyAction(ctx, st.level.QuickAI(ctx, query), loads)
	}},
	cmdChat: {run: func(e *Engine, ctx context.Context, c *engineCmd, loads *sync.WaitGroup) {
		chat := e.top().level.Chat
		if chat == nil {
			return
		}
		if actions := chat.Offer(c.target).Actions; c.action < len(actions) {
			e.applyAction(ctx, actions[c.action].Run(ctx), loads)
		}
	}},
	cmdChatActions: {run: func(e *Engine, ctx context.Context, c *engineCmd, loads *sync.WaitGroup) {
		if chat := e.top().level.Chat; chat != nil {
			offer := chat.Offer(c.target)
			e.pushActionsPanel(ctx, offer.Title, offer.Actions, nil, loads)
		}
	}},
	cmdAttach: {run: func(e *Engine, ctx context.Context, c *engineCmd, loads *sync.WaitGroup) {
		if chat := e.top().level.Chat; chat != nil {
			e.applyAction(ctx, chat.Attach(ctx, c.pictures), loads)
		}
	}},
	cmdChoosePicture: {run: func(e *Engine, ctx context.Context, _ *engineCmd, loads *sync.WaitGroup) {
		if chat := e.top().level.Chat; chat != nil {
			e.applyAction(ctx, chat.ChoosePicture(), loads)
		}
	}},
	cmdPublish: {
		run: func(e *Engine, _ context.Context, c *engineCmd, _ *sync.WaitGroup) {
			if c.load != c.state.load || c.ask != c.corpus.ask {
				return
			}
			c.corpus.set(c.entries)
			if c.state == e.top() {
				e.frame(frameOpts{late: true})
			}
		},
		overtaken: func(c *engineCmd, rest []engineCmd) bool {
			for i := range rest {
				if rest[i].kind == cmdPublish && rest[i].corpus == c.corpus && rest[i].load >= c.load && rest[i].ask >= c.ask {
					return true
				}
			}
			return false
		},
	},
}

func (e *Engine) run(ctx context.Context, root *Level, then Outcome, openFrecency func() (*Frecency, error)) {
	defer close(e.done)
	if openFrecency != nil {
		f, err := openFrecency()
		if err != nil {
			log.Printf("launcher: %v", err)
		}
		e.learn(f)
	}
	var loads sync.WaitGroup
	defer loads.Wait()
	defer e.leaveAll()
	e.push(ctx, root, &loads)
	e.frame(frameOpts{setField: true})
	e.apply(ctx, then, &loads)
	for {
		c, ok := e.next(ctx)
		if !ok {
			return
		}
		cmdKinds[c.kind].run(e, ctx, &c, &loads)
	}
}

func (e *Engine) top() *levelState { return e.stack[len(e.stack)-1] }

// quickHint is the hint saying key's quick key, "" for none.
func (e *Engine) quickHint(key string) string {
	quick, ok := e.quick[key]
	if !ok {
		return ""
	}
	hint, ok := e.hints[key]
	if !ok {
		hint = shelllocale.T("launcher-quick-key", i18n.Str("keys", quick))
		e.hints[key] = hint
	}
	return hint
}

// push enters a level and starts its providers.
func (e *Engine) push(ctx context.Context, l *Level, loads *sync.WaitGroup) {
	e.stack = append(e.stack, e.enter(ctx, l, loads))
}

func (e *Engine) enter(ctx context.Context, l *Level, loads *sync.WaitGroup) *levelState {
	levelCtx, cancel := context.WithCancel(ctx)
	st := &levelState{level: l, query: l.Query, cancel: cancel, corpora: corporaOf(l.Providers)}
	st.start(levelCtx, e, loads)
	e.ask(st, loads)
	return st
}

func corporaOf(providers []Provider) []*corpus {
	corpora := make([]*corpus, len(providers))
	for i, p := range providers {
		corpora[i] = newCorpus(p)
	}
	return corpora
}

func (st *levelState) start(ctx context.Context, e *Engine, loads *sync.WaitGroup) {
	st.ctx = ctx
	st.load++
	st.learned = e.learned
	load := st.load
	for i, p := range st.level.Providers {
		l, isLoader := p.(Loader)
		if !isLoader {
			continue
		}
		c := st.corpora[i]
		if _, now := p.(Immediate); now {
			l.Load(ctx, c.set)
			continue
		}
		if k, ok := p.(rowsKeeper); ok {
			entries, has, fresh := k.keptRows()
			if has {
				c.set(entries)
			}
			if fresh {
				continue
			}
		}
		loads.Go(func() {
			e.load(ctx, l, func(entries []Entry) {
				e.send(engineCmd{kind: cmdPublish, state: st, load: load, corpus: c, entries: entries})
			})
		})
	}
}

// ask asks st's Queriers its query: each whose last question it no
// longer is, once the query is long enough for it, and forgets the rows
// of those it has grown too short for.
func (e *Engine) ask(st *levelState, loads *sync.WaitGroup) {
	queryLen := utf8.RuneCountInString(st.query)
	for _, c := range st.corpora {
		q, ok := c.prov.(Querier)
		if !ok {
			continue
		}
		if c.outOfScope || queryLen < max(st.minQuery(c), leastAsked(c.prov)) || !asks(c.prov, st.query) {
			if c.asking || len(c.entries) > 0 {
				c.forget()
			}
			continue
		}
		if c.asking && c.asked == st.query {
			continue
		}
		c.forget()
		c.asked, c.asking = st.query, true
		ctx, cancel := context.WithCancel(st.ctx)
		c.stop = cancel
		query, ask, load := st.query, c.ask, st.load
		loads.Go(func() {
			q.Query(ctx, query, func(entries []Entry) {
				e.send(engineCmd{kind: cmdPublish, state: st, load: load, ask: ask, corpus: c, entries: entries})
			})
		})
	}
}

func (e *Engine) leaveAll() {
	for _, st := range e.stack {
		st.leave()
	}
}

func (st *levelState) leave() {
	st.cancel()
	if st.level.Leave != nil {
		st.level.Leave()
	}
}

func (e *Engine) back() {
	if len(e.stack) == 1 {
		e.deliver(func() { e.sink.Finish(Cancel{}) })
		return
	}
	e.top().leave()
	e.stack = e.stack[:len(e.stack)-1]
	e.frame(frameOpts{setField: true})
}

// rowByID finds a row of the last frame.
func (e *Engine) rowByID(id string) (Row, bool) {
	for _, r := range e.rows {
		if r.Header == "" && r.Entry.ID == id {
			return r, true
		}
	}
	return Row{}, false
}

func (e *Engine) record(learn, query string) {
	if e.freq == nil || learn == "" {
		return
	}
	if err := e.freq.Record(learn, query); err != nil {
		log.Printf("launcher: %v", err)
	}
	e.learned = e.freq.Boosts()
}

func (e *Engine) activate(ctx context.Context, c *engineCmd, loads *sync.WaitGroup) {
	row, ok := e.rowByID(c.id)
	if !ok {
		return
	}
	actions := row.Actions()
	if c.action >= len(actions) {
		return
	}
	e.record(row.Entry.Learn, e.top().query)
	e.applyAction(ctx, actions[c.action].Run(ctx), loads)
}

// actionsProvider lists a row's actions as rows of their own.
type actionsProvider struct {
	actions []Action
}

func (*actionsProvider) Spec() Spec { return Spec{Section: SectionNone} }

func (*actionsProvider) Immediate() {}

func (p *actionsProvider) Load(_ context.Context, publish func([]Entry)) {
	entries := make([]Entry, len(p.actions))
	for i, a := range p.actions {
		entries[i] = Entry{ID: strconv.Itoa(i), Title: a.Title, Hint: a.Key.Label(), Icon: launcher.IconName(a.Icon), Data: a}
	}
	publish(entries)
}

func (*actionsProvider) Actions(e Entry) []Action {
	a, ok := e.Data.(Action)
	if !ok {
		return nil
	}
	return []Action{a}
}

func (e *Engine) pushActions(ctx context.Context, id string, loads *sync.WaitGroup) {
	row, ok := e.rowByID(id)
	if !ok {
		return
	}
	actions := row.Actions()
	if st := e.top(); st.level.Shortcuts != nil {
		if rid, ok := st.rowID(row); ok {
			actions = append(slices.Clip(actions), st.level.Shortcuts.actions(rid, row.Entry.Title)...)
		}
	}
	e.pushActionsPanel(ctx, row.Entry.Title, actions, []string{row.Entry.Learn}, loads)
}

// pushMarkedActions enters the actions panel of marks: each marking
// provider's actions on its marked entries, in the order they were
// marked.
func (e *Engine) pushMarkedActions(ctx context.Context, marks []Mark, loads *sync.WaitGroup) {
	var markers []Marker
	learn := make([]string, len(marks))
	for i, m := range marks {
		learn[i] = m.entry.Learn
		if !slices.Contains(markers, m.marker) {
			markers = append(markers, m.marker)
		}
	}
	var actions []Action
	for _, p := range markers {
		var entries []Entry
		for _, m := range marks {
			if m.marker == p {
				entries = append(entries, m.entry)
			}
		}
		actions = append(actions, p.MarkedActions(entries)...)
	}
	e.pushActionsPanel(ctx, shelllocale.T("launcher-marked-title", i18n.Int("count", int64(len(marks)))), actions, learn, loads)
}

// pushActionsPanel enters an actions panel titled title over actions,
// each recording learn with the query it was reached from as it runs;
// nothing without actions.
func (e *Engine) pushActionsPanel(ctx context.Context, title string, actions []Action, learn []string, loads *sync.WaitGroup) {
	if len(actions) == 0 {
		return
	}
	query := e.top().query
	wrapped := make([]Action, len(actions))
	for i, a := range actions {
		run := a.Run
		a.Run = func(ctx context.Context) Outcome {
			for _, l := range learn {
				e.record(l, query)
			}
			return run(ctx)
		}
		wrapped[i] = a
	}
	e.push(ctx, &Level{
		Title:       title,
		Placeholder: shelllocale.T("launcher-actions-placeholder"),
		Providers:   []Provider{&actionsProvider{actions: wrapped}},
	}, loads)
	e.top().actions = true
	e.frame(frameOpts{setField: true})
}

// applyAction does what an action asked, telling a sink that keeps the
// panel open when the action did not end it.
func (e *Engine) applyAction(ctx context.Context, o Outcome, loads *sync.WaitGroup) {
	if o != nil {
		if _, ending := o.(Ending); !ending {
			e.deliver(func() {
				if k, ok := e.sink.(KeptSink); ok {
					k.ActionKept()
				}
			})
		}
	}
	e.apply(ctx, o, loads)
}

// apply does what an action asked; nil, an action that gave up once its
// context ended, does nothing.
func (e *Engine) apply(ctx context.Context, o Outcome, loads *sync.WaitGroup) {
	if o == nil {
		return
	}
	o.apply(e, ctx, loads)
}

// finish hands the panel the outcome that ends the session.
func (e *Engine) finish(o Ending) { e.deliver(func() { e.sink.Finish(o) }) }

func (o Close) apply(e *Engine, _ context.Context, _ *sync.WaitGroup)     { e.finish(o) }
func (o CloseThen) apply(e *Engine, _ context.Context, _ *sync.WaitGroup) { e.finish(o) }
func (o Cancel) apply(e *Engine, _ context.Context, _ *sync.WaitGroup)    { e.finish(o) }
func (o Copy) apply(e *Engine, _ context.Context, _ *sync.WaitGroup)      { e.finish(o) }
func (o Type) apply(e *Engine, _ context.Context, _ *sync.WaitGroup)      { e.finish(o) }
func (o Paste) apply(e *Engine, _ context.Context, _ *sync.WaitGroup)     { e.finish(o) }

// apply searches again from the level that was searching: a query typed
// in an actions panel belongs to that panel.
func (o SetQuery) apply(e *Engine, _ context.Context, _ *sync.WaitGroup) {
	e.leaveActions()
	e.top().query = o.Text
	e.frame(frameOpts{setField: true})
}

// leaveActions leaves the actions panels on top, and reports whether
// there were any.
func (e *Engine) leaveActions() bool {
	left := false
	for len(e.stack) > 1 && e.top().actions {
		e.top().leave()
		e.stack = e.stack[:len(e.stack)-1]
		left = true
	}
	return left
}

func (o LeaveActions) apply(e *Engine, ctx context.Context, loads *sync.WaitGroup) {
	if e.leaveActions() {
		e.frame(frameOpts{setField: true})
	}
	e.apply(ctx, o.Then, loads)
}

func (Restart) apply(e *Engine, ctx context.Context, loads *sync.WaitGroup) {
	Replace{Level: e.top().level}.apply(e, ctx, loads)
}

func (o RootQuery) apply(e *Engine, _ context.Context, _ *sync.WaitGroup) {
	e.toRoot()
	e.top().query = o.Text
	e.frame(frameOpts{setField: true})
}

func (o Narrow) apply(e *Engine, _ context.Context, loads *sync.WaitGroup) {
	e.toRoot()
	st := e.top()
	if sc := scopeOf(st.level.Scopes, o.Source); sc != nil {
		st.narrow(sc)
	}
	st.query = o.Text
	e.ask(st, loads)
	e.frame(frameOpts{setField: true})
}

// toRoot leaves every level above the root.
func (e *Engine) toRoot() {
	for len(e.stack) > 1 {
		e.top().leave()
		e.stack = e.stack[:len(e.stack)-1]
	}
}

func (o Push) apply(e *Engine, ctx context.Context, loads *sync.WaitGroup) {
	e.push(ctx, o.Level, loads)
	e.frame(frameOpts{setField: true})
}

func (o Replace) apply(e *Engine, ctx context.Context, loads *sync.WaitGroup) {
	old := e.top()
	old.cancel()
	if old.level != o.Level && old.level.Leave != nil {
		old.level.Leave()
	}
	e.stack[len(e.stack)-1] = e.enter(ctx, o.Level, loads)
	e.frame(frameOpts{setField: true})
}

func (Reload) apply(e *Engine, ctx context.Context, loads *sync.WaitGroup) {
	st := e.top()
	st.cancel()
	levelCtx, cancel := context.WithCancel(ctx)
	st.cancel = cancel
	st.start(levelCtx, e, loads)
	for _, c := range st.corpora {
		c.asking = false
	}
	e.ask(st, loads)
}

func (Return) apply(e *Engine, ctx context.Context, loads *sync.WaitGroup) {
	if len(e.stack) > 1 {
		e.top().leave()
		e.stack = e.stack[:len(e.stack)-1]
	}
	Reload{}.apply(e, ctx, loads)
	e.frame(frameOpts{setField: true})
}

func (o Stay) apply(e *Engine, _ context.Context, _ *sync.WaitGroup) {
	if o.Message != "" {
		e.deliver(func() { e.sink.Notice(o.Message) })
	}
}

func (o Failed) apply(e *Engine, _ context.Context, _ *sync.WaitGroup) {
	log.Printf("launcher: %s: %v", o.Summary, o.Err)
	e.deliver(func() { e.sink.Notice(o.Summary) })
}

type frameOpts struct {
	setField bool
	late     bool
}

// takeRows is an empty row slice from the UI loop's returns.
func (e *Engine) takeRows() []Row {
	e.mu.Lock()
	defer e.mu.Unlock()
	if n := len(e.freeRows); n > 0 {
		rows := e.freeRows[n-1]
		e.freeRows = e.freeRows[:n-1]
		return rows
	}
	return make([]Row, 0, 64)
}

func (e *Engine) takeBox() *frameBox {
	e.mu.Lock()
	defer e.mu.Unlock()
	if n := len(e.freeBoxes); n > 0 {
		box := e.freeBoxes[n-1]
		e.freeBoxes = e.freeBoxes[:n-1]
		return box
	}
	box := &frameBox{}
	box.run = func() {
		e.sink.Results(box.frame)
		box.frame = Frame{}
		e.mu.Lock()
		e.freeBoxes = append(e.freeBoxes, box)
		e.mu.Unlock()
	}
	return box
}

// frame computes the list for the current level and query and delivers
// it.
func (e *Engine) frame(o frameOpts) {
	st := e.top()
	rows := e.compute(st, o.late, e.takeRows())
	if o.late && SameRows(rows, e.rows) {
		e.Recycle(rows)
		return
	}
	// e.rows reads the frame's rows; the UI loop only writes them when it
	// recycles, and it recycles a frame only after a newer one reached it.
	e.rows = rows
	box := e.takeBox()
	box.frame = Frame{
		Depth: len(e.stack) - 1, Title: st.level.Title, Scope: st.scopeTitle(), Placeholder: st.level.Placeholder, Message: st.level.Message,
		Mask: st.level.Mask, SubmitTitle: st.level.SubmitTitle, CanSubmit: st.level.Submit != nil,
		QuickAI: st.level.QuickAI != nil,
		Query:   st.query, QuerySeq: e.seq, SetField: o.setField, Field: st.query, Late: o.late, Rows: rows, Chat: st.level.Chat,
	}
	e.deliver(box.run)
}

// SameRows reports a list that reads as the one showing: rows arriving
// late that change nothing on screen are not delivered.
func SameRows(a, b []Row) bool {
	return slices.EqualFunc(a, b, func(x, y Row) bool {
		if x.Header != y.Header || (x.Entry == nil) != (y.Entry == nil) {
			return false
		}
		if x.Entry == nil {
			return true
		}
		ex, ey := x.Entry, y.Entry
		return ex.ID == ey.ID && ex.Title == ey.Title && ex.Subtitle == ey.Subtitle && ex.Hint == ey.Hint && ex.Glyph == ey.Glyph &&
			ex.Alert == ey.Alert && ex.Icon == ey.Icon && ex.Tint == ey.Tint && x.quick == y.quick
	})
}

// isRoot is a level that suggests rather than lists when nothing is
// typed.
func (st *levelState) isRoot() bool { return st.level.Title == "" }

// sectionOf is the working section for s, opened on first use.
func (e *Engine) sectionOf(s Section) *sectionRows {
	for i := range e.sections {
		if e.sections[i].section == s {
			return &e.sections[i]
		}
	}
	e.sections = append(e.sections, sectionRows{section: s, rows: e.secBuf[s][:0]})
	return &e.sections[len(e.sections)-1]
}

// compute answers st's query into rows.
func (e *Engine) compute(st *levelState, late bool, rows []Row) []Row {
	e.query.Set(st.query)
	if e.query.Empty() {
		return e.emptyRows(st, rows)
	}
	useBoosts := false
	if e.freq != nil {
		clear(e.boosts)
		useBoosts = e.freq.QueryBoostsInto(e.boosts, st.query)
	}
	e.sections = e.sections[:0]
	queryLen := 0
	for range st.query {
		queryLen++
	}
	for _, c := range st.corpora {
		if c.outOfScope {
			continue
		}
		if _, ok := providerAs[Fallback](c.prov); ok {
			continue
		}
		spec := c.spec
		limit := spec.Section.rowCap()
		if a, ok := c.prov.(Answerer); ok {
			if answers := a.Answer(st.query); len(answers) > 0 {
				sec := e.sectionOf(spec.Section)
				for i := range answers {
					sec.rows = append(sec.rows, ranked{corpus: c, answer: &answers[i], score: intconv.Clamp[int32](answerScore - i)})
				}
				slices.SortStableFunc(sec.rows, better)
			}
		}
		if queryLen < st.minQuery(c) {
			continue
		}
		if s, ok := c.prov.(Searcher); ok {
			e.searched(c, s.Search(Ask{Query: &e.query, Text: st.query, Limit: limit, Learned: Learned{overall: st.learned, query: e.boosts}}), limit)
			continue
		}
		if _, ok := c.prov.(Querier); ok {
			e.queried(c)
			continue
		}
		c.scan(&e.matcher, st.query)
		if len(c.hits) == 0 {
			continue
		}
		sec := e.sectionOf(spec.Section)
		for _, h := range c.hits {
			entry := &c.entries[h.index]
			lift := intconv.Clamp[int32](entry.Rank + st.learned[entry.Learn])
			if useBoosts && entry.Learn != "" {
				lift += intconv.Clamp[int32](e.boosts[entry.Learn])
			}
			score := h.match.worth(lift) + intconv.Clamp[int32](spec.Weight)
			sec.rows = insertTop(sec.rows, ranked{corpus: c, index: h.index, score: score}, limit)
		}
	}
	lead, hasLead := e.aliasedRow(st)
	kept := e.sections[:0]
	for _, s := range e.sections {
		if hasLead {
			s.rows = slices.DeleteFunc(s.rows, func(r ranked) bool { return lead.is(r.corpus.prov, r.entry()) })
		}
		if len(s.rows) > 0 {
			kept = append(kept, s)
		}
	}
	e.sections = kept
	e.fallBack(st, len(e.sections) == 0 || queryLen >= fallbackAllQuery)
	st.sections = orderSections(e.sections, st.sections, late)
	flat := len(e.sections) == 1 && (e.sections[0].section == SectionNone || !st.isRoot() || st.scope != nil)
	if hasLead {
		rows = append(rows, Row{Header: lead.prov.Spec().Section.Title()}, lead)
	}
	for i := range e.sections {
		sec := &e.sections[i]
		if !flat && sec.section != SectionNone {
			rows = append(rows, Row{Header: sec.section.Title()})
		}
		for _, r := range sec.rows {
			rows = append(rows, e.rowOf(r))
		}
		e.secBuf[sec.section] = sec.rows[:0]
	}
	return rows
}

// fallbackAllQuery is the query length, in characters, from which every
// fallback is offered whatever else matched: a query that long is more
// likely a question than a name.
const fallbackAllQuery = 24

// fallBack ranks st's Fallbacks' rows into their sections, the order
// they came in: every one when all, else only the first.
func (e *Engine) fallBack(st *levelState, all bool) {
	for _, c := range st.corpora {
		f, ok := providerAs[Fallback](c.prov)
		if !ok || c.outOfScope {
			continue
		}
		rows := f.Fallbacks(st.query, c.entries, all)
		if len(rows) == 0 {
			continue
		}
		sec := e.sectionOf(c.spec.Section)
		for i := range rows {
			sec.rows = append(sec.rows, ranked{corpus: c, answer: &rows[i], score: intconv.Clamp[int32](answerScore - i)})
		}
	}
}

// queried ranks a Querier's rows into its section in the order they
// came.
func (e *Engine) queried(c *corpus) {
	if len(c.entries) == 0 {
		return
	}
	sec := e.sectionOf(c.spec.Section)
	limit := c.spec.Section.rowCap()
	for i := range c.entries[:min(len(c.entries), limit)] {
		score := intconv.Clamp[int32](queriedScore + c.spec.Weight - i)
		sec.rows = insertTop(sec.rows, ranked{corpus: c, index: intconv.Clamp[int32](i), score: score}, limit)
	}
}

// searched ranks a Searcher's rows into its section, but those it answered with.
func (e *Engine) searched(c *corpus, found []Found, limit int) {
	if len(found) == 0 {
		return
	}
	sec := e.sectionOf(c.spec.Section)
	for i := range found {
		f := &found[i]
		if slices.ContainsFunc(sec.rows, func(r ranked) bool { return r.corpus == c && r.entry().ID == f.Entry.ID }) {
			continue
		}
		score := f.Score + intconv.Clamp[int32](c.spec.Weight)
		sec.rows = insertTop(sec.rows, foundRow(c, f, score), limit)
	}
}

func (e *Engine) rowOf(r ranked) Row {
	row := Row{Entry: r.entry(), prov: r.corpus.prov, matched: r.answer == nil || r.found}
	if row.matched {
		row.quick = e.quickHint(row.Entry.Learn)
	}
	return row
}

// leastAsked is the shortest query, in characters, p is asked: the empty
// one for an EmptyQuerier, else one character.
func leastAsked(p Provider) int {
	if _, ok := p.(EmptyQuerier); ok {
		return 0
	}
	return 1
}

// asks reports whether a Querier asks query: every query unless it is
// Selective.
func asks(p Provider, query string) bool {
	s, ok := p.(Selective)
	return !ok || s.Asks(query)
}

// emptyRows is an empty query's list: at the root what its Suggesters
// suggest, then what gets used most; in any other level everything, used
// things first.
func (e *Engine) emptyRows(st *levelState, rows []Row) []Row {
	st.sections = st.sections[:0]
	cands := e.emptyCand[:0]
	root := st.isRoot() && st.scope == nil
	if root {
		rows = e.favouriteRows(st, rows)
		rows = e.suggested(st, rows)
	}
	for _, c := range st.corpora {
		if c.outOfScope || st.minQuery(c) > 0 && !root {
			continue
		}
		if _, ok := providerAs[Fallback](c.prov); ok {
			continue
		}
		if s, ok := c.prov.(Searcher); ok {
			var found []Found
			if !root {
				found = s.Search(Ask{Query: &e.query, Limit: flatRowCap, Learned: Learned{overall: st.learned}})
			} else if r, ok := c.prov.(Recaller); ok {
				found = r.Used(Ask{Query: &e.query, Limit: recentRows + len(e.favs), Learned: Learned{overall: st.learned}})
			}
			for i := range found {
				if f := &found[i]; !root || !e.favourite(c.prov, &f.Entry) {
					cands = append(cands, foundRow(c, f, f.Score))
				}
			}
			continue
		}
		suggester, suggests := providerAs[Suggester](c.prov)
		for i := range c.entries {
			boost := intconv.Clamp[int32](st.learned[c.entries[i].Learn])
			if root && (boost == 0 || suggests && suggester.Suggests(&c.entries[i]) || e.favourite(c.prov, &c.entries[i])) {
				continue
			}
			cands = append(cands, ranked{corpus: c, index: intconv.Clamp[int32](i), score: boost})
		}
	}
	e.emptyCand = cands
	if root {
		slices.SortStableFunc(cands, better)
		cands = cands[:min(len(cands), recentRows)]
		if len(cands) == 0 {
			return rows
		}
		rows = append(rows, Row{Header: SectionRecent.Title()})
		for _, r := range cands {
			rows = append(rows, e.rowOf(r))
		}
		return rows
	}
	slices.SortStableFunc(cands, func(a, b ranked) int { return int(b.score) - int(a.score) })
	for _, r := range cands[:min(len(cands), flatRowCap)] {
		rows = append(rows, e.rowOf(r))
	}
	return rows
}

// suggested appends the rows st's Suggesters suggest, each provider's
// under its section's heading, those used most first and at most its
// section's cap, but for those listed as favourites.
func (e *Engine) suggested(st *levelState, rows []Row) []Row {
	for _, c := range st.corpora {
		s, ok := providerAs[Suggester](c.prov)
		if !ok {
			continue
		}
		picked := e.suggestBuf[:0]
		for i := range c.entries {
			if !s.Suggests(&c.entries[i]) || e.favourite(c.prov, &c.entries[i]) {
				continue
			}
			picked = append(picked, ranked{corpus: c, index: intconv.Clamp[int32](i), score: intconv.Clamp[int32](st.learned[c.entries[i].Learn])})
		}
		e.suggestBuf = picked
		if len(picked) == 0 {
			continue
		}
		slices.SortStableFunc(picked, func(a, b ranked) int { return cmp.Compare(b.score, a.score) })
		rows = append(rows, Row{Header: c.spec.Section.Title()})
		for _, r := range picked[:min(len(picked), c.spec.Section.rowCap())] {
			rows = append(rows, e.rowOf(r))
		}
	}
	return rows
}

// rowID is row's ID at st, a level with shortcuts: the source of the
// scope its provider belongs to, and its entry's ID.
func (st *levelState) rowID(row Row) (rowid.ID, bool) {
	if row.Entry == nil || row.Entry.ID == "" {
		return "", false
	}
	for _, sc := range st.level.Scopes {
		if slices.Contains(sc.Providers, row.prov) {
			return rowid.New(sc.Source, row.Entry.ID), true
		}
	}
	return "", false
}

// rowOfID is the row id names among st's rows loaded so far.
func (e *Engine) rowOfID(st *levelState, id rowid.ID) (Row, bool) {
	source, entry, ok := id.Split()
	if !ok {
		return Row{}, false
	}
	sc := scopeOf(st.level.Scopes, source)
	if sc == nil {
		return Row{}, false
	}
	for _, c := range st.corpora {
		if !slices.Contains(sc.Providers, c.prov) {
			continue
		}
		if f, ok := c.prov.(Finder); ok {
			if found, ok := f.Find(entry); ok {
				return e.rowOf(foundRow(c, &found, found.Score)), true
			}
			continue
		}
		for i := range c.entries {
			if c.entries[i].ID == entry {
				return e.rowOf(ranked{corpus: c, index: intconv.Clamp[int32](i)}), true
			}
		}
	}
	return Row{}, false
}

// aliasedRow is the row st's query names by its alias, at a root
// searching every source.
func (e *Engine) aliasedRow(st *levelState) (Row, bool) {
	if st.level.Shortcuts == nil || st.scope != nil {
		return Row{}, false
	}
	id, ok := st.level.Shortcuts.aliased(st.query)
	if !ok {
		return Row{}, false
	}
	return e.rowOfID(st, id)
}

// favouriteRows appends st's favourites loaded so far, in their order
// under their heading, and keeps them in favs.
func (e *Engine) favouriteRows(st *levelState, rows []Row) []Row {
	e.favs = e.favs[:0]
	if st.level.Shortcuts == nil {
		return rows
	}
	for _, id := range st.level.Shortcuts.favourites {
		row, ok := e.rowOfID(st, id)
		if !ok {
			continue
		}
		if len(e.favs) == 0 {
			rows = append(rows, Row{Header: SectionFavourites.Title()})
		}
		rows = append(rows, row)
		e.favs = append(e.favs, row)
	}
	return rows
}

// favourite reports a row of the favourites listed.
func (e *Engine) favourite(prov Provider, entry *Entry) bool {
	for _, f := range e.favs {
		if f.is(prov, entry) {
			return true
		}
	}
	return false
}
