package settings

import (
	"io"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

type memFiles struct {
	m    fstest.MapFS
	temp int
}

func newMemFiles(files map[string]string) *memFiles {
	f := &memFiles{m: fstest.MapFS{}}
	for name, data := range files {
		f.m[f.key(name)] = &fstest.MapFile{Data: []byte(data), Mode: 0o644}
	}
	return f
}

func (*memFiles) key(name string) string { return strings.TrimPrefix(path.Clean(name), "/") }

func (f *memFiles) ReadFile(name string) ([]byte, error) { return f.m.ReadFile(f.key(name)) }

func (f *memFiles) ReadDir(name string) ([]fs.DirEntry, error) { return f.m.ReadDir(f.key(name)) }

func (f *memFiles) Stat(name string) (fs.FileInfo, error) { return f.m.Stat(f.key(name)) }

func (f *memFiles) Lstat(name string) (fs.FileInfo, error) { return f.m.Lstat(f.key(name)) }

func (f *memFiles) Readlink(name string) (string, error) { return f.m.ReadLink(f.key(name)) }

func (f *memFiles) OpenFile(name string, flag int) (io.Closer, error) {
	info, err := f.m.Stat(f.key(name))
	if err != nil {
		return nil, err
	}
	need := fs.FileMode(0o400)
	switch flag & (os.O_RDONLY | os.O_WRONLY | os.O_RDWR) {
	case os.O_WRONLY:
		need = 0o200
	case os.O_RDWR:
		need = 0o600
	}
	if info.Mode().Perm()&need != need {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	return io.NopCloser(nil), nil
}

func (f *memFiles) MkdirAll(name string, perm fs.FileMode) error {
	for dir := f.key(name); dir != "." && dir != ""; dir = path.Dir(dir) {
		if file, ok := f.m[dir]; ok && !file.Mode.IsDir() {
			return &fs.PathError{Op: "mkdir", Path: name, Err: fs.ErrExist}
		}
		f.m[dir] = &fstest.MapFile{Mode: fs.ModeDir | perm}
	}
	return nil
}

func (f *memFiles) WriteFile(name string, data []byte, perm fs.FileMode) error {
	if dir := path.Dir(f.key(name)); dir != "." {
		if _, err := f.m.Stat(dir); err != nil {
			return &fs.PathError{Op: "write", Path: name, Err: fs.ErrNotExist}
		}
	}
	f.m[f.key(name)] = &fstest.MapFile{Data: append([]byte(nil), data...), Mode: perm}
	return nil
}

func (f *memFiles) Remove(name string) error {
	if _, ok := f.m[f.key(name)]; !ok {
		return &fs.PathError{Op: "remove", Path: name, Err: fs.ErrNotExist}
	}
	delete(f.m, f.key(name))
	return nil
}

func (f *memFiles) MkdirTemp(pattern string) (string, error) {
	f.temp++
	dir := "/tmp/" + pattern + strconv.Itoa(f.temp)
	return dir, f.MkdirAll(dir, 0o700)
}

func (f *memFiles) RemoveAll(name string) error {
	key := f.key(name)
	for k := range f.m {
		if k == key || strings.HasPrefix(k, key+"/") {
			delete(f.m, k)
		}
	}
	return nil
}

func (f *memFiles) text(t *testing.T, name string) string {
	t.Helper()
	data, err := f.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(data)
}
