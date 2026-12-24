package file

import (
	"context"
	"path/filepath"
	"time"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
)

// Paths are files that something was done to.
type Paths struct {
	Paths []string `json:"paths"`
}

func (p Paths) list() op.Document {
	lines := make(op.Document, len(p.Paths))
	for i, path := range p.Paths {
		lines[i] = op.Line{op.Text(path)}
	}
	return lines
}

func trash(on op.Service[files]) op.Operation {
	return op.New(on, op.Spec[files, []op.File, Paths]{
		Verb: "trash", Effect: op.Write,
		Summary: locale.Key("file-trash"),
		Help:    locale.Key("file-trash-help"),
		Params: func(paths *[]op.File) []op.Param {
			return []op.Param{op.Arg("path", paths, locale.Key("file-param-file-or-folder"))}
		},
		Files: func(_ context.Context, _ files, paths *[]op.File) (op.Files, error) {
			return op.Files{Changes: op.Strings(*paths)}, nil
		},
		Run: func(ctx context.Context, f files, paths []op.File) (Paths, error) {
			gone := Paths{Paths: op.Strings(paths)}
			return gone, f.Trash(ctx, gone.Paths)
		},
		View: Paths.list,
	})
}

// Trashed is something in the trash.
type Trashed struct {
	// Name is what it is called in the trash, where every name is another.
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	Trashed time.Time `json:"trashed,omitzero"`
	// Trash is the folder of the trash it is in.
	Trash string `json:"trash"`
}

// called compares a path as the command line took it.
func (t Trashed) called(name string) bool {
	if t.Name == name {
		return true
	}
	path, err := filepath.Abs(name)
	return err == nil && t.Path == path
}

func (t Trashed) candidate() op.Candidate {
	return op.Candidate{Value: t.Name, Help: locale.Verbatim(t.Path)}
}

var trashedFields = op.Fields[Trashed]{
	{Label: "ctl-label-name", Value: func(t Trashed) op.Value { return op.Text(t.Name) }},
	{Label: "file-label-from", Value: func(t Trashed) op.Value { return op.Text(t.Path) }},
	{Label: "file-label-trashed", Value: func(t Trashed) op.Value { return timeValue(t.Trashed) }},
}

func listTrash(on op.Service[files]) op.Operation {
	return op.New(on, op.Spec[files, op.None, []Trashed]{
		Verb: "list-trash", Effect: op.Read,
		Summary: locale.Key("file-list-trash"),
		Run:     func(ctx context.Context, f files, _ op.None) ([]Trashed, error) { return f.Trashed(ctx) },
		View:    trashedFields.Table(locale.Key("file-list-trash-empty"), nil),
	})
}

func trashedCalled(ctx context.Context, f files, names []string) ([]Trashed, error) {
	items, err := f.Trashed(ctx)
	if err != nil {
		return nil, err
	}
	found := make([]Trashed, len(names))
	for i, name := range names {
		if found[i], err = named.One(named.Kind{NoneCalled: "file-error-no-trashed", SeveralCalled: "file-error-several-trashed"}, items, name, Trashed.called); err != nil {
			return nil, err
		}
	}
	return found, nil
}

// restoreParams names what to restore, and is what those names stood for once
// that was looked up for a question about it.
type restoreParams struct {
	Names []string
	found []Trashed
}

func (p *restoreParams) find(ctx context.Context, f files) error {
	if p.found != nil {
		return nil
	}
	found, err := trashedCalled(ctx, f, p.Names)
	p.found = found
	return err
}

func restore(on op.Service[files]) op.Operation {
	return op.New(on, op.Spec[files, restoreParams, Paths]{
		Verb: "restore", Effect: op.Write,
		Summary: locale.Key("file-restore"),
		Help:    locale.Key("file-restore-help"),
		Params: func(p *restoreParams) []op.Param {
			return []op.Param{op.Arg("file", &p.Names, locale.Key("file-restore-file")).
				Completing(named.Completing(on, func(ctx context.Context, f files) ([]Trashed, error) { return f.Trashed(ctx) }, Trashed.candidate))}
		},
		Files: func(ctx context.Context, f files, p *restoreParams) (op.Files, error) {
			err := p.find(ctx, f)
			paths := make([]string, len(p.found))
			for i, item := range p.found {
				paths[i] = item.Path
			}
			return op.Files{Changes: paths}, err
		},
		Run: func(ctx context.Context, f files, p restoreParams) (Paths, error) {
			if err := p.find(ctx, f); err != nil {
				return Paths{}, err
			}
			var back Paths
			for _, item := range p.found {
				if err := f.Restore(ctx, item); err != nil {
					return back, err
				}
				back.Paths = append(back.Paths, item.Path)
			}
			return back, nil
		},
		View: Paths.list,
	})
}

// Emptied is how much the trash held.
type Emptied struct {
	Files int `json:"files"`
}

func emptyTrash(on op.Service[files]) op.Operation {
	return op.New(on, op.Spec[files, op.None, Emptied]{
		Verb: "empty-trash", Effect: op.Destructive,
		Summary:      locale.Key("file-empty-trash"),
		Confirm:      func(op.None) locale.Text { return locale.Key("file-empty-trash-confirm") },
		WaitsForUser: true,
		Run: func(ctx context.Context, f files, _ op.None) (Emptied, error) {
			items, err := f.Trashed(ctx)
			if err != nil {
				return Emptied{}, err
			}
			return Emptied{Files: len(items)}, f.EmptyTrash(ctx)
		},
		View: func(e Emptied) op.Document {
			return op.Answer(op.Message(locale.Say("file-deleted", locale.Int("count", e.Files))))
		},
	})
}
