// Package sysfs reads and writes the kernel's attribute files under /sys
// and /proc. A write never creates the file: an attribute that is not
// there, because a directory is wrong or a device went away, is an error
// and not a new regular file.
package sysfs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"syscall"

	"github.com/stubbedev/lys/lib/kernfile"
)

// ErrRefused is a write the kernel rejected the value of, as a driver
// returning EPERM for a setting it does not allow does.
var ErrRefused = errors.New("the kernel refused the value")

// Write stores value in the existing attribute at path.
func Write(path, value string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return classify(path, value, err)
	}
	_, werr := f.WriteString(value)
	return classify(path, value, errors.Join(werr, f.Close()))
}

func classify(path, value string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, syscall.EPERM):
		return fmt.Errorf("writing %q to %s: %w: %w", value, path, ErrRefused, err)
	default:
		return fmt.Errorf("writing %q to %s: %w", value, path, err)
	}
}

// Read is the attribute at path as the kernel writes it.
func Read(path string) (string, error) {
	var r kernfile.Reader
	raw, err := r.Read(path)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", path, err)
	}
	return string(raw), nil
}

// ReadTrim is the attribute at path without surrounding white space.
func ReadTrim(path string) (string, error) {
	raw, err := Read(path)
	return strings.TrimSpace(raw), err
}

// Optional is what a read of an attribute that need not exist returned,
// false where there is none.
func Optional[T any](value T, err error) (T, bool, error) {
	if errors.Is(err, fs.ErrNotExist) {
		var none T
		return none, false, nil
	}
	return value, err == nil, err
}

// ReadUint is the attribute at path as a decimal unsigned integer.
func ReadUint(path string) (uint64, error) {
	raw, err := ReadTrim(path)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parsing %s %q: %w", path, raw, err)
	}
	return n, nil
}
