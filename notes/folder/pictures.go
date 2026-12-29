package folder

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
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

// along is a picture that goes with a note that moves: where it is, and where
// it is now too.
type along struct {
	from, to string
	// made is that there was none at to, and only that no other note shows it
	// where it was.
	made, only bool
}

type taken []along

// back takes away what takeAlong made.
func (t taken) back() error {
	var failed error
	for _, p := range t {
		if p.made {
			failed = errors.Join(failed, os.Remove(p.to))
		}
	}
	return failed
}

// leave takes away what only the note showed that went. One that will not go is
// in both places, which costs its room alone.
func (t taken) leave() {
	for _, p := range t {
		if p.only {
			_ = os.Remove(p.from)
		}
	}
}

// takeAlong puts the pictures of a note where it will look for them as to.
func (f Folder) takeAlong(id, to notesapi.ID) (taken, error) {
	if id.Folder() == to.Folder() {
		return nil, nil
	}
	text, err := f.Read(id)
	if err != nil {
		return nil, err
	}
	var out taken
	for _, address := range digest.Pictures(text) {
		p, there, err := f.copyBeside(id, to, address)
		if err != nil {
			return nil, errors.Join(err, out.back())
		}
		if there {
			out = append(out, p)
		}
	}
	return out, f.alone(id, out)
}

// alone marks those of went that lie right beside the note and are of no other
// one there.
func (f Folder) alone(id notesapi.ID, went taken) error {
	in, beside := filepath.Join(f.dir, id.Folder()), map[string]*along{}
	for i := range went {
		if filepath.Dir(went[i].from) == in {
			beside[filepath.Base(went[i].from)] = &went[i]
		}
	}
	if len(beside) == 0 {
		return nil
	}
	shared, err := f.sharedIn(id.Folder(), slices.Collect(maps.Keys(beside)), id)
	if err != nil {
		return errors.Join(err, went.back())
	}
	for name, p := range beside {
		p.only = !shared[name]
	}
	return nil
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

// sharedIn are those of names that a note right in a folder speaks of, other
// than one.
func (f Folder) sharedIn(folder string, names []string, but notesapi.ID) (map[string]bool, error) {
	entries, err := os.ReadDir(filepath.Join(f.dir, folder))
	if err != nil {
		return nil, fmt.Errorf("look for the notes that show a picture: %w", err)
	}
	shared := map[string]bool{}
	for _, e := range entries {
		id := notesapi.ID(path.Join(folder, e.Name()))
		if !isNote(e.Name()) || e.IsDir() || id == but {
			continue
		}
		text, err := f.Read(id)
		if errors.Is(err, notesapi.ErrNoSuchNote) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			if bytes.Contains(text, []byte(name)) || bytes.Contains(text, []byte(url.PathEscape(name))) {
				shared[name] = true
			}
		}
	}
	return shared, nil
}
