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
	"testing"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/docrender"
)

// RunIfServing serves documents and exits when the test binary was
// started as lys-docthumb's serving command (Installed's); TestMain
// calls it first. Any other start returns at once. It does not hold
// itself to the serving memory: a test binary is built with the Green
// Tea collector, in which dochelper's Memory.Limit fails with
// ErrGreenTea, so that a document past that memory is told as
// ErrTooLarge only by lys-docthumb's own tests, which build it as it
// ships.
func RunIfServing() {
	if filepath.Base(os.Args[0]) != dochelper.Program {
		return
	}
	_, ok, err := dochelper.ParseServing(os.Args[1:])
	if !ok {
		return
	}
	if err == nil {
		err = dochelper.Serve(os.Stdin, os.Stdout, &docrender.Reader{})
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(dochelper.ExitCode(err))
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
