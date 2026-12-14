package preview

import (
	"context"
	"fmt"
	"image"

	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/desktop/thumbnail"
)

// presentation is how a view shows content of one renderer. name names
// the renderer, "" for a value no renderer has; load loads a file its type gives the renderer, off the
// loop, by default as its thumbnail; land shows
// content that landed, false when it finishes the landing itself; refit
// fits what shows into new boxes; size is its own size, zero for none;
// fitted is the size a shape of it takes fitted into a box at most page
// wide; page scrolls it a page, nil for content that does not scroll;
// detail is the line under its name; paged says it shows pages, a
// document's or a font's specimen.
type presentation struct {
	name   string
	load   func(ctx context.Context, src Sources, req Request, info Info) Content
	land   func(v *View, c Content, name string) bool
	refit  func(v *View)
	size   func(v *View) image.Point
	fitted func(size, box image.Point, page int) (image.Point, bool)
	page   func(v *View, delta int) bool
	detail func(name string, c Content) string
	paged  bool
}

// presentationOf is how a view shows content of r.
func presentationOf(r Renderer) presentation {
	p := presentation{
		load: loadOwnThumbnail,
		land: func(_ *View, c Content, _ string) bool {
			panic(fmt.Sprintf("preview: a load landed as %v", c.renderer))
		},
		refit:  func(*View) {},
		size:   func(*View) image.Point { return image.Point{} },
		fitted: func(image.Point, image.Point, int) (image.Point, bool) { return image.Point{}, true },
		detail: plainDetail,
	}
	switch r {
	case Empty:
		p.name = "empty"
	case Loading:
		p.name = "loading"
		p.refit = func(v *View) { v.load(v.path, v.memory, v.name.Text()) }
		p.fitted = func(image.Point, image.Point, int) (image.Point, bool) { return image.Point{}, false }
	case Image:
		p.name, p.load = "image", loadImage
		p.land, p.refit, p.size, p.fitted = landPicture, (*View).fitPicture, pictureSize, fittedOwnSize
	case Thumbnail:
		p.name = "thumbnail"
		p.land, p.refit, p.size, p.fitted = landPicture, (*View).fitPicture, pictureSize, fittedOwnSize
	case Video:
		p.name, p.load = "video", loadVideoOr
		p.land, p.refit, p.size, p.fitted = landVideo, (*View).fitVideo, videoSize, fittedOwnSize
	case Text:
		p.name, p.load = "text", loadTextOr
		p.land, p.refit, p.fitted, p.page = landText, refitCode, fittedPageWide, pageCode
	case Markdown:
		p.name, p.load = "markdown", loadMarkdownOr
		p.land, p.refit, p.fitted, p.page = landMarkdown, refitMarkdown, fittedPageWide, pageMarkdown
	case Table:
		p.name, p.load = "table", loadTableOr
		p.land, p.refit, p.fitted, p.detail = landTable, refitTable, fittedPageWide, tableDetail
	case Archive:
		p.name, p.load = "archive", loadArchiveOf
		p.land, p.refit, p.fitted, p.detail = landArchive, refitTable, fittedPageWide, archiveDetail
	case Document:
		p.name = "document"
		p.land, p.refit, p.fitted, p.paged = landPages, (*View).refitPages, fittedPageWide, true
	case Font:
		p.name, p.load = "font", loadFontOr
		p.land, p.refit, p.fitted, p.paged = landPages, (*View).refitPages, fittedPageWide, true
	case Message:
		p.name, p.load = "message", loadMessageOr
		p.land, p.refit, p.fitted, p.page = landMessage, refitMessage, fittedPageWide, pageMessage
	case Folder:
		p.name, p.load = "folder", loadFolder
		p.land, p.detail = landFolder, folderDetail
	case Icon:
		p.name = "icon"
		p.land = landIcon
	case Failed:
		p.name = "failed"
		p.land = landFailed
	}
	return p
}

func landPicture(v *View, c Content, _ string) bool {
	if r := c.picture.refine; r != nil {
		v.picture.SetStandIn(c.picture.img, r.stored, c.picture.orient)
		v.refine(r)
	} else {
		v.picture.SetImage(c.picture.img, c.picture.orient)
	}
	if c.model != nil {
		v.startRotation(c)
	}
	v.fitPicture()
	return true
}

func landVideo(v *View, c Content, name string) bool {
	v.playVideo(c, name)
	v.rendered()
	return false
}

func landText(v *View, c Content, name string) bool {
	if v.code.Text() != c.text.body || v.code.Name() != name {
		v.code.SetText(c.text.body, name)
	}
	v.code.SetMore(cutNote(c.text.more))
	v.fit(v.code, v.boxes.text)
	return true
}

func landMarkdown(v *View, c Content, _ string) bool {
	v.showDocument(v.markdown, c.markdown.doc)
	return true
}

// landTable shows a table, no column expanding; landArchive an
// archive's files, its first column expanding.
func landTable(v *View, c Content, _ string) bool   { return v.showTable(c, -1) }
func landArchive(v *View, c Content, _ string) bool { return v.showTable(c, 0) }

func (v *View) showTable(c Content, expand int) bool {
	v.table = newTable(v.cfg.Font, smallPx(), c.table, expand)
	v.fit(v.table, v.boxes.text)
	return true
}

func landPages(v *View, c Content, _ string) bool {
	v.pages.show(c.document, v.boxes.image)
	v.fit(v.pages.root, v.pagesSize())
	return true
}

func landFolder(v *View, _ Content, _ string) bool {
	v.showIcon(folderIcon)
	return true
}

func landIcon(v *View, c Content, _ string) bool {
	v.showIcon(v.iconOf(c.info))
	return true
}

func landFailed(v *View, c Content, _ string) bool {
	v.fail(c.failure, c.err)
	v.notePages()
	return true
}

// refitCode, refitMarkdown and refitTable fit what fills the Text box
// into it, the Markdown view's width following the box.
func refitCode(v *View)     { v.refitText(v.code) }
func refitMarkdown(v *View) { v.refitText(v.markdown.Widget()) }
func refitTable(v *View)    { v.refitText(v.table) }

func (v *View) refitText(textual widget.Widget) {
	v.markdown.SetNaturalWidth(v.boxes.text.X)
	v.fit(textual, v.boxes.text)
}

// refitPages fits the pages into the Image box, loading a reflowed
// document again for a box of another width, laid out at that width.
func (v *View) refitPages() {
	if d := v.pages.doc; d.reflowed() && d.column != v.request().Column {
		v.load(v.path, v.memory, v.name.Text())
		return
	}
	v.pages.fit(v.boxes.image)
	v.fit(v.pages.root, v.pagesSize())
}

func pictureSize(v *View) image.Point {
	size := v.shown.picture.img.Bounds().Size()
	if r := v.shown.picture.refine; r != nil {
		size = r.stored
	}
	w, h := v.shown.picture.orient.Size(size.X, size.Y)
	return image.Pt(w, h)
}

func videoSize(v *View) image.Point {
	w, h := v.stream.Size()
	return image.Pt(w, h)
}

// fittedOwnSize is a picture's or video's own shape fitted into box,
// false while its size is not known.
func fittedOwnSize(size, box image.Point, _ int) (image.Point, bool) {
	if size.X <= 0 || size.Y <= 0 {
		return image.Point{}, false
	}
	return thumbnail.FitSize(image.Rectangle{Max: size}, box.X, box.Y), true
}

// fittedPageWide is the box at most page wide.
func fittedPageWide(_, box image.Point, page int) (image.Point, bool) {
	return image.Pt(min(box.X, page), box.Y), true
}

func pageCode(v *View, delta int) bool {
	switch {
	case delta < 0:
		return v.code.PageUp()
	case delta > 0:
		return v.code.PageDown()
	}
	return false
}

func pageMarkdown(v *View, delta int) bool {
	switch {
	case delta < 0:
		return v.markdown.PageUp()
	case delta > 0:
		return v.markdown.PageDown()
	}
	return false
}
