package richtext

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func mustPicture(t *testing.T, id, name string) Picture {
	t.Helper()
	p, err := NewPicture(id, name)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAPictureIsNamedByAContentIDACidURLNamesAsItIs(t *testing.T) {
	p := mustPicture(t, "1.a$b@lys.example", " the\tcat\n.png ")
	if p.ID() != "1.a$b@lys.example" || p.Name() != "the cat .png" || p.URL() != "cid:1.a$b@lys.example" {
		t.Errorf("the picture is %q named %q at %q", p.ID(), p.Name(), p.URL())
	}
	if p := mustPicture(t, "x@y", ""); p.Name() != "x@y" {
		t.Errorf("a picture without a name is named %q, want its id", p.Name())
	}
	for _, id := range []string{"", "a b", "<x@y>", `a"b`, "a%20b", `a\b`, "é@x", "a\x00b"} {
		if p, err := NewPicture(id, "x.png"); !errors.Is(err, ErrPicture) {
			t.Errorf("NewPicture(%q) = %+v, %v; want ErrPicture", id, p, err)
		}
	}
}

func TestAPictureStandsOnALineOfItsOwn(t *testing.T) {
	cat := mustPicture(t, "cat@x", "cat.png")
	d := New(Block{Kind: Bullet, Spans: []Span{plain("before"), {Picture: cat}, plain("after")}})
	if d.Len() != 3 {
		t.Fatalf("text around a picture makes %d blocks, want 3: %q", d.Len(), d.Text())
	}
	if b := d.Block(0); b.Kind != Bullet || b.Text() != "before" {
		t.Errorf("before the picture is %+v", b)
	}
	if p, ok := d.Block(1).Picture(); !ok || p != cat || d.Block(1).Kind != Paragraph || d.Block(1).Len() != 1 {
		t.Errorf("the picture's block is %+v, want a paragraph of the one picture", d.Block(1))
	}
	if b := d.Block(2); b.Kind != Bullet || b.Text() != "after" {
		t.Errorf("after the picture is %+v", b)
	}
	if _, ok := d.Block(0).Picture(); ok {
		t.Error("a block of text reads as a picture")
	}
	if got := d.Pictures(); !slices.Equal(got, []Picture{cat}) {
		t.Errorf("the pictures are %+v", got)
	}
}

func TestTypingBesideAPictureStartsALineAndThePictureDeletesAsOne(t *testing.T) {
	cat := mustPicture(t, "cat@x", "cat.png")
	d, at := FromPlain("abcd").InsertPicture(Pos{Offset: 2}, Pos{Offset: 2}, cat)
	if d.Text() != "ab\n￼\ncd" || at != (Pos{Block: 1, Offset: 1}) {
		t.Fatalf("a picture put in a line reads %q, caret %+v", d.Text(), at)
	}
	typed, at := d.InsertText(at, at, "x", Style{})
	if typed.Text() != "ab\n￼\nx\ncd" || at != (Pos{Block: 2, Offset: 1}) {
		t.Errorf("typing after the picture reads %q, caret %+v", typed.Text(), at)
	}
	typed, at = d.InsertText(Pos{Block: 1}, Pos{Block: 1}, "y", Style{})
	if typed.Text() != "ab\ny\n￼\ncd" || at != (Pos{Block: 1, Offset: 1}) {
		t.Errorf("typing before the picture reads %q, caret %+v", typed.Text(), at)
	}
	broken, at := d.Break(Pos{Block: 1, Offset: 1}, Pos{Block: 1, Offset: 1}, Style{})
	if broken.Text() != "ab\n￼\n\ncd" || at != (Pos{Block: 2}) {
		t.Errorf("a line break after the picture reads %q, caret %+v", broken.Text(), at)
	}
	gone, at := d.Delete(Pos{Block: 1}, Pos{Block: 1, Offset: 1})
	if gone.Text() != "ab\n\ncd" || len(gone.Pictures()) != 0 || at != (Pos{Block: 1}) {
		t.Errorf("the picture deleted reads %q with pictures %+v, caret %+v", gone.Text(), gone.Pictures(), at)
	}
	if joined, _ := d.Delete(Pos{Offset: 2}, Pos{Block: 1}); !joined.Equal(d) {
		t.Errorf("joining a line onto a picture reads %q, want the picture kept on its line", joined.Text())
	}
}

func TestStylesAndKindsPassOverAPicture(t *testing.T) {
	cat := mustPicture(t, "cat@x", "cat.png")
	d := New(Block{Spans: []Span{plain("ab")}}, PictureBlock(cat))
	all := Pos{Block: 1, Offset: 1}
	bold := d.ToggleMarks(Pos{}, all, Bold)
	if got := bold.MarksIn(Pos{}, all); got != Bold {
		t.Errorf("bold over text and a picture holds %v, want bold", got)
	}
	if b := bold.Block(1); b.Spans[0].Style != (Style{}) {
		t.Errorf("the picture took the style %+v", b.Spans[0].Style)
	}
	if got := d.MarksIn(Pos{Block: 1}, all); got != 0 {
		t.Errorf("a picture alone holds the marks %v", got)
	}
	listed := d.SetKind(Pos{}, all, Bullet)
	if listed.Block(0).Kind != Bullet || listed.Block(1).Kind != Paragraph {
		t.Errorf("a list over text and a picture made kinds %v and %v", listed.Block(0).Kind, listed.Block(1).Kind)
	}
}

func TestAPictureWritesAsACidImageReadsBackAndPlainNamesIt(t *testing.T) {
	cat := mustPicture(t, "cat&1@x", `a "cat".png`)
	d := New(Block{Spans: []Span{plain("Look:")}}, PictureBlock(cat), Block{Kind: Bullet, Spans: []Span{plain("ok")}})
	html := d.HTML()
	if !strings.Contains(html, `<div><img src="cid:cat&amp;1@x" alt="a &#34;cat&#34;.png" style="max-width:100%"></div>`) {
		t.Errorf("the HTML is %s", html)
	}
	back, err := ParseHTML(html)
	if err != nil {
		t.Fatal(err)
	}
	if !back.Equal(d) {
		t.Errorf("the HTML reads back as %q, want %q", back.Text(), d.Text())
	}
	if got, want := d.Plain(), "Look:\n[picture: a \"cat\".png]\n- ok"; got != want {
		t.Errorf("the plain text is %q, want %q", got, want)
	}
	if got := d.Slice(Pos{Block: 1}, Pos{Block: 1, Offset: 1}).Plain(); got != "[picture: a \"cat\".png]" {
		t.Errorf("the picture copied is %q", got)
	}
	if !New(PictureBlock(cat)).Formatted() {
		t.Error("a document of a picture reads as plain text")
	}
}

func TestHTMLReadsOnlyPicturesNamedByACidURL(t *testing.T) {
	d, err := ParseHTML(`<div>a <img src="CID:x%40y" alt="x">b</div><img src="https://example.org/t.png"><img src="data:image/png;base64,AA=="><img src="cid:bad%20id"><img src="cid:">`)
	if err != nil {
		t.Fatal(err)
	}
	got := d.Pictures()
	if len(got) != 1 || got[0].ID() != "x@y" || got[0].Name() != "x" {
		t.Fatalf("the pictures read are %+v, want the one named by cid:x@y", got)
	}
	if d.Text() != "a\n￼\nb" {
		t.Errorf("the text reads %q", d.Text())
	}
}

func TestWithPicturesPutsOthersInTheirPlace(t *testing.T) {
	cat, dog := mustPicture(t, "cat@x", "cat"), mustPicture(t, "dog@x", "dog")
	d := New(PictureBlock(cat), Block{Spans: []Span{plain("x")}}, PictureBlock(cat))
	got := d.WithPictures(func(p Picture) Picture {
		if p != cat {
			t.Errorf("asked for %+v", p)
		}
		return dog
	})
	if !slices.Equal(got.Pictures(), []Picture{dog, dog}) || got.Text() != d.Text() {
		t.Errorf("the document reads %q with %+v", got.Text(), got.Pictures())
	}
	if !slices.Equal(d.Pictures(), []Picture{cat, cat}) {
		t.Errorf("the document it was made from has %+v", d.Pictures())
	}
}

func TestWithoutPicturesDropsTheirLines(t *testing.T) {
	cat, dog := mustPicture(t, "cat@x", "cat"), mustPicture(t, "dog@x", "dog")
	d := New(PictureBlock(cat), Block{Spans: []Span{plain("x")}}, PictureBlock(dog))
	kept := d.WithoutPictures(func(p Picture) bool { return p == cat })
	if !slices.Equal(kept.Pictures(), []Picture{dog}) || kept.Text() != "x\n￼" {
		t.Errorf("without the cat the document reads %q with %+v", kept.Text(), kept.Pictures())
	}
	if none := New(PictureBlock(cat)).WithoutPictures(func(Picture) bool { return true }); none.Len() != 1 || none.Text() != "" {
		t.Errorf("a document of one picture dropped reads %q in %d blocks", none.Text(), none.Len())
	}
}
