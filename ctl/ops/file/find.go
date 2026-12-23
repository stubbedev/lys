package file

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/launch"
	"github.com/stubbedev/lys/desktop/desktopentry"
)

// Query is what to look for.
type Query struct {
	Words string
	In    string
	Limit int
	// Hidden looks at hidden files as well.
	Hidden bool
}

// Found is a file whose name has every word of a query.
type Found struct {
	Path   string `json:"path"`
	Folder bool   `json:"folder"`
	// Recent marks a file that was used of late.
	Recent bool `json:"recent"`
}

func (f Found) name() op.Value {
	if f.Folder {
		return op.Text(filepath.Base(f.Path) + "/").In(op.Active)
	}
	return op.Text(filepath.Base(f.Path))
}

var foundFields = op.Fields[Found]{
	{Label: "Name", Value: Found.name},
	{Label: "Path", Value: func(f Found) op.Value { return op.Text(f.Path).In(op.Muted) }},
}

const (
	searchLimit   = 50
	longestSearch = 1000
)

type searchParams struct {
	Words  []string
	In     op.File
	Limit  int
	Hidden bool
}

func search(on op.Service[files]) op.Operation {
	return op.New(on, op.Spec[files, searchParams, []Found]{
		Verb: "search", Effect: op.Read,
		Summary:  "Find files by the words in their names",
		Help:     "The best match comes first, files used of late before the rest. Caches, build outputs and other drives are left out.",
		Examples: []op.Example{{Args: "tax 2025 --in ~/Documents", Does: "find the names with both words"}},
		Params: func(p *searchParams) []op.Param {
			p.Limit = searchLimit
			return []op.Param{
				op.Arg("word", &p.Words, "A part of the name, in whatever case"),
				op.Flag("in", &p.In, "The folder to look in, the home folder unless given"),
				op.Flag("limit", &p.Limit, "The most files to list"),
				op.Flag("hidden", &p.Hidden, "Look at hidden files too"),
			}
		},
		Run: func(ctx context.Context, f files, p searchParams) ([]Found, error) {
			if p.Limit < 1 || p.Limit > longestSearch {
				return nil, op.Errorf(op.Misused, "the limit %d is not from 1 to %d", p.Limit, longestSearch)
			}
			return f.Search(ctx, Query{Words: strings.Join(p.Words, " "), In: string(p.In), Limit: p.Limit, Hidden: p.Hidden})
		},
		View: foundFields.Table("No file is called that.", nil),
	})
}

// Opening is a target and the app to open it with.
type Opening struct {
	Target launch.Target
	App    desktopentry.App
}

// Opened is a target and the app it was opened with.
type Opened struct {
	Target string `json:"target"`
	App    string `json:"app"`
}

var openedFields = op.Fields[Opened]{
	{Label: "Target", Value: func(o Opened) op.Value { return op.Text(o.Target) }},
	{Label: "App", Value: func(o Opened) op.Value { return op.Text(o.App) }},
}

type openParams struct {
	Targets []launch.Target
	App     string
}

func open(on op.Service[files]) op.Operation {
	return op.New(on, op.Spec[files, openParams, []Opened]{
		Verb: "open", Effect: op.Write,
		Summary:  "Open files or links with the app for them",
		Help:     "app default tells which app that is, and app openers which others there are.",
		Examples: []op.Example{{Args: "photo.png --app gimp", Does: "open a picture with another app"}},
		Params: func(p *openParams) []op.Param {
			targets := op.Arg("target", &p.Targets, "A file or a link")
			targets.Files = true
			return []op.Param{targets, op.Flag("app", &p.App, "The id or the name of the app to use")}
		},
		Run: func(ctx context.Context, f files, p openParams) ([]Opened, error) {
			openings, err := f.Openings(ctx, p.Targets, p.App)
			if err != nil {
				return nil, err
			}
			opened := make([]Opened, len(openings))
			for i, o := range openings {
				opened[i] = Opened{Target: string(o.Target), App: o.App.AppID()}
			}
			return opened, f.Open(ctx, openings)
		},
		View: openedFields.Table("", nil),
	})
}

func reveal(on op.Service[files]) op.Operation {
	return op.New(on, op.Spec[files, []Location, Paths]{
		Verb: "reveal", Effect: op.Write,
		Summary: "Show files selected in the file manager",
		Params: func(paths *[]Location) []op.Param {
			files := op.Arg("path", paths, "A file or a folder")
			files.Files = true
			return []op.Param{files}
		},
		Run: func(ctx context.Context, f files, paths []Location) (Paths, error) {
			shown := Paths{Paths: make([]string, len(paths))}
			for i, path := range paths {
				shown.Paths[i] = string(path)
			}
			return shown, f.Reveal(ctx, shown.Paths)
		},
		View: Paths.list,
	})
}
