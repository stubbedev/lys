package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"

	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/compose"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
)

const (
	// pictureSide is the longest side a picture in the text is decoded
	// to, in pixels at scale 1.
	pictureSide = 1280
	// maxPicturePixels is the most pixels a picture is decoded from to
	// show in the text; a larger one shows its name.
	maxPicturePixels = 64 << 20
)

var errNotPicture = errors.New("not a picture the text can show")

// carriage is what a message written in doc carries of its
// attachments: doc without the pictures none of them is, the parts of
// stored messages and the local files, each under the Content-ID the
// text shows it by or attached, and those attachments in the order the
// draft names them, parts first.
type carriage struct {
	doc     richtext.Doc
	parts   []mailapi.Part
	local   []localFile
	carried []*attached
}

// carry is what a message written in doc carries of list: each it
// shows inline, each else it attaches as a file, and nothing of a
// picture taken out of the text.
func carry(doc richtext.Doc, list []*attached) carriage {
	c := carriage{doc: heldText(doc, list), parts: []mailapi.Part{}}
	shown := shownIn(c.doc)
	var local []*attached
	for _, a := range list {
		cid := ""
		switch {
		case a.cid != "" && shown[a.cid]:
			cid = a.cid
			delete(shown, a.cid)
		case !a.file:
			continue
		}
		if a.local() {
			local = append(local, a)
			c.local = append(c.local, localFile{name: a.name, media: a.media, path: a.path, cid: cid})
			continue
		}
		part := a.part
		part.ContentID = cid
		c.parts = append(c.parts, part)
		c.carried = append(c.carried, a)
	}
	c.carried = append(c.carried, local...)
	return c
}

// heldText is doc without the pictures no picture of list is.
func heldText(doc richtext.Doc, list []*attached) richtext.Doc {
	return doc.WithoutPictures(func(p richtext.Picture) bool {
		return !slices.ContainsFunc(list, func(a *attached) bool { return a.cid == p.ID() && body.IsPicture(a.media) })
	})
}

// shownIn are the Content-IDs of the pictures doc shows.
func shownIn(doc richtext.Doc) map[string]bool {
	out := map[string]bool{}
	for _, id := range pictureIDs(doc) {
		out[id] = true
	}
	return out
}

// pictureIDs are the Content-IDs of the pictures doc shows, in order.
func pictureIDs(doc richtext.Doc) []string {
	pics := doc.Pictures()
	out := make([]string, len(pics))
	for i, p := range pics {
		out[i] = p.ID()
	}
	return out
}

// edited notes an edit of the text, and lists the files again where
// the pictures it shows changed.
func (m *composer) edited() {
	m.mark()
	if ids := pictureIDs(m.text.Document()); !slices.Equal(ids, m.shown) {
		m.shown = ids
		m.relistFiles()
	}
}

// holding is the attachment shown under cid, nil for none.
func (m *composer) holding(cid string) *attached {
	at := slices.IndexFunc(m.attached, func(a *attached) bool { return a.cid == cid })
	if at < 0 {
		return nil
	}
	return m.attached[at]
}

// picture is a as a picture of the text, given a Content-ID of its own
// where it has none yet.
func (m *composer) picture(a *attached) (richtext.Picture, error) {
	if a.cid == "" {
		id, err := compose.NewMessageID(m.identities[m.identity].Address, m.cfg.Random)
		if err != nil {
			return richtext.Picture{}, fmt.Errorf("a content id for %q: %w", a.name, err)
		}
		a.cid = id
	}
	return richtext.NewPicture(a.cid, a.name)
}

// inline makes those of more inline reports, that are pictures, the
// text's pictures, and is the blocks showing them.
func (m *composer) inline(more []*attached, inline func(a *attached) bool) ([]richtext.Block, error) {
	var out []richtext.Block
	for _, a := range more {
		if !inline(a) || !body.IsPicture(a.media) {
			continue
		}
		p, err := m.picture(a)
		if err != nil {
			return nil, err
		}
		a.file = false
		out = append(out, richtext.PictureBlock(p))
		m.showPixels(a)
	}
	return out, nil
}

// placePictures puts the pictures at paths in the text at the caret,
// and attaches the other files.
func (m *composer) placePictures(paths []string) {
	m.take(paths, func(*attached) bool { return true })
}

// choosePictures asks for pictures to put in the text.
func (m *composer) choosePictures() {
	m.cfg.Host.ChooseFiles(locale.T().Get("mail-format-picture"), m.placePictures)
}

// showInText puts attachment a in the text at the caret.
func (m *composer) showInText(a *attached) {
	p, err := m.picture(a)
	if err != nil {
		m.fail("mail-compose-attach-failed", err)
		return
	}
	m.text.InsertPicture(p)
	m.showPixels(a)
	m.focus(m.text)
}

// attachSelected takes the picture selected out of the text and
// attaches it instead.
func (m *composer) attachSelected() {
	p, ok := m.text.SelectedPicture()
	if !ok {
		return
	}
	a := m.holding(p.ID())
	if a == nil {
		return
	}
	a.file = true
	m.text.RemovePictures(func(q richtext.Picture) bool { return q.ID() == p.ID() })
	m.focus(m.text)
}

// showPixels decodes a's pixels away from the loop and shows them in
// the text, which shows its name meanwhile and where they do not
// decode.
func (m *composer) showPixels(a *attached) {
	cid, path, part, side := a.cid, a.path, a.part, m.cfg.px(pictureSide)
	files, mail := m.cfg.Files, m.cfg.Mail
	off(m, func(ctx context.Context) (image.Image, error) {
		var f *os.File
		var err error
		if path != "" {
			f, err = files.Open(path)
		} else {
			f, err = mail.Attachment(ctx, part.Message, part.Part)
		}
		if err != nil {
			return nil, err
		}
		defer func() { _ = f.Close() }()
		data, err := io.ReadAll(io.LimitReader(f, compose.MaxAttached+1))
		if err != nil {
			return nil, fmt.Errorf("read the picture %s: %w", f.Name(), err)
		}
		return previewPicture(data, side)
	}, func(img image.Image, err error) {
		if err != nil {
			m.cfg.Log.Printf("mail: show the picture %s: %v", cid, err)
			return
		}
		m.text.SetPictureImage(cid, img)
	})
}

// previewPicture is the picture data encodes, shrunk to fit side by
// side; a picture of more than maxPicturePixels is refused undecoded.
func previewPicture(data []byte, side int) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNotPicture, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxPicturePixels {
		return nil, fmt.Errorf("%w: %dx%d pixels", errNotPicture, cfg.Width, cfg.Height)
	}
	img, err := render.DecodeImage(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNotPicture, err)
	}
	w, h := cfg.Width, cfg.Height
	if w <= side && h <= side {
		return img, nil
	}
	if w >= h {
		w, h = side, max(1, h*side/w)
	} else {
		w, h = max(1, w*side/h), side
	}
	return render.Resample(img, img.Bounds(), w, h), nil
}

// textDrop is the message's text, scrolled, which keeps its least
// height and takes files dropped on it: pictures in the text where
// they fall, other files attached.
type textDrop struct {
	*widget.Scroll
	fileDrop
}

func (m *composer) newTextDrop() *textDrop {
	s := widget.NewScroll(m.text)
	s.VerticalOnly, s.FillX, s.FillY = true, true, true
	s.SetSizeRequest(0, m.cfg.space(leastText))
	return &textDrop{Scroll: s, mark: s, dropped: func(paths []string, at widget.Point) {
		m.text.CaretTo(at)
		m.placePictures(paths)
	}}
}
