package greeter

import (
	"errors"
	"fmt"
	"image"
	"log"

	"github.com/stubbedev/lys/desktop/outputsize"
	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// handOverOutputs is the compositor's outputs as the frame the greeter hands
// over records them: the ones that report a connector name and a mode, in the
// compositor's order.
func handOverOutputs(outputs []*app.Output) []splashframe.Output {
	out := make([]splashframe.Output, 0, len(outputs))
	for _, o := range outputs {
		size, ok := outputsize.Device(o)
		if !ok || o.Name == "" {
			continue
		}
		out = append(out, splashframe.Output{Name: o.Name, Size: size, Scale: max(o.Scale, 1)})
	}
	return out
}

// handOverPictures paints the frame the greeter leaves on the screen, one
// picture per output, for the session's compositor to dissolve its first
// frames in over. It runs on the loop, where the widget tree is, and returns
// nil when there is no picture to hand over.
func (s *screen) handOverPictures() []splashframe.GreeterOutput {
	outputs := s.d.frameOutputs()
	pictures := make([]splashframe.GreeterOutput, 0, len(outputs))
	for _, out := range outputs {
		pictures = append(pictures, splashframe.GreeterOutput{
			Name: out.Name, Size: out.Size, Scale: out.Scale,
			Picture: s.framePicture(out),
		})
	}
	if len(pictures) == 0 {
		log.Printf("greeter: no output reports a name and a size, so the session has no frame to dissolve in over")
		return nil
	}
	return pictures
}

// framePicture paints the greeter's screen on out at the output's own scale:
// the cover every output shows, and the greeter's window over it on the output
// the window is on, at the opacity it has when the greeter leaves.
func (s *screen) framePicture(out splashframe.Output) image.Image {
	size := image.Pt(out.Size.X/out.Scale, out.Size.Y/out.Scale)
	data := make([]byte, render.Stride(out.Size.X)*out.Size.Y)
	cv := render.NewScaled(data, render.Stride(out.Size.X), out.Size.X, out.Size.Y, render.DeviceScale{Num: out.Scale, Denom: 1})
	cover := s.cover(s.font, s.sheet)
	widget.SizeWithin(cover, widget.Size{W: size.X, H: size.Y})
	widget.ArrangeOwn(cover, render.Rect{W: size.X, H: size.Y})
	widget.PaintRoot(cv, cover)
	if s.d.windowOutput() == out.Name {
		widget.PaintRoot(cv, s.root)
	}
	return render.NRGBA(data, render.Stride(out.Size.X), out.Size.X, out.Size.Y)
}

// recordHandOver writes the greeter's frame where the session's compositor
// takes it over, off the loop. It runs between the presented frame and the
// request that starts the session, so a frame that cannot be written only
// means the session cuts rather than dissolves: the error says so and the
// login goes on.
func (s *screen) recordHandOver(pictures []splashframe.GreeterOutput) error {
	if len(pictures) == 0 {
		return errors.New("greeter: no frame to hand over, so the session cuts to its own screen")
	}
	f := splashframe.GreeterFrame{Written: s.d.now(), Outputs: pictures}
	if err := s.d.saveFrame(splashframe.GreeterFramePath, f); err != nil {
		return fmt.Errorf("greeter: the session cuts to its own screen rather than dissolving over the greeter's: %w", err)
	}
	log.Printf("greeter: the session dissolves in over the greeter's frame on %d outputs, recorded in %s", len(pictures), splashframe.GreeterFramePath)
	return nil
}
