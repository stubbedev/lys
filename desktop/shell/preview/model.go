package preview

import (
	"context"
	"image"

	"github.com/stubbedev/lys/lib/exif"
)

// loadModel is the 3D model at path shown as the picture lys-docthumb
// draws of it (dochelper.ModelFormat), framed whole and lit, as src's
// thumbnailer has the helper draw it (loadConfined). The picture's
// pixel size is the drawing's, not the model's, so the detail line
// leaves it out; a model past what the helper draws is ModelTooLarge.
func loadModel(ctx context.Context, src Sources, path string, info Info) Content {
	c := loadConfined(ctx, src, path, info, exif.TopLeft)
	c.picture.size = image.Point{}
	if c.failure == TooLarge {
		c.failure = ModelTooLarge
	}
	return c
}
