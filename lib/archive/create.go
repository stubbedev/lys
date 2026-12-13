package archive

import (
	"archive/tar"
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/flate"
	"github.com/klauspost/compress/gzip"
	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

// Target is a format lys creates archives in.
type Target uint8

// The targets: a zip, and a tar compressed with gzip, zstd or xz.
const (
	TargetZip Target = iota + 1
	TargetTarGz
	TargetTarZst
	TargetTarXz
)

// Targets are the formats lys creates, the one picked first.
var Targets = []Target{TargetZip, TargetTarGz, TargetTarZst, TargetTarXz}

var targetKinds = [...]Kind{
	TargetZip:    {Format: Zip},
	TargetTarGz:  {Format: Tar, Codec: Gzip},
	TargetTarZst: {Format: Tar, Codec: Zstd},
	TargetTarXz:  {Format: Tar, Codec: Xz},
}

// Kind is the kind of archive t creates.
func (t Target) Kind() Kind { return targetKinds[t] }

// String names t as its extension does.
func (t Target) String() string { return t.Kind().String() }

// Extension is what the name of an archive t creates ends in.
func (t Target) Extension() string { return "." + t.Kind().String() }

// source is one thing an archive is made of: where it is, its name in
// the archive and what it is.
type source struct {
	path, name string
	info       fs.FileInfo
}

// Create writes to w an archive of t holding names, files and folders
// in dir, each under its own name, a folder with all it holds and a
// symbolic link as a link, telling progress how far it is when set:
// Done and Total count the bytes of the files archived. It stops once
// ctx is done.
func Create(ctx context.Context, w io.Writer, t Target, dir string, names []string, progress func(Progress)) error {
	sources, total, err := gather(dir, names)
	if err != nil {
		return err
	}
	c := &creator{ctx: ctx, progress: progress, p: Progress{Total: total}, buf: make([]byte, chunk)}
	switch t {
	case TargetZip:
		return c.zip(w, sources)
	case TargetTarGz, TargetTarZst, TargetTarXz:
		return c.tar(w, t.Kind().Codec, sources)
	}
	return fmt.Errorf("%w: creating target %d", ErrUnsupported, t)
}

// gather lists what names in dir hold, each folder before what is in
// it, and the bytes of their files.
func gather(dir string, names []string) ([]source, int64, error) {
	var sources []source
	var total int64
	for _, n := range names {
		if n == "" || strings.ContainsRune(n, '/') || n == "." || n == ".." {
			return nil, 0, fmt.Errorf("archive: %q is no name in %s", n, dir)
		}
		err := filepath.WalkDir(filepath.Join(dir, n), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			switch {
			case info.Mode().IsRegular():
				total += info.Size()
			case info.IsDir(), info.Mode()&fs.ModeSymlink != 0:
			default:
				return nil
			}
			sources = append(sources, source{path: p, name: filepath.ToSlash(rel), info: info})
			return nil
		})
		if err != nil {
			return nil, 0, fmt.Errorf("archive: reading %s: %w", filepath.Join(dir, n), err)
		}
	}
	return sources, total, nil
}

// creator is an archive being written.
type creator struct {
	ctx      context.Context
	progress func(Progress)
	p        Progress
	buf      []byte
}

func (c *creator) report(current string) {
	c.p.Current = current
	if c.progress != nil {
		c.progress(c.p)
	}
}

func (c *creator) zip(w io.Writer, sources []source) (err error) {
	zw := zip.NewWriter(w)
	zw.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(out, flate.DefaultCompression)
	})
	defer func() { err = errors.Join(err, zw.Close()) }()
	for _, s := range sources {
		h, err := zip.FileInfoHeader(s.info)
		if err != nil {
			return fmt.Errorf("archive: %s: %w", s.path, err)
		}
		h.Name, h.Method = s.name, zip.Store
		switch {
		case s.info.IsDir():
			h.Name += "/"
		case s.info.Mode().IsRegular():
			h.Method = zip.Deflate
		}
		out, err := zw.CreateHeader(h)
		if err != nil {
			return fmt.Errorf("archive: %s: %w", s.path, err)
		}
		if err := c.body(out, s); err != nil {
			return err
		}
	}
	return nil
}

func (c *creator) tar(w io.Writer, codec Codec, sources []source) (err error) {
	cw, err := encoder(codec, w)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, cw.Close()) }()
	tw := tar.NewWriter(cw)
	defer func() { err = errors.Join(err, tw.Close()) }()
	for _, s := range sources {
		link := ""
		if s.info.Mode()&fs.ModeSymlink != 0 {
			if link, err = os.Readlink(s.path); err != nil {
				return fmt.Errorf("archive: %w", err)
			}
		}
		h, err := tar.FileInfoHeader(s.info, link)
		if err != nil {
			return fmt.Errorf("archive: %s: %w", s.path, err)
		}
		h.Name = s.name
		if s.info.IsDir() {
			h.Name += "/"
		}
		if err := tw.WriteHeader(h); err != nil {
			return fmt.Errorf("archive: %s: %w", s.path, err)
		}
		if s.info.Mode().IsRegular() {
			if err := c.body(tw, s); err != nil {
				return err
			}
		}
	}
	return nil
}

// body writes what s holds to out: a file's contents, a link's target
// in a zip.
func (c *creator) body(out io.Writer, s source) (err error) {
	if err := c.ctx.Err(); err != nil {
		return err
	}
	switch {
	case s.info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(s.path)
		if err != nil {
			return fmt.Errorf("archive: %w", err)
		}
		_, err = io.WriteString(out, target)
		return err
	case !s.info.Mode().IsRegular():
		return nil
	}
	f, err := os.Open(s.path)
	if err != nil {
		return fmt.Errorf("archive: %w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	var n int64
	for {
		if err := c.ctx.Err(); err != nil {
			return err
		}
		read, rerr := io.ReadFull(f, c.buf)
		if _, err := out.Write(c.buf[:read]); err != nil {
			return fmt.Errorf("archive: writing %s: %w", s.name, err)
		}
		n += int64(read)
		c.p.Done += int64(read)
		if errors.Is(rerr, io.EOF) || errors.Is(rerr, io.ErrUnexpectedEOF) {
			break
		}
		if rerr != nil {
			return fmt.Errorf("archive: reading %s: %w", s.path, rerr)
		}
		c.report(s.name)
	}
	if n != s.info.Size() {
		return fmt.Errorf("archive: %s changed while it was archived", s.path)
	}
	c.p.Entries++
	c.report(s.name)
	return nil
}

// encoder compresses what is written to it with codec into w.
func encoder(codec Codec, w io.Writer) (io.WriteCloser, error) {
	//exhaustive:enforce
	switch codec {
	case Gzip:
		return gzip.NewWriterLevel(w, gzip.DefaultCompression)
	case Zstd:
		return zstd.NewWriter(w)
	case Xz:
		return xz.NewWriter(w)
	case NoCodec, Bzip2, Lzma, Lzip, Lz4, Brotli, Compress:
	}
	return nil, fmt.Errorf("%w: compressing with %s", ErrUnsupported, codecNames[codec])
}
