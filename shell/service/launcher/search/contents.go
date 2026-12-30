package search

import (
	"context"
	"log"
	"path/filepath"
	"strconv"

	"github.com/stubbedev/lys/lib/textsearch"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/contentindex"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// ContentIndex is the text of the files under the content roots and of
// the screenshots (*contentindex.Index).
type ContentIndex interface {
	Search(ctx context.Context, kind contentindex.Kind, q textsearch.Query, limit int) ([]contentindex.Hit, error)
	Lines(ctx context.Context, id int64, q textsearch.Query) ([]launcher.PreviewLine, error)
}

// contentRows bounds what one content search shows.
const contentRows = 20

// contentMinQuery is the shortest query a content search asks the index
// for: fewer letters match too much of every document to be worth it.
const contentMinQuery = 3

// Contents finds the files, or the screenshots, whose text holds every
// word of the query, from three typed letters, asking the index for
// each query; the pane shows the lines that matched. Its rows act as the
// files source's do.
type Contents struct {
	index ContentIndex
	kind  contentindex.Kind
	files *Files
	spec  Spec
}

// NewFileContents finds the files under the content roots by their
// text, acting on them as files does with cfg.
func NewFileContents(env Env, cfg FilesConfig, index ContentIndex) *Contents {
	return &Contents{index: index, kind: contentindex.Files, files: NewFiles(env, cfg), spec: Spec{Section: SectionContents, MinQuery: contentMinQuery}}
}

// NewScreenshotText finds the screenshots by the text OCR read in them,
// acting on them as files does with cfg.
func NewScreenshotText(env Env, cfg FilesConfig, index ContentIndex) *Contents {
	return &Contents{index: index, kind: contentindex.Shots, files: NewFiles(env, cfg), spec: Spec{Section: SectionScreenshotText, MinQuery: contentMinQuery}}
}

// Spec implements Provider.
func (c *Contents) Spec() Spec { return c.spec }

// Query implements Querier: the documents whose text holds every word of
// query, best first; an index that cannot be read shows none, logged.
func (c *Contents) Query(ctx context.Context, query string, publish func([]Entry)) {
	q := textsearch.Parse(query, textsearch.EachBegins)
	if q.Empty() {
		return
	}
	hits, err := c.index.Search(ctx, c.kind, q, contentRows)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("launcher: content search: %v", err)
		}
		return
	}
	if ctx.Err() != nil {
		return
	}
	entries := make([]Entry, len(hits))
	data := make([]fileData, len(hits))
	icons := map[string]launcher.Icon{}
	for i, h := range hits {
		data[i] = fileData{path: h.Path}
		e := c.files.entry(&data[i], fileRow{title: filepath.Base(h.Path), shown: xdg.CollapseHome(filepath.Dir(h.Path), c.files.cfg.Home)}, icons)
		e.ID = "content:" + strconv.FormatInt(h.ID, 10)
		if c.files.cfg.Previews {
			id := h.ID
			e.Preview = launcher.Preview{Lines: func(ctx context.Context) ([]launcher.PreviewLine, error) { return c.index.Lines(ctx, id, q) }}
		}
		entries[i] = e
	}
	publish(entries)
}

// Actions implements Provider: the files source's.
func (c *Contents) Actions(e Entry) []Action { return c.files.Actions(e) }
