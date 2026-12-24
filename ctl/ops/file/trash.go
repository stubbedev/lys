package file

import (
	"context"
	"path/filepath"
	"time"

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
		Summary: "Put files in the trash",
		Help:    "Each goes to the trash of the drive it is on, and restore brings it back.",
		Params:  func(paths *[]op.File) []op.Param { return []op.Param{op.Arg("path", paths, "A file or a folder")} },
		Files: func(_ context.Context, _ files, paths []op.File) (op.Files, error) {
			return op.Files{Changes: op.Strings(paths)}, nil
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

func (t Trashed) candidate() op.Candidate { return op.Candidate{Value: t.Name, Help: t.Path} }

var trashedFields = op.Fields[Trashed]{
	{Label: "Name", Value: func(t Trashed) op.Value { return op.Text(t.Name) }},
	{Label: "From", Value: func(t Trashed) op.Value { return op.Text(t.Path) }},
	{Label: "Trashed", Value: func(t Trashed) op.Value { return timeValue(t.Trashed) }},
}

func listTrash(on op.Service[files]) op.Operation {
	return op.New(on, op.Spec[files, op.None, []Trashed]{
		Verb: "list-trash", Effect: op.Read,
		Summary: "List what is in the trash of every drive",
		Run:     func(ctx context.Context, f files, _ op.None) ([]Trashed, error) { return f.Trashed(ctx) },
		View:    trashedFields.Table("The trash is empty.", nil),
	})
}

func trashedCalled(ctx context.Context, f files, names []string) ([]Trashed, error) {
	items, err := f.Trashed(ctx)
	if err != nil {
		return nil, err
	}
	found := make([]Trashed, len(names))
	for i, name := range names {
		if found[i], err = named.One(named.Kind{Word: "trashed file", Key: "name in the trash"}, items, name, Trashed.called); err != nil {
			return nil, err
		}
	}
	return found, nil
}

func restore(on op.Service[files]) op.Operation {
	return op.New(on, op.Spec[files, []string, Paths]{
		Verb: "restore", Effect: op.Write,
		Summary: "Put files from the trash back where they were",
		Help:    "Nothing that is there by now is written over.",
		Params: func(names *[]string) []op.Param {
			return []op.Param{op.Arg("file", names, "Its name in the trash, as list-trash shows it, or the path it had").
				Completing(named.Completing(on, func(ctx context.Context, f files) ([]Trashed, error) { return f.Trashed(ctx) }, Trashed.candidate))}
		},
		Files: func(ctx context.Context, f files, names []string) (op.Files, error) {
			found, err := trashedCalled(ctx, f, names)
			paths := make([]string, len(found))
			for i, item := range found {
				paths[i] = item.Path
			}
			return op.Files{Changes: paths}, err
		},
		Run: func(ctx context.Context, f files, names []string) (Paths, error) {
			found, err := trashedCalled(ctx, f, names)
			if err != nil {
				return Paths{}, err
			}
			var back Paths
			for _, item := range found {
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
		Summary:      "Delete everything in the trash for good",
		Confirm:      func(op.None) string { return "Delete everything in the trash for good?" },
		WaitsForUser: true,
		Run: func(ctx context.Context, f files, _ op.None) (Emptied, error) {
			items, err := f.Trashed(ctx)
			if err != nil {
				return Emptied{}, err
			}
			return Emptied{Files: len(items)}, f.EmptyTrash(ctx)
		},
		View: func(e Emptied) op.Document { return op.Answer(op.Text("deleted " + fileCount(e.Files))) },
	})
}
