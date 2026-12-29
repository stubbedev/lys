// Package faces shows the pictures of people whom the contacts know, each read
// when it is first shown.
package faces

import (
	"context"
	"errors"
	"image"
	"log"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/shell/offloop"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/lru"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// kept is how many bytes of pictures a window keeps.
const kept = 24 << 20

// Pictures has the pictures of people; a contactsapi.Client does.
type Pictures interface {
	Picture(ctx context.Context, id contactsapi.CardID, side uint32) ([]byte, error)
}

// Config is what Faces are made of.
type Config struct {
	widgets.Metrics
	Pictures Pictures
	// Life is for how long pictures are read, and Loop where they are shown and
	// everything of Faces is called.
	Life context.Context
	Loop offloop.Loop
	Log  *log.Logger
}

// key is a picture as it is shown: another picture has another key.
type key struct {
	picture string
	side    int
}

// Faces are the pictures a window shows.
type Faces struct {
	cfg  Config
	kept *lru.Cache[key, image.Image]
	// wanted are those that are being read, and the avatars that wait for them.
	wanted map[key][]*widget.Avatar
}

// New is Faces that have read none yet.
func New(cfg Config) *Faces {
	return &Faces{cfg: cfg, kept: lru.New[key, image.Image](kept), wanted: map[key][]*widget.Avatar{}}
}

// Of is the picture of who, side pixels wide at scale 1, or their initials in the
// colour that is theirs.
func (f *Faces) Of(who contactsapi.Summary, side int) *widget.Avatar {
	px := f.cfg.Px(side)
	a := widget.NewAvatar(f.cfg.Font, px, who.Untitled())
	a.SetOwner(string(who.ID))
	if who.Picture == "" {
		return a
	}
	k := key{who.Picture, px}
	if img, known := f.kept.Get(k); known {
		a.SetImage(img)
		return a
	}
	waiting, asked := f.wanted[k]
	f.wanted[k] = append(waiting, a)
	if !asked {
		f.read(who.ID, k)
	}
	return a
}

func (f *Faces) read(id contactsapi.CardID, k key) {
	asks := uint32(min(k.side, contactsapi.MaxSide)) //nolint:gosec // up to contactsapi.MaxSide
	offloop.Call(f.cfg.Life, f.cfg.Loop, dbusx.AnswerTimeout, func(ctx context.Context) (image.Image, error) {
		data, err := f.cfg.Pictures.Picture(ctx, id, asks)
		if err != nil {
			return nil, err
		}
		return render.DecodePreview(data, k.side)
	}, func(img image.Image, err error) {
		waiting := f.wanted[k]
		delete(f.wanted, k)
		if err != nil {
			if !errors.Is(err, contactsapi.ErrNoPicture) {
				f.cfg.Log.Printf("contacts: %v", err)
			}
			return
		}
		b := img.Bounds()
		f.kept.Put(k, img, 4*b.Dx()*b.Dy())
		for _, a := range waiting {
			a.SetImage(img)
		}
	})
}
