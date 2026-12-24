// Package window is the operations on windows: what there are, which one
// has the focus, and where and how each shows.
package window

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// windows is what the operations need of lys-wm.
type windows interface {
	// DispatchOn runs actions on the window, nil for the focused one; a
	// named window does not take the focus.
	DispatchOn(ctx context.Context, window *wmipc.WindowID, actions ...string) error
	// DispatchTo runs the action that act makes for a window, nil for the
	// focused one.
	DispatchTo(ctx context.Context, window *wmipc.WindowID, act func(*wmipc.WindowID) string) error
	// DispatchAnywhere runs an action on a window that lys-wm picks.
	DispatchAnywhere(ctx context.Context, action string) error
	action.WindowLister
	action.WorkspaceLister
	action.OutputLister
	action.ScratchpadLister
	WindowDetails(context.Context) ([]wmipc.WindowDetails, error)
	ActiveWindowDetails(context.Context) (wmipc.WindowDetails, error)
	PickWindow(context.Context) (wmipc.WindowID, error)
	Icon(ctx context.Context, window wmipc.WindowID, size int) (wmipc.IconImage, error)
}

// Noun is `lysctl window`.
func Noun() op.Noun {
	return noun(dial.Compositor(func(c *wmclient.Client) windows { return service{c} }))
}

// service is lys-wm over its socket.
type service struct{ *wmclient.Client }

func (s service) DispatchOn(ctx context.Context, window *wmipc.WindowID, actions ...string) error {
	if window == nil {
		return s.Dispatch(ctx, actions...)
	}
	return s.Client.DispatchOn(ctx, *window, actions...)
}

func (s service) DispatchTo(ctx context.Context, window *wmipc.WindowID, act func(*wmipc.WindowID) string) error {
	return s.Dispatch(ctx, act(window))
}

func (s service) DispatchAnywhere(ctx context.Context, action string) error {
	return s.Dispatch(ctx, action)
}

func noun(on op.Service[windows]) op.Noun {
	on = op.Within(on, func(w windows, limits op.Limits) windows { return limited{windows: w, limits: limits} })
	return op.Noun{
		Name:    "window",
		Area:    op.Compositor,
		Summary: "The windows: their focus, their place and how each shows",
		Declare: func() []op.Operation {
			return []op.Operation{
				list(on), show(on), pick(on), icon(on),
				focus(on), closeWindow(on), minimize(on), restore(on), summon(on),
				float(on), fullscreen(on), maximize(on), pin(on), swallow(on),
				move(on), swap(on), resize(on), place(on),
				moveToWorkspace(on), moveToOutput(on), moveToScratchpad(on),
				group(on), regroup(on), tab(on), lockTabs(on), equalize(on),
				consume(on), expel(on), center(on), columnWidth(on), columnLayout(on),
				set(on), cast(on),
			}
		},
	}
}

func focused(w wmipc.WindowDetails) bool { return w.Focused }

// where is the workspace of the window, or the scratchpad it is in.
func where(w wmipc.WindowDetails) op.Value {
	if w.Scratchpad != "" {
		return op.Text(w.Scratchpad)
	}
	return op.Text(strconv.Itoa(w.Workspace))
}

func state(w wmipc.WindowDetails) op.Value {
	var words []string
	for _, s := range []struct {
		holds bool
		word  string
	}{
		{w.Unresponsive, "unresponsive"},
		{w.Urgent, "urgent"},
		{w.Floating, "floating"},
		{w.Fullscreen, "fullscreen"},
		{w.Maximized, "maximized"},
		{w.Pinned, "pinned"},
		{w.Minimized, "minimized"},
		{w.SwallowedBy != 0, "swallowed"},
	} {
		if s.holds {
			words = append(words, s.word)
		}
	}
	text := op.Text(strings.Join(words, ", "))
	if w.Unresponsive || w.Urgent {
		return text.In(op.Warn)
	}
	return text
}

var listFields = op.Fields[wmipc.WindowDetails]{
	{Label: "ID", Value: func(w wmipc.WindowDetails) op.Value { return op.Count(w.ID) }},
	{Label: "App", Value: func(w wmipc.WindowDetails) op.Value { return op.Text(w.AppID) }},
	{Label: "Title", Value: func(w wmipc.WindowDetails) op.Value { return op.Text(w.Title) }},
	{Label: "Workspace", Value: where},
	{Label: "Output", Value: func(w wmipc.WindowDetails) op.Value { return op.Text(w.Output) }},
	{Label: "State", Value: state},
}

func list(on op.Service[windows]) op.Operation {
	return op.New(on, op.Spec[windows, op.None, []wmipc.WindowDetails]{
		Verb: "list", Effect: op.Read,
		Summary: "List the windows, oldest first, and mark the focused one",
		Run: func(ctx context.Context, s windows, _ op.None) ([]wmipc.WindowDetails, error) {
			return s.WindowDetails(ctx)
		},
		View: listFields.Table("There are no windows.", focused),
	})
}

var placeFields = op.Fields[wmipc.WindowDetails]{
	{Label: "Position", Value: func(w wmipc.WindowDetails) op.Value { return op.Text(fmt.Sprintf("%d,%d", w.Rect.X, w.Rect.Y)) }},
	{Label: "Size", Value: func(w wmipc.WindowDetails) op.Value {
		return op.Text(fmt.Sprintf("%dx%d", w.Rect.Width, w.Rect.Height))
	}},
	{Label: "Process", Value: func(w wmipc.WindowDetails) op.Value { return op.Count(w.PID) }},
}

type windowParams struct{ Window *wmipc.WindowID }

func (p *windowParams) target() **wmipc.WindowID { return &p.Window }

// targeting is the parameters of an operation on one window.
type targeting[P any] interface {
	*P
	target() **wmipc.WindowID
}

func windowArg(on op.Service[windows], into **wmipc.WindowID) op.Param {
	return windowParam(on, into, op.OptionalArg[*wmipc.WindowID])
}

func windowFlag(on op.Service[windows], into **wmipc.WindowID) op.Param {
	return windowParam(on, into, op.Flag[*wmipc.WindowID]).Short('w')
}

func windowParam(on op.Service[windows], into **wmipc.WindowID, declare func(string, **wmipc.WindowID, string) op.Param) op.Param {
	return declare("window", into, "The ID of the window, the focused one when left out").Completing(action.Windows(on))
}

// at declares the operation that runs its action on the window that
// --window names, the focused one without it.
func at[P any, T targeting[P]](on op.Service[windows], spec action.Spec[P]) op.Operation {
	own := spec.Params
	spec.Params = func(p *P) []op.Param {
		var params []op.Param
		if own != nil {
			params = own(p)
		}
		return append(params, windowFlag(on, T(p).target()))
	}
	return aimed[P, T](on, spec, func(ctx context.Context, s windows, p P, act func(P) string) error {
		return s.DispatchOn(ctx, *T(&p).target(), act(p))
	})
}

// aimed declares the operation that run makes run its action, which names
// the window it acts on to a person asked about it.
func aimed[P any, T targeting[P]](on op.Service[windows], spec action.Spec[P], run func(ctx context.Context, s windows, p P, act func(P) string) error) op.Operation {
	declared := action.SpecOf(spec, run)
	declared.Subject = subject[P, T]
	return op.New(on, declared)
}

// subject names the window that p targets, the focused one when it names
// none, and fixes p to it.
func subject[P any, T targeting[P]](ctx context.Context, s windows, p *P) (string, error) {
	window := T(p).target()
	w, err := find(ctx, s, *window)
	if err != nil {
		return "", err
	}
	*window = &w.ID
	return described(w), nil
}

// subjectGiven names the window, nothing for nil.
func subjectGiven(ctx context.Context, s windows, window *wmipc.WindowID) (string, error) {
	if window == nil {
		return "", nil
	}
	w, err := find(ctx, s, window)
	if err != nil {
		return "", err
	}
	return described(w), nil
}

func described(w wmipc.WindowDetails) string {
	return fmt.Sprintf("window %d of %s, %q", w.ID, w.AppID, w.Title)
}

func show(on op.Service[windows]) op.Operation {
	return op.New(on, op.Spec[windows, windowParams, wmipc.WindowDetails]{
		Verb: "show", Effect: op.Read,
		Summary: "Show a window",
		Params:  func(p *windowParams) []op.Param { return []op.Param{windowArg(on, &p.Window)} },
		Run: func(ctx context.Context, s windows, p windowParams) (wmipc.WindowDetails, error) {
			return find(ctx, s, p.Window)
		},
		View: slices.Concat(listFields, placeFields).Record,
	})
}

func find(ctx context.Context, s windows, id *wmipc.WindowID) (wmipc.WindowDetails, error) {
	if id == nil {
		return s.ActiveWindowDetails(ctx)
	}
	all, err := s.WindowDetails(ctx)
	if err != nil {
		return wmipc.WindowDetails{}, err
	}
	i := slices.IndexFunc(all, func(w wmipc.WindowDetails) bool { return w.ID == *id })
	if i < 0 {
		return wmipc.WindowDetails{}, wmipc.NotFound("no window %d", *id)
	}
	return all[i], nil
}

// Picked is the window a person clicked on.
type Picked struct {
	ID wmipc.WindowID `json:"id"`
}

func pick(on op.Service[windows]) op.Operation {
	return op.New(on, op.Spec[windows, op.None, Picked]{
		Verb: "pick", Effect: op.Read, WaitsForUser: true,
		Summary: "Wait for a click on a window and print its ID",
		Help:    "Escape cancels.",
		Run: func(ctx context.Context, s windows, _ op.None) (Picked, error) {
			id, err := s.PickWindow(ctx)
			return Picked{ID: id}, err
		},
		View: func(p Picked) op.Document { return op.Answer(op.Count(p.ID)) },
	})
}

const iconSize = 64

type iconParams struct {
	Window wmipc.WindowID
	Size   int
}

func icon(on op.Service[windows]) op.Operation {
	return op.New(on, op.Spec[windows, iconParams, wmipc.IconImage]{
		Verb: "icon", Effect: op.Read,
		Summary:  "Print the icon a window gave itself, as a PNG",
		Examples: []op.Example{{Args: "7 --size 128 > icon.png", Does: "save the icon of window 7"}},
		Params: func(p *iconParams) []op.Param {
			p.Size = iconSize
			return []op.Param{
				op.Arg("window", &p.Window, "The ID of the window").Completing(action.Windows(on)),
				op.Flag("size", &p.Size, "The edge in pixels it is wanted at: the image closest to it is printed").Short('s'),
			}
		},
		Run: func(ctx context.Context, s windows, p iconParams) (wmipc.IconImage, error) {
			return s.Icon(ctx, p.Window, p.Size)
		},
		View: func(i wmipc.IconImage) op.Document { return op.Document{op.Raw(i.PNG)} },
	})
}
