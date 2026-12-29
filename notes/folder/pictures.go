package folder

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/notes/digest"
	"github.com/stubbedev/lys/notes/notesapi"
)

// maxPicture is the largest picture that is kept beside a note.
const maxPicture = 64 << 20

// Attach keeps a picture beside a note, under name or that and the first number
// that is free, and gives its address for the note.
func (f Folder) Attach(id notesapi.ID, name string, data []byte) (string, error) {
	if path.Base(name) != name || !local(name) || strings.ContainsRune(name, 0) || isNote(name) {
		return "", fmt.Errorf("keep the picture %q: not a name for one", name)
	}
	if len(data) > maxPicture {
		return "", fmt.Errorf("keep the picture %s: %w", name, notesapi.ErrTooLarge)
	}
	in, err := f.within(id.Folder())
	if err != nil {
		return "", fmt.Errorf("keep the picture %s: %w", name, err)
	}
	ext := path.Ext(name)
	kept, err := vacant(strings.TrimSuffix(name, ext), ext, func(name string) error {
		return atomicfile.CreateFile(filepath.Join(in, name), data, filePerm)
	})
	if err != nil {
		return "", fmt.Errorf("keep a picture beside the note %s: %w", id, err)
	}
	return url.PathEscape(kept), nil
}

// along is a picture that went with a note that moved: where it was and where
// it is now too.
type along struct {
	from, to string
	// was is what from is called in the folder of the notes, by the note as it
	// is called now, and sum that of what was copied.
	was string
	by  notesapi.ID
	sum [sha256.Size]byte
	// made is that there was none at to, and own that it lay right beside the
	// note.
	made, own bool
}

// Taken are the pictures that notes took along as they moved, which are still
// where they were as well until Leave.
type Taken []along

// back takes away what takeAlong made.
func (t Taken) back() error {
	var failed error
	for _, p := range t {
		if p.made {
			failed = errors.Join(failed, os.Remove(p.to))
		}
	}
	return failed
}

// Leave removes the pictures from where they were that no note shows or speaks
// of there. All of them stay while there is a note that cannot be read, and one
// stays that no longer is what was taken along.
func (f Folder) Leave(ctx context.Context, taken Taken) error {
	left := map[string]along{}
	mine := map[notesapi.ID]map[string]bool{}
	for _, p := range taken {
		if !p.own || p.from == p.to {
			continue
		}
		left[p.was] = p
		if mine[p.by] == nil {
			mine[p.by] = map[string]bool{}
		}
		mine[p.by][p.was] = true
	}
	if len(left) == 0 {
		return nil
	}
	notes, err := f.Scan(ctx)
	if err = errors.Join(err, notes.Unread); err != nil {
		return fmt.Errorf("look for the notes that show a picture: %w", err)
	}
	for id := range notes.Files {
		if len(left) == 0 {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		text, err := f.Read(id)
		if err != nil {
			return fmt.Errorf("look for the notes that show a picture: %w", err)
		}
		plain := unescaped(text)
		for name := range left {
			if bytes.Contains(plain, unescaped([]byte(path.Base(name)))) && tells(id, text, name, mine[id][name]) {
				delete(left, name)
			}
		}
	}
	for _, p := range left {
		if _, removed := atomicfile.RemoveFile(p.from, p.sum); removed != nil && !errors.Is(removed, fs.ErrNotExist) {
			err = errors.Join(err, removed)
		}
	}
	return err
}

// tells reports whether the note text shows the picture name, or speaks of it
// other than in the address of another picture. Of its own it may speak.
func tells(id notesapi.ID, text []byte, name string, own bool) bool {
	for _, address := range digest.Pictures(text) {
		switch at, in := id.Beside(html.UnescapeString(strings.ReplaceAll(address, `\`, ""))); {
		case in && at == name:
			return true
		case in:
			text = bytes.ReplaceAll(text, []byte("]("+address), nil)
		}
	}
	return !own && bytes.Contains(unescaped(text), unescaped([]byte(path.Base(name))))
}

// unescaped is text with every character as itself that an address of Markdown
// may write in another way: with a backslash, as one of HTML, or in percent.
func unescaped(text []byte) []byte {
	if !bytes.ContainsAny(text, `%&\`) {
		return text
	}
	plain := html.UnescapeString(string(bytes.ReplaceAll(text, []byte(`\`), nil)))
	out := make([]byte, 0, len(plain))
	for i := 0; i < len(plain); i++ {
		if plain[i] == '%' && i+2 < len(plain) {
			if c, err := strconv.ParseUint(plain[i+1:i+3], 16, 8); err == nil {
				out = append(out, byte(c))
				i += 2
				continue
			}
		}
		out = append(out, plain[i])
	}
	return out
}

// takeAlong puts the pictures of a note where it will look for them as to.
func (f Folder) takeAlong(id, to notesapi.ID) (Taken, error) {
	if id.Folder() == to.Folder() {
		return nil, nil
	}
	text, err := f.Read(id)
	if err != nil {
		return nil, err
	}
	var out Taken
	for _, address := range digest.Pictures(text) {
		p, there, err := f.copyBeside(id, to, address)
		if err != nil {
			return nil, errors.Join(err, out.back())
		}
		if there {
			out = append(out, p)
		}
	}
	return out, nil
}

func (f Folder) copyBeside(id, to notesapi.ID, address string) (p along, there bool, err error) {
	from, in := id.Beside(address)
	at, within := to.Beside(address)
	if !in || !within {
		return p, false, nil
	}
	dir, err := f.within(notesapi.ID(from).Folder())
	if errors.Is(err, notesapi.ErrNoSuchFolder) {
		return p, false, nil
	}
	if err != nil {
		return p, false, err
	}
	p.from = filepath.Join(dir, path.Base(from))
	data, err := picture(p.from)
	if err != nil || data == nil {
		return p, false, err
	}
	p.was, p.own, p.sum = from, notesapi.ID(from).Folder() == id.Folder(), sha256.Sum256(data)
	if err = f.haveFolder(path.Dir(at)); err == nil {
		dir, err = f.within(notesapi.ID(at).Folder())
	}
	if err != nil {
		return p, false, fmt.Errorf("take the picture %s along: %w", from, err)
	}
	p.to = filepath.Join(dir, path.Base(at))
	err = atomicfile.CreateFile(p.to, data, filePerm)
	if errors.Is(err, fs.ErrExist) {
		var held []byte
		if held, err = picture(p.to); err == nil && !bytes.Equal(held, data) {
			err = notesapi.ErrPictureThere
		}
	} else {
		p.made = err == nil
	}
	if err != nil {
		return p, false, fmt.Errorf("take the picture %s along: %w", from, err)
	}
	return p, true, nil
}

// picture is what the file of a picture holds, nil for one that is not there.
func picture(at string) ([]byte, error) {
	info, err := os.Stat(at)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !info.Mode().IsRegular() {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read a picture: %w", err)
	}
	file, err := os.Open(at) //nolint:gosec // a file of the user's own folder of notes
	if err != nil {
		return nil, fmt.Errorf("read a picture: %w", err)
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxPicture+1))
	if err != nil {
		return nil, fmt.Errorf("read a picture: %w", err)
	}
	if len(data) > maxPicture {
		return nil, fmt.Errorf("the picture %s: %w", at, notesapi.ErrTooLarge)
	}
	return data, nil
}
