// Package remember keeps what a window remembers across restarts.
package remember

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/stubbedev/lys/lib/atomicfile"
)

// Memory keeps a T.
type Memory[T any] interface {
	Recall() (T, error)
	Keep(v T) error
}

// FileName is what In names the file.
const FileName = "window.json"

// The modes the file and its directory are made with.
const (
	DirMode  = 0o700
	FileMode = 0o600
)

// File is a Memory in a JSON file; with no file Recall answers nothing
// remembered and an error wrapping fs.ErrNotExist.
type File[T interface{ Valid() error }] struct{ Path string }

// In is the File in a program's state directory dir.
func In[T interface{ Valid() error }](dir string) File[T] {
	return File[T]{Path: filepath.Join(dir, FileName)}
}

// Recall implements Memory.
func (f File[T]) Recall() (T, error) {
	var none, v T
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return none, fmt.Errorf("read what the window remembers: %w", err)
	}
	if err = json.Unmarshal(data, &v); err == nil {
		err = v.Valid()
	}
	if err != nil {
		return none, fmt.Errorf("read what the window remembers from %s: %w", f.Path, err)
	}
	return v, nil
}

// Keep implements Memory.
func (f File[T]) Keep(v T) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("remember %+v: %w", v, err)
	}
	if err := os.MkdirAll(filepath.Dir(f.Path), DirMode); err != nil {
		return fmt.Errorf("remember the window in %s: %w", f.Path, err)
	}
	if err := atomicfile.WriteFile(f.Path, data, FileMode); err != nil {
		return fmt.Errorf("remember the window in %s: %w", f.Path, err)
	}
	return nil
}

const keepDelay = 500 * time.Millisecond

// Keeper holds what a window remembers and writes it a moment after it
// changes.
type Keeper[T any] struct {
	memory Memory[T]
	after  func(d time.Duration, fn func()) (stop func())
	log    *log.Logger
	value  T
	stop   func()
}

// Recalled is a Keeper of what memory has, or of nothing where it cannot be
// read. After runs a function on the window's loop once d went by.
func Recalled[T any](memory Memory[T], after func(d time.Duration, fn func()) (stop func()), to *log.Logger) *Keeper[T] {
	v, err := memory.Recall()
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		to.Printf("the window opens as it did the first time: %v", err)
	}
	return &Keeper[T]{memory: memory, after: after, log: to, value: v}
}

// Value is what is remembered.
func (k *Keeper[T]) Value() T { return k.value }

// Change changes what is remembered.
func (k *Keeper[T]) Change(change func(*T)) {
	was := k.value
	change(&k.value)
	if k.stop != nil || reflect.DeepEqual(was, k.value) {
		return
	}
	k.stop = k.after(keepDelay, k.write)
}

func (k *Keeper[T]) write() {
	k.stop = nil
	if err := k.memory.Keep(k.value); err != nil {
		k.log.Print(err)
	}
}

// Flush writes at once what waits to be written.
func (k *Keeper[T]) Flush() {
	if stop := k.stop; stop != nil {
		stop()
		k.write()
	}
}

// Text is the name of v, one of names, for encoding.TextMarshaler; what says
// what it is.
func Text[T ~uint8](v T, names []string, what string) ([]byte, error) {
	if int(v) >= len(names) {
		return nil, fmt.Errorf("no name for %s %d", what, v)
	}
	return []byte(names[v]), nil
}

// Parse reads the name Text wrote into v.
func Parse[T ~uint8](text []byte, names []string, what string, into *T) error {
	for v := range T(len(names)) {
		if names[v] == string(text) {
			*into = v
			return nil
		}
	}
	return fmt.Errorf("%s is %q, not one of %v", what, text, names)
}
