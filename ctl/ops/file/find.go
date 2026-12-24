package file

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/locale"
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
	{Label: "ctl-label-name", Value: Found.name},
	{Label: "ctl-label-path", Value: func(f Found) op.Value { return op.Text(f.Path).In(op.Muted) }},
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
		Summary:  locale.Key("file-search"),
		Help:     locale.Key("file-search-help"),
		Examples: []op.Example{{Args: "tax 2025 --in ~/Documents", Does: locale.Key("file-search-example-1")}},
		Params: func(p *searchParams) []op.Param {
			p.Limit = searchLimit
			return []op.Param{
				op.Arg("word", &p.Words, locale.Key("file-search-word")),
				op.Flag("in", &p.In, locale.Key("file-search-in")),
				op.Flag("limit", &p.Limit, locale.Key("file-search-limit")),
				op.Flag("hidden", &p.Hidden, locale.Key("file-search-hidden")),
			}
		},
		Run: func(ctx context.Context, f files, p searchParams) ([]Found, error) {
			if p.Limit < 1 || p.Limit > longestSearch {
				return nil, op.Fail(op.Misused, "file-error-limit", locale.Str("limit", strconv.Itoa(p.Limit)), locale.Str("longest", strconv.Itoa(longestSearch)))
			}
			return f.Search(ctx, Query{Words: strings.Join(p.Words, " "), In: string(p.In), Limit: p.Limit, Hidden: p.Hidden})
		},
		View: foundFields.Table(locale.Key("file-search-empty"), nil),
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
	{Label: "file-label-target", Value: func(o Opened) op.Value { return op.Text(o.Target) }},
	{Label: "ctl-label-app", Value: func(o Opened) op.Value { return op.Text(o.App) }},
}

type openParams struct {
	Targets []launch.Target
	App     string
}

func open(on op.Service[files]) op.Operation {
	return op.New(on, op.Spec[files, openParams, []Opened]{
		Verb: "open", Effect: op.Write,
		Summary:  locale.Key("file-open"),
		Help:     locale.Key("file-open-help"),
		Examples: []op.Example{{Args: "photo.png --app gimp", Does: locale.Key("file-open-example-1")}},
		Params: func(p *openParams) []op.Param {
			targets := op.Arg("target", &p.Targets, locale.Key("file-open-target"))
			targets.Files = true
			return []op.Param{targets, op.Flag("app", &p.App, locale.Key("file-open-app"))}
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
		View: openedFields.Table(nil, nil),
	})
}

func reveal(on op.Service[files]) op.Operation {
	return op.New(on, op.Spec[files, []Location, Paths]{
		Verb: "reveal", Effect: op.Write,
		Summary: locale.Key("file-reveal"),
		Params: func(paths *[]Location) []op.Param {
			files := op.Arg("path", paths, locale.Key("file-param-file-or-folder"))
			files.Files = true
			return []op.Param{files}
		},
		Run: func(ctx context.Context, f files, paths []Location) (Paths, error) {
			shown := Paths{Paths: op.Strings(paths)}
			return shown, f.Reveal(ctx, shown.Paths)
		},
		View: Paths.list,
	})
}
