package preview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/thumbnail"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/livedb"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/mail/bodyview"
	"github.com/stubbedev/lys/ui/media"
)

// What a preview reads: a text file's first TextBytes, a folder's
// first folderWalkEntries entries counting down its tree, read
// folderReadBatch at a time.
const (
	TextBytes         = 64 << 10
	folderWalkEntries = 100_000
	folderReadBatch   = 256
)

// PictureBudget is the bytes of decoded pixels a host's previews hold
// by default: one 64-megapixel picture.
const PictureBudget = 256 << 20

// Pictures holds the pictures previews decode: their pixels, a JPEG's
// off the Go heap, within one budget of bytes until the view showing
// them lets them go. A picture past the whole budget is not decoded.
// The tiles a message file is drawn in are held off the Go heap here
// too, outside the budget, until the view lets the message go.
type Pictures struct {
	mem    memory.Shared
	budget *thumbnail.Budget
}

// NewPictures holds pictures within total bytes.
func NewPictures(total int64) *Pictures {
	return &Pictures{budget: thumbnail.NewBudget(total)}
}

// Held is the bytes of the pictures shown or decoding.
func (p *Pictures) Held() int64 { return p.budget.Held() }

// Sources are what loading reads files through: the MIME database
// that types them, the thumbnailer that makes a document's thumbnail
// (nil makes none, so such a file shows its icon), the fonts a message
// file is laid out with (nil lays none out, so it shows its thumbnail),
// the pictures' budget, what opens a document whole for a request for
// its pages and a font for its specimen, in the helper (nil opens none,
// so a document shows its thumbnail and a font its icon), and what
// makes a file or folder on a network location readable (nil reads
// none, so such a file is Unreadable), and what gives the bytes of a
// picture in a message by an address of the program's own, ErrNoPicture
// for any other (nil knows none).
type Sources struct {
	MIME       *mime.Database
	Thumbnails *thumbnail.Thumbnailer
	Fonts      *htmlview.Fonts
	Pictures   *Pictures
	Documents  func(doc dochelper.Opening) *dochelper.Client
	Remote     func(ctx context.Context, loc string) (Fetched, error)
	Own        func(ctx context.Context, address string) ([]byte, error)
}

// errNoRemote is a file on a network location loaded with nothing to
// reach it through.
var errNoRemote = errors.New("preview: no network location is reached")

// Request is a file to load, or a picture held in memory (Memory, when
// Path is ""), the box in pixels a thumbnail is made to fit, whether a
// document loads its pages rather than its thumbnail, which page (from
// zero) of a picture of several pages, a TIFF's or an MPO's, loads, the
// view a 3D model is drawn in, and how a message file is laid out, the
// zero MessageLayout for a view at no scale, which shows its thumbnail.
type Request struct {
	Path    string
	Memory  *Memory
	Fit     image.Point
	Pages   bool
	Page    int
	View    dochelper.ModelView
	Message MessageLayout
}

// Fetched is a file or a folder on a network location made readable:
// a file's local copy, or what a folder's listing found.
type Fetched struct {
	Local  string
	Listed *Listed
}

// Listed is what a listing of a folder found: its items, the bytes of
// the files among them, whether it holds folders whose bytes are not
// counted, and when it was modified.
type Listed struct {
	Items    int
	Bytes    int64
	Partial  bool
	Modified time.Time
}

// Info is what is known of a file besides its contents: its MIME type
// and the type's description ("" when the database has none), whether
// it is a folder, its size and when it was modified.
type Info struct {
	Type        string
	Description string
	Dir         bool
	Size        int64
	Modified    time.Time
}

// Failure is why a file shows a message in place of its contents.
type Failure uint8

// The failures: a file that cannot be read, one that does not decode,
// a picture past the budget, a video in a format or codec lys does not
// play, a file of sound alone that fails as it plays, and a 3D model
// past what lys-docthumb draws.
const (
	Unreadable Failure = iota + 1
	Undecodable
	TooLarge
	Unsupported
	Unplayable
	ModelTooLarge
)

// Content is a loaded preview of one file: its Info and what it shows
// as, by its renderer (an archive's item count and size in folder), for
// a document shown as its thumbnail or icon, why its pages are not
// (docErr), and for a picture, the pages its file holds (pages, 0 for a
// file whose pages are not counted) and why those past them do not
// show (pagesErr), for a 3D model's drawing, the model it is of, and
// for a message, the document it is laid out as. A
// view frees what it holds once nothing shows it (discard).
type Content struct {
	info     Info
	renderer Renderer
	picture  picture
	text     textHead
	markdown mdHead
	table    table
	video    media.Source
	folder   folderStats
	document document
	failure  Failure
	err      error
	docErr   error
	pages    int
	pagesErr error
	model    *shownModel
	message  bodyview.Message
}

// Renderer is what the content shows as.
func (c Content) Renderer() Renderer { return c.renderer }

// textHead is a text file as far as a preview reads it, its first
// TextBytes, and whether the file goes on past them.
type textHead struct {
	body string
	more bool
}

// picture is a decoded image, stored in its file's orientation, and the
// source's pixel size as shown (zero for a thumbnail, whose source size
// is not known); free lets its pixels and budget go. refine is, for a
// stand-in, the picture itself decoding.
type picture struct {
	img    image.Image
	orient exif.Orientation
	size   image.Point
	free   func()
	refine *refinement
}

// refinement is the picture a stand-in stands for: decode decodes it
// off the loop, stored is its stored size, and full, once decode gave
// it, is freed with the content, or at once when the content went
// first.
type refinement struct {
	decode func() (imagedecode.Decoded, error)
	stored image.Point
	mu     sync.Mutex
	full   imagedecode.Decoded
	gone   bool
}

// land keeps full, the picture decode gave, false when the content went
// first and full was freed instead.
func (r *refinement) land(full imagedecode.Decoded) bool {
	r.mu.Lock()
	gone := r.gone
	if !gone {
		r.full = full
	}
	r.mu.Unlock()
	if gone {
		if err := full.Free(); err != nil {
			log.Printf("preview: freeing a picture its preview let go of: %v", err)
		}
	}
	return !gone
}

// release frees the picture decode gave, and anything it gives later.
func (r *refinement) release() error {
	r.mu.Lock()
	r.gone = true
	full := r.full
	r.full = imagedecode.Decoded{}
	r.mu.Unlock()
	return full.Free()
}

// folderStats is a folder's count of items and the bytes of the
// regular files under it; a more flag says the walk stopped short (at
// its cap, or at a subfolder it could not read), so the number is a
// floor.
type folderStats struct {
	items     int
	itemsMore bool
	bytes     int64
	bytesMore bool
}

func failed(info Info, f Failure, err error) Content {
	return Content{info: info, renderer: Failed, failure: f, err: err}
}

// Load finds out what to show of a file, off the UI loop, and gives up
// with a Failed content once ctx is done. A folder counts what it
// holds; a picture decodes whole within the budget, an SVG drawing
// drawn to fill the request's box; a video opens its demuxer; text
// reads its first TextBytes, Markdown laid out, a CSV or TSV table read
// into rows and JSON indented; an archive lists its entries. A drawing
// or table that does not read shows as its text. A video without a
// picture, text that does not read as text, an archive that does not
// read, a font file that does not begin as one, and every other type
// show their thumbnail fitted into the request's box, else their icon.
// A picture held in memory decodes as a picture file does. A 3D model
// shows as the picture lys-docthumb draws of it. A document
// asked for its pages, and a font for its specimen, opens through the
// helper, which parses it, falling back to its thumbnail, else its
// icon, with why. A file on a network location loads as its fetched
// copy, and one that cannot be fetched is Unreadable; a folder there
// shows what its listing found.
func Load(ctx context.Context, src Sources, req Request) Content {
	if req.Memory != nil {
		return loadMemory(ctx, src, *req.Memory, req.Page)
	}
	if vfs.IsRemote(req.Path) {
		got, err := fetch(ctx, src, req.Path)
		switch {
		case err != nil:
			return failed(Info{Type: src.MIME.TypeByName(req.Path)}, Unreadable, err)
		case got.Listed != nil:
			l := got.Listed
			info := Info{Type: mediatype.Directory, Description: src.MIME.Comment(mediatype.Directory), Dir: true, Modified: l.Modified}
			return Content{info: info, renderer: Folder, folder: folderStats{items: l.Items, bytes: l.Bytes, bytesMore: l.Partial}}
		}
		req.Path = got.Local
	}
	info, err := stat(src.MIME, req.Path)
	if err != nil {
		return failed(info, Unreadable, err)
	}
	if dochelper.PictureFile(req.Path, info.Type) {
		return loadConfined(ctx, src, shownFile{path: req.Path, info: info}, exif.TopLeft)
	}
	if dochelper.ModelFile(src.MIME, req.Path, info.Type) {
		return loadModel(ctx, src, shownFile{path: req.Path, info: info}, req.View)
	}
	if req.Pages && src.Documents != nil && dochelper.ServesFile(src.MIME, req.Path, info.Type) {
		return loadPages(ctx, src, req, info, Document)
	}
	return presentationOf(RendererFor(src.MIME, info.Type)).load(ctx, src, req, info)
}

func loadFolder(ctx context.Context, _ Sources, req Request, info Info) Content {
	stats, err := walkFolder(ctx, req.Path, folderWalkEntries)
	if err != nil {
		return failed(info, Unreadable, err)
	}
	return Content{info: info, renderer: Folder, folder: stats}
}

func loadImage(ctx context.Context, src Sources, req Request, info Info) Content {
	if thumbnail.IsConfined(src.MIME, info.Type) {
		return loadConfined(ctx, src, shownFile{path: req.Path, info: info}, exif.TopLeft)
	}
	if !src.MIME.IsA(info.Type, mediatype.SVG) {
		return loadPictureFile(ctx, src, req, info)
	}
	if c, ok := loadSVG(ctx, src.Pictures, req, info); ok {
		return c
	}
	return loadTextOr(ctx, src, req, info)
}

func loadVideoOr(ctx context.Context, src Sources, req Request, info Info) Content {
	if c, ok := loadVideo(req.Path, info); ok {
		return c
	}
	return loadOwnThumbnail(ctx, src, req, info)
}

func loadMarkdownOr(ctx context.Context, src Sources, req Request, info Info) Content {
	if c, ok := loadMarkdown(ctx, src, req.Path, info); ok {
		return c
	}
	return loadOwnThumbnail(ctx, src, req, info)
}

func loadTableOr(ctx context.Context, src Sources, req Request, info Info) Content {
	if c, ok := loadTable(src.MIME, req.Path, info); ok {
		return c
	}
	return loadTextOr(ctx, src, req, info)
}

func loadArchiveOf(ctx context.Context, _ Sources, req Request, info Info) Content {
	return loadArchive(ctx, req.Path, info)
}

func loadFontOr(ctx context.Context, src Sources, req Request, info Info) Content {
	if src.Documents != nil && dochelper.FontFile(req.Path) {
		return loadPages(ctx, src, req, info, Font)
	}
	return loadOwnThumbnail(ctx, src, req, info)
}

// loadOwnThumbnail is the file's thumbnail, else its icon.
func loadOwnThumbnail(ctx context.Context, src Sources, req Request, info Info) Content {
	return loadThumbnail(ctx, src.Thumbnails, req, info)
}

// loadTextOr is the file as text, JSON indented, else its thumbnail,
// else its icon.
func loadTextOr(ctx context.Context, src Sources, req Request, info Info) Content {
	if c, ok := loadText(src.MIME, req.Path, info); ok {
		return c
	}
	return loadThumbnail(ctx, src.Thumbnails, req, info)
}

// fetch makes the file or folder at the network location loc readable
// through src.
func fetch(ctx context.Context, src Sources, loc string) (Fetched, error) {
	if src.Remote == nil {
		return Fetched{}, fmt.Errorf("preview %s: %w", loc, errNoRemote)
	}
	return src.Remote(ctx, loc)
}

func isDocument(db *mime.Database, mimeType string) bool { return dochelper.Reads(db, mimeType) }

// loadPages opens the document at path, or the font whose specimen it
// shows, through the helper, showing its pages as r, and reads what it
// says of itself. One that does not open shows its thumbnail, else its
// icon, saying why; the helper it started is closed.
func loadPages(ctx context.Context, src Sources, req Request, info Info, r Renderer) Content {
	client := src.Documents(dochelper.Opening{Path: req.Path})
	pages, err := client.Info()
	if err == nil && ctx.Err() == nil {
		return Content{info: info, renderer: r, document: document{client: client, info: pages}}
	}
	if cerr := client.Close(); cerr != nil {
		log.Printf("preview: closing %s: %v", req.Path, cerr)
	}
	if err == nil {
		return failed(info, Unreadable, ctx.Err())
	}
	c := loadThumbnail(ctx, src.Thumbnails, req, info)
	c.docErr = fmt.Errorf("preview: reading %s: %w", req.Path, err)
	return c
}

// stat is what the file is: its type by name and contents, a folder's
// inode/directory.
func stat(db *mime.Database, path string) (Info, error) {
	st, err := os.Stat(path)
	if err != nil {
		return Info{Type: db.TypeByName(path)}, err
	}
	info := Info{Dir: st.IsDir(), Size: st.Size(), Modified: st.ModTime()}
	if info.Type, err = db.TypeOfFile(path); err != nil {
		return info, err
	}
	info.Description = db.Comment(info.Type)
	return info, nil
}

// loadVideo opens the video or sound at path: a YUV4MPEG2 stream
// decoded on the CPU, or a file demuxed for the GPU to decode its video
// and Go its sound. A video lys cannot open is Unsupported; a sound file
// in a container lys reads that is damaged or in a codec it does not
// decode is Undecodable, and one in any other container is not one
// (false).
func loadVideo(path string, info Info) (Content, bool) {
	src, err := media.OpenFile(path)
	switch {
	case err == nil:
		return Content{info: info, renderer: Video, video: src}, true
	case mediatype.IsVideo(info.Type):
		return failed(info, Unsupported, err), true
	case errors.Is(err, demux.ErrUnknownFormat):
		return Content{}, false
	}
	return failed(info, Undecodable, err), true
}

// loadText reads the first TextBytes of path as text, a whole JSON
// file indented, false when they do not read as text.
func loadText(db *mime.Database, path string, info Info) (Content, bool) {
	text, cut, ok, err := readText(path, info)
	switch {
	case err != nil:
		return failed(info, Unreadable, err), true
	case !ok:
		return Content{}, false
	}
	if !cut && db.IsA(info.Type, mediatype.JSON) {
		if formatted, ok := formatJSON(text); ok {
			text = formatted
		}
	}
	return Content{info: info, renderer: Text, text: textHead{body: text, more: cut}}, true
}

// readHead reads the first n bytes of path, and no more.
func readHead(path string, n int) ([]byte, error) {
	f, err := livedb.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, n)
	read, err := io.ReadFull(f, buf)
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		err = nil
	}
	if err != nil {
		return nil, fmt.Errorf("preview: reading %s: %w", path, err)
	}
	return buf[:read], nil
}

// textOf is data as text when it reads as text: something, no NUL, and
// valid UTF-8 but for a character cut at the end of what was read.
func textOf(data []byte, cut bool) (string, bool) {
	if len(data) == 0 || bytes.IndexByte(data, 0) >= 0 {
		return "", false
	}
	if cut {
		for range utf8.UTFMax {
			if utf8.Valid(data) {
				break
			}
			data = data[:len(data)-1]
		}
	}
	if !utf8.Valid(data) {
		return "", false
	}
	return string(data), true
}

// loadThumbnail is the file's thumbnail fitted into the request's box,
// else its icon: there is no thumbnailer, nothing makes one, or the
// source is past what is thumbnailed.
func loadThumbnail(ctx context.Context, th *thumbnail.Thumbnailer, req Request, info Info) Content {
	if th == nil {
		return Content{info: info, renderer: Icon}
	}
	raster, err := th.Fit(ctx, req.Path, info.Type, req.Fit)
	switch {
	case errors.Is(err, thumbnail.ErrNone), errors.Is(err, thumbnail.ErrTooLarge):
		return Content{info: info, renderer: Icon}
	case err != nil:
		return failed(info, Undecodable, err)
	}
	free := func() {
		if err := th.Free(raster); err != nil {
			log.Printf("preview: freeing the thumbnail of %s: %v", req.Path, err)
		}
	}
	return Content{info: info, renderer: Thumbnail, picture: picture{img: raster.Image, orient: exif.TopLeft, free: free}}
}

// walkFolder counts dir's items and the bytes of the regular files
// under it, breadth first, so the items are counted before anything
// below them, stopping at limit entries and once ctx is done. Links are
// not followed. A subfolder that cannot be read makes the bytes a
// floor; dir itself not reading is the error.
func walkFolder(ctx context.Context, dir string, limit int) (folderStats, error) {
	w := folderWalk{ctx: ctx, limit: limit, queue: []string{dir}}
	for top := true; len(w.queue) > 0 && !w.stopped; top = false {
		d := w.queue[0]
		w.queue = w.queue[1:]
		err := w.read(d, top)
		if err == nil {
			continue
		}
		if top || ctx.Err() != nil {
			return w.stats, err
		}
		w.stats.bytesMore = true
	}
	return w.stats, nil
}

// folderWalk is a walk under way: what it found, the folders it has
// still to read, and the entries it has seen against its limit.
type folderWalk struct {
	ctx     context.Context
	limit   int
	seen    int
	stopped bool
	queue   []string
	stats   folderStats
}

// read reads the folder d, top when it is the folder walked, queuing
// its subfolders.
func (w *folderWalk) read(d string, top bool) error {
	f, err := os.Open(d) //nolint:gosec // a folder being previewed
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	for {
		entries, err := f.ReadDir(folderReadBatch)
		for _, e := range entries {
			if err := w.ctx.Err(); err != nil {
				return err
			}
			if w.seen == w.limit {
				w.stats.itemsMore = w.stats.itemsMore || top
				w.stats.bytesMore, w.stopped = true, true
				return nil
			}
			w.seen++
			if top {
				w.stats.items++
			}
			w.count(d, e)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("preview: reading %s: %w", d, err)
		}
	}
}

// count adds the entry e of the folder d: a subfolder to read, a
// regular file's bytes.
func (w *folderWalk) count(d string, e fs.DirEntry) {
	switch {
	case e.IsDir():
		w.queue = append(w.queue, filepath.Join(d, e.Name()))
	case e.Type().IsRegular():
		fi, err := e.Info()
		if err != nil {
			w.stats.bytesMore = true
			return
		}
		w.stats.bytes += fi.Size()
	}
}
