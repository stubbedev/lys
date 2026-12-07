package archive

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"math/bits"
	"path"
	"strings"
	"time"
	"unicode/utf16"
)

// An ISO 9660 image: volume descriptors from sector 16, the primary's
// and a Joliet one's root directory each a tree of directory records,
// named in ISO 9660's short names, Joliet's UCS-2 or, through the
// System Use Sharing Protocol, Rock Ridge's POSIX names, modes, links
// and times. Rock Ridge is read where it is, else Joliet, else the
// primary tree's own names.
const (
	isoSector        = 2048
	isoFirstVD       = 16
	isoMaxVDs        = 64
	isoPrimary       = 1
	isoSupplementary = 2
	isoTerminator    = 255
	isoRootRecord    = 156
	isoFlagDir       = 0x02
	isoFlagMulti     = 0x80
	isoMaxDepth      = 128
	isoMaxDirBytes   = 64 << 20
	isoMaxCE         = 16
)

// isoRecord is a directory record and what its System Use entries say.
type isoRecord struct {
	name     string
	extent   uint32
	size     uint32
	flags    byte
	modified time.Time
	// Rock Ridge's: a name, a mode, a link's target, whether this is a
	// relocated folder to leave out, the extent a relocated folder's
	// placeholder leads to.
	rrName    string
	mode      uint32
	hasMode   bool
	link      string
	relocated bool
	child     uint32
}

// isoWalker reads an image's tree.
type isoWalker struct {
	a       *Archive
	ctx     context.Context
	visit   func(Entry, io.Reader) error
	joliet  bool
	rr      bool
	skip    int
	visited map[uint32]bool
}

func (a *Archive) walkISO(ctx context.Context, visit func(Entry, io.Reader) error) error {
	w := &isoWalker{a: a, ctx: ctx, visit: visit, visited: map[uint32]bool{}}
	primary, joliet, err := w.descriptors()
	if err != nil {
		return entryError(a.name, err)
	}
	root, err := w.record(primary[isoRootRecord:])
	if err != nil {
		return entryError(a.name, err)
	}
	dot, err := w.readDir(root)
	if err != nil {
		return entryError(a.name, err)
	}
	if len(dot) > 0 {
		w.rr = w.hasRockRidge(dot)
	}
	if !w.rr && joliet != nil {
		if root, err = w.record(joliet[isoRootRecord:]); err != nil {
			return entryError(a.name, err)
		}
		w.joliet = true
	}
	return w.dir(root, "", 0)
}

// descriptors finds the primary volume descriptor and a Joliet one,
// nil for none.
func (w *isoWalker) descriptors() (primary, joliet []byte, err error) {
	for i := range isoMaxVDs {
		vd := make([]byte, isoSector)
		if _, err := w.a.at.ReadAt(vd, int64(isoFirstVD+i)*isoSector); err != nil {
			return nil, nil, corrupt(fmt.Errorf("an ISO 9660 volume descriptor: %w", unexpectedEOF(err)))
		}
		if string(vd[1:6]) != isoMagic {
			return nil, nil, fmt.Errorf("%w: an ISO 9660 volume descriptor without its signature", ErrCorrupt)
		}
		switch vd[0] {
		case isoPrimary:
			if primary == nil {
				primary = vd
			}
		case isoSupplementary:
			if esc := string(vd[88:91]); esc == "%/@" || esc == "%/C" || esc == "%/E" {
				joliet = vd
			}
		case isoTerminator:
			if primary == nil {
				return nil, nil, fmt.Errorf("%w: an ISO 9660 image without a primary volume", ErrCorrupt)
			}
			if binary.LittleEndian.Uint16(primary[128:]) != isoSector {
				return nil, nil, fmt.Errorf("%w: ISO 9660 blocks of %d bytes", ErrUnsupported, binary.LittleEndian.Uint16(primary[128:]))
			}
			return primary, joliet, nil
		}
	}
	return nil, nil, fmt.Errorf("%w: no ISO 9660 terminator in %d descriptors", ErrCorrupt, isoMaxVDs)
}

// hasRockRidge reports whether the root's "." record starts the System
// Use Sharing Protocol, and keeps how many bytes it skips.
func (w *isoWalker) hasRockRidge(dirData []byte) bool {
	n := int(dirData[0])
	if n < 34 || n > len(dirData) {
		return false
	}
	su := systemUse(dirData[:n])
	if len(su) >= 7 && string(su[:2]) == "SP" && su[4] == 0xbe && su[5] == 0xef {
		w.skip = int(su[6])
		return true
	}
	return false
}

// systemUse is the System Use area of a directory record.
func systemUse(rec []byte) []byte {
	nameLen := int(rec[32])
	start := 33 + nameLen
	if nameLen%2 == 0 {
		start++
	}
	if start > len(rec) {
		return nil
	}
	return rec[start:]
}

// record parses a directory record; with Rock Ridge, its System Use
// entries too.
func (w *isoWalker) record(rec []byte) (isoRecord, error) {
	if len(rec) < 34 || int(rec[0]) > len(rec) || int(rec[0]) < 34 || 33+int(rec[32]) > int(rec[0]) {
		return isoRecord{}, fmt.Errorf("%w: an ISO 9660 directory record cut short", ErrCorrupt)
	}
	rec = rec[:rec[0]]
	r := isoRecord{
		extent: binary.LittleEndian.Uint32(rec[2:]), size: binary.LittleEndian.Uint32(rec[10:]),
		flags: rec[25], modified: isoTime(rec[18:25]),
	}
	raw := rec[33 : 33+int(rec[32])]
	switch {
	case w.joliet:
		units := make([]uint16, len(raw)/2)
		for i := range units {
			units[i] = binary.BigEndian.Uint16(raw[2*i:])
		}
		r.name = string(utf16.Decode(units))
	default:
		r.name = string(raw)
	}
	if i := strings.LastIndexByte(r.name, ';'); i >= 0 {
		r.name = r.name[:i]
	}
	if !w.joliet {
		r.name = strings.ToLower(strings.TrimSuffix(r.name, "."))
	}
	if w.rr && !w.joliet {
		if err := w.susp(&r, systemUse(rec), 0); err != nil {
			return isoRecord{}, err
		}
	}
	return r, nil
}

// susp reads the System Use entries of su into r, following
// continuation areas at most isoMaxCE deep.
func (w *isoWalker) susp(r *isoRecord, su []byte, depth int) error {
	if depth > isoMaxCE {
		return fmt.Errorf("%w: Rock Ridge continuations past %d", ErrCorrupt, isoMaxCE)
	}
	if w.skip < len(su) && depth == 0 {
		su = su[w.skip:]
	}
	var linkParts []string
	linkOpen := false
	for len(su) >= 4 {
		n := int(su[2])
		if n < 4 || n > len(su) {
			break
		}
		e := su[:n]
		su = su[n:]
		switch string(e[:2]) {
		case "NM":
			if n > 5 && e[4]&0x06 == 0 {
				r.rrName += string(e[5:])
			}
		case "PX":
			if n >= 12 {
				r.mode, r.hasMode = binary.LittleEndian.Uint32(e[4:]), true
			}
		case "SL":
			if n > 5 {
				linkParts, linkOpen = slComponents(e[5:], linkParts, linkOpen)
			}
		case "TF":
			if t, ok := tfModified(e); ok {
				r.modified = t
			}
		case "RE":
			r.relocated = true
		case "CL":
			if n >= 8 {
				r.child = binary.LittleEndian.Uint32(e[4:])
			}
		case "CE":
			if n < 28 {
				continue
			}
			block, off, size := binary.LittleEndian.Uint32(e[4:]), binary.LittleEndian.Uint32(e[12:]), binary.LittleEndian.Uint32(e[20:])
			if size > isoSector {
				return fmt.Errorf("%w: a Rock Ridge continuation of %d bytes", ErrCorrupt, size)
			}
			more := make([]byte, size)
			if _, err := w.a.at.ReadAt(more, int64(block)*isoSector+int64(off)); err != nil {
				return corrupt(fmt.Errorf("a Rock Ridge continuation: %w", unexpectedEOF(err)))
			}
			if err := w.susp(r, more, depth+1); err != nil {
				return err
			}
		case "ST":
			su = nil
		}
	}
	if linkParts != nil {
		r.link = strings.Join(linkParts, "/")
		if r.link == "" {
			r.link = "/"
		}
	}
	return nil
}

// slComponents adds the components of an SL entry to parts: "." for
// the current folder, ".." for the parent, "" before the rest for the
// root, a component continuing into the next when open.
func slComponents(c []byte, parts []string, open bool) ([]string, bool) {
	for len(c) >= 2 {
		flags, n := c[0], int(c[1])
		if 2+n > len(c) {
			break
		}
		var s string
		switch {
		case flags&0x02 != 0:
			s = "."
		case flags&0x04 != 0:
			s = ".."
		case flags&0x08 != 0:
			s = ""
		default:
			s = string(c[2 : 2+n])
		}
		if open && len(parts) > 0 {
			parts[len(parts)-1] += s
		} else {
			parts = append(parts, s)
		}
		open = flags&0x01 != 0
		c = c[2+n:]
	}
	return parts, open
}

// tfModified is the modification time a TF entry gives.
func tfModified(e []byte) (time.Time, bool) {
	if len(e) < 5 {
		return time.Time{}, false
	}
	flags := e[4]
	if flags&0x02 == 0 {
		return time.Time{}, false
	}
	size := 7
	if flags&0x80 != 0 {
		size = 17
	}
	at := 5 + size*bits.OnesCount8(flags&0x01)
	if at+size > len(e) {
		return time.Time{}, false
	}
	if size == 17 {
		return isoLongTime(e[at : at+17]), true
	}
	return isoTime(e[at : at+7]), true
}

// isoTime is a directory record's date: years since 1900, month, day,
// hour, minute, second and the offset from UTC in quarter hours.
func isoTime(b []byte) time.Time {
	if b[1] == 0 {
		return time.Time{}
	}
	zone := time.FixedZone("", int(int8(b[6]))*15*60) //nolint:gosec // the offset is signed
	return time.Date(1900+int(b[0]), time.Month(b[1]), int(b[2]), int(b[3]), int(b[4]), int(b[5]), 0, zone).UTC()
}

// isoLongTime is a volume descriptor's date: digits of the year, month,
// day, hour, minute, second and hundredths, then the offset.
func isoLongTime(b []byte) time.Time {
	var n [7]int
	widths := [7]int{4, 2, 2, 2, 2, 2, 2}
	at := 0
	for i, w := range widths {
		for _, c := range b[at : at+w] {
			n[i] = n[i]*10 + int(c-'0')
		}
		at += w
	}
	zone := time.FixedZone("", int(int8(b[16]))*15*60) //nolint:gosec // the offset is signed
	return time.Date(n[0], time.Month(n[1]), n[2], n[3], n[4], n[5], n[6]*1e7, zone).UTC()
}

// readDir reads the records of the folder r.
func (w *isoWalker) readDir(r isoRecord) ([]byte, error) {
	if r.size > isoMaxDirBytes {
		return nil, fmt.Errorf("%w: an ISO 9660 folder of %d bytes", ErrUnsupported, r.size)
	}
	data := make([]byte, r.size)
	if _, err := w.a.at.ReadAt(data, int64(r.extent)*isoSector); err != nil {
		return nil, corrupt(fmt.Errorf("an ISO 9660 folder: %w", unexpectedEOF(err)))
	}
	return data, nil
}

// dir visits what the folder r, named name, holds, depth folders deep.
func (w *isoWalker) dir(r isoRecord, name string, depth int) error {
	if depth > isoMaxDepth || w.visited[r.extent] {
		return entryError(name, fmt.Errorf("%w: an ISO 9660 folder inside itself", ErrCorrupt))
	}
	w.visited[r.extent] = true
	data, err := w.readDir(r)
	if err != nil {
		return entryError(name, err)
	}
	var multi []io.Reader
	var multiSize int64
	for off := 0; off < len(data); {
		if err := w.ctx.Err(); err != nil {
			return err
		}
		n := int(data[off])
		if n == 0 {
			off = (off/isoSector + 1) * isoSector
			continue
		}
		rec, err := w.record(data[off:])
		if err != nil {
			return entryError(name, err)
		}
		off += n
		raw := data[off-n+33]
		if data[off-n+32] == 1 && (raw == 0 || raw == 1) || rec.relocated {
			continue
		}
		child := path.Join(name, rec.displayName())
		if rec.child != 0 {
			dot, err := w.readDir(isoRecord{extent: rec.child, size: isoSector})
			if err != nil {
				return entryError(child, err)
			}
			if len(dot) < 34 {
				return entryError(child, fmt.Errorf("%w: a relocated folder", ErrCorrupt))
			}
			rec.extent, rec.size, rec.flags = rec.child, binary.LittleEndian.Uint32(dot[10:]), rec.flags|isoFlagDir
		}
		section := io.NewSectionReader(w.a.at, int64(rec.extent)*isoSector, int64(rec.size))
		if rec.flags&isoFlagMulti != 0 {
			multi, multiSize = append(multi, section), multiSize+int64(rec.size)
			continue
		}
		e := Entry{Name: child, Kind: File, Size: int64(rec.size), Mode: rec.perm(), Modified: rec.modified}
		var body io.Reader = section
		if multi != nil {
			body, e.Size = io.MultiReader(append(multi, section)...), multiSize+int64(rec.size)
			multi, multiSize = nil, 0
		}
		switch {
		case rec.flags&isoFlagDir != 0:
			e.Kind, e.Size = Dir, 0
			if err := w.visit(e, nil); err != nil {
				return err
			}
			if err := w.dir(rec, child, depth+1); err != nil {
				return err
			}
			continue
		case rec.link != "" || rec.hasMode && rec.mode&unixTypeMask == unixSymlink:
			e.Kind, e.Size, e.Link, body = Symlink, 0, rec.link, nil
		}
		if err := w.visit(e, body); err != nil {
			return err
		}
	}
	return nil
}

// displayName is the record's name as Rock Ridge gives it, else its
// own.
func (r isoRecord) displayName() string {
	if r.rrName != "" {
		return r.rrName
	}
	return r.name
}

// perm is the record's permission bits: Rock Ridge's, else a folder's
// or a file's usual ones.
func (r isoRecord) perm() fs.FileMode {
	switch {
	case r.hasMode:
		return fs.FileMode(r.mode) & fs.ModePerm
	case r.flags&isoFlagDir != 0:
		return 0o755
	}
	return 0o644
}
