package service

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/vcard"
)

const (
	// given is the side of a picture as it was given.
	given = 0
	// largest is the side that a new picture fits, which address books take, and
	// quality how it is written.
	largest = 512
	quality = 90
	// rest is how long a picture that could not be had is not asked for again.
	rest = time.Hour
)

// faces makes one picture at a time, and remembers those there were none of.
type faces struct {
	mu   sync.Mutex
	none map[string]time.Time
}

// Picture is the middle of the picture of a person at side by side, or as it was
// given.
func (s *Service) Picture(ctx context.Context, id contactsapi.CardID, side int) ([]byte, error) {
	if side > contactsapi.MaxSide {
		return nil, dbusx.ErrInvalidArgs.Errorf("a picture of %d is larger than %d", side, contactsapi.MaxSide)
	}
	cards, err := s.persons(ctx, []contactsapi.CardID{id})
	if err != nil {
		return nil, err
	}
	for _, c := range cards {
		if c.Picture != "" {
			return s.picture(ctx, c, side)
		}
	}
	return nil, contactsapi.ErrNoPicture
}

func (s *Service) picture(ctx context.Context, c store.Card, side int) ([]byte, error) {
	if kept, there, err := s.store.Picture(ctx, c.Picture, side); err != nil || there {
		return kept, err
	}
	s.faces.mu.Lock()
	defer s.faces.mu.Unlock()
	if kept, there, err := s.store.Picture(ctx, c.Picture, side); err != nil || there {
		return kept, err
	}
	now := s.cfg.Now()
	if at, missed := s.faces.none[c.Picture]; missed && now.Before(at.Add(rest)) {
		return nil, contactsapi.ErrNoPicture
	}
	out, err := s.made(ctx, c, side)
	if err != nil && ctx.Err() == nil {
		if s.faces.none == nil {
			s.faces.none = map[string]time.Time{}
		}
		s.faces.none[c.Picture] = now
		return nil, contactsapi.ErrNoPicture.Errorf("the picture of %s: %v", c.ID, err)
	}
	return out, err
}

func (s *Service) made(ctx context.Context, c store.Card, side int) ([]byte, error) {
	data, err := s.givenPicture(ctx, c)
	if err != nil || side == given {
		return data, err
	}
	img, err := s.cfg.Decode(data)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	middle := min(b.Dx(), b.Dy())
	crop := image.Rect(0, 0, middle, middle).Add(b.Min).Add(image.Pt((b.Dx()-middle)/2, (b.Dy()-middle)/2))
	var out bytes.Buffer
	if err := png.Encode(&out, render.Resample(img, crop, side, side)); err != nil {
		return nil, err
	}
	return out.Bytes(), s.store.SetPicture(ctx, c.Picture, side, out.Bytes())
}

// givenPicture is the picture that a card has or names. Only a server that the
// user has an account on may name one that is elsewhere: whoever sends a card
// would learn from it when it is looked at.
func (s *Service) givenPicture(ctx context.Context, c store.Card) ([]byte, error) {
	is, err := parsed(c)
	if err != nil {
		return nil, err
	}
	if data, err := is.Photo.Data(); err != nil || len(data) > 0 {
		return data, err
	}
	if kept, there, err := s.store.Picture(ctx, c.Picture, given); err != nil || there {
		return kept, err
	}
	b, _, err := s.book(ctx, c.Book)
	if err != nil {
		return nil, err
	}
	if b.Kind != contactsapi.Online || !strings.HasPrefix(strings.ToLower(is.Photo.URL), urischeme.HTTPS) {
		return nil, fmt.Errorf("it is elsewhere, at %q", is.Photo.URL)
	}
	data, err := s.cfg.Fetch(ctx, is.Photo.URL)
	if err != nil {
		return nil, err
	}
	return data, s.store.SetPicture(ctx, c.Picture, given, data)
}

// SetPicture gives a card a picture, or none.
func (s *Service) SetPicture(ctx context.Context, id contactsapi.CardID, picture []byte) (contactsapi.Changed, error) {
	var photo vcard.Photo
	if len(picture) > 0 {
		img, err := s.cfg.Decode(picture)
		if err != nil {
			return contactsapi.Changed{}, dbusx.ErrInvalidArgs.Errorf("the picture: %v", err)
		}
		size := render.FitSize(img.Bounds(), largest, largest)
		page := image.NewRGBA(image.Rectangle{Max: size})
		draw.Draw(page, page.Rect, image.NewUniform(color.White), image.Point{}, draw.Src)
		draw.Draw(page, page.Rect, render.Resample(img, img.Bounds(), size.X, size.Y), image.Point{}, draw.Over)
		var out bytes.Buffer
		if err := jpeg.Encode(&out, page, &jpeg.Options{Quality: quality}); err != nil {
			return contactsapi.Changed{}, fmt.Errorf("write a picture: %w", err)
		}
		photo = vcard.NewPhoto(mediatype.JPEG, out.Bytes())
	}
	return s.changed(ctx, func() (contactsapi.CardID, undo, error) {
		c, is, err := s.card(ctx, id)
		if err != nil {
			return "", nil, err
		}
		is.Photo = photo
		return s.replace(ctx, c, is)
	})
}
