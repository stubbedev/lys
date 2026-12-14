// Package dochelpertest makes a test binary lys-docthumb serving
// documents through docrender, so a test reads real documents through
// the helper without building it.
package dochelpertest

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/docrender"
	"github.com/stubbedev/lys/desktop/imagedecode/confined"
	"github.com/stubbedev/lys/desktop/model"
)

// RunIfServing serves documents, or answers a picture request (a
// model's drawn among them), and exits
// when the test binary was started as lys-docthumb's serving or picture
// command (Installed's); TestMain calls it first. Any other start
// returns at once. It does not hold itself to the serving memory: a test binary is built with the Green
// Tea collector, in which dochelper's Memory.Limit fails with
// ErrGreenTea, so that a document past that memory is told as
// ErrTooLarge only by lys-docthumb's own tests, which build it as it
// ships.
func RunIfServing() {
	if filepath.Base(os.Args[0]) != dochelper.Program {
		return
	}
	if req, ok, err := dochelper.ParsePicture(os.Args[1:]); ok {
		if err == nil {
			err = answerPicture(req)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(dochelper.ExitCode(err))
	}
	s, ok, err := dochelper.ParseServing(os.Args[1:])
	if !ok {
		return
	}
	var r *docrender.Reader
	if err == nil {
		r, err = docrender.NewReader(s.Zone, s.Languages)
	}
	if err == nil {
		err = dochelper.Serve(os.Stdin, os.Stdout, faultOf(os.Args[0]).handler(r))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(dochelper.ExitCode(err))
}

// answerPicture answers a picture request as lys-docthumb does: a
// model drawn, else a picture decoded.
func answerPicture(req dochelper.PictureRequest) error {
	if f, ok := dochelper.ModelFormatOf(req.Input); ok {
		return model.Answer(req, f, os.Stdout)
	}
	return confined.Answer(req)
}

// Installed is the test binary installed as lys-docthumb in a fresh
// directory: the path dochelper.Opener starts it from.
func Installed(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), dochelper.Program)
	if err := os.Symlink(exe, path); err != nil {
		t.Fatal(err)
	}
	return path
}

// Fault is how the parser of a Faulty helper fails on every file it
// opens, as a hostile file can make a real one fail: it crashes the
// helper with a fault the runtime cannot recover from, or it never
// returns.
type Fault string

// The faults.
const (
	Crash Fault = "crash"
	Hang  Fault = "hang"
)

// Faulty is the test binary installed as a lys-docthumb whose parser
// meets fault opening any file, in a fresh directory named for it.
func Faulty(t *testing.T, fault Fault) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), string(fault))
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, dochelper.Program)
	if err := os.Symlink(exe, path); err != nil {
		t.Fatal(err)
	}
	return path
}

// faultOf is the fault of the helper started as program, "" for a
// sound one.
func faultOf(program string) Fault {
	switch f := Fault(filepath.Base(filepath.Dir(program))); f {
	case Crash, Hang:
		return f
	}
	return ""
}

// handler is h, opening files as f says.
func (f Fault) handler(h dochelper.Handler) dochelper.Handler {
	if f == "" {
		return h
	}
	return faulty{Handler: h, fault: f}
}

// faulty is a handler whose Open meets its fault.
type faulty struct {
	dochelper.Handler
	fault Fault
}

func (f faulty) Open(o dochelper.Opening, _ time.Time) (dochelper.Info, error) {
	path := o.Path
	if f.fault == Crash {
		go func() { panic("dochelpertest: the parser crashed on " + path) }()
	}
	time.Sleep(time.Hour)
	return dochelper.Info{}, fmt.Errorf("dochelpertest: the parser came back from %s", path)
}

// LinkedWorkbook is an XLSX workbook of two sheets, Links and "Sheet
// 2", whose first sheet's cells link out to https://example.org/ (A1,
// a hyperlink), to row 3 of the second sheet (A2, a hyperlink's
// location) and out to https://example.com/ (A3, a HYPERLINK formula),
// A4 being plain text: the workbook Quick Look's XLSX link tests open.
func LinkedWorkbook(t *testing.T) []byte {
	t.Helper()
	const (
		main = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
		rels = `xmlns="http://schemas.openxmlformats.org/package/2006/relationships"`
		ws   = `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"`
	)
	parts := []struct{ name, body string }{
		{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`},
		{"xl/workbook.xml", `<workbook ` + main + `><sheets><sheet name="Links" sheetId="1" r:id="rId1"/><sheet name="Sheet 2" sheetId="2" r:id="rId2"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<Relationships ` + rels + `><Relationship Id="rId1" ` + ws + ` Target="worksheets/sheet1.xml"/><Relationship Id="rId2" ` + ws + ` Target="worksheets/sheet2.xml"/></Relationships>`},
		{"xl/worksheets/sheet1.xml", `<worksheet ` + main + `><sheetData>` +
			`<row r="1"><c r="A1" t="inlineStr"><is><t>Visit example.org</t></is></c></row>` +
			`<row r="2"><c r="A2" t="inlineStr"><is><t>Go to the second sheet</t></is></c></row>` +
			`<row r="3"><c r="A3" t="str"><f>HYPERLINK("https://example.com/","Visit example.com")</f><v>Visit example.com</v></c></row>` +
			`<row r="4"><c r="A4" t="inlineStr"><is><t>Plain text</t></is></c></row>` +
			`</sheetData><hyperlinks><hyperlink ref="A1" r:id="rId1"/><hyperlink ref="A2" location="'Sheet 2'!A3"/></hyperlinks></worksheet>`},
		{"xl/worksheets/_rels/sheet1.xml.rels", `<Relationships ` + rels + `><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.org/" TargetMode="External"/></Relationships>`},
		{"xl/worksheets/sheet2.xml", `<worksheet ` + main + `><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>Second</t></is></c></row><row r="3"><c r="A3" t="inlineStr"><is><t>Target</t></is></c></row></sheetData></worksheet>`},
	}
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, p := range parts {
		f, err := w.Create(p.name)
		if err == nil {
			_, err = f.Write([]byte(p.body))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Letter is a DOCX document of one paragraph, "A letter".
func Letter(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, p := range []struct{ name, body string }{
		{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`},
		{"word/document.xml", `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
			`<w:p><w:r><w:t>A letter</w:t></w:r></w:p></w:body></w:document>`},
	} {
		f, err := w.Create(p.name)
		if err == nil {
			_, err = f.Write([]byte(p.body))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Deck is a PPTX presentation of slides 4:3 slides, the n'th filled
// with the n'th of a few clear colours: the presentation Quick Look's
// slide strip tests open.
func Deck(t *testing.T, slides int) []byte {
	t.Helper()
	const ns = `xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	const rel = `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide"`
	colors := []string{"C00000", "00B050", "0070C0", "FFC000", "7030A0"}
	var ids, rels strings.Builder
	parts := []struct{ name, body string }{{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`}}
	for i := range slides {
		n := strconv.Itoa(i + 1)
		ids.WriteString(`<p:sldId id="` + strconv.Itoa(256+i) + `" r:id="rId` + n + `"/>`)
		rels.WriteString(`<Relationship Id="rId` + n + `" ` + rel + ` Target="slides/slide` + n + `.xml"/>`)
		parts = append(parts, struct{ name, body string }{"ppt/slides/slide" + n + ".xml", `<p:sld ` + ns + `><p:cSld><p:bg><p:bgPr><a:solidFill><a:srgbClr val="` +
			colors[i%len(colors)] + `"/></a:solidFill></p:bgPr></p:bg><p:spTree/></p:cSld></p:sld>`})
	}
	parts = append(parts,
		struct{ name, body string }{"ppt/presentation.xml", `<p:presentation ` + ns + `><p:sldIdLst>` + ids.String() + `</p:sldIdLst><p:sldSz cx="9144000" cy="6858000"/></p:presentation>`},
		struct{ name, body string }{"ppt/_rels/presentation.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + rels.String() + `</Relationships>`})
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, p := range parts {
		f, err := w.Create(p.name)
		if err == nil {
			_, err = f.Write([]byte(p.body))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
