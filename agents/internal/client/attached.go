package client

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/attach"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

// attached are the files that go with the prompt.
type attached struct {
	w    *composer
	root *widget.FlowBox
	all  []agentsapi.File
}

func newAttached(w *composer) *attached {
	gap := w.c.cfg.Space(tokens.SpaceXS)
	a := &attached{w: w, root: widget.NewWrapBox(gap, gap, widget.JustifyStart)}
	a.root.SetVisible(false)
	return a
}

func (a *attached) files() []agentsapi.File { return slices.Clone(a.all) }

func (a *attached) become(files []agentsapi.File) {
	a.all = files
	a.root.Clear()
	a.root.SetVisible(len(files) > 0)
	t := locale.T()
	for i, f := range files {
		name := f.Name
		if name == "" {
			name = t.Get("agents-picture")
		}
		one := widget.NewChip(a.w.c.cfg.Font, name)
		one.SetDismiss(func(name string) string { return t.Get("agents-remove-file", i18n.Str("name", name)) }, func() {
			a.become(slices.Delete(slices.Clone(a.all), i, i+1))
			a.w.c.focus(a.w.field)
		})
		a.root.Append(one)
	}
}

func (a *attached) dropLast() bool {
	if len(a.all) == 0 {
		return false
	}
	a.become(slices.Clone(a.all[:len(a.all)-1]))
	return true
}

func (a *attached) add(files []agentsapi.File) {
	all := slices.Concat(a.all, files)
	if len(all) > agentsapi.MaxFiles {
		all = all[:agentsapi.MaxFiles]
		a.w.tell(locale.T().Get("agents-too-many-files", i18n.Int("count", agentsapi.MaxFiles)))
	}
	a.become(all)
}

func (w *composer) chooseFiles() {
	w.c.cfg.Host.ChooseFiles(locale.T().Get("agents-add-files"), w.addPaths)
}

// take takes files and a picture that were pasted or dropped, and reports
// false for anything else.
func (w *composer) take(kind string, data []byte) bool {
	if w.session == "" {
		return false
	}
	if kind == mediatype.URIList {
		paths := transfer.FilePaths(transfer.ParseURIList(data))
		if len(paths) > 0 {
			w.addPaths(paths)
		}
		return len(paths) > 0
	}
	if !slices.Contains(transfer.ImageMimes(), kind) {
		return false
	}
	w.add(func(ctx context.Context) taken {
		pic, err := attach.PictureOfData(ctx, w.c.cfg.Pictures, data)
		if err != nil {
			return taken{failed: err}
		}
		return taken{files: []agentsapi.File{{MIME: pic.MIME, Data: pic.Data}}}
	})
	return true
}

// taken are the files of a drop: those that go with the prompt, and the paths
// of the others, which it names. Failed is why a picture could not be read.
type taken struct {
	files  []agentsapi.File
	paths  []string
	failed error
}

func (w *composer) addPaths(paths []string) {
	root := ""
	if w.shown != nil {
		if in := w.c.projects.Of(w.shown.Session.Workspace); in != nil {
			root = in.Root
		}
	}
	src := w.c.cfg.Pictures
	w.add(func(ctx context.Context) taken {
		var out taken
		for _, path := range paths {
			f, ok, err := fileAt(ctx, src, root, path)
			switch {
			case err != nil:
				out.failed = err
				out.paths = append(out.paths, path)
			case ok:
				out.files = append(out.files, f)
			default:
				out.paths = append(out.paths, named(root, path))
			}
		}
		return out
	})
}

func (w *composer) add(read func(context.Context) taken) {
	id := w.session
	ask(w.c, func(ctx context.Context) (taken, error) { return read(ctx), nil }, func(got taken, _ error) {
		if id != w.session {
			w.drafts[id] = w.drafts[id].before(draft{files: got.files, text: strings.Join(got.paths, " ")})
			return
		}
		if len(got.files) > 0 {
			w.files.add(got.files)
		}
		if len(got.paths) > 0 {
			w.field.Insert(strings.Join(got.paths, " ") + " ")
		}
		if got.failed != nil {
			w.c.cfg.Log.Printf("agents: %v", got.failed)
			w.tell(locale.T().Get("agents-file-unread"))
		}
		w.c.focus(w.field)
	})
}

// within is path from root on, false for one that is not in it.
func within(root, path string) (string, bool) {
	if root == "" {
		return "", false
	}
	in, err := filepath.Rel(root, path)
	return in, err == nil && filepath.IsLocal(in)
}

// named is how a prompt names the file at path.
func named(root, path string) string {
	if in, ok := within(root, path); ok {
		return fileMark + in
	}
	return path
}

// fileAt is the file at path to go with a prompt, false for one that the
// prompt names instead: a text of the project, which the agent reads itself,
// and what is neither a picture nor a text that is short enough.
func fileAt(ctx context.Context, src preview.Sources, root, path string) (agentsapi.File, bool, error) {
	var none agentsapi.File
	name := filepath.Base(path)
	if preview.PictureNamed(src.MIME, name) {
		pic, err := attach.PictureOfFile(ctx, src, path)
		return agentsapi.File{Name: name, MIME: pic.MIME, Data: pic.Data}, err == nil, err
	}
	if _, ok := within(root, path); ok {
		return none, false, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return none, false, err
	}
	if !info.Mode().IsRegular() || info.Size() > agentsapi.MaxFile {
		return none, false, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return none, false, err
	}
	if !utf8.Valid(data) || slices.Contains(data, 0) || len(data) > agentsapi.MaxFile {
		return none, false, nil
	}
	return agentsapi.File{Name: name, MIME: mediatype.Text, Data: data}, true, nil
}
