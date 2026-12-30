package client

import (
	"context"
	"fmt"
	"image"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/transcript"
	"github.com/stubbedev/lys/ui/widget"
)

// pictureW and pictureH are the most a picture that is opened takes, in pixels
// at scale 1.
const pictureW, pictureH = 960, 640

// fileAddress is the address of a file in a message, by where it is.
const fileAddress = "agents-file:%d/%d/%d/%s"

func addressOf(at agentsapi.FileRef) string {
	return fmt.Sprintf(fileAddress, at.Message, at.Part, at.Nth, at.Session)
}

// picture is the file at an address of ours.
func (c *Client) picture(ctx context.Context, address string) ([]byte, error) {
	var at agentsapi.FileRef
	if _, err := fmt.Sscanf(address, fileAddress, &at.Message, &at.Part, &at.Nth, &at.Session); err != nil {
		return nil, fmt.Errorf("%w: %w", preview.ErrNoPicture, err)
	}
	ctx, stop := context.WithTimeout(ctx, callTimeout)
	defer stop()
	f, err := c.cfg.Service.File(ctx, at)
	return f.Data, err
}

// showPicture shows the picture at an address larger than the conversation
// does.
func (c *Client) showPicture(address string) {
	most := image.Pt(c.cfg.Px(pictureW), c.cfg.Px(pictureH))
	ask(c, func(ctx context.Context) (preview.FittedPicture, error) {
		return preview.PictureOfAddress(ctx, c.cfg.Pictures, address, most.Mul(transcript.PictureHeld))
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
