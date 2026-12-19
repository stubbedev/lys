package launcher

import "context"

// ActivateKind is how an entry was accepted: ActivateDefault,
// ActivateAlt, ActivateCustom, or ActivateKbCustom.
type ActivateKind interface{ isActivateKind() }

// ActivateDefault is the plain accept (Enter).
type ActivateDefault struct{}

// ActivateAlt is the alternate accept (Shift+Enter: run in a terminal,
// the window alt command).
type ActivateAlt struct{}

// ActivateCustom accepts typed text that matches no row.
type ActivateCustom struct{ Text string }

// ActivateKbCustom is kb-custom-N, N in 1..19 (dmenu and script exit
// codes 10..28).
type ActivateKbCustom struct{ N uint8 }

func (ActivateDefault) isActivateKind()  {}
func (ActivateAlt) isActivateKind()      {}
func (ActivateCustom) isActivateKind()   {}
func (ActivateKbCustom) isActivateKind() {}

// RowVerb is what a row action does to its row: accept it as
// ActivateDefault, ActivateAlt or ActivateKbCustom does, or DeleteRow.
type RowVerb interface {
	// Accepts reports whether doing it accepts the row, as the accept
	// keys do: -on-entry-accepted announces it. A custom key and a
	// delete act on the row without accepting it.
	Accepts() bool
	run(ctx context.Context, s *Session, row uint32) Action
}

// DeleteRow is shift-delete as a row action.
type DeleteRow struct{}

func (k ActivateDefault) run(ctx context.Context, s *Session, row uint32) Action {
	return s.Activate(ctx, RowTarget(row), k)
}

func (k ActivateAlt) run(ctx context.Context, s *Session, row uint32) Action {
	return s.Activate(ctx, RowTarget(row), k)
}

func (k ActivateKbCustom) run(ctx context.Context, s *Session, row uint32) Action {
	return s.Activate(ctx, RowTarget(row), k)
}

func (DeleteRow) run(ctx context.Context, s *Session, row uint32) Action { return s.Delete(ctx, row) }

// Accepts implements RowVerb.
func (ActivateDefault) Accepts() bool { return true }

// Accepts implements RowVerb.
func (ActivateAlt) Accepts() bool { return true }

// Accepts implements RowVerb.
func (ActivateKbCustom) Accepts() bool { return false }

// Accepts implements RowVerb.
func (DeleteRow) Accepts() bool { return false }

// RowAction is one thing a mode does to a row: Label names it in a
// row's context menu, Verb does it.
type RowAction struct {
	Label string
	Verb  RowVerb
}

// Target is what an accept is about: one row, or no row (the typed
// text). The zero Target is no row, so a forgotten index can never
// silently mean row 0.
type Target struct {
	row uint32
	ok  bool
}

// RowTarget targets row index i of the mode's items.
func RowTarget(i uint32) Target { return Target{row: i, ok: true} }

// NoRow targets the typed text rather than a row.
var NoRow = Target{}

// Row returns the targeted index, false when the target is no row.
func (t Target) Row() (uint32, bool) { return t.row, t.ok }

// Selection is one accepted row handed back to a dmenu client.
type Selection struct {
	// Index is the row's input index; -1 for accepted custom input.
	Index int64
	// Text is the row text, or the custom input.
	Text string
}

// Action is what the surface should do after a mode handled an event.
type Action interface{ isAction() }

// ActionNothing means nothing to do (a state refresh at most).
type ActionNothing struct{}

// ActionClose is done: hide the surface.
type ActionClose struct{}

// ActionReload replaces the list, prompt, and message with new state.
type ActionReload struct{ State ModeState }

// ActionSwitchMode switches to the named mode (script switch-mode).
type ActionSwitchMode struct{ Name string }

// ActionSetInput replaces the query text.
type ActionSetInput struct{ Text string }

// ActionCopy puts Text on the clipboard and ends the session (calc).
type ActionCopy struct{ Text string }

// ActionType ends the session and enters Text in the window it leaves
// focused (emoji).
type ActionType struct{ Text string }

// ActionPaste ends the session and pastes the clipboard into the window
// it leaves focused (clipboard, which put the entry on it first).
type ActionPaste struct{}

// ActionExit ends the session with an exit code and the accepted rows
// (dmenu), forwarded to the waiting CLI.
type ActionExit struct {
	// Code is the process exit code: 0 accept, 10..28 kb-custom-N.
	Code int
	// Selected are the accepted rows in input order.
	Selected []Selection
}

func (ActionNothing) isAction()    {}
func (ActionClose) isAction()      {}
func (ActionReload) isAction()     {}
func (ActionSwitchMode) isAction() {}
func (ActionSetInput) isAction()   {}
func (ActionCopy) isAction()       {}
func (ActionType) isAction()       {}
func (ActionPaste) isAction()      {}
func (ActionExit) isAction()       {}

// ModeState is everything the surface needs to render a mode's list.
type ModeState struct {
	// Items are the rows; the slice index is the row identity.
	Items []Item
	// Prompt is the text left of the input.
	Prompt string
	// Message is the optional (markup) row between input and list; nil
	// for none.
	Message *string
	// MarkupRows renders every row's text as Pango markup.
	MarkupRows bool
	// MultiSelect allows toggling several rows before accepting.
	MultiSelect bool
	// NoCustom rejects custom (non-row) input.
	NoCustom bool
	// UseHotKeys routes kb-custom-N to the mode instead of closing.
	UseHotKeys bool
	// KeepSelection keeps the selected position across a reload
	// (script keep-selection).
	KeepSelection bool
	// NewSelection is an absolute selection to apply (script
	// new-selection); nil for none.
	NewSelection *uint32
	// KeepFilter keeps the typed filter across a reload (script
	// keep-filter).
	KeepFilter bool
	// Password masks the input: what is typed is a secret (a master
	// password), so it shows as dots and no hook is told it.
	Password bool
}

// Mode is one launch mode (drun, run, window, ssh, script, dmenu, ...).
// Modes run on the session's engine goroutine; nothing calls them
// concurrently. The optional behaviors are the Querier, MultiActivator,
// Deleter, RowActioner, CustomPolicy, and Subsetter interfaces.
type Mode interface {
	// Name is the canonical name ("drun", or a script mode's name).
	Name() string
	// Load produces the initial list state.
	Load(ctx context.Context) ModeState
	// Activate handles an accept of a row or of custom input; input is
	// the query text at accept time (ROFI_INPUT).
	Activate(ctx context.Context, target Target, kind ActivateKind, input string) Action
}

// Querier is a mode whose rows are the query's answer rather than
// something to search through (calc, files). Query returns the new
// state, or false to leave the list as it is. It runs on every
// keystroke, so anything that waits for the world belongs in Load; ctx
// ends once a newer query is typed, and a Query that sees it end
// returns false.
type Querier interface {
	Query(ctx context.Context, query string) (ModeState, bool)
}

// MultiActivator handles a multi-select accept (dmenu). Without it the
// session activates the first index.
type MultiActivator interface {
	ActivateMany(ctx context.Context, indices []uint32, input string) Action
}

// Deleter handles shift-delete on a row (history removal, window
// close). Without it the key does nothing.
type Deleter interface {
	Delete(ctx context.Context, index uint32) Action
}

// RowActioner names what a mode does to a row, in the order its
// context menu lists them: only the actions that apply to the row now,
// none leaving it without a menu.
type RowActioner interface {
	RowActions(index uint32) []RowAction
}

// Previewer describes a row for the preview pane, cheaply: whatever
// costs (a capture, a read) is in the Preview's funcs, which run off the
// UI loop once the row is selected. false leaves the row without one.
type Previewer interface {
	RowPreview(index uint32) (Preview, bool)
}

// CustomPolicy lets a mode refuse typed text that matches no row.
// Without it custom input is allowed.
type CustomPolicy interface {
	AllowsCustom() bool
}

// Subsetter is combi's !bang support. Restricts reports whether a bang
// prefix names a sub-mode, and Subset is the item mask for one it does
// (true = shown), asked once the query has rebuilt the list.
type Subsetter interface {
	Restricts(bang string) bool
	Subset(bang string) []bool
}

// Trailer is a mode whose rows a combined list ranks after the other
// modes' while Trails holds for the query (files under apps while the
// query is short).
type Trailer interface {
	Trails(query string) bool
}

// Demoter is a mode with rows that rank after the rest for a query: the
// mask of those rows (true = after), nil for none.
type Demoter interface {
	Demoted(query string) []bool
}

// AllowsCustom reports whether m accepts typed text that matches no
// row: the CustomPolicy answer, true for modes without one.
func AllowsCustom(m Mode) bool {
	if p, ok := m.(CustomPolicy); ok {
		return p.AllowsCustom()
	}
	return true
}

// ActivateMany forwards a multi-select accept: the mode's own
// MultiActivator, else an accept of the first index (Mode's default).
func ActivateMany(ctx context.Context, m Mode, indices []uint32, input string) Action {
	if ma, ok := m.(MultiActivator); ok {
		return ma.ActivateMany(ctx, indices, input)
	}
	if len(indices) == 0 {
		return ActionNothing{}
	}
	return m.Activate(ctx, RowTarget(indices[0]), ActivateDefault{}, input)
}

// Delete forwards shift-delete: the mode's own Deleter, else nothing.
func Delete(ctx context.Context, m Mode, index uint32) Action {
	if d, ok := m.(Deleter); ok {
		return d.Delete(ctx, index)
	}
	return ActionNothing{}
}

// RowActions are what m does to row index: the mode's own RowActioner,
// else none.
func RowActions(m Mode, index uint32) []RowAction {
	if r, ok := m.(RowActioner); ok {
		return r.RowActions(index)
	}
	return nil
}
