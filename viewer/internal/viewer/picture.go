package viewer

import (
	"fmt"

	"github.com/stubbedev/lys/desktop/imagedecode/helped"
	"github.com/stubbedev/lys/ui/transfer"
)

func pictureContent(path string) (transfer.Content, error) {
	img, err := helped.Open(path)
	if err != nil {
		return transfer.Content{}, fmt.Errorf("decode %s: %w", path, err)
	}
	return transfer.Image(img)
}
