// Package capture is the operations on what is on the screen: pictures of
// it, the text and the colors in it, and recordings.
package capture

import (
	"context"
	"os"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
)

// Noun is `lysctl capture`.
func Noun(c *dial.Connections) op.Noun { return noun(reached(c)) }

func noun(on services) op.Noun {
	on = on.within()
	return op.Noun{
		Name:    "capture",
		Area:    op.Media,
		Summary: "Screenshots, recordings, and the text and colors on the screen",
		Declare: func() []op.Operation {
			return []op.Operation{
				region(on.screenshots), output(on), window(on), screen(on.screenshots),
				text(on.screenshots), qr(on.screenshots), color(on.screenshots),
				start(on.recorder), stop(on.recorder), toggle(on.recorder), pause(on.recorder), resume(on.recorder),
				status(on.recorder), watch(on.recorder), replay(on.recorder), saveReplay(on.recorder),
			}
		},
	}
}

// File is a file that a capture was saved in.
type File struct {
	Path string `json:"file"`
}

func (f File) view() op.Document { return op.Answer(op.Text(f.Path)) }

// Screenshot is the file of a picture.
type Screenshot struct{ File }

// Picture is the picture, and its file beside it.
func (s Screenshot) Picture() (image []byte, beside any, err error) {
	image, err = os.ReadFile(s.Path)
	return image, s.File, err
}

const savedAs = "It is saved, copied and announced as the settings say. "

// screenshot declares a command that takes the shot its parameters make.
func screenshot[P any](on op.Service[screenshots], spec op.Spec[screenshots, P, Screenshot], shot func(P) screenshotipc.Shot) op.Operation {
	spec.Effect, spec.View = op.Write, Screenshot.view
	spec.Run = func(ctx context.Context, s screenshots, p P) (Screenshot, error) {
		path, err := s.Capture(ctx, portaldialogs.Caller{}, shot(p))
		return Screenshot{File{Path: path}}, err
	}
	return op.New(on, spec)
}

func region(on op.Service[screenshots]) op.Operation {
	return screenshot(on, op.Spec[screenshots, op.None, Screenshot]{
		Verb: "region", WaitsForUser: true,
		Summary: "Take a screenshot of a region that is dragged, or of a window that is clicked, and print its file",
		Help:    savedAs + "Escape cancels it, which ends the command with status 4.",
	}, func(op.None) screenshotipc.Shot { return screenshotipc.Shot{Mode: config.ScreenshotRegion} })
}

func screen(on op.Service[screenshots]) op.Operation {
	return screenshot(on, op.Spec[screenshots, op.None, Screenshot]{
		Verb:    "screen",
		Summary: "Take a screenshot of every output side by side, and print its file",
		Help:    savedAs,
	}, func(op.None) screenshotipc.Shot { return screenshotipc.Shot{Mode: config.ScreenshotScreen} })
}

type outputParams struct{ Output string }

func output(on services) op.Operation {
	return screenshot(on.screenshots, op.Spec[screenshots, outputParams, Screenshot]{
		Verb:    "output",
		Summary: "Take a screenshot of an output, and print its file",
		Help:    savedAs,
		Params: func(p *outputParams) []op.Param {
			return []op.Param{op.OptionalArg("output", &p.Output, "The name of the output, the focused one when left out").Completing(action.Outputs(on.desk))}
		},
	}, func(p outputParams) screenshotipc.Shot {
		return screenshotipc.Shot{Mode: config.ScreenshotOutput, Target: p.Output}
	})
}

type windowParams struct{ Window *wmipc.WindowID }

func window(on services) op.Operation {
	return screenshot(on.screenshots, op.Spec[screenshots, windowParams, Screenshot]{
		Verb:    "window",
		Summary: "Take a screenshot of a window, and print its file",
		Help:    savedAs,
		Params: func(p *windowParams) []op.Param {
			return []op.Param{op.OptionalArg("window", &p.Window, "The ID of the window, the focused one when left out").Completing(action.Windows(on.desk))}
		},
	}, func(p windowParams) screenshotipc.Shot {
		shot := screenshotipc.Shot{Mode: config.ScreenshotWindow}
		if p.Window != nil {
			shot.Target = p.Window.ToplevelIdentifier()
		}
		return shot
	})
}

// Text is what was read off the screen.
type Text struct {
	Text string `json:"text"`
}

func (t Text) view() op.Document { return op.Document{op.Prose(t.Text)} }

func reading(on op.Service[screenshots], kind config.ScreenReading, verb, summary, help string) op.Operation {
	return op.New(on, op.Spec[screenshots, op.None, Text]{
		Verb: verb, Effect: op.Write, WaitsForUser: true,
		Summary: summary, Help: help,
		Run: func(ctx context.Context, s screenshots, _ op.None) (Text, error) {
			read, err := s.Read(ctx, portaldialogs.Caller{}, kind)
			return Text{Text: read}, err
		},
		View: Text.view,
	})
}

func text(on op.Service[screenshots]) op.Operation {
	return reading(on, config.ScreenReadText, "text",
		"Copy the text in a region that is dragged, and print it", "")
}

func qr(on op.Service[screenshots]) op.Operation {
	return reading(on, config.ScreenReadQR, "qr",
		"Read the QR code in a region that is dragged, and print what it says", "A notification offers to copy it, and to open a link.")
}

// Color is a color as the picker wrote it.
type Color struct {
	Color string `json:"color"`
}

func (c Color) view() op.Document { return op.Answer(op.Text(c.Color)) }

// Format is how a color is written.
type Format string

// Values is every format of the picker.
func (Format) Values() []string {
	formats := make([]string, len(config.ColorFormats))
	for i, f := range config.ColorFormats {
		formats[i] = string(f)
	}
	return formats
}

type colorParams struct {
	Format  Format
	NoLoupe bool
	Copy    bool
}

func color(on op.Service[screenshots]) op.Operation {
	return op.New(on, op.Spec[screenshots, colorParams, Color]{
		Verb: "color", Effect: op.Write, WaitsForUser: true,
		Summary: "Pick a color on the screen, and print it",
		Help:    "Tab goes on to the next format. Escape cancels it, which ends the command with status 4.",
		Examples: []op.Example{
			{Args: "--format oklch --copy", Does: "pick one as oklch(...) and copy it"},
		},
		Params: func(p *colorParams) []op.Param {
			return []op.Param{
				op.Flag("format", &p.Format, "The format to start in, instead of the one of the settings or the last one used").Short('f'),
				op.Flag("copy", &p.Copy, "Copy the color as well").Short('c'),
				op.Flag("no-loupe", &p.NoLoupe, "Show a crosshair instead of the magnifier"),
			}
		},
		Run: func(ctx context.Context, s screenshots, p colorParams) (Color, error) {
			picked, err := s.PickColorText(ctx, portaldialogs.Caller{}, screenshotipc.Pick{Format: config.ColorFormat(p.Format), NoLoupe: p.NoLoupe, Copy: p.Copy})
			return Color{Color: picked}, err
		},
		View: Color.view,
	})
}
