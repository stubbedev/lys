package window

import (
	"context"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/lib/wmipc"
)

const (
	onScrolling = "It is for a scrolling workspace."
	nearestTabs = "the nearest tab group around "
)

type directionParams struct {
	windowParams

	Direction action.Direction
}

func directional(on op.Service[windows], verb, summary, help string) op.Operation {
	return at(on, action.Spec[directionParams]{
		Verb: verb, Public: true, Summary: summary, Help: help,
		Params: func(p *directionParams) []op.Param {
			return []op.Param{op.Arg("direction", &p.Direction, "Which way")}
		},
		Action: func(p directionParams) string { return action.With(verb, string(p.Direction)) },
	})
}

func swap(on op.Service[windows]) op.Operation {
	return directional(on, "swap", "Exchange a window with its neighbour", "Each place keeps its size.")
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
		Summary: "Move a window",
		Help:    "At the edge of its workspace the window crosses to the neighbouring output. Out lifts it out of its group.",
		Params: func(p *moveParams) []op.Param {
			return []op.Param{op.Arg("way", &p.Way, "Which way, or out of its group")}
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
		Summary:  "Grow or shrink a window",
		Examples: []op.Example{{Args: "40 -20", Does: "make it 40 pixels wider and 20 lower"}},
		Params: func(p *resizeParams) []op.Param {
			return []op.Param{
				op.Arg("width", &p.Width, "The pixels to add to its width"),
				op.Arg("height", &p.Height, "The pixels to add to its height"),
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
		Summary: "Float a window onto a part of the screen",
		Help:    "Restore returns the window to where it was before, floating or tiled.",
		Params: func(p *placeParams) []op.Param {
			return []op.Param{op.Arg("position", &p.Position, "The part of the usable area")}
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
		Summary: "Wrap a window in a new group",
		Params: func(p *groupParams) []op.Param {
			return []op.Param{
				op.Arg("layout", &p.Layout, "How the group lays out its windows"),
				op.Flag("ephemeral", &p.Ephemeral, "Dissolve the group when one window is left"),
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
		Summary: "Change the layout of a window's group",
		Help:    "Toggle-tabs goes between tabs and the split before them, opposite between the two splits.",
		Params: func(p *regroupParams) []op.Param {
			return []op.Param{op.Arg("layout", &p.Layout, "The new layout")}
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
		Summary: "Show a tab of " + nearestTabs + "the focused window",
		Params: func(p *tabParams) []op.Param {
			return []op.Param{
				op.Arg("tab", &p.Tab, "The number of the tab from 1, next or prev"),
				op.Flag("wrap", &p.Wrap, "Go on at the other end after the last tab"),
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
		Summary: "Keep new windows out of " + nearestTabs + "a window",
		Params: func(p *lockParams) []op.Param {
			return []op.Param{op.Arg("state", &p.State, "Lock the group, unlock it, or switch between the two")}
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
		Summary: "Give the windows of a window's group equal shares",
		Params: func(p *equalizeParams) []op.Param {
			return []op.Param{op.Flag("all", &p.All, "Do so for every group of the workspace").Short('a')}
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
		Summary: "Move a window into the column beside it",
		Help:    onScrolling,
		Params: func(p *consumeParams) []op.Param {
			return []op.Param{op.Arg("side", &p.Side, "The side the column is on")}
		},
		Action: func(p consumeParams) string { return action.With("consume", string(p.Side)) },
	})
}

func expel(on op.Service[windows]) op.Operation {
	return at(on, action.Spec[windowParams]{
		Verb: "expel", Public: true,
		Summary: "Take a window out into a column of its own",
		Help:    onScrolling,
		Action:  func(windowParams) string { return "expel" },
	})
}

func center(on op.Service[windows]) op.Operation {
	return at(on, action.Spec[windowParams]{
		Verb: "center", Public: true,
		Summary: "Scroll a window's column to the middle of the output",
		Help:    onScrolling,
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
		Summary: "Set the width of a window's column",
		Help:    "WIDTH is a share of the output such as 50%, pixels such as 800px, either with + or - to change it by that much, or next and prev for the presets of the config. " + onScrolling,
		Examples: []op.Example{
			{Args: "50%", Does: "take half of the output"},
			{Args: "+10%", Does: "take a tenth of it more"},
			{Args: "next", Does: "go to the next preset"},
		},
		Params: func(p *columnWidthParams) []op.Param {
			return []op.Param{op.Arg("width", &p.Width, "The width, or the change")}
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
		Summary: "Show the windows of a window's column stacked or as tabs",
		Help:    onScrolling,
		Params: func(p *columnLayoutParams) []op.Param {
			return []op.Param{op.Arg("layout", &p.Layout, "How to show them")}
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
		Summary: "Give a window a rule of its own until it closes",
		Help:    "KEY and VALUE are those of a window rule in lys-wm's config, and win over every rule there.",
		Examples: []op.Example{
			{Args: "7 opacity 0.8", Does: "let window 7 shine through"},
			{Args: "7 border '{active: red}'", Does: "give it a red border"},
		},
		Params: func(p *setParams) []op.Param {
			return []op.Param{
				op.Arg("window", &p.Window, "The ID of the window").Completing(action.Windows(on)),
				op.Arg("key", &p.Key, "The key of the rule"),
				op.Arg("value", &p.Value, "Its value, as in the config file"),
			}
		},
		Action: func(p setParams) string {
			return action.With("setprop", action.Window(&p.Window), p.Key, p.Value)
		},
	}, func(ctx context.Context, s windows, p setParams, act func(setParams) string) error {
		return s.DispatchTo(ctx, &p.Window, func(*wmipc.WindowID) string { return act(p) })
	})
	declared.Subject = func(ctx context.Context, s windows, p *setParams) (string, error) {
		return subjectGiven(ctx, s, &p.Window)
	}
	return op.New(on, declared)
}

func cast(on op.Service[windows]) op.Operation {
	return aimed(on, action.Spec[windowParams]{
		Verb: "cast", Public: true,
		Summary: "Show a window in the dynamic screencasts",
		Help:    "A dynamic screencast goes on without a stop when it is pointed at something else.",
		Params:  func(p *windowParams) []op.Param { return []op.Param{windowArg(on, &p.Window)} },
		Action:  func(p windowParams) string { return action.With("casttarget window", action.Window(p.Window)) },
	}, to)
}
