package htmlview

import (
	"image/color"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/onerender"
)

func TestABackgroundAttributeDrawsItsPictureUnderTheAuthorsStyle(t *testing.T) {
	picture := map[string][]byte{"cid:0": bluePNG(t, 10, 10)}
	for name, c := range map[string]struct {
		html string
		want color.RGBA
	}{
		"a table":             {`<table cellspacing=0 background="cid:0"><tr><td width=40 height=40></table>`, blue},
		"a row":               {`<table cellspacing=0><tr background="cid:0"><td width=40 height=40></table>`, blue},
		"a cell":              {`<table cellspacing=0><tr><td background="cid:0" width=40 height=40></table>`, blue},
		"over a ground":       {`<table cellspacing=0><tr><td background="cid:0" bgcolor=red width=40 height=40></table>`, blue},
		"a style without one": {`<table cellspacing=0><tr><td background="cid:0" style="background:red" width=40 height=40></table>`, red},
	} {
		d := prepare(t, `<body style="margin:0">`+c.html, picture, oneToOne)
		if got := pixel(t, d, 35, 35); got != c.want {
			t.Errorf("%s draws %v, want %v", name, got, c.want)
		}
	}
}

func TestATableWithABorderColorHasPlainLinesOfIt(t *testing.T) {
	const cell = `style="padding:0" width=20 height=20`
	d := prepare(t, `<body style="margin:0"><table border=4 cellspacing=2 bordercolor=red><tr><td `+cell+`><td `+cell+`></table>`+
		`<table border=4 cellspacing=2 style="color:lime"><tr><td `+cell+`></table>`, nil, oneToOne)
	for name, at := range map[string][2]int{
		"the table's left side":   {1, 10},
		"the first cell's side":   {6, 15},
		"the first cell's bottom": {15, 27},
		"the second cell's side":  {30, 15},
		"the table's bottom":      {15, 32},
	} {
		if got := pixel(t, d, at[0], at[1]); got != red {
			t.Errorf("%s is %v, want red", name, got)
		}
	}
	lit, shadow := pixel(t, d, 1, 44), pixel(t, d, 15, 34+30)
	if want := (color.RGBA{G: 0xff, A: 0xff}); lit != want || shadow.G >= lit.G || shadow.R != 0 {
		t.Errorf("a table without a bordercolor has a border of %v and %v, want its text's colour and a darker one", lit, shadow)
	}
}

func TestACellDrawsItsOwnTablesBorderNotThatOfALikeCell(t *testing.T) {
	table := func(attrs, id string) string {
		return `<table border=1 cellspacing=0 ` + attrs + `><tr><td id=` + id + ` width=20 height=20></table>`
	}
	d := prepare(t, table("", "grey")+table("bordercolor=black", "black"), nil, oneToOne)
	style := func(id string) onerender.BorderStyle {
		return d.page.Tree().Style(elementByID(t, d, id)).BorderStyle[onerender.EdgeLeft]
	}
	if grey, black := style("grey"), style("black"); grey != onerender.BorderInset || black != onerender.BorderSolid {
		t.Errorf("the cells' left borders are %v and %v, want an inset one and a plain one", grey, black)
	}
}

func TestARuleIsABarOfItsColourAndItsSize(t *testing.T) {
	for attrs, want := range map[string]struct {
		height float64
		ink    color.RGBA
	}{
		`color=red size=6`: {6, red},
		`color=red size=1`: {1, red},
		`color=red`:        {2, red},
		`noshade size=6`:   {6, color.RGBA{R: 128, G: 128, B: 128, A: 255}},
		`color=red size=1 style="border-width:2px"`: {4, red},
	} {
		d := prepare(t, `<body style="margin:0;background:white"><style>hr{margin:0}</style><hr id=rule `+attrs+`>`, nil, oneToOne)
		if got := boxOf(t, d, "rule").H; got != want.height {
			t.Errorf("<hr %s> is %v tall, want %v", attrs, got, want.height)
		}
		for y := range int(want.height) {
			if got := pixel(t, d, 50, y); got != want.ink {
				t.Errorf("<hr %s> is %v in row %d, want %v", attrs, got, y, want.ink)
			}
		}
	}
}
