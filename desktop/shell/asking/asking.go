// Package asking asks for a name in a popover of a window.
package asking

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/shell/offloop"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// promptW is the width of a question at scale 1.
const promptW = 300

// Host is the window that is asked in.
type Host interface {
	offloop.Loop
	Popover(cfg app.PopoverConfig) (dismiss func(), err error)
}

// Asker asks in a window for as long as Life, and waits Timeout for what
// becomes of an answer.
type Asker struct {
	widgets.Metrics
	Host    Host
	Life    context.Context
	Timeout time.Duration
	Log     *log.Logger
}

// Name asks for a name under Anchor. It stays open with the reason for as long
// as the name is refused.
type Name[T any] struct {
	Anchor widget.Boundser
	Title  string
	// Verb is the button that answers, and Was the name there is.
	Verb, Was string
	// Answer makes the change of a name, Refused says why it was not made, and
	// Done goes on from it.
	Answer  func(ctx context.Context, name string) (T, error)
	Refused func(error) string
	Done    func(name string, made T)
}

// ForName asks q.
func ForName[T any](a Asker, q Name[T]) {
	entry := widget.NewEntry(a.Face(styling.Body), 0)
	entry.SetText(q.Was)
	entry.SelectAll()
	entry.SetAccessibleName(q.Title)
	title := widget.NewLabel(a.Face(styling.Body), q.Title, 0)
	title.AddClass(css.Heading)
	problem := widget.NewLabel(a.Face(styling.Caption), "", 0)
	problem.AddClass(css.Caption, css.Error)
	problem.SetWrap(true)
	problem.SetVisible(false)
	apply := widget.NewButton(widget.NewLabel(a.Face(styling.Body), q.Verb, 0), 0, 0)
	apply.AddClass(css.SuggestedAction)
	line := widget.NewBox(widget.Row, a.Space(tokens.SpaceSM), 0)
	line.AppendAligned(entry, true, widget.AlignCenter)
	line.AppendAligned(apply, false, widget.AlignCenter)
	card := widget.NewBox(widget.Column, a.Space(tokens.SpaceSM), a.Space(tokens.SpaceMD))
	card.SetSizeRequest(a.Px(promptW), 0)
	card.Append(title, false)
	card.Append(line, false)
	card.Append(problem, false)
	dismiss, err := a.Host.Popover(app.PopoverConfig{Anchor: q.Anchor, Content: card, Focus: entry, Align: app.PopoverStart, Gap: widget.PopoverGap()})
	if err != nil {
		a.Log.Printf("ask for a name: %v", err)
		return
	}
	asking := false
	submit := func() {
		name := strings.TrimSpace(entry.Text())
		if asking || name == "" {
			return
		}
		asking = true
		offloop.Call(a.Life, a.Host, a.Timeout, func(ctx context.Context) (T, error) { return q.Answer(ctx, name) }, func(made T, err error) {
			asking = false
			if err != nil {
				a.Log.Printf("%s: %v", q.Title, err)
				problem.SetText(q.Refused(err))
				problem.SetVisible(true)
				return
			}
			dismiss()
			q.Done(name, made)
		})
	}
	entry.OnActivate = func(string) { submit() }
	apply.OnClick = submit
}
