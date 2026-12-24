package window

import (
	"context"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/lib/wmipc"
)

type directionParams struct {
	windowParams

	Direction action.Direction
}

func directional(on op.Service[windows], verb string, summary, help locale.Text) op.Operation {
	return at(on, action.Spec[directionParams]{
		Verb: verb, Public: true, Summary: summary, Help: help,
		Params: func(p *directionParams) []op.Param {
			return []op.Param{op.Arg("direction", &p.Direction, locale.Key("window-swap-direction"))}
		},
		Action: func(p directionParams) string { return action.With(verb, string(p.Direction)) },
	})
}

func swap(on op.Service[windows]) op.Operation {
	return directional(on, "swap", locale.Key("window-swap"), locale.Key("window-swap-help"))
}

// way is where move takes a window: a direction, or out of its group.
type way string

const out way = "out"

func (way) Values() []string { return append(action.Direction("").Values(), string(out)) }

type moveParams struct {
	windowParams

	Way way
}

func move(on op.Service[windows]) op.Operation {
	return at(on, action.Spec[moveParams]{
		Verb: "move", Public: true,
		Summary: locale.Key("window-move"),
		Help:    locale.Key("window-move-help"),
		Params: func(p *moveParams) []op.Param {
			return []op.Param{op.Arg("way", &p.Way, locale.Key("window-move-way"))}
		},
		Action: func(p moveParams) string {
			if p.Way == out {
				return "moveout"
			}
			return action.With("move", string(p.Way))
		},
	})
}

type resizeParams struct {
	windowParams

	Width, Height int
}

func resize(on op.Service[windows]) op.Operation {
	return at(on, action.Spec[resizeParams]{
		Verb: "resize", Public: true,
		Summary:  locale.Key("window-resize"),
		Examples: []op.Example{{Args: "40 -20", Does: locale.Key("window-resize-example-1")}},
		Params: func(p *resizeParams) []op.Param {
			return []op.Param{
				op.Arg("width", &p.Width, locale.Key("window-resize-width")),
				op.Arg("height", &p.Height, locale.Key("window-resize-height")),
			}
		},
		Action: func(p resizeParams) string {
			return action.With("resizeactive", strconv.Itoa(p.Width), strconv.Itoa(p.Height))
		},
	})
}

// position is a part of the usable area, or where the window was before
// the last one.
type position string

func (position) Values() []string {
	return []string{
		"left", "right", "top", "bottom", "top-left", "top-right", "bottom-left", "bottom-right",
		"left-third", "center-third", "right-third", "left-two-thirds", "right-two-thirds",
		"fill", "almost-fill", "center", "restore",
	}
}

type placeParams struct {
	windowParams

	Position position
}

func place(on op.Service[windows]) op.Operation {
	return at(on, action.Spec[placeParams]{
		Verb: "place", Public: true,
		Summary: locale.Key("window-place"),
		Help:    locale.Key("window-place-help"),
		Params: func(p *placeParams) []op.Param {
			return []op.Param{op.Arg("position", &p.Position, locale.Key("window-place-position"))}
		},
		Action: func(p placeParams) string {
			return action.With("place", strings.ReplaceAll(string(p.Position), "-", ""))
		},
	})
}

// groupLayout is a layout of a group, in the words of the command line.
type groupLayout string

const (
	horizontal groupLayout = "horizontal"
	vertical   groupLayout = "vertical"
	tabs       groupLayout = "tabs"
)

func (groupLayout) Values() []string {
	return []string{string(horizontal), string(vertical), string(tabs)}
}

func (l groupLayout) wire() string {
	switch l {
	case horizontal:
		return "h"
	case vertical:
		return "v"
	default:
		return "tab"
	}
}

type groupParams struct {
	windowParams

	Layout    groupLayout
	Ephemeral bool
}

func group(on op.Service[windows]) op.Operation {
	return at(on, action.Spec[groupParams]{
		Verb: "group", Public: true,
		Summary: locale.Key("window-group"),
		Params: func(p *groupParams) []op.Param {
			return []op.Param{
				op.Arg("layout", &p.Layout, locale.Key("window-group-layout")),
				op.Flag("ephemeral", &p.Ephemeral, locale.Key("window-group-ephemeral")),
			}
		},
		Action: func(p groupParams) string {
			return action.With("makegroup", p.Layout.wire(), action.If(p.Ephemeral, "ephemeral"))
		},
	})
}

// groupChange is a layout, or one that depends on the layout there is.
type groupChange string

const (
	toggleTabs groupChange = "toggle-tabs"
	opposite   groupChange = "opposite"
)

func (groupChange) Values() []string {
	return append(groupLayout("").Values(), string(toggleTabs), string(opposite))
}

func (c groupChange) wire() string {
	switch c {
	case toggleTabs:
		return "toggletab"
	case opposite:
		return "opposite"
	default:
		return groupLayout(c).wire()
	}
}

type regroupParams struct {
	windowParams

	Layout groupChange
}

func regroup(on op.Service[windows]) op.Operation {
	return at(on, action.Spec[regroupParams]{
		Verb: "regroup", Public: true,
		Summary: locale.Key("window-regroup"),
		Help:    locale.Key("window-regroup-help"),
		Params: func(p *regroupParams) []op.Param {
			return []op.Param{op.Arg("layout", &p.Layout, locale.Key("window-regroup-layout"))}
		},
		Action: func(p regroupParams) string { return action.With("changegroup", p.Layout.wire()) },
	})
}

type tabParams struct {
	Tab  string
	Wrap bool
}

func tab(on op.Service[windows]) op.Operation {
	return action.Through(on, action.Spec[tabParams]{
		Verb: "tab", Public: true,
		Summary: locale.Key("window-tab"),
		Params: func(p *tabParams) []op.Param {
			return []op.Param{
				op.Arg("tab", &p.Tab, locale.Key("window-tab-tab")),
				op.Flag("wrap", &p.Wrap, locale.Key("window-tab-wrap")),
			}
		},
		Action: func(p tabParams) string { return action.With("focustab", p.Tab, action.If(p.Wrap, "wrap")) },
	}, anywhere)
}

type lockParams struct {
	windowParams

	State op.Switch
}

func lockTabs(on op.Service[windows]) op.Operation {
	return at(on, action.Spec[lockParams]{
		Verb: "lock-tabs", Public: true,
		Summary: locale.Key("window-lock-tabs"),
		Params: func(p *lockParams) []op.Param {
			return []op.Param{op.Arg("state", &p.State, locale.Key("window-lock-tabs-state"))}
		},
		Action: func(p lockParams) string { return action.With("locktab", string(p.State)) },
	})
}

type equalizeParams struct {
	windowParams

	All bool
}

func equalize(on op.Service[windows]) op.Operation {
	return at(on, action.Spec[equalizeParams]{
		Verb: "equalize", Public: true,
		Summary: locale.Key("window-equalize"),
		Params: func(p *equalizeParams) []op.Param {
			return []op.Param{op.Flag("all", &p.All, locale.Key("window-equalize-all")).Short('a')}
		},
		Action: func(p equalizeParams) string { return action.With("equalize", action.If(p.All, "all")) },
	})
}

// side is a side of the focused column.
type side string

func (side) Values() []string { return []string{string(action.Left), string(action.Right)} }

type consumeParams struct {
	windowParams

	Side side
}

func consume(on op.Service[windows]) op.Operation {
	return at(on, action.Spec[consumeParams]{
		Verb: "consume", Public: true,
		Summary: locale.Key("window-consume"),
		Help:    locale.Key("window-consume-help"),
		Params: func(p *consumeParams) []op.Param {
			return []op.Param{op.Arg("side", &p.Side, locale.Key("window-consume-side"))}
		},
		Action: func(p consumeParams) string { return action.With("consume", string(p.Side)) },
	})
}

func expel(on op.Service[windows]) op.Operation {
	return at(on, action.Spec[windowParams]{
		Verb: "expel", Public: true,
		Summary: locale.Key("window-expel"),
		Help:    locale.Key("window-expel-help"),
		Action:  func(windowParams) string { return "expel" },
	})
}

func center(on op.Service[windows]) op.Operation {
	return at(on, action.Spec[windowParams]{
		Verb: "center", Public: true,
		Summary: locale.Key("window-center"),
		Help:    locale.Key("window-center-help"),
		Action:  func(windowParams) string { return "center" },
	})
}

type columnWidthParams struct {
	windowParams

	Width string
}

func columnWidth(on op.Service[windows]) op.Operation {
	return at(on, action.Spec[columnWidthParams]{
		Verb: "column-width", Public: true,
		Summary: locale.Key("window-column-width"),
		Help:    locale.Key("window-column-width-help"),
		Examples: []op.Example{
			{Args: "50%", Does: locale.Key("window-column-width-example-1")},
			{Args: "+10%", Does: locale.Key("window-column-width-example-2")},
			{Args: "next", Does: locale.Key("window-column-width-example-3")},
		},
		Params: func(p *columnWidthParams) []op.Param {
			return []op.Param{op.Arg("width", &p.Width, locale.Key("window-column-width-width"))}
		},
		Action: func(p columnWidthParams) string {
			return action.With("columnwidth", action.If(p.Width == "next" || p.Width == "prev", "preset"), p.Width)
		},
	})
}

// columnLayout is how a column shows its windows.
type columnView string

const (
	stacked columnView = "stack"
	tabbed  columnView = "tabs"
)

func (columnView) Values() []string { return []string{string(stacked), string(tabbed)} }

type columnLayoutParams struct {
	windowParams

	Layout columnView
}

func columnLayout(on op.Service[windows]) op.Operation {
	return at(on, action.Spec[columnLayoutParams]{
		Verb: "column-layout", Public: true,
		Summary: locale.Key("window-column-layout"),
		Help:    locale.Key("window-column-layout-help"),
		Params: func(p *columnLayoutParams) []op.Param {
			return []op.Param{op.Arg("layout", &p.Layout, locale.Key("window-column-layout-layout"))}
		},
		Action: func(p columnLayoutParams) string {
			if p.Layout == tabbed {
				return "columndisplay tab"
			}
			return "columndisplay stack"
		},
	})
}

type setParams struct {
	Window     wmipc.WindowID
	Key, Value string
}

func set(on op.Service[windows]) op.Operation {
	declared := action.SpecOf(action.Spec[setParams]{
		Verb: "set", Public: true,
		Summary: locale.Key("window-set"),
		Help:    locale.Key("window-set-help"),
		Examples: []op.Example{
			{Args: "7 opacity 0.8", Does: locale.Key("window-set-example-1")},
			{Args: "7 border '{active: red}'", Does: locale.Key("window-set-example-2")},
		},
		Params: func(p *setParams) []op.Param {
			return []op.Param{
				op.Arg("window", &p.Window, locale.Key("window-param-id")).Completing(action.Windows(on)),
				op.Arg("key", &p.Key, locale.Key("window-set-key")),
				op.Arg("value", &p.Value, locale.Key("window-set-value")),
			}
		},
		Action: func(p setParams) string {
			return action.With("setprop", action.Window(&p.Window), p.Key, p.Value)
		},
	}, func(ctx context.Context, s windows, p setParams, act func(setParams) string) error {
		return s.DispatchTo(ctx, &p.Window, func(*wmipc.WindowID) string { return act(p) })
	})
	declared.Subject = func(ctx context.Context, s windows, p *setParams) (locale.Text, error) {
		return subjectGiven(ctx, s, &p.Window)
	}
	return op.New(on, declared)
}

func cast(on op.Service[windows]) op.Operation {
	return aimed(on, action.Spec[windowParams]{
		Verb: "cast", Public: true,
		Summary: locale.Key("window-cast"),
		Help:    locale.Key("window-cast-help"),
		Params:  func(p *windowParams) []op.Param { return []op.Param{windowArg(on, &p.Window)} },
		Action:  func(p windowParams) string { return action.With("casttarget window", action.Window(p.Window)) },
	}, to)
}
