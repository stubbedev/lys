package note

import (
	"context"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/notes/notesapi"
)

// Folder is a folder of notes, and how many are right in it.
type Folder struct {
	Folder string `json:"folder"`
	Notes  int64  `json:"notes"`
}

func (f Folder) line() op.Document { return op.Answer(op.Text(f.Folder)) }

func folderFields() op.Fields[Folder] {
	return op.Fields[Folder]{
		{Label: "note-label-folder", Value: func(f Folder) op.Value { return op.Text(f.Folder) }},
		{Label: "note-label-notes", Value: func(f Folder) op.Value { return op.Count(f.Notes) }},
	}
}

func foldersOf(ctx context.Context, k keeper) ([]Folder, error) {
	all, err := k.Folders(ctx)
	out := make([]Folder, len(all))
	for i, f := range all {
		out[i] = Folder{Folder: f.Path, Notes: f.Notes}
	}
	return out, err
}

func folders(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, op.None, []Folder]{
		Verb: "folders", Effect: op.Read,
		Summary: locale.Key("note-folders"),
		Run:     func(ctx context.Context, k keeper, _ op.None) ([]Folder, error) { return foldersOf(ctx, k) },
		View:    folderFields().Table(locale.Key("note-folders-empty"), nil),
	})
}

func completing(on op.Service[keeper], p op.Param) op.Param {
	return p.Completing(named.Completing(on, func(ctx context.Context, k keeper) ([]notesapi.Folder, error) { return k.Folders(ctx) },
		func(f notesapi.Folder) op.Candidate { return op.Candidate{Value: f.Path} }))
}

func createFolder(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, string, Folder]{
		Verb: "create-folder", Effect: op.Write,
		Summary: locale.Key("note-create-folder"),
		Help:    locale.Key("note-create-folder-help"),
		Params: func(folder *string) []op.Param {
			return []op.Param{op.Arg("folder", folder, locale.Key("note-param-folder"))}
		},
		Run: func(ctx context.Context, k keeper, folder string) (Folder, error) {
			_, err := k.CreateFolder(ctx, folder)
			return Folder{Folder: folder}, err
		},
		View: Folder.line,
	})
}

type renameParams struct{ Folder, To string }

func renameFolder(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, renameParams, Folder]{
		Verb: "rename-folder", Effect: op.Write,
		Summary: locale.Key("note-rename-folder"),
		Help:    locale.Key("note-rename-folder-help"),
		Params: func(p *renameParams) []op.Param {
			return []op.Param{
				completing(on, op.Arg("folder", &p.Folder, locale.Key("note-param-folder"))),
				op.Arg("to", &p.To, locale.Key("note-rename-folder-to")),
			}
		},
		Run: func(ctx context.Context, k keeper, p renameParams) (Folder, error) {
			if _, err := k.RenameFolder(ctx, p.Folder, p.To); err != nil {
				return Folder{}, err
			}
			return folderAt(ctx, k, p.To)
		},
		View: Folder.line,
	})
}

func deleteFolder(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, string, Folder]{
		Verb: "delete-folder", Effect: op.Write,
		Summary: locale.Key("note-delete-folder"),
		Params: func(folder *string) []op.Param {
			return []op.Param{completing(on, op.Arg("folder", folder, locale.Key("note-param-folder")))}
		},
		Run: func(ctx context.Context, k keeper, folder string) (Folder, error) {
			f, err := folderAt(ctx, k, folder)
			if err != nil {
				return Folder{}, err
			}
			_, err = k.DeleteFolder(ctx, folder)
			return f, err
		},
		View: Folder.line,
	})
}

func folderAt(ctx context.Context, k keeper, path string) (Folder, error) {
	all, err := foldersOf(ctx, k)
	if err != nil {
		return Folder{}, err
	}
	for _, f := range all {
		if f.Folder == path {
			return f, nil
		}
	}
	return Folder{}, notesapi.ErrNoSuchFolder
}
