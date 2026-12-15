package launcher

import (
	"fmt"
	"log"

	"github.com/stubbedev/lys/desktop/config"

	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

// fileIndex is the index the files mode and the search panel's files
// search: opened by the first session that asks for it and kept for the
// shell's lifetime, so typing reads memory, and opened again once the
// roots it covers change. It is touched only on the UI loop.
type fileIndex struct {
	open   func(fileindex.Config) (*fileindex.Index, error)
	home   string
	getenv func(string) string
	key    string
	index  *fileindex.Index
	// touched hears the index's updates while the content index reads
	// the content roots; nil hears none.
	touched func(fileindex.Touched)
}

// get is the index over cfg's roots; nil when it cannot be opened, which
// is logged once for those roots.
func (f *fileIndex) get(cfg config.LauncherSearchConfig) search.FileIndex {
	ic, err := search.IndexConfig(cfg, f.getenv, f.home)
	if content, _ := search.ContentConfig(cfg, nil, f.home); len(content.Roots) > 0 {
		ic.Touched = f.touched
	}
	key := fmt.Sprintf("%q\x00%q\x00%q\x00%t", ic.Roots, ic.Rules.Exclude, ic.RecentPath, ic.Touched != nil)
	if key == f.key {
		if f.index == nil {
			return nil
		}
		return f.index
	}
	f.close()
	f.key = key
	if err == nil {
		f.index, err = f.open(ic)
	}
	if err != nil {
		log.Printf("launcher: no file search: %v", err)
		return nil
	}
	return f.index
}

func (f *fileIndex) close() {
	if f.index != nil {
		f.index.Close()
		f.index = nil
	}
}
