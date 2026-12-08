package archive

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"time"
)

// An ar archive: "!<arch>\n", then members, each a 60-byte header of
// its name, time, owner, mode and size in text, its data, and a byte
// padding it to even. GNU ar keeps names past 15 bytes in the member
// "//" and refers to them as "/offset"; BSD ar writes "#1/length" and
// the name ahead of the data. Symbol tables are left out.
const (
	arMagic      = "!<arch>\n"
	arHeaderSize = 60
	arMaxNames   = 1 << 20
)

func (a *Archive) walkAr(ctx context.Context, r io.Reader, visit func(Entry, io.Reader) error) error {
	br := bufio.NewReader(r)
	if _, err := br.Discard(len(arMagic)); err != nil {
		return entryError(a.name, corrupt(unexpectedEOF(err)))
	}
	var names []byte
	last := a.name
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		var h [arHeaderSize]byte
		n, err := io.ReadFull(br, h[:])
		if n == 0 && err == io.EOF { //nolint:errorlint // io.ReadFull returns io.EOF itself when nothing was read
			return nil
		}
		if err != nil {
			return entryError(last, corrupt(fmt.Errorf("an ar header: %w", unexpectedEOF(err))))
		}
		if string(h[58:60]) != "`\n" {
			return entryError(last, fmt.Errorf("%w: an ar header without its end", ErrCorrupt))
		}
		size, err := arNumber(h[48:58], 10, 64)
		if err != nil {
			return entryError(last, err)
		}
		name := strings.TrimRight(string(h[:16]), " ")
		data := &io.LimitedReader{R: br, N: size}
		switch {
		case name == "//":
			if size > arMaxNames {
				return entryError(last, fmt.Errorf("%w: ar names of %d bytes", ErrUnsupported, size))
			}
			if names, err = io.ReadAll(data); err != nil {
				return entryError(last, corrupt(unexpectedEOF(err)))
			}
			name = ""
		case name == "/", name == "/SYM64/", name == "__.SYMDEF", name == "__.SYMDEF SORTED":
			name = ""
		case strings.HasPrefix(name, "#1/"):
			n, err := strconv.ParseInt(name[3:], 10, 32)
			if err != nil || n <= 0 || n > size || n > cpioMaxName {
				return entryError(last, fmt.Errorf("%w: a BSD ar name of %q", ErrCorrupt, name))
			}
			long := make([]byte, n)
			if _, err := io.ReadFull(data, long); err != nil {
				return entryError(last, corrupt(unexpectedEOF(err)))
			}
			name = string(bytes.TrimRight(long, "\x00"))
		case strings.HasPrefix(name, "/") && len(name) > 1:
			off, err := strconv.Atoi(name[1:])
			if err != nil || off < 0 || off >= len(names) {
				return entryError(last, fmt.Errorf("%w: an ar name at %q", ErrCorrupt, name))
			}
			end := bytes.Index(names[off:], []byte("/\n"))
			if end < 0 {
				return entryError(last, fmt.Errorf("%w: an ar name at %q without its end", ErrCorrupt, name))
			}
			name = string(names[off : off+end])
		default:
			name = strings.TrimSuffix(name, "/")
		}
		if name != "" {
			last = name
			mtime, err := arNumber(h[16:28], 10, 64)
			if err != nil {
				return entryError(name, err)
			}
			mode, err := arNumber(h[40:48], 8, 32)
			if err != nil {
				return entryError(name, err)
			}
			e := Entry{Name: name, Kind: File, Size: data.N, Mode: fs.FileMode(mode) & fs.ModePerm, Modified: time.Unix(mtime, 0).UTC()} //nolint:gosec // permission bits alone are kept
			if err := visit(e, &arData{lr: data, name: name}); err != nil {
				return err
			}
		}
		if _, err := io.Copy(io.Discard, data); err != nil {
			return entryError(last, corrupt(err))
		}
		if data.N > 0 {
			return entryError(last, fmt.Errorf("%w: cut short", ErrCorrupt))
		}
		if err := skipPad(br, uint64(size), 2); err != nil { //nolint:gosec // size is non-negative
			return entryError(last, err)
		}
	}
}

// arNumber reads a header field of digits in base as a value of bitSize
// bits, blank or padded with spaces; blank is zero.
func arNumber(field []byte, base, bitSize int) (int64, error) {
	s := strings.TrimSpace(string(field))
	if s == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(s, base, bitSize)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("%w: an ar header field %q", ErrCorrupt, field)
	}
	return v, nil
}

// arData reads a member's data, failing when it is cut short.
type arData struct {
	lr   *io.LimitedReader
	name string
}

func (d *arData) Read(p []byte) (int, error) {
	n, err := d.lr.Read(p)
	if err == io.EOF && d.lr.N > 0 {
		return n, entryError(d.name, fmt.Errorf("%w: cut short", ErrCorrupt))
	}
	return n, err
}
