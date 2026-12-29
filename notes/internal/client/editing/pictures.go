package editing

import (
	"context"
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/nametime"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// pictureSide is the longest side, at scale 1, that a picture is decoded to.
const pictureSide = 1280

// extensions are those of the pictures that a note keeps beside it. The first
// of a type is what a pasted one gets.
var extensions = map[string][]string{
	mediatype.PNG:  {".png"},
	mediatype.JPEG: {".jpg", ".jpeg"},
	mediatype.GIF:  {".gif"},
	mediatype.WebP: {".webp"},
}

func isPicture(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	for _, all := range extensions {
		if slices.Contains(all, ext) {
			return true
		}
	}
	return false
}

// showPicture loads a picture that came into view. One on the web is not
// fetched, and one that is not there shows its name.
func (d *Desk) showPicture(in *widget.BlockEditor, id notesapi.ID, p richtext.Picture) {
	file, beside := id.Beside(p.URL())
	if !beside {
		return
	}
	cfg := d.cfg
	ask(d, func(ctx context.Context) (image.Image, error) {
		home, err := cfg.Notes.Home(ctx)
		if err != nil {
			return nil, err
		}
		data, err := cfg.ReadFile(filepath.Join(home, file))
		if err != nil {
			return nil, err
		}
		return DecodePicture(cfg.Metrics, data)
	}, func(img image.Image, err error) {
		if err != nil {
			cfg.Log.Printf("notes: show the picture %s: %v", file, err)
			return
		}
		in.SetPictureImage(p, img)
	})
}

// DecodePicture is the picture data holds, no larger than a note shows one.
func DecodePicture(m widgets.Metrics, data []byte) (image.Image, error) {
	return render.DecodePreview(data, m.Px(pictureSide))
}

// kept is a picture that went to the folder of a note, by its address there.
type kept struct {
	address, name string
	err           error
}

// pastePicture keeps a pasted picture beside the note and shows it.
func (n *Note) pastePicture(mime string, data []byte) {
	ext, known := extensions[mime]
	if !known {
		n.say(pictureNotKept)
		return
	}
	name := "picture-" + n.desk.cfg.Now().UTC().Format(nametime.Layout) + ext[0]
	n.keep(name, "", func() ([]byte, error) { return data, nil })
}

// keep puts a picture beside the note, once there is one to put it beside.
func (n *Note) keep(file, name string, read func() ([]byte, error)) {
	n.OnceKept(func() { n.attach(file, name, read) })
}

func (n *Note) attach(file, name string, read func() ([]byte, error)) {
	id, d, answer := n.id, n.desk, make(chan kept, 1)
	d.keeping[answer] = n
	d.cfg.Loop.Spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), askTimeout)
		defer cancel()
		k := kept{name: name}
		var data []byte
		if data, k.err = read(); k.err == nil {
			k.address, k.err = d.cfg.Notes.Attach(ctx, id, file, data)
		}
		answer <- k
		d.cfg.Loop.Invoke(func() {
			select {
			case k := <-answer:
				_ = d.hold(answer, k)
			default:
			}
		})
	})
}

// hold shows a picture that is beside its note now.
func (d *Desk) hold(answer chan kept, k kept) error {
	n := d.keeping[answer]
	delete(d.keeping, answer)
	var p richtext.Picture
	if k.err == nil {
		p, k.err = richtext.PictureAt(k.address, k.name)
	}
	if k.err != nil {
		err := fmt.Errorf("keep a picture beside the note %s: %w", n.id, k.err)
		d.cfg.Log.Printf("notes: %v", err)
		n.say(pictureNotKept)
		return err
	}
	n.Text.InsertPicture(p)
	return nil
}

// flushPictures waits for the pictures on their way and puts them in their
// notes.
func (d *Desk) flushPictures(ctx context.Context) error {
	var failed error
	for answer, n := range d.keeping {
		select {
		case k := <-answer:
			failed = errors.Join(failed, d.hold(answer, k))
		case <-ctx.Done():
			return errors.Join(failed, fmt.Errorf("keep a picture beside the note %s: %w", n.id, ctx.Err()))
		}
	}
	return failed
}

// drop takes files dropped on the text: a picture is kept beside the note and
// shown, and any other file is linked to where it is.
func (n *Note) drop(paths []string, at widget.Point) {
	n.Text.CaretTo(at)
	for _, path := range paths {
		name := filepath.Base(path)
		if isPicture(path) {
			read := n.desk.cfg.ReadFile
			n.keep(name, strings.TrimSuffix(name, filepath.Ext(name)), func() ([]byte, error) { return read(path) })
			continue
		}
		l, err := richtext.LinkTo(transfer.FileURI(path))
		if err != nil {
			n.desk.cfg.Log.Printf("notes: link the file %s: %v", path, err)
			continue
		}
		n.Text.InsertLink(l, name)
	}
	n.focus(n.Text)
}
