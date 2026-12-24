package file

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/lib/atomicfile"
)

// longestRead is the most bytes that are read at once.
const longestRead = 32 << 20

// Part is a part of a file.
type Part struct {
	Location string
	Offset   int64
	// Length is how many bytes it has at most, the file's end aside.
	Length int64
}

// Read is what a file holds.
type Read struct {
	Location string `json:"location"`
	Size     int64  `json:"size"`
	// Next is where the rest begins, 0 when nothing is left.
	Next int64 `json:"next,omitzero"`
	op.Content
}

// Picture is the file when it is an image and all of it was read.
func (r Read) Picture() (image []byte, beside any, err error) {
	if r.Next != 0 {
		return nil, nil, nil
	}
	image, r.Data = r.Data, nil
	return image, r, nil
}

type readParams struct {
	Location Location
	Offset   int64
	Length   int64
	Password op.Secret
}

func read(on op.Service[files]) op.Operation {
	return op.New(on, op.Spec[files, readParams, Read]{
		Verb: "read", Effect: op.Read,
		Summary: "Print a file, on a server or a phone too",
		Help:    "cat does the same for a file on this computer. " + op.ContentHelp + " Of a file longer than 32 MiB a part is read, which an offset and a length name; copy takes all of it. " + locationHelp,
		Examples: []op.Example{
			{Args: "sftp://ann@host/etc/motd", Does: "print a file on a server"},
			{Args: "system.log --offset 1000 --length 500", Does: "print a part of a file"},
		},
		WaitsForUser: true,
		Params: func(p *readParams) []op.Param {
			location := op.Arg("location", &p.Location, "The file to read")
			location.Files = true
			return []op.Param{
				location,
				op.Flag("offset", &p.Offset, "How many bytes to skip"),
				op.Flag("length", &p.Length, "The most bytes to read, all that is left unless given"),
				passwordFlag(&p.Password),
			}
		},
		Files: func(_ context.Context, _ files, p readParams) (op.Files, error) {
			return op.Files{Reads: local([]string{string(p.Location)})}, nil
		},
		Run: func(ctx context.Context, f files, p readParams) (Read, error) {
			if p.Offset < 0 || p.Length < 0 || p.Length > longestRead {
				return Read{}, op.Errorf(op.Misused, "read a part from 0 on and of up to %d bytes", longestRead)
			}
			return f.Read(ctx, Part{Location: string(p.Location), Offset: p.Offset, Length: p.Length}, string(p.Password))
		},
		View: func(r Read) op.Document { return r.Raw() },
	})
}

// Written is a file that was written.
type Written struct {
	Path  string `json:"path"`
	Bytes uint64 `json:"bytes"`
}

func (w Written) size() string { return op.Bytes(w.Bytes).Text }

type writeParams struct {
	Path op.File
	Text string
}

func (p writeParams) written() Written {
	return Written{Path: string(p.Path), Bytes: uint64(len(p.Text))}
}

func write(on op.Service[files]) op.Operation {
	return op.New(on, op.Spec[files, writeParams, Written]{
		Verb: "write", Effect: op.Destructive,
		Summary:  "Write a text to a file",
		Help:     "It takes the place of all that the file held, at once: whoever reads the file gets the old text or the new one. The folders it needs are made.",
		Examples: []op.Example{{Args: "notes.txt --text - < draft.txt", Does: "write what another file holds"}},
		Params: func(p *writeParams) []op.Param {
			text := op.Flag("text", &p.Text, "What to write").Short('t').OrStdin()
			text.Required = true
			return []op.Param{op.Arg("path", &p.Path, "The file to write"), text}
		},
		Confirm: func(p writeParams) string {
			return fmt.Sprintf("Write %s to %s, in place of what it holds?", p.written().size(), p.Path)
		},
		Files: func(_ context.Context, _ files, p writeParams) (op.Files, error) {
			return op.Files{Changes: []string{string(p.Path)}}, nil
		},
		Run: func(ctx context.Context, f files, p writeParams) (Written, error) {
			return p.written(), f.Write(ctx, string(p.Path), p.Text)
		},
		View: func(w Written) op.Document { return op.Answer(op.Text(w.size() + " to " + w.Path)) },
	})
}

func (s filesService) Read(ctx context.Context, part Part, password string) (_ Read, err error) {
	mounts, err := s.reach(ctx, password, part.Location)
	if err != nil {
		return Read{}, err
	}
	defer func() { err = errors.Join(err, mounts.Close()) }()
	if !vfs.IsRemote(part.Location) {
		if _, err := regular(part.Location); err != nil {
			return Read{}, err
		}
	}
	fsys, path, err := mounts.Resolve(part.Location)
	if err != nil {
		return Read{}, err
	}
	info, err := fsys.Stat(ctx, path)
	if err != nil {
		return Read{}, err
	}
	if info.IsDir {
		return Read{}, fmt.Errorf("%s is a folder", part.Location)
	}
	file, err := fsys.Open(ctx, path)
	if err != nil {
		return Read{}, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	data, more, err := part.of(file)
	if err != nil {
		return Read{}, fmt.Errorf("read %s: %w", part.Location, err)
	}
	end := part.Offset + int64(len(data))
	held := Read{Location: part.Location, Size: max(info.Size, end), Content: op.ContentOf(data)}
	if more {
		held.Next = end
	}
	return held, nil
}

// of is the part of file, and whether there is more after it.
func (p Part) of(file io.Reader) (data []byte, more bool, err error) {
	if err := skip(file, p.Offset); err != nil {
		return nil, false, err
	}
	length := p.Length
	if length == 0 {
		length = longestRead
	}
	data, err = io.ReadAll(io.LimitReader(file, length+1))
	if err != nil || int64(len(data)) <= length {
		return data, false, err
	}
	if p.Length == 0 {
		return nil, false, op.Errorf(op.Misused, "more than %d bytes are left of it; read a part of that length", longestRead)
	}
	return wholeRunes(data[:length]), true, nil
}

func skip(file io.Reader, offset int64) error {
	if seeker, ok := file.(io.Seeker); ok {
		_, err := seeker.Seek(offset, io.SeekStart)
		return err
	}
	if _, err := io.CopyN(io.Discard, file, offset); !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// wholeRunes is data without the start of a character that goes on after it,
// unless that is all there is.
func wholeRunes(data []byte) []byte {
	for start := len(data) - 1; start > 0 && start > len(data)-utf8.UTFMax; start-- {
		if utf8.RuneStart(data[start]) {
			if !utf8.FullRune(data[start:]) {
				return data[:start]
			}
			break
		}
	}
	return data
}

// regular is the file at path, and an error for a folder, and for a device or
// a pipe, which could keep its reader waiting for good.
func regular(path string) (os.FileInfo, error) {
	info, err := os.Stat(path)
	if err == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is no file with a content of its own", path)
	}
	return info, err
}

// newFile is the permissions of a file that was not there.
const newFile = 0o600

func (s filesService) Write(_ context.Context, path, text string) error {
	at, err := filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return err
		}
		return atomicfile.WriteFile(path, []byte(text), newFile)
	}
	if err != nil {
		return err
	}
	info, err := regular(at)
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(at, []byte(text), info.Mode().Perm())
}
