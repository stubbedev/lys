package client

import (
	"context"
	"image"

	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/transcript"
	"github.com/stubbedev/lys/ui/widget"
)

// pictureW and pictureH are the most a picture that is opened takes, in pixels
// at scale 1.
const pictureW, pictureH = 960, 640

// showPicture shows the picture at an address larger than the conversation
// does.
func (c *Client) showPicture(address string) {
	data, ok := preview.DataPicture(address)
	if !ok {
		return
	}
	most := image.Pt(c.cfg.Px(pictureW), c.cfg.Px(pictureH))
	ask(c, func(ctx context.Context) (preview.FittedPicture, error) {
		return preview.PictureOfData(ctx, c.cfg.Pictures, data, most.Mul(transcript.PictureHeld))
	}, func(p preview.FittedPicture, err error) {
		if err != nil {
			c.failed("agents-open-picture-failed", err, func() { c.showPicture(address) })
			return
		}
		size := fitted(p.Size, most)
		shown := widget.NewImage(p.Image)
		shown.SetScale(widget.ImageFit)
		shown.AddClass("agents-picture")
		shown.SetAccessibleName(locale.T().Get("agents-picture"))
		box := widget.NewBox(widget.Column, 0, 0)
		box.SetSizeRequest(size.X, size.Y)
		c.popover(c.page.talk.composer.root, box.Append(shown, true), nil)
	})
}

// fitted is size, smaller where that is more than most.
func fitted(size, most image.Point) image.Point {
	if size.X > most.X {
		size = image.Pt(most.X, max(1, size.Y*most.X/size.X))
	}
	if size.Y > most.Y {
		size = image.Pt(max(1, size.X*most.Y/size.Y), most.Y)
	}
	return size
}
