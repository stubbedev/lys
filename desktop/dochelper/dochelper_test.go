package dochelper

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/tzdb"
)

// Every error the helper exits after is told again by its status, and a
// status no error has tells none.
func TestExitStatusesTellTheErrors(t *testing.T) {
	for _, want := range []error{ErrDamaged, ErrEncrypted, ErrTooLarge, ErrUnsupported} {
		code := ExitCode(fmt.Errorf("opening x: %w", want))
		if code <= exitRuntime {
			t.Errorf("%v exits %d, a status of its own is past %d", want, code, exitRuntime)
		}
		if got := ExitError(code, nil); !errors.Is(got, want) {
			t.Errorf("status %d tells %v, want %v", code, got, want)
		}
	}
	if code := ExitCode(nil); code != 0 {
		t.Errorf("success exits %d", code)
	}
	if code := ExitCode(errors.New("disk full")); code != exitFailed {
		t.Errorf("an untyped failure exits %d, want %d", code, exitFailed)
	}
	for _, code := range []int{0, exitFailed, exitRuntime, 99, -1} {
		if err := ExitError(code, []byte("panic: boom")); err != nil {
			t.Errorf("status %d tells %v, want none", code, err)
		}
	}
}

// The Go runtime dying out of memory, as the helper's limit makes it, is
// ErrTooLarge; another status printing the same is not.
func TestRunningOutOfMemoryIsTooLarge(t *testing.T) {
	for _, fatal := range []string{"fatal error: out of memory", "fatal error: runtime: out of memory", "fatal error: out of memory allocating heap arena metadata", "fatal error: runtime: cannot allocate memory"} {
		out := []byte("runtime: out of memory: cannot allocate 100663296-byte block (3866624 in use)\n" + fatal + "\n\ngoroutine 1 [running]:\n")
		if err := ExitError(exitRuntime, out); !errors.Is(err, ErrTooLarge) {
			t.Errorf("the runtime dying with %q = %v, want ErrTooLarge", fatal, err)
		}
		if err := ExitError(exitFailed, out); err != nil {
			t.Errorf("status %d printing %q = %v, want none", exitFailed, fatal, err)
		}
	}
	for _, other := range []string{"panic: out of memory in my parser", "fatal error: concurrent map writes"} {
		if err := ExitError(exitRuntime, []byte(other+"\n")); err != nil {
			t.Errorf("the runtime dying with %q = %v, want none", other, err)
		}
	}
}

// The data a process maps is its status's VmData line in bytes; a
// status without one, or with one that is not a size in kB, is an
// error.
func TestMappedDataIsTheVmDataLine(t *testing.T) {
	status := []byte("Name:\tlys-docthumb\nVmPeak:\t  999 kB\nVmData:\t  124308 kB\nVmStk:\t 132 kB\n")
	if got, err := mappedData(status); err != nil || got != 124308<<10 {
		t.Errorf("mappedData(%q) = %d, %v, want %d", status, got, err, 124308<<10)
	}
	for name, status := range map[string]string{
		"no line":   "Name:\tlys-docthumb\nVmRSS:\t 10 kB\n",
		"no unit":   "VmData:\t 124308\n",
		"other":     "VmData:\t 124308 MB\n",
		"no number": "VmData:\t many kB\n",
		"negative":  "VmData:\t -1 kB\n",
		"overflow":  "VmData:\t 18014398509481984 kB\n",
	} {
		if got, err := mappedData([]byte(status)); err == nil {
			t.Errorf("%s: mappedData(%q) = %d, want an error", name, status, got)
		}
	}
}

// reading is the moment the tests' requests are asked at.
var reading = time.Date(2026, 3, 2, 9, 30, 0, 0, time.UTC)

// copenhagen is the time zone of Copenhagen.
func copenhagen(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Copenhagen")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// The helper shows times in the zone the machine keeps, by $TZ or
// /etc/localtime; in UTC where it keeps none, or one the tz database
// lacks.
func TestTheHelpersZoneIsTheMachines(t *testing.T) {
	host := func(tz string, set bool) tzdb.Host {
		return tzdb.Host{Root: t.TempDir(), LookupEnv: func(name string) (string, bool) { return tz, set && name == "TZ" }}
	}
	for name, c := range map[string]struct {
		host tzdb.Host
		want string
	}{
		"by TZ":         {host("Europe/Copenhagen", true), "Europe/Copenhagen"},
		"unknown":       {host("Nowhere/Atlantis", true), "UTC"},
		"no TZ or link": {host("", false), "UTC"},
	} {
		if got := zoneOf(c.host).String(); got != c.want {
			t.Errorf("%s: the zone is %s, want %s", name, got, c.want)
		}
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "etc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/usr/share/zoneinfo/Europe/Copenhagen", filepath.Join(root, "etc", "localtime")); err != nil {
		t.Fatal(err)
	}
	linked := tzdb.Host{Root: root, LookupEnv: func(string) (string, bool) { return "", false }}
	if got := zoneOf(linked).String(); got != "Europe/Copenhagen" {
		t.Errorf("by /etc/localtime: the zone is %s, want Europe/Copenhagen", got)
	}
}

// A request reads back as written, font directories in order, its time
// zone by name, UTC where it named none, its languages in order, the
// moment it was asked at, and an input or output that looks like a flag
// stays a path.
func TestARequestRoundTrips(t *testing.T) {
	want := Request{Input: "-in.pdf", Output: "/tmp/out.png", Size: 256, Memory: 768 << 20, FontDirs: []string{"/usr/share/fonts", "/run/lys-fonts/1"}, Zone: copenhagen(t), Languages: []i18n.LangID{i18n.MustLangID("de"), i18n.MustLangID("en-GB")}, Now: reading.In(copenhagen(t))}
	got, err := ParseRequest(want.Args())
	if err != nil || got.Zone.String() != "Europe/Copenhagen" {
		t.Fatalf("ParseRequest(%q) = %+v, %v, want %+v", want.Args(), got, err, want)
	}
	if !got.Now.Equal(want.Now) {
		t.Errorf("the request was asked at %v, want %v", got.Now, want.Now)
	}
	got.Zone, want.Zone, got.Now, want.Now = nil, nil, time.Time{}, time.Time{}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseRequest(%q) = %+v, want %+v", want.Args(), got, want)
	}
	want.Now = reading
	if utc, err := ParseRequest(want.Args()); err != nil || utc.Zone != time.UTC {
		t.Errorf("a request of no zone reads as %v, %v, want UTC", utc.Zone, err)
	}
}

// A request without its paths, or with a size or memory out of range,
// is refused.
func TestABadRequestIsRefused(t *testing.T) {
	good := Request{Input: "in", Output: "out", Size: 128, Memory: 1 << 20, Now: reading}
	for name, r := range map[string]Request{
		"no input":    {Output: "out", Size: 128, Memory: 1 << 20},
		"zero size":   {Input: "in", Output: "out", Memory: 1 << 20},
		"huge size":   {Input: "in", Output: "out", Size: MaxSize + 1, Memory: 1 << 20},
		"no memory":   {Input: "in", Output: "out", Size: 128},
		"neg. memory": {Input: "in", Output: "out", Size: 128, Memory: -1},
	} {
		if _, err := ParseRequest(r.Args()); err == nil {
			t.Errorf("%s: %q parsed", name, r.Args())
		}
	}
	for name, args := range map[string][]string{
		"one path":   good.Args()[:len(good.Args())-1],
		"three":      append(good.Args(), "more"),
		"bad flag":   append([]string{"-colour", "red"}, good.Args()...),
		"bad number": {"-size", "big", "-memory", "1", "-zone", "UTC", "-now", "2026-03-02T09:30:00Z", "--", "in", "out"},
		"no zone":    {"-size", "1", "-memory", "1", "-now", "2026-03-02T09:30:00Z", "--", "in", "out"},
		"bad zone":   {"-size", "1", "-memory", "1", "-zone", "Nowhere/Atlantis", "-now", "2026-03-02T09:30:00Z", "--", "in", "out"},
		"bad lang":   {"-size", "1", "-memory", "1", "-zone", "UTC", "-now", "2026-03-02T09:30:00Z", "-lang", "not a language!", "--", "in", "out"},
		"no now":     {"-size", "1", "-memory", "1", "-zone", "UTC", "--", "in", "out"},
		"bad now":    {"-size", "1", "-memory", "1", "-zone", "UTC", "-now", "yesterday", "--", "in", "out"},
	} {
		if _, err := ParseRequest(args); err == nil {
			t.Errorf("%s: %q parsed", name, args)
		}
	}
}

// PDFs, books and office documents are the helper's, and so is each
// subtype of one the database's lineage names (a macro-enabled
// document, a Word template, a binary workbook); web pages, messages,
// calendars, contacts and certificates are too, but not among the types
// a document viewer opens; images, plain text and a type that is no
// document's subtype are not.
func TestTheHelperReadsDocumentsAndTheirSubtypes(t *testing.T) {
	dir := t.TempDir()
	subclasses := "application/vnd.ms-word.document.macroEnabled.12 application/vnd.openxmlformats-officedocument.wordprocessingml.document\n" +
		"application/msword-template application/msword\n" +
		"application/vnd.ms-excel.sheet.binary.macroEnabled.12 application/vnd.openxmlformats-officedocument.spreadsheetml.sheet\n" +
		"application/x-not-a-document application/zip\n"
	if err := os.MkdirAll(filepath.Join(dir, "mime"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mime", "subclasses"), []byte(subclasses), 0o644); err != nil {
		t.Fatal(err)
	}
	db := mime.Load([]string{dir})
	for _, mimeType := range []string{
		"application/pdf", "application/epub+zip", "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		"application/vnd.ms-word.document.macroEnabled.12", "application/msword-template", "application/vnd.ms-excel.sheet.binary.macroEnabled.12",
	} {
		if !Reads(db, mimeType) {
			t.Errorf("%s is not the helper's", mimeType)
		}
	}
	for _, mimeType := range []string{"image/png", "image/svg+xml", "text/plain", "application/x-not-a-document", "application/zip", ""} {
		if Reads(db, mimeType) {
			t.Errorf("%s is the helper's", mimeType)
		}
	}
	for _, elsewhere := range []string{"text/html", "application/xhtml+xml", "application/x-mswinurl", "message/rfc822", "text/calendar", "text/vcard", "application/pkix-cert", "application/pkcs12"} {
		if !Reads(db, elsewhere) {
			t.Errorf("the web page, message, calendar or contacts type %s is not the helper's", elsewhere)
		}
		if slices.Contains(Types(), elsewhere) {
			t.Errorf("the web page, message, calendar or contacts type %s is among the types a document viewer opens", elsewhere)
		}
	}
}

// A file of the helper's types is the helper's, a package directory
// that is a bundle is, a desktop entry is when it is a link, and a file
// the MIME database types only as bytes, XML or text is when its name is
// a web archive's or a link's; a file of another type, an application's
// desktop entry, one that cannot be read, or a generic one of another
// name, is not.
func TestTheHelperReadsFilesByTypeBundleOrName(t *testing.T) {
	dir := t.TempDir()
	db := mime.Load([]string{dir})
	rtfd := filepath.Join(dir, "notes.rtfd")
	if err := os.MkdirAll(rtfd, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rtfd, "TXT.rtf"), []byte(`{\rtf1 x}`), 0o600); err != nil {
		t.Fatal(err)
	}
	link, app := filepath.Join(dir, "site.desktop"), filepath.Join(dir, "editor.desktop")
	for path, entry := range map[string]string{
		link: "[Desktop Entry]\nType=Link\nName=Site\nURL=https://example.com\n",
		app:  "[Desktop Entry]\nType=Application\nName=Editor\nExec=editor\n",
	} {
		if err := os.WriteFile(path, []byte(entry), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		path, mimeType string
		want           bool
	}{
		{"paper.pdf", "application/pdf", true},
		{rtfd, mime.Directory, true},
		{dir, mime.Directory, false},
		{"page.webarchive", mime.Unknown, true},
		{"PAGE.WEBARCHIVE", mime.Unknown, true},
		{"blob.bin", mime.Unknown, false},
		{"page.webarchive", "image/png", false},
		{"site.webloc", mime.Unknown, true},
		{"site.webloc", "application/xml", true},
		{"site.webloc", "image/png", false},
		{"Info.plist", mime.Unknown, true},
		{"Info.plist", "application/xml", true},
		{"Info.plist", "image/png", false},
		{"notes.txt", "text/plain", false},
		{link, "application/x-desktop", true},
		{app, "application/x-desktop", false},
		{filepath.Join(dir, "missing.desktop"), "application/x-desktop", false},
	} {
		if got := ReadsFile(db, c.path, c.mimeType); got != c.want {
			t.Errorf("ReadsFile(%s, %s) = %v, want %v", c.path, c.mimeType, got, c.want)
		}
	}
}

// A PowerVR texture, typed only as bytes, is a picture the helper
// decodes, and so the helper's, when its name and its first bytes say
// so; one of another name, other bytes or another type, or one that
// cannot be read, is not.
func TestAnUntypedPowerVRTextureIsAPictureTheHelperDecodes(t *testing.T) {
	dir := t.TempDir()
	db := mime.Load([]string{dir})
	write := func(name, data string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	texture, upper := write("brick.pvr", PVRMagic+"rest"), write("BRICK.PVR", PVRMagic)
	for _, c := range []struct {
		path, mimeType string
		want           bool
	}{
		{texture, mime.Unknown, true},
		{upper, mime.Unknown, true},
		{texture, "image/png", false},
		{write("old.pvr", "PVR!"), mime.Unknown, false},
		{write("short.pvr", "PV"), mime.Unknown, false},
		{write("brick.bin", PVRMagic), mime.Unknown, false},
		{filepath.Join(dir, "missing.pvr"), mime.Unknown, false},
	} {
		if got := PictureFile(c.path, c.mimeType); got != c.want {
			t.Errorf("PictureFile(%s, %s) = %v, want %v", filepath.Base(c.path), c.mimeType, got, c.want)
		}
		if got := ReadsFile(db, c.path, c.mimeType); got != c.want {
			t.Errorf("ReadsFile(%s, %s) = %v, want %v", filepath.Base(c.path), c.mimeType, got, c.want)
		}
	}
}

// A directory named *.rtfd holding TXT.rtf, or an iWork document's
// package holding its archive, is a bundle the helper reads; one without
// them, one of another name, and a file of that name are not.
func TestAnRTFDBundleIsTheHelpers(t *testing.T) {
	dir := t.TempDir()
	mk := func(name string, text bool) string {
		p := filepath.Join(dir, name)
		if err := os.Mkdir(p, 0o700); err != nil {
			t.Fatal(err)
		}
		if text {
			if err := os.WriteFile(filepath.Join(p, "TXT.rtf"), []byte(`{\rtf1 x}`), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return p
	}
	if !bundle(mk("notes.rtfd", true)) || !bundle(mk("UPPER.RTFD", true)) {
		t.Error("an RTFD bundle is not the helper's")
	}
	pages := filepath.Join(dir, "letter.pages")
	if err := os.MkdirAll(filepath.Join(pages, "Index"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pages, "Index", "Document.iwa"), []byte{0}, 0o600); err != nil {
		t.Fatal(err)
	}
	if !bundle(pages) {
		t.Error("an iWork document's package is not the helper's")
	}
	if bundle(mk("empty.numbers", false)) {
		t.Error("a *.numbers directory of no archive or preview is the helper's")
	}
	file := filepath.Join(dir, "file.rtfd")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{mk("empty.rtfd", false), mk("notes.d", true), file} {
		if bundle(p) {
			t.Errorf("%s is the helper's bundle", p)
		}
	}
}

// A bare command line is refused for want of its zone first, then, with
// a zone, for want of its moment, then, with both, for want of its
// paths: the order the packages' docthumb check runs the helper in.
func TestARequestIsRefusedForWhatItLacksInOrder(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, "lys-docthumb: no -zone"},
		{[]string{"-zone", "UTC"}, "lys-docthumb: no -now"},
		{[]string{"-zone", "UTC", "-now", "2026-01-01T00:00:00Z"}, "lys-docthumb: want an input and an output"},
	} {
		if _, err := ParseRequest(c.args); err == nil || !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("ParseRequest(%q) = %v, want %q", c.args, err, c.want)
		}
	}
}

// A file that begins as a TrueType or OpenType font, a collection, a
// WOFF or a WOFF2 font, or a PostScript Type 1 font as a PFA or a PFB,
// is a font file, whatever it is called, and a suitcase is one named
// .dfont that begins as a resource fork; one that begins otherwise, an
// ICO picture beginning as a suitcase does, a file shorter than a
// font's tag and one that cannot be read are not.
func TestAFontFileIsKnownByHowItBegins(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, c := range []struct {
		path string
		want bool
	}{
		{write("a.ttf", "\x00\x01\x00\x00rest"), true},
		{write("a.otf", "OTTOrest"), true},
		{write("a.dfont", "truerest"), true},
		{write("a.bin", "typ1rest"), true},
		{write("a.ttc", "ttcfrest"), true},
		{write("a.woff", "wOFFrest"), true},
		{write("a.woff2", "wOF2rest"), true},
		{write("a.pfa", "%!PS-AdobeFont-1.0: Test 001.000\n"), true},
		{write("b.pfa", "%!FontType1-1.1: Test\n"), true},
		{write("a.pfb", "\x80\x01\x20\x00\x00\x00%!PS-AdobeFont-1.0: Test"), true},
		{write("type1", "\x80\x01\x20\x00\x00\x00%!FontType1-1.1: Test"), true},
		{write("s.dfont", "\x00\x00\x01\x00\x00\x00\x02\x00"), true},
		{write("B.DFONT", "\x00\x00\x01\x00"), true},
		{write("a.ico", "\x00\x00\x01\x00\x00\x00\x02\x00"), false},
		{write("c.dfont", "\x00\x00\x02\x00\x00\x00\x02\x00"), false},
		{write("c.pfa", "%!PS-Adobe-3.0\n"), false},
		{write("c.pfb", "\x80\x01\x20\x00\x00\x00%!PS-Adobe-3.0"), false},
		{write("d.pfb", "\x80\x01\x20"), false},
		{write("b.ttf", "not a font"), false},
		{write("c.ttf", "OTT"), false},
		{write("d.ttf", ""), false},
		{filepath.Join(dir, "missing.ttf"), false},
	} {
		if got := FontFile(c.path); got != c.want {
			t.Errorf("FontFile(%s) = %v, want %v", filepath.Base(c.path), got, c.want)
		}
	}
}

// A file that begins as a TrueType or OpenType collection holds a
// collection of fonts, whatever it is called (a .otc the MIME database
// types as a chart template), and so does a suitcase; a single font,
// an ICO picture beginning as a suitcase does, a file shorter than the
// tag and one that cannot be read do not.
func TestAFontCollectionIsKnownByHowItBegins(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, c := range []struct {
		path string
		want bool
	}{
		{write("a.otc", "ttcf\x00\x01\x00\x00"), true},
		{write("a.ttc", "ttcf\x00\x02\x00\x00"), true},
		{write("a.dfont", "\x00\x00\x01\x00\x00\x00\x02\x00"), true},
		{write("a.ttf", "\x00\x01\x00\x00rest"), false},
		{write("a.ico", "\x00\x00\x01\x00\x00\x00\x02\x00"), false},
		{write("b.otc", "PK\x03\x04mimetype"), false},
		{write("c.otc", "ttc"), false},
		{filepath.Join(dir, "missing.otc"), false},
	} {
		if got := FontCollection(c.path); got != c.want {
			t.Errorf("FontCollection(%s) = %v, want %v", filepath.Base(c.path), got, c.want)
		}
	}
}
