package settings

import (
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// cardStateKind is which state a cardState shows.
type cardStateKind uint8

// The states.
const (
	// stateNone shows nothing: the card has its content.
	stateNone cardStateKind = iota
	// stateEmpty is a list holding nothing.
	stateEmpty
	// stateLoading is content still being read.
	stateLoading
	// stateUnavailable is a service the card cannot reach.
	stateUnavailable
	// stateError is a failure, which a retry may get past.
	stateError
)

// shown is whether the state shows in place of the card's content.
func (k cardStateKind) shown() bool { return k != stateNone }

// loading is whether the state says the content is being read.
func (k cardStateKind) loading() bool { return k == stateLoading }

// failed is whether the state says something failed.
func (k cardStateKind) failed() bool { return k == stateError }

// cardStateIconPx is the size of a state's glyph on its media tile.
const cardStateIconPx = 16

// stateFace is where a state's summary and glyph show: a card's row,
// whose title and media tile they are, or an inline line's.
type stateFace interface {
	showState(on bool)
	setSummary(kind cardStateKind, text string)
	setMedia(w widget.Widget)
	// setAction places b as the action in place of was, nil for none.
	setAction(was, b *widget.Button)
}

// stateParts is what every state shows, whatever its face: the glyph (a
// spinner while loading), the error behind it in a dim monospace detail
// out of sight until the disclosure opens it, and the action a state
// may offer: a failure's retry, or what fills an empty card.
type stateParts struct {
	k    *kit
	face stateFace
	kind cardStateKind
	// shown is the state as it shows, nil before the first.
	shown   *stateView
	glyph   *widget.Icon
	spinner *widget.Spinner
	detail  *widget.Label
	// reveal opens the detail, offered only while there is one.
	reveal *disclosure
	// action is built for the first state that offers one, nil until then.
	action *widget.Button
	// iconed is whether the action button was built to show an icon.
	iconed bool
	// wear has the action button read an action.
	wear func(stateAction)
	// onAction is the shown state's action, nil while the action button
	// is hidden.
	onAction func()
}

// stateAction is a state's button: its icon, if any, its label and what a
// click runs.
type stateAction struct {
	icon  string
	label string
	run   func()
}

func (k *kit) stateParts(face stateFace) *stateParts {
	s := &stateParts{k: k, face: face, glyph: k.icon(symbolic.Failed), spinner: widget.NewSpinner(cardStateIconPx)}
	s.detail = wrapped(k.label("", "card-state-detail", css.Caption, css.DimLabel, css.Monospace))
	s.reveal = k.chevronDisclosure(false, s.detail.SetVisible)
	return s
}

// cardState is the one row a card shows in place of content it lacks: a
// list holding nothing, content still loading, a service it cannot
// reach, a failure. A list or panel holds one and switches it, so no
// page adds or removes such labels by hand. It is a setting row, inset
// like the rows around it: the glyph (a spinner while loading) on the
// media tile beside a localized summary. The error behind a failure is
// never the summary: it waits in a dim monospace detail under it, shown
// once the disclosure at the row's end opens. A failure that can be
// retried carries the retry as the row's control.
type cardState struct {
	onRow
	*stateParts
	// group is the item group lone made, shown only while the state is.
	group *widget.ItemGroup
}

// cardState is a state row showing nothing until it is switched.
func (k *kit) cardState() *cardState {
	s := &cardState{}
	s.setRoot(k.row("", ""), s)
	s.stateParts = k.stateParts(s)
	s.root.AddClass("card-state")
	s.root.SetLines(0, rowDescriptionLines)
	s.root.AddDetail(s.detail)
	s.root.AddTrailing(s.reveal.button)
	s.Clear()
	return s
}

func (s *cardState) showState(on bool) {
	s.root.SetVisible(on)
	if s.group != nil {
		s.group.SetVisible(on)
	}
}

func (s *cardState) setSummary(_ cardStateKind, text string) { s.root.SetTitle(text) }

func (s *cardState) setAction(_, b *widget.Button) { s.root.withControl(b) }

func (s *cardState) setMedia(w widget.Widget) { s.root.SetMedia(w, widget.MediaTile) }

// inlineState is the same state outside a card's rows: a page's or a
// form's line saying why an action failed, a note in a preview, a
// row's status. The glyph sits beside a caption summary, red for a
// failure and dim otherwise, the disclosure and the action after it,
// and the detail under the line.
type inlineState struct {
	onBox
	*stateParts
	line    *widget.Box
	summary *widget.Label
}

// inlineState is an inline state showing nothing until it is switched.
func (k *kit) inlineState() *inlineState {
	s := &inlineState{summary: wrapped(k.label("", "inline-state-summary", css.Caption))}
	s.root = rootBox{gapBox(widget.Column), owned{s}}
	s.stateParts = k.stateParts(s)
	s.root.AddClass("inline-state")
	s.line = gapBox(widget.Row)
	s.line.AppendAligned(s.glyph, false, widget.AlignCenter)
	s.line.AppendAligned(s.spinner, false, widget.AlignCenter)
	s.line.AppendAligned(s.summary, true, widget.AlignCenter)
	s.line.AppendAligned(s.reveal.button, false, widget.AlignCenter)
	s.root.Append(s.line, false)
	s.root.Append(s.detail, false)
	s.stateParts.Clear()
	return s
}

// Clear hides the line.
func (s *inlineState) Clear() { s.stateParts.Clear() }

// Text is the summary the line shows.
func (s *inlineState) Text() string { return s.summary.Text() }

func (s *inlineState) showState(on bool) { s.root.SetVisible(on) }

// setSummary shows text, the glyph beside it in its color: red for a
// failure, dim otherwise.
func (s *inlineState) setSummary(kind cardStateKind, text string) {
	s.summary.SetText(text)
	for _, w := range []interface{ SetClass(string, bool) }{s.summary, s.glyph} {
		w.SetClass(css.Error, kind.failed())
		w.SetClass(css.DimLabel, !kind.failed())
	}
}

func (s *inlineState) setAction(was, b *widget.Button) {
	if was != nil {
		s.line.Remove(was)
	}
	s.line.AppendAligned(b, false, widget.AlignCenter)
}

func (s *inlineState) setMedia(w widget.Widget) {
	s.glyph.SetVisible(w == widget.Widget(s.glyph))
	s.spinner.SetVisible(w == widget.Widget(s.spinner))
}

// Clear hides the state: the card shows its content.
func (s *stateParts) Clear() { s.show(stateView{}) }

// Empty says the list holds nothing, icon ("" for none) beside text.
func (s *stateParts) Empty(icon, text string) {
	s.show(stateView{kind: stateEmpty, icon: icon, summary: text})
}

// Offer says the content is not there yet, icon beside text, with the
// action labelled label, which starts it, run once per click.
func (s *stateParts) Offer(icon, text, label string, run func()) {
	s.show(stateView{kind: stateEmpty, icon: icon, summary: text, act: &stateAction{label: label, run: run}})
}

// Loading says the content is being read, a spinner beside text.
func (s *stateParts) Loading(text string) { s.show(stateView{kind: stateLoading, summary: text}) }

// Unavailable says a service cannot be reached: icon beside summary, a
// one-line localized sentence, and detail, the error why, behind the
// disclosure.
func (s *stateParts) Unavailable(icon, summary string, detail error) {
	s.show(stateView{kind: stateUnavailable, icon: icon, summary: summary, detail: detail})
}

// Error says something failed: summary, and detail behind the
// disclosure, with retry, when not nil, run once per click of the
// state's retry button.
func (s *stateParts) Error(summary string, detail error, retry func()) {
	var act *stateAction
	if retry != nil {
		act = &stateAction{label: locale.T().Get("settings-card-retry"), run: retry}
	}
	s.show(stateView{kind: stateError, icon: symbolic.Failed, summary: summary, detail: detail, act: act})
}

// Result says how an action ended: nothing when err is nil, else the
// failure, summary over err behind the disclosure.
func (s *stateParts) Result(summary string, err error) {
	if err == nil {
		s.Clear()
		return
	}
	s.Error(summary, err, nil)
}

// Note says summary, a localized sentence, dim: with detail, when not
// nil, the error behind it, out of sight behind the disclosure;
// nothing for an empty summary.
func (s *stateParts) Note(summary string, detail error) {
	switch {
	case summary == "":
		s.Clear()
	case detail == nil:
		s.Empty("", summary)
	default:
		s.Unavailable(symbolic.Failed, summary, detail)
	}
}

// errText is err's text, "" for nil.
func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// stateView is one state as it shows: its kind, its glyph ("" for
// none), its summary, the error behind it, and the action it offers.
type stateView struct {
	kind    cardStateKind
	icon    string
	summary string
	detail  error
	act     *stateAction
}

// offer has the action button read a, built anew where the one there is was not
// built for an icon as a has it: most actions have none, and a button that could
// have one costs every state three widgets for its label's one.
func (s *stateParts) offer(a stateAction) {
	if iconed := a.icon != ""; s.action == nil || s.iconed != iconed {
		was := s.action
		s.iconed = iconed
		if iconed {
			b, content := s.k.contentButton(roleSecondary, a.icon, a.label, s.runAction)
			s.action, s.wear = b, func(a stateAction) {
				content.SetIconName(a.icon)
				content.SetLabel(a.label)
			}
		} else {
			label := s.k.label("")
			s.action, s.wear = s.k.roleButton(roleSecondary, label, s.runAction), func(a stateAction) { label.SetText(a.label) }
		}
		s.face.setAction(was, s.action)
	}
	s.wear(a)
}

// reads is whether v reads as was does, whatever their actions run.
func (v stateView) reads(was stateView) bool {
	if v.kind != was.kind || v.icon != was.icon || v.summary != was.summary || (v.detail == nil) != (was.detail == nil) || errText(v.detail) != errText(was.detail) {
		return false
	}
	if v.act == nil || was.act == nil {
		return v.act == was.act
	}
	return v.act.icon == was.act.icon && v.act.label == was.act.label
}

func (s *stateParts) show(v stateView) {
	if s.shown != nil && v.reads(*s.shown) {
		if v.act != nil {
			s.onAction = v.act.run
		}
		s.shown = &v
		return
	}
	s.shown = &v
	s.kind = v.kind
	s.face.showState(v.kind.shown())
	s.face.setSummary(v.kind, v.summary)
	s.spinner.SetSpinning(v.kind.loading())
	switch {
	case v.kind.loading():
		s.face.setMedia(s.spinner)
	case v.icon != "":
		s.glyph.SetThemeName(v.icon)
		s.face.setMedia(s.glyph)
	default:
		s.face.setMedia(nil)
	}
	s.detail.SetText(errText(v.detail))
	s.reveal.button.SetVisible(v.detail != nil)
	s.reveal.setOpen(false)
	s.onAction = nil
	if v.act != nil {
		s.onAction = v.act.run
		s.offer(*v.act)
	}
	if s.action != nil {
		s.action.SetVisible(v.act != nil)
	}
}

// lone is the state in an item group of its own, for a card whose other
// content is in no group with it: the group shows only while the state
// does, so a cleared state leaves no gap above the content.
func (s *cardState) lone() *widget.ItemGroup {
	s.group = widget.NewItemGroup(s.widget())
	s.group.SetVisible(s.kind.shown())
	return s.group
}

// runAction runs the shown state's action; the hidden button runs none.
func (s *stateParts) runAction() {
	if s.onAction != nil {
		s.onAction()
	}
}

// stateBox is the body of a card whose content a service gives: the
// content, and the cardState shown in its place while there is none.
type stateBox struct {
	onBox
	state   *cardState
	content *widget.Box
}

func (k *kit) stateBox() *stateBox {
	b := &stateBox{state: k.cardState(), content: gapBox(widget.Column)}
	b.root = rootBox{gapBox(widget.Column), owned{b}}
	b.root.Append(b.state.lone(), false)
	b.root.Append(b.content, false)
	return b
}
