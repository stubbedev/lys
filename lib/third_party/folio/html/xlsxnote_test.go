package html

import (
	"strings"
	"testing"
)

// notedWorkbook is a workbook whose sheet has a threaded comment and its
// reply on A1 (with the legacy note Excel writes beside it), a legacy
// note in runs on B2, a note on C2, a cell its part leaves out, and a
// note on no cell at all.
func notedWorkbook(t *testing.T) []byte {
	t.Helper()
	const ws = `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"`
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"xl/workbook.xml":     `<workbook ` + xlsxMain + `><sheets><sheet name="Notes" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rId1" ` + ws + ` Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.microsoft.com/office/2017/10/relationships/person" Target="persons/person.xml"/></Relationships>`,
		"xl/persons/person.xml": `<personList xmlns="http://schemas.microsoft.com/office/spreadsheetml/2018/threadedcomments">` +
			`<person displayName="Bo Berg" id="{P1}"/><person displayName="Cy Cole" id="{P2}"/></personList>`,
		"xl/worksheets/sheet1.xml": `<worksheet ` + xlsxMain + `><sheetData>` +
			`<row r="1"><c r="A1" t="inlineStr"><is><t>Total</t></is></c></row>` +
			`<row r="2"><c r="B2"><v>42</v></c></row></sheetData></worksheet>`,
		"xl/worksheets/_rels/sheet1.xml.rels": `<Relationships ` + relsNS + `>` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/comments" Target="../comments1.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.microsoft.com/office/2017/10/relationships/threadedComment" Target="../threadedComments/threadedComment1.xml"/></Relationships>`,
		"xl/comments1.xml": `<comments ` + xlsxMain + `><authors><author>tc={T1}</author><author>Ana Alm</author></authors><commentList>` +
			`<comment ref="A1" authorId="0"><text><t>[Threaded comment] Your version of Excel allows you to read this threaded comment</t></text></comment>` +
			`<comment ref="B2" authorId="1"><text><r><rPr><b/></rPr><t>Ana Alm:</t></r><r><t xml:space="preserve"> check this</t></r></text></comment>` +
			`<comment ref="C2" authorId="1"><text><t>blank cell</t></text></comment>` +
			`<comment ref="nowhere" authorId="1"><text><t>lost</t></text></comment></commentList></comments>`,
		"xl/threadedComments/threadedComment1.xml": `<ThreadedComments xmlns="http://schemas.microsoft.com/office/spreadsheetml/2018/threadedcomments">` +
			`<threadedComment ref="A1" personId="{P1}" id="{T1}"><text>Is this right?</text></threadedComment>` +
			`<threadedComment ref="A1" personId="{P2}" id="{T2}" parentId="{T1}"><text>Yes &amp; done</text></threadedComment></ThreadedComments>`,
	})
}

// A sheet lists its notes under its table, in the order of their cells,
// each by its cell and every part by its author, a thread's replies
// under it and not the legacy copy of the thread; a cell with a note,
// written in the part or not, carries the note's marker, and a note on
// no cell is none.
func TestASheetListsItsNotesAndMarksTheirCells(t *testing.T) {
	d, err := Load(notedWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	notes := page[strings.Index(page, `<div class="notes">`):]
	want := `<div class="notes"><p id="note-1-0"><b>A1</b> <i>Bo Berg</i>: Is this right?<br/> <i>Cy Cole</i>: Yes &amp; done</p>` +
		`<p id="note-2-1"><b>B2</b> <i>Ana Alm</i>: <span style="font-weight:bold">Ana Alm:</span> check this</p>` +
		`<p id="note-2-2"><b>C2</b> <i>Ana Alm</i>: blank cell</p></div>`
	if !strings.HasPrefix(notes, want) {
		t.Errorf("the notes read\n%s\nwant\n%s", notes, want)
	}
	for _, gone := range []string{"[Threaded comment]", "lost"} {
		if strings.Contains(page, gone) {
			t.Errorf("the page shows %q", gone)
		}
	}
	if n := strings.Count(page, "background-image:url(cell"); n != 3 {
		t.Errorf("%d cells carry a note's marker, want A1, B2 and C2", n)
	}
	pic, err := d.Read(page[strings.Index(page, "url(cell")+4 : strings.Index(page, ".svg)")+4])
	if err != nil || !strings.Contains(string(pic), `fill="`+xlsxNoteColor+`"`) {
		t.Errorf("the marker's picture is %s, %v", pic, err)
	}
	if _, err := d.Page(0); err != nil {
		t.Fatal(err)
	}
}
