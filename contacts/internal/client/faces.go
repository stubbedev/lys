package client

import (
	"context"
	"errors"
	"image"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/lib/lru"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// facesKept is how many bytes of pictures the window keeps.
const facesKept = 24 << 20

// faceKey is a picture as it is shown: another picture has another key.
type faceKey struct {
	picture string
	side    int
}

// faces are the pictures of people, each read when it is first shown.
type faces struct {
	c    *Client
	kept *lru.Cache[faceKey, image.Image]
	// wanted are those that are being read, and the avatars that wait for them.
	wanted map[faceKey][]*widget.Avatar
}

func newFaces(c *Client) *faces {
	return &faces{c: c, kept: lru.New[faceKey, image.Image](facesKept), wanted: map[faceKey][]*widget.Avatar{}}
}

// of is the picture of who, side pixels wide at scale 1, or their initials in the
// colour that is theirs.
func (f *faces) of(who contactsapi.Summary, side int) *widget.Avatar {
	px := f.c.cfg.Px(side)
	a := widget.NewAvatar(f.c.cfg.Font, px, who.Name)
	a.SetOwner(string(who.ID))
	if who.Picture == "" {
		return a
	}
	key := faceKey{who.Picture, px}
	if img, known := f.kept.Get(key); known {
		a.SetImage(img)
		return a
	}
	waiting, asked := f.wanted[key]
	f.wanted[key] = append(waiting, a)
	if asked {
		return a
	}
	service, asks := f.c.cfg.Service, uint32(min(px, contactsapi.MaxSide)) //nolint:gosec // up to contactsapi.MaxSide
	ask(f.c, func(ctx context.Context) (image.Image, error) {
		data, err := service.Picture(ctx, who.ID, asks)
		if err != nil {
			return nil, err
		}
		return render.DecodePreview(data, px)
	}, func(img image.Image, err error) {
		waiting := f.wanted[key]
		delete(f.wanted, key)
		if err != nil {
			if !errors.Is(err, contactsapi.ErrNoPicture) {
				f.c.cfg.Log.Printf("contacts: %v", err)
			}
			return
		}
		b := img.Bounds()
		f.kept.Put(key, img, 4*b.Dx()*b.Dy())
		for _, a := range waiting {
			a.SetImage(img)
		}
	})
	return a
}
