// Package search is the launcher's search: one ranked list across
// providers (apps, windows, files, answers, ...), frecency that learns,
// levels you enter and leave, and the actions of a selected row. Pure
// logic and effects behind small interfaces, no widgets; the panel that
// shows it is shell/launcher's. Everything here runs on the session's
// engine goroutine or a provider's own, never on the UI loop.
package search

import (
	"context"
	"sync"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/launchermatch"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
)

// Section is the heading a row sits under.
type Section uint8

// The sections. Their order breaks ties between sections of equal rank.
const (
	SectionAnswer Section = iota
	// SectionFavourites leads an empty query: the rows pinned, in their
	// order.
	SectionFavourites
	// SectionRecent is what an empty query shows: what gets used.
	SectionRecent
	SectionApps
	SectionWindows
	// SectionFocusedApp is what the app focused before the panel opened
	// offers: its desktop actions, tray menu and window actions.
	SectionFocusedApp
	SectionPositions
	SectionWorkspaces
	SectionCommands
	SectionAudio
	SectionDisplays
	SectionNetwork
	SectionBluetooth
	SectionNotifications
	SectionTray
	SectionTimers
	SectionTodos
	SectionAgents
	SectionNotes
	SectionCalendar
	SectionDrives
	SectionCaptures
	SectionServices
	SectionAI
	SectionProjects
	SectionKeybindings
	SectionLinks
	SectionBrowser
	SectionSettings
	SectionContacts
	SectionFiles
	SectionContents
	SectionScreenshotText
	SectionMail
	SectionClipboard
	SectionEmoji
	SectionCharacters
	SectionVault
	SectionPasswords
	SectionTabs
	// SectionFallbacks closes the list: what to search with when nothing
	// else answers.
	SectionFallbacks
	// SectionNone is a flat list: an actions panel or a picker.
	SectionNone
	sectionCount
)

var sectionKeys = [sectionCount]string{
	SectionAnswer: "launcher-section-answer", SectionFavourites: "launcher-section-favourites", SectionRecent: "launcher-section-recent", SectionApps: "launcher-section-apps",
	SectionWindows: "launcher-section-windows", SectionFocusedApp: "launcher-section-focused-app", SectionPositions: "launcher-section-positions", SectionWorkspaces: "launcher-section-workspaces", SectionCommands: "launcher-section-commands",
	SectionAudio: "launcher-section-audio", SectionDisplays: "launcher-section-displays", SectionNetwork: "launcher-section-network", SectionBluetooth: "launcher-section-bluetooth",
	SectionNotifications: "launcher-section-notifications", SectionTray: "launcher-section-tray",
	SectionTimers: "launcher-section-timers", SectionTodos: "launcher-section-todos", SectionAgents: "launcher-section-agents", SectionNotes: "launcher-section-notes", SectionCalendar: "launcher-section-calendar", SectionDrives: "launcher-section-drives",
	SectionCaptures: "launcher-section-captures", SectionServices: "launcher-section-services", SectionAI: "launcher-section-ai", SectionProjects: "launcher-section-projects", SectionKeybindings: "launcher-section-keybindings",
	SectionLinks: "launcher-section-links", SectionBrowser: "launcher-section-browser", SectionSettings: "launcher-section-settings",
	SectionContacts: "launcher-section-contacts", SectionFiles: "launcher-section-files", SectionContents: "launcher-section-contents", SectionScreenshotText: "launcher-section-screenshot-text", SectionMail: "launcher-section-mail", SectionClipboard: "launcher-section-clipboard",
	SectionEmoji: "launcher-section-emoji", SectionCharacters: "launcher-section-characters", SectionVault: "launcher-section-vault",
	SectionPasswords: "launcher-section-passwords", SectionTabs: "launcher-section-tabs", SectionFallbacks: "launcher-section-fallbacks",
}

// sectionCaps bound what a section shows, whichever providers fill it; a
// section without one is bound only by flatRowCap.
var sectionCaps = [sectionCount]int{
	SectionApps: 6, SectionWindows: 5, SectionFocusedApp: 6, SectionPositions: 5, SectionWorkspaces: 5, SectionCommands: 5, SectionAudio: 6, SectionDisplays: 5, SectionNetwork: 6, SectionBluetooth: 5, SectionNotifications: 5, SectionTray: 6, SectionTimers: 5, SectionTodos: 5, SectionAgents: 5, SectionNotes: 5, SectionCalendar: 5, SectionDrives: 5, SectionCaptures: 5, SectionServices: 6, SectionProjects: 5, SectionKeybindings: 5, SectionLinks: 6, SectionBrowser: 6,
	SectionSettings: 4, SectionContacts: 4, SectionFiles: 6, SectionContents: 6, SectionScreenshotText: 4, SectionMail: 6, SectionClipboard: 3, SectionEmoji: 4, SectionCharacters: 4,
	SectionAI:        5,
	SectionPasswords: 5, SectionTabs: 6,
}

// rowCap is how many rows the section shows.
func (s Section) rowCap() int {
	if c := sectionCaps[s]; c > 0 {
		return c
	}
	return flatRowCap
}

// Title is the section's heading, "" for a flat list.
func (s Section) Title() string {
	if s == SectionNone {
		return ""
	}
	sectionTitlesOnce.Do(func() {
		for i, key := range sectionKeys {
			if key != "" {
				sectionTitles[i] = shelllocale.T(key)
			}
		}
	})
	return sectionTitles[s]
}

// The headings, read from the locale once: every keystroke shows them.
var (
	sectionTitlesOnce sync.Once
	sectionTitles     [sectionCount]string
)

// Entry is one row a provider offers.
type Entry struct {
	// ID identifies the row across queries, so the selection can follow
	// it. Unique within its provider.
	ID string
	// Learn is the frecency key; "" never learns. Rows that are the same
	// thing to the user share one (every window of an application).
	Learn string
	// Title is the row's main text, matched and highlighted.
	Title string
	// Subtitle is the dim text beside it, matched.
	Subtitle string
	// SubtitleFit is how a word of the query lies in it and the Keywords; with
	// FitFolder it is a folder alone, with no Alert and no Keywords.
	SubtitleFit launchermatch.Fit
	// Keywords are matched and never shown.
	Keywords string
	// Icon leads the row; Glyph leads it instead when set (an emoji).
	Icon  launcher.Icon
	Glyph string
	// Tint is the color of a symbolic Icon, 0 for that of the text.
	Tint render.Color
	// Alert is what is wrong with it, before the subtitle in the color of an
	// error.
	Alert string
	// Completion is what Tab puts in the search field ("" opens the
	// actions panel instead).
	Completion string
	// Hint is the dim text at the row's end, as an action's key.
	Hint string
	// Rank is added to the row's score: a recent file over one merely
	// indexed.
	Rank int
	// Order is its place among rows that match equally, the lowest first.
	Order int
	// Preview is the row's side pane.
	Preview launcher.Preview
	// LargeType is the text Large Type (Ctrl+L) shows across the screen,
	// at most largeTypeMaxBytes; "" for a row with none.
	LargeType string
	// Data is the provider's own, for Actions.
	Data any
}

// largeTypeMaxBytes bounds a row's Large Type: more is no longer read
// across a room.
const largeTypeMaxBytes = 4096

// largeType is text as a row's LargeType: "" past largeTypeMaxBytes.
func largeType(text string) string {
	if len(text) > largeTypeMaxBytes {
		return ""
	}
	return text
}

// Action is one thing to do with a row. Run happens on the engine
// goroutine: it may wait for the world, and the panel stays live.
type Action struct {
	// Title names it in the panel and the footer.
	Title string
	// Icon leads its row in the actions panel.
	Icon string
	// Key runs it straight from the list, without the actions panel.
	Key ActionKey
	// Run does it.
	Run func(ctx context.Context) Outcome
}

// ActionKey is a key that runs a row's action from the list itself.
type ActionKey uint8

const (
	// ActionKeyNone is an action reached through the actions panel only.
	ActionKeyNone ActionKey = iota
	// ActionKeyDelete is Ctrl+Backspace: remove what the row stands for.
	ActionKeyDelete
)

// Label is the key as the actions panel shows it, "" for none.
func (k ActionKey) Label() string {
	if k == ActionKeyDelete {
		return "Ctrl+Backspace"
	}
	return ""
}

// Outcome is what the panel does after an action ran. Each outcome
// carries out its own effect, so one cannot exist without saying what it
// does, and none is passed over unhandled.
type Outcome interface {
	apply(e *Engine, ctx context.Context, loads *sync.WaitGroup)
}

// Ending is an Outcome that ends the session, handed to Sink.Finish.
// Each ending tells the Ender ending the session which one it is, so
// the panel handles every ending or does not build.
type Ending interface {
	Outcome
	End(Ender)
}

// Ender ends a session the way each Ending asks.
type Ender interface {
	Close()
	Cancel()
	CloseThen(run func())
	Copy(text string)
	Type(t Type)
	Paste()
}

type (
	// Close ends the session: the action did its work.
	Close struct{}
	// Cancel ends the session with nothing done (Esc at the root).
	Cancel struct{}
	// CloseThen ends the session and runs Run on the UI loop once the panel
	// has left the screen.
	CloseThen struct{ Run func() }
	// Copy puts Text on the clipboard and ends the session.
	Copy struct{ Text string }
	// Type ends the session and enters Text in the window it leaves
	// focused, the caret left CaretBack characters before its end.
	Type struct {
		Text      string
		CaretBack int
	}
	// Paste ends the session and pastes the clipboard into the window it
	// leaves focused.
	Paste struct{}
	// SetQuery replaces the search field's text.
	SetQuery struct{ Text string }
	// RootQuery goes back to the root level and replaces its search
	// field's text.
	RootQuery struct{ Text string }
	// Push enters a level; Esc comes back.
	Push struct{ Level *Level }
	// Replace swaps the current level for another.
	Replace struct{ Level *Level }
	// Stay leaves everything as it is, Message shown when not empty (a
	// failure said in the footer rather than swallowed).
	Stay struct{ Message string }
	// Failed leaves everything as it is and says Summary, what failed in
	// the launcher's words, in the footer; the footer has no room for a
	// detail, so Err goes to the log.
	Failed struct {
		Summary string
		Err     error
	}
	// Reload loads the current level's providers again.
	Reload struct{}
	// LeaveActions leaves the actions panel the action ran in, if it ran in
	// one, for the level under it as it was, and does Then there, nil for
	// nothing.
	LeaveActions struct{ Then Outcome }
	// Restart enters the current level anew, its field empty.
	Restart struct{}
	// Return leaves the current level, when one is under it, and loads
	// the level it is then at again, as a field of a form comes back to
	// the form with its value.
	Return struct{}
	// Narrow goes back to the root level, narrowed to the scope of
	// Source, and replaces its search field's text; a root without that
	// scope is only given the text.
	Narrow struct {
		Source config.LauncherSearchProvider
		Text   string
	}
)

// End implements Ending.
func (Close) End(e Ender) { e.Close() }

// End implements Ending.
func (o CloseThen) End(e Ender) { e.CloseThen(o.Run) }

// End implements Ending.
func (Cancel) End(e Ender) { e.Cancel() }

// End implements Ending.
func (o Copy) End(e Ender) { e.Copy(o.Text) }

// End implements Ending.
func (o Type) End(e Ender) { e.Type(o) }

// End implements Ending.
func (Paste) End(e Ender) { e.Paste() }

// Spec says how a provider's rows take part in a list.
type Spec struct {
	Section Section
	// MinQuery is the query length, in characters, below which its rows
	// stay out: a one-letter query should not list every emoji.
	MinQuery int
	// Weight is added to its rows' score: a good app beats an equally
	// good match in a file name.
	Weight int
}

// Provider offers rows: through Load when it is a Loader, as answers to
// the query when it is an Answerer, from its own table when it is a
// Searcher. Actions lists a row's actions, the first the default; it
// must not wait for anything, as the panel calls it when the selection
// moves.
type Provider interface {
	Spec() Spec
	Actions(e Entry) []Action
}

// Marker is a provider whose rows can be marked, several at once, and
// acted on together.
type Marker interface {
	Provider
	// Markable reports whether e can be marked.
	Markable(e Entry) bool
	// MarkedActions are the actions on marked, entries Markable took, in
	// the order they were marked.
	MarkedActions(marked []Entry) []Action
}

// Mark is a row marked, kept across queries: the provider that
// published it, the Marker that acts on it, and its entry.
type Mark struct {
	prov   Provider
	marker Marker
	entry  Entry
}

// Title is the marked row's title.
func (m Mark) Title() string { return m.entry.Title }

// standIn is a provider standing for another, as a kept source does.
type standIn interface{ standsFor() Provider }

// markerOf is the Marker p is or stands for.
func markerOf(p Provider) (Marker, bool) { return providerAs[Marker](p) }

// providerAs is p, or the provider it stands for, as a T.
func providerAs[T any](p Provider) (T, bool) {
	for {
		if t, ok := p.(T); ok {
			return t, true
		}
		s, ok := p.(standIn)
		if !ok {
			var none T
			return none, false
		}
		p = s.standsFor()
	}
}

// Loader is a provider with rows to publish. Load runs once per level on
// its own goroutine: it reads the disk or a socket and calls publish with
// the rows it has, as often as it learns more, each call replacing the
// last; it returns when done or ctx ends.
type Loader interface {
	Provider
	Load(ctx context.Context, publish func([]Entry))
}

// Immediate marks a provider whose rows are already in memory: its Load
// runs as the level opens, so the level's first frame has them and the
// panel does not change height a moment later.
type Immediate interface{ Immediate() }

// rowsKeeper is a provider holding the rows a Sources kept of it: what it
// kept, whether it has any, and whether they are fresh enough to show
// without loading again.
type rowsKeeper interface {
	keptRows() (entries []Entry, has, fresh bool)
}

// Whole marks a provider whose Load publishes once, every row it has: what
// it published is its whole list even when the session ended before Load
// returned, so a Sources keeps it.
type Whole interface{ Whole() }

// Concealed marks a provider whose rows show what only the user is to
// see: a password just made, what the clipboard holds. The panel lists
// them; Once, which answers other programs, does not.
type Concealed interface{ Concealed() }

// Staged marks a provider whose Load publishes in stages, the last its
// whole list: LoadStaged is that Load, reporting whether the session's
// end cut it short. One that was not cut published its whole list even
// when the session ended as it returned, so a Sources keeps it.
type Staged interface {
	LoadStaged(ctx context.Context, publish func([]Entry)) (whole bool)
}

// Answerer is a provider whose rows answer the query rather than being
// searched through (a calculation, a web search). Answer runs on every
// query on the engine goroutine, so it must be quick.
type Answerer interface {
	Answer(query string) []Entry
}

// Searcher is a provider with too many rows to publish (every character
// Unicode names, every file indexed): it matches the query against a
// compact table of its own, on the engine goroutine, and returns the rows
// asked for with their scores, best first, building only those. An empty
// query lists its first rows, those used most ahead. One that is a Loader
// too publishes no rows: a publish of none says it has more to find than
// when it was last asked.
type Searcher interface {
	Search(ask Ask) []Found
}

// Recaller is a Searcher whose rows learn from their use. Used are those
// that get used, scored by how much, the best first as a query's are.
type Recaller interface {
	Used(ask Ask) []Found
}

// Finder is a Searcher that finds a row by its ID, for an alias, a
// favourite or a hotkey naming it. Find is safe on any goroutine.
type Finder interface {
	Find(id string) (Found, bool)
}

// Ask is what a Searcher is asked: the query compiled and as typed, at
// most how many rows, and what was learned, which lifts the rows it names.
type Ask struct {
	Query   *launchermatch.FuzzyQuery
	Text    string
	Limit   int
	Learned Learned
}

// Learned is the score each key's history adds: overall, naming every key
// learned, and for the query asked.
type Learned struct {
	overall, query map[string]int
}

// boost is what key's history adds.
func (l Learned) boost(key []byte) int32 {
	return intconv.Clamp[int32](l.overall[string(key)] + l.query[string(key)])
}

// Querier is a provider whose rows answer the query by asking something
// beyond the process (a mail store's search). Query runs on a goroutine
// of its own for each query of at least its Spec's MinQuery characters,
// cancelled once another query or the level's end overtakes it, and
// publishes the rows that answer it, which show in the order given and
// are not matched again. A shorter query asks nothing, allocates nothing
// and shows none of its rows.
type Querier interface {
	Query(ctx context.Context, query string, publish func([]Entry))
}

// EmptyQuerier is a Querier asked the empty query too, as its level
// opens and whenever the field is emptied again: a script filter lists
// what it lists before anything is typed.
type EmptyQuerier interface{ AsksEmpty() }

// Selective is a Querier that asks only the queries Asks reports: any
// other asks nothing, allocates nothing and shows none of its rows, as a
// query shorter than its Spec's MinQuery does. Asks runs on every query
// on the engine goroutine, so it must be quick.
type Selective interface {
	Asks(query string) bool
}

// Suggester is a provider whose rows an empty query at the root suggests
// above what gets used, under the provider's own heading: those Suggests
// reports, read as they are published.
type Suggester interface {
	Suggests(e *Entry) bool
}

// Fallback is a provider whose rows close the list: what to search with
// when nothing else answers the query. Fallbacks runs on every query on
// the engine goroutine, so it must be quick: loaded are the rows its Load
// published, and all reports whether every fallback is offered (nothing
// else matched, or the query is long) or only the first.
type Fallback interface {
	Fallbacks(query string, loaded []Entry, all bool) []Entry
}

// QueryTaker is a provider some of whose rows take an argument: Tab on
// such a row hands it the query typed, through PassQuery, rather than
// opening its actions.
type QueryTaker interface {
	TakesQuery(e Entry) bool
	PassQuery(ctx context.Context, e Entry, query string) Outcome
}

// Found is a row a Searcher built and its score.
type Found struct {
	Entry Entry
	Score int32
}

// Level is one screen of the panel: the search field and what it
// searches. Esc goes back through levels, then closes.
type Level struct {
	// Title is the breadcrumb beside the field; "" at the root.
	Title string
	// Placeholder is the empty field's text.
	Placeholder string
	// Message is shown above the rows, in Pango markup.
	Message string
	// Mask shows the field as dots: the input is a secret.
	Mask bool
	// Providers are searched.
	Providers []Provider
	// Submit is Enter with no row selected: the typed text is the
	// answer (a script's argument, a master password). Nil: nothing.
	Submit func(ctx context.Context, text string) Outcome
	// SubmitTitle names Submit in the footer.
	SubmitTitle string
	// QuickAI answers the typed query in a chat level; nil offers none.
	QuickAI func(ctx context.Context, query string) Outcome
	// Query is what the field starts with.
	Query string
	// Scopes narrow the level's search to one source each: a leading
	// `/word` naming it, or Ctrl+1…9 for the first nine.
	Scopes       []Scope
	prefixScopes []Scope
	// Shortcuts are the rows the user named, by the sources of Scopes:
	// their aliases and the favourites; nil names none.
	Shortcuts *Shortcuts
	// Chat is the conversation the level shows instead of rows, its field
	// what goes on with it; nil shows rows.
	Chat Chat
	// Leave ends what the level holds when it is left, replaced or the
	// session ends; nil holds nothing.
	Leave func()
}

// Chat is a conversation a level shows and acts on. Its methods are safe
// on any goroutine, and only Attach waits.
type Chat interface {
	// Conversation is the conversation now.
	Conversation() conversation.Conversation
	// Watch runs changed, on any goroutine, each time the conversation
	// changed, until stop.
	Watch(changed func()) (stop func())
	// Offer is what can be done with t.
	Offer(t conversation.Target) Offer
	// Attach reads the pictures from holds, waiting for them, to go with the
	// next message. One that cannot be read, or that what answers does not
	// take, is said.
	Attach(ctx context.Context, from []PictureSource) Outcome
	// Detach lets go of the picture attached numbered id.
	Detach(id int)
	// ChoosePicture leads to where a picture file is picked to attach.
	ChoosePicture() Outcome
	// EndEdit gives up editing a message: the next one sent is added.
	EndEdit()
	// Stop ends the answer under way, what there is of it kept.
	Stop()
}

// Offer is what can be done with something in a chat, by its name: the
// default first.
type Offer struct {
	Title   string
	Actions []Action
}

// Scope is one source the search can be narrowed to: its name in
// launcher.search.providers, the chip the field shows while narrowed,
// and the providers it keeps.
type Scope struct {
	Source    config.LauncherSearchProvider
	Title     string
	Providers []Provider
	prefixes  []string
}

// The icons rows of more than one provider share.
var (
	iconCalc     launcher.Icon = launcher.IconName(symbolic.Calculator)
	iconWeb      launcher.Icon = launcher.IconName(symbolic.Globe)
	iconTerminal launcher.Icon = launcher.IconName(symbolic.Terminal)
	iconFolder   launcher.Icon = launcher.IconName(symbolic.Folder)
)
