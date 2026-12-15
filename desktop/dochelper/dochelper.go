// Package dochelper is the contract between lys and lys-docthumb, the
// program that renders documents in a process of its own so that no
// long-running lys process parses them: where it is installed and how
// it is started, its command lines (one thumbnail, one picture's pixels
// (picture.go), or serving one open document over the framed protocol
// of protocol.go), the memory cap it
// holds itself to, the exit statuses its failures are told by, and the
// document types it reads. It links no renderer.
package dochelper

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/tzdb"
)

// Program is the helper's executable, installed next to the programs
// that run it.
const Program = "lys-docthumb"

// The failures a document renders with.
var (
	ErrDamaged     = errors.New("document: damaged")
	ErrEncrypted   = errors.New("document: encrypted with a password")
	ErrTooLarge    = errors.New("document: too large to render")
	ErrUnsupported = errors.New("document: unsupported")
	ErrTimeout     = errors.New("document: took too long to render")
	ErrNoText      = errors.New("no text found")
	ErrBlank       = fmt.Errorf("%w: the region is blank", ErrNoText)
	ErrNotText     = fmt.Errorf("%w: nothing in the region reads as text", ErrNoText)
	ErrHelperDied  = errors.New("helper: died")
)

// ErrGreenTea is Memory's Limit in a program built with Go's Green Tea
// garbage collector, which can die of a segmentation fault at the
// memory limit rather than run out of memory, so that a document past
// it would not be told as ErrTooLarge. Program is built without it, in
// the environment BuildEnv names.
var ErrGreenTea = errors.New("built with the Green Tea garbage collector, which crashes at a memory limit rather than running out of memory: build with GOEXPERIMENT=nogreenteagc")

// The helper's exit statuses past success. exitFailed is a failure none
// of the errors names, and exitRuntime the status the Go runtime exits
// with on a fatal error, which running out of the helper's memory is.
const (
	exitFailed  = 1
	exitRuntime = 2
)

// exits are the statuses the errors are told by.
var exits = []struct {
	code int
	err  error
}{
	{3, ErrDamaged},
	{4, ErrEncrypted},
	{5, ErrTooLarge},
	{6, ErrUnsupported},
	{7, ErrBlank},
	{8, ErrNotText},
}

// ExitCode is the status the helper exits with after err: 0 for none.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	for _, e := range exits {
		if errors.Is(err, e.err) {
			return e.code
		}
	}
	return exitFailed
}

// The Go runtime's fatal error line, which when the helper's memory
// limit fails an allocation says it ran out of memory or could not
// allocate it (in a few wordings, by where the allocation was).
var (
	fatalError  = []byte("fatal error: ")
	outOfMemory = [][]byte{[]byte("out of memory"), []byte("cannot allocate memory")}
)

// ExitError is the error a helper's exit status and output tell: one of
// the errors for the statuses ExitCode gives them, ErrTooLarge for the
// runtime dying out of memory, and nil for any other status.
func ExitError(code int, output []byte) error {
	if code == exitRuntime && ranOutOfMemory(output) {
		return ErrTooLarge
	}
	for _, e := range exits {
		if e.code == code {
			return e.err
		}
	}
	return nil
}

// ranOutOfMemory reports output holding the runtime's fatal error for
// running out of memory.
func ranOutOfMemory(output []byte) bool {
	for line := range bytes.Lines(output) {
		fatal, ok := bytes.CutPrefix(line, fatalError)
		if ok && slices.ContainsFunc(outOfMemory, func(w []byte) bool { return bytes.Contains(fatal, w) }) {
			return true
		}
	}
	return false
}

// softShare is the part of the hard memory limit the garbage collector
// keeps the heap within when no soft limit is given.
const softShare = 3

// Memory is what a helper may hold: Hard bytes of data mapped past what
// the program maps of its own when it limits itself, past which an
// allocation kills it, and Soft bytes of heap the collector works to
// stay within.
type Memory struct {
	Hard, Soft int64
}

// LimitMemory caps the data the calling process maps at limit bytes
// past what it maps already and has the collector work to stay within
// a third of it, as Memory's Limit does.
func LimitMemory(limit int64) error { return Memory{Hard: limit, Soft: limit / softShare}.Limit() }

// procStatus is the calling process's status, whose VmData line is the
// data it maps as RLIMIT_DATA counts it.
const procStatus = "/proc/self/status"

var (
	vmDataField = []byte("VmData:")
	kibUnit     = []byte(" kB")
)

// mappedData is the bytes of data the VmData line of a process status
// says it maps.
func mappedData(status []byte) (uint64, error) {
	for line := range bytes.Lines(status) {
		rest, ok := bytes.CutPrefix(line, vmDataField)
		if !ok {
			continue
		}
		kib, ok := bytes.CutSuffix(bytes.TrimSpace(rest), kibUnit)
		if !ok {
			return 0, fmt.Errorf("%s: %s says %q, not a size in kB", Program, procStatus, bytes.TrimSpace(line))
		}
		n, err := strconv.ParseUint(string(bytes.TrimSpace(kib)), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("%s: %s says %q: %w", Program, procStatus, bytes.TrimSpace(line), err)
		}
		if n > math.MaxUint64>>10 {
			return 0, fmt.Errorf("%s: %s says %d kB, past what 64 bits of bytes hold", Program, procStatus, n)
		}
		return n << 10, nil
	}
	return 0, fmt.Errorf("%s: %s has no %s line", Program, procStatus, vmDataField)
}

func (m Memory) validate() error {
	if m.Hard <= 0 || m.Soft <= 0 || m.Soft > m.Hard {
		return fmt.Errorf("%s: memory of %d soft and %d hard bytes is not positive with soft within hard", Program, m.Soft, m.Hard)
	}
	return nil
}

// MaxSize is the largest box side a request may ask for.
const MaxSize = 4096

// Request is one thumbnail: the first page of the document at Input,
// fitted into a Size square and written to Output as a PNG, by a helper
// holding at most Memory bytes as LimitMemory caps it, looking up the
// fonts the document does not carry in FontDirs, showing its times in
// Zone, UTC where it is nil, saying what it composes in the first of
// Languages it has a catalogue for, and telling a certificate's
// validity at Now, the moment it was asked at.
type Request struct {
	Input, Output string
	Size          int
	Memory        int64
	FontDirs      []string
	Zone          *time.Location
	Languages     []i18n.LangID
	Now           time.Time
}

const (
	sizeFlag    = "size"
	memoryFlag  = "memory"
	fontDirFlag = "font-dir"
	zoneFlag    = "zone"
	langFlag    = "lang"
	nowFlag     = "now"
)

// Args is the helper's command line for r, after the program.
func (r Request) Args() []string {
	args := make([]string, 0, 10+2*len(r.FontDirs)+2*len(r.Languages))
	args = append(args, "-"+sizeFlag, strconv.Itoa(r.Size), "-"+memoryFlag, strconv.FormatInt(r.Memory, 10), "-"+zoneFlag, r.Zone.String(), "-"+nowFlag, nowArg(r.Now))
	args = appendFontDirs(args, r.FontDirs)
	args = appendLanguages(args, r.Languages)
	return append(args, "--", r.Input, r.Output)
}

// ParseRequest reads the request Args wrote.
func ParseRequest(args []string) (Request, error) {
	var r Request
	fs := flag.NewFlagSet(Program, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.IntVar(&r.Size, sizeFlag, 0, "")
	fs.Int64Var(&r.Memory, memoryFlag, 0, "")
	fontDirsFlag(fs, &r.FontDirs)
	zoneFlagVar(fs, &r.Zone)
	languagesFlag(fs, &r.Languages)
	nowFlagVar(fs, &r.Now)
	if err := fs.Parse(args); err != nil {
		return Request{}, fmt.Errorf("%s: %w", Program, err)
	}
	if r.Zone == nil {
		return Request{}, fmt.Errorf("%s: no -%s", Program, zoneFlag)
	}
	if r.Now.IsZero() {
		return Request{}, fmt.Errorf("%s: no -%s", Program, nowFlag)
	}
	if fs.NArg() != 2 {
		return Request{}, fmt.Errorf("%s: want an input and an output, got %q", Program, fs.Args())
	}
	r.Input, r.Output = fs.Arg(0), fs.Arg(1)
	if r.Input == "" || r.Output == "" {
		return Request{}, fmt.Errorf("%s: an empty input or output path", Program)
	}
	if r.Size < 1 || r.Size > MaxSize {
		return Request{}, fmt.Errorf("%s: size %d is not within 1 to %d", Program, r.Size, MaxSize)
	}
	if r.Memory <= 0 {
		return Request{}, fmt.Errorf("%s: memory %d is not positive", Program, r.Memory)
	}
	return r, nil
}

// appendFontDirs is args with a font directory flag for each of dirs.
func appendFontDirs(args, dirs []string) []string {
	for _, dir := range dirs {
		args = append(args, "-"+fontDirFlag, dir)
	}
	return args
}

// nowArg is a moment as the now flag writes it.
func nowArg(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// nowFlagVar reads the now flag into now.
func nowFlagVar(fs *flag.FlagSet, now *time.Time) {
	fs.Func(nowFlag, "", func(s string) error {
		t, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			return fmt.Errorf("the moment %q: %w", s, err)
		}
		*now = t
		return nil
	})
}

// appendLanguages is args with a language flag for each of langs.
func appendLanguages(args []string, langs []i18n.LangID) []string {
	for _, l := range langs {
		args = append(args, "-"+langFlag, l.String())
	}
	return args
}

// languagesFlag reads every language flag into langs, in order.
func languagesFlag(fs *flag.FlagSet, langs *[]i18n.LangID) {
	fs.Func(langFlag, "", func(s string) error {
		l, err := i18n.ParseLangID(s)
		if err != nil {
			return fmt.Errorf("the language %q: %w", s, err)
		}
		*langs = append(*langs, l)
		return nil
	})
}

// zoneFlagVar reads the zone flag into zone, the time zone it names.
func zoneFlagVar(fs *flag.FlagSet, zone **time.Location) {
	fs.Func(zoneFlag, "", func(name string) error {
		loc, err := time.LoadLocation(name)
		if err != nil {
			return fmt.Errorf("the time zone %q: %w", name, err)
		}
		*zone = loc
		return nil
	})
}

// Zone is the time zone the machine keeps, for the helper to show a
// document's times in: UTC, with why logged, where the machine keeps
// none it can name or the tz database does not hold the one it names.
func Zone() *time.Location { return zoneOf(tzdb.System) }

// zoneOf is the time zone host keeps, as Zone says.
func zoneOf(host tzdb.Host) *time.Location {
	name, err := host.Zone()
	if err != nil {
		log.Printf("%s: documents show their times in UTC: %v", Program, err)
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		log.Printf("%s: documents show their times in UTC: %v", Program, err)
		return time.UTC
	}
	return loc
}

// fontDirsFlag reads every font directory flag into dirs, in order.
func fontDirsFlag(fs *flag.FlagSet, dirs *[]string) {
	fs.Func(fontDirFlag, "", func(dir string) error {
		*dirs = append(*dirs, dir)
		return nil
	})
}

// ServeCommand is the first argument of a helper serving one document
// over its standard input and output (Serve) until it is told to close
// or its input ends.
const ServeCommand = "serve"

// Serving is the helper serving one document, holding Memory, looking
// up the fonts the document does not carry in FontDirs, showing its
// times in Zone, UTC where it is nil, and saying what it composes in
// the first of Languages it has a catalogue for. The moment a
// certificate's validity is told at comes with each open request.
type Serving struct {
	Memory    Memory
	FontDirs  []string
	Zone      *time.Location
	Languages []i18n.LangID
}

const softMemoryFlag = "soft-memory"

// Args is the helper's command line for s, after the program.
func (s Serving) Args() []string {
	args := make([]string, 0, 7+2*len(s.FontDirs)+2*len(s.Languages))
	args = append(args, ServeCommand, "-"+memoryFlag, strconv.FormatInt(s.Memory.Hard, 10), "-"+softMemoryFlag, strconv.FormatInt(s.Memory.Soft, 10), "-"+zoneFlag, s.Zone.String())
	return appendLanguages(appendFontDirs(args, s.FontDirs), s.Languages)
}

// ParseServing reads the command line Serving's Args wrote, and is
// false for one that does not start with ServeCommand.
func ParseServing(args []string) (Serving, bool, error) {
	if len(args) == 0 || args[0] != ServeCommand {
		return Serving{}, false, nil
	}
	var s Serving
	fs := flag.NewFlagSet(Program+" "+ServeCommand, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Int64Var(&s.Memory.Hard, memoryFlag, 0, "")
	fs.Int64Var(&s.Memory.Soft, softMemoryFlag, 0, "")
	fontDirsFlag(fs, &s.FontDirs)
	zoneFlagVar(fs, &s.Zone)
	languagesFlag(fs, &s.Languages)
	if err := fs.Parse(args[1:]); err != nil {
		return Serving{}, true, fmt.Errorf("%s: %w", Program, err)
	}
	if s.Zone == nil {
		return Serving{}, true, fmt.Errorf("%s %s: no -%s", Program, ServeCommand, zoneFlag)
	}
	if fs.NArg() != 0 {
		return Serving{}, true, fmt.Errorf("%s %s: unexpected arguments %q", Program, ServeCommand, fs.Args())
	}
	if err := s.Memory.validate(); err != nil {
		return Serving{}, true, err
	}
	return s, true, nil
}

// types are the MIME types the helper reads, as shared-mime-info names
// them.
var types = []string{
	"application/pdf",
	"application/epub+zip",
	"application/x-mobipocket-ebook",
	"application/vnd.amazon.mobi8-ebook",
	"application/x-fictionbook+xml",
	"application/vnd.ms-htmlhelp",
	"application/msword",
	"application/rtf",
	"application/vnd.apple.keynote",
	"application/vnd.apple.numbers",
	"application/vnd.apple.pages",
	"application/vnd.oasis.opendocument.graphics",
	"application/vnd.oasis.opendocument.graphics-flat-xml",
	"application/vnd.oasis.opendocument.graphics-template",
	"application/vnd.oasis.opendocument.presentation",
	"application/vnd.oasis.opendocument.presentation-flat-xml",
	"application/vnd.oasis.opendocument.presentation-template",
	"application/vnd.oasis.opendocument.spreadsheet",
	"application/vnd.oasis.opendocument.spreadsheet-flat-xml",
	"application/vnd.oasis.opendocument.spreadsheet-template",
	"application/vnd.oasis.opendocument.text",
	"application/vnd.oasis.opendocument.text-flat-xml",
	"application/vnd.oasis.opendocument.text-template",
	"application/vnd.ms-excel",
	"application/vnd.ms-powerpoint",
	"image/wmf",
	"image/x-eps",
	"image/emf",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.template",
	"application/vnd.openxmlformats-officedocument.presentationml.presentation",
	"application/vnd.openxmlformats-officedocument.presentationml.slideshow",
	"application/vnd.openxmlformats-officedocument.presentationml.template",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.template",
}

// bundles are the package directories the helper reads, by the
// extension their name ends in, and the files one of which marks one:
// RTFD's text, and an iWork document's archive or previews.
var bundles = map[string][]string{
	".rtfd":    {"TXT.rtf"},
	".pages":   iworkMarks,
	".numbers": iworkMarks,
	".key":     iworkMarks,
}

// iworkMarks are the files an iWork document's package holds.
var iworkMarks = []string{"Index/Document.iwa", "Index.zip", "QuickLook/Preview.pdf", "preview.jpg"}

// bundle reports whether the directory at path is a document the
// helper reads: an RTFD bundle, a directory named *.rtfd holding its
// text as TXT.rtf, or an iWork document's package, a *.pages, *.numbers
// or *.key directory holding its archive or a preview. The MIME database
// types every directory as one, so a bundle is known by its name and
// what it holds.
func bundle(path string) bool {
	marks := bundles[strings.ToLower(filepath.Ext(path))]
	return slices.ContainsFunc(marks, func(mark string) bool {
		st, err := os.Stat(filepath.Join(path, filepath.FromSlash(mark)))
		return err == nil && st.Mode().IsRegular()
	})
}

// MessageType is an Internet message's type, a .eml file's: the helper
// thumbnails one, and never serves its pages (ServesFile), for a reader
// shows a message as lys-mail does, through mail/bodyview.
const MessageType = "message/rfc822"

// openedElsewhere are the types the helper reads too, for previews and
// thumbnails, that another application opens rather than a document
// viewer: web pages and Internet shortcuts a web browser, messages a
// mail client, calendars a calendar, contacts an address book,
// certificates and keys a certificate viewer.
var openedElsewhere = []string{
	"text/html", "application/xhtml+xml", "application/x-mswinurl", MessageType, "text/calendar", "text/vcard",
	"application/pkix-cert", "application/x-x509-ca-cert", "application/x-pkcs7-certificates", "application/pkcs7-mime",
	"application/pkcs12", "application/pkcs10", "application/pkcs8", "application/pkcs8-encrypted",
}

// untyped are the extensions of the files the helper reads that the
// MIME database has no type for, typing them as no more than bytes, XML
// or text (generic): Safari's web archives and links (.webloc), and
// property lists (.plist), binary or XML.
var untyped = []string{".webarchive", ".webloc", ".plist"}

// PVRMagic begins a PowerVR texture (version 3), a picture the helper
// decodes that the MIME database has no type for.
const PVRMagic = "PVR\x03"

// untypedPictures are the pictures the helper decodes that the MIME
// database has no type for, typing them as no more than bytes: each
// one's extension and the bytes it begins with.
var untypedPictures = []struct{ ext, magic string }{{".pvr", PVRMagic}}

// PictureFile reports whether the file at path, of mimeType, is a
// picture the helper decodes that the MIME database has no type for:
// typed generically, its name and its first bytes say it is one. One
// that cannot be read is none.
func PictureFile(path, mimeType string) bool {
	if !slices.Contains(generic, mimeType) {
		return false
	}
	ext := strings.ToLower(filepath.Ext(path))
	i := slices.IndexFunc(untypedPictures, func(p struct{ ext, magic string }) bool { return p.ext == ext })
	if i < 0 {
		return false
	}
	f, err := os.Open(path) //nolint:gosec // the file a reader asks about
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, len(untypedPictures[i].magic))
	if _, err := io.ReadFull(f, head); err != nil {
		return false
	}
	return string(head) == untypedPictures[i].magic
}

// fontMagics are what a font file begins with: a TrueType font, an
// OpenType font, Apple's TrueType and PostScript fonts, a collection, a
// WOFF and a WOFF2 font.
var fontMagics = [...]string{"\x00\x01\x00\x00", "OTTO", "true", "typ1", mime.FontCollectionMagic, "wOFF", "wOF2"}

// What a PostScript Type 1 font's clear text begins with.
const (
	adobeFontMagic = "%!PS-AdobeFont-1."
	fontType1Magic = "%!FontType1-1."
)

// type1Magics are what a PostScript Type 1 font's clear text begins
// with.
var type1Magics = [...]string{adobeFontMagic, fontType1Magic}

// pfbClearText begins a PFB, the segments a Type 1 font is stored in
// as a binary file: the mark and type of its clear text segment, then
// that segment's length in four bytes.
const pfbClearText = "\x80\x01"

// pfbHead is how many bytes a PFB's first segment header takes.
const pfbHead = 6

// Type1Font reports whether data begins as a PostScript Type 1 font
// program does: a PFA's clear text, or a PFB's first segment holding
// it.
func Type1Font(data []byte) bool {
	if bytes.HasPrefix(data, []byte(pfbClearText)) && len(data) >= pfbHead {
		data = data[pfbHead:]
	}
	return slices.ContainsFunc(type1Magics[:], func(m string) bool { return bytes.HasPrefix(data, []byte(m)) })
}

// The suitcase a Mac keeps fonts in as a data file (.dfont): its name,
// and the first four bytes of its resource fork, its resource data
// beginning after the fork's 256-byte header. ICO pictures begin with
// those bytes too, so a suitcase is known by both.
const (
	dfontExt   = ".dfont"
	dfontMagic = "\x00\x00\x01\x00"
)

// fontHead is how much of a file tells whether it is a font: a PFB's
// first segment header and the longest of type1Magics.
const fontHead = pfbHead + max(len(adobeFontMagic), len(fontType1Magic))

// FontFile reports whether the file at path begins as a font file does,
// which the helper serves as its specimen rather than as a document: a
// TrueType, OpenType, WOFF or WOFF2 font or a collection by its first
// four bytes, a PostScript Type 1 font by its clear text (Type1Font),
// or a suitcase by its name and first bytes. One that cannot be read is
// none.
func FontFile(path string) bool {
	head := fontHeadOf(path)
	return len(head) >= 4 && slices.Contains(fontMagics[:], string(head[:4])) || Type1Font(head) || suitcase(path, head)
}

// suitcase reports whether the file at path, beginning with head, is a
// suitcase.
func suitcase(path string, head []byte) bool {
	return strings.EqualFold(filepath.Ext(path), dfontExt) && bytes.HasPrefix(head, []byte(dfontMagic))
}

// fontHeadOf is the first fontHead bytes of the file at path, fewer for
// a shorter file, none for one that cannot be read.
func fontHeadOf(path string) []byte {
	f, err := os.Open(path) //nolint:gosec // the file a reader asks about
	if err != nil {
		return nil
	}
	defer f.Close()
	head := make([]byte, fontHead)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil
	}
	return head[:n]
}

// generic are the types the MIME database gives a file it can say no
// more of than that it holds bytes, XML or text.
var generic = []string{mime.Unknown, "application/xml", "text/xml", "text/plain"}

// desktopType is a desktop entry's type, which the helper reads where it
// is a link.
const desktopType = "application/x-desktop"

// maxDesktopEntry bounds what of a desktop entry is read to tell a link.
const maxDesktopEntry = 64 << 10

// ReadsFile reports whether the helper reads, and thumbnails, the file
// at path of mimeType: one of a type Reads says, a package directory
// that is a bundle the helper reads, a desktop entry of the Link type,
// or a file the MIME database types generically whose name says it is
// one the helper reads, or whose name and first bytes say it is a
// picture it decodes (PictureFile).
func ReadsFile(db *mime.Database, path, mimeType string) bool {
	switch {
	case Reads(db, mimeType):
		return true
	case mimeType == mime.Directory:
		return bundle(path)
	case db.IsA(mimeType, desktopType):
		return desktopLink(path)
	case slices.Contains(generic, mimeType):
		return slices.Contains(untyped, strings.ToLower(filepath.Ext(path))) || PictureFile(path, mimeType)
	}
	return false
}

// ServesFile reports whether the helper serves the pages of the file at
// path of mimeType to a reader: every file it reads (ReadsFile) but a
// message (MessageType), which it only thumbnails.
func ServesFile(db *mime.Database, path, mimeType string) bool {
	return ReadsFile(db, path, mimeType) && !db.IsA(mimeType, MessageType)
}

// desktopLink reports whether the file at path is a desktop entry of the
// Link type; one that cannot be read, or does not parse, is none.
func desktopLink(path string) bool {
	f, err := os.Open(path) //nolint:gosec // the file a reader asks about
	if err != nil {
		return false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxDesktopEntry))
	if err != nil {
		return false
	}
	kf, err := desktopentry.ParseKeyFile(b, nil)
	if err != nil {
		return false
	}
	kind, _ := kf.String(desktopentry.DesktopGroup, "Type")
	return kind == "Link"
}

// Reads reports whether the helper reads, and thumbnails, files of
// mimeType: one of its types, a web page, an Internet shortcut, a
// message, a calendar, contacts, or certificates and keys, or, as db's
// lineage says, a subtype of one (a macro-enabled workbook, a Word
// template).
func Reads(db *mime.Database, mimeType string) bool {
	is := func(t string) bool { return db.IsA(mimeType, t) }
	return slices.ContainsFunc(types, is) || slices.ContainsFunc(openedElsewhere, is)
}

// Types are the document types the helper reads, which a document
// viewer opens: lys-viewer claims them. Web pages and messages are not
// among them.
func Types() []string { return slices.Clone(types) }
