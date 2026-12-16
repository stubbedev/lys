package groups

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/stubbedev/lys/mcp"
)

type FileEntry struct {
	Name string `json:"name"`
	Dir  bool   `json:"dir"`
	Size int64  `json:"size"`
}

type FileHit struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Dir    bool   `json:"dir"`
	Recent bool   `json:"recent,omitempty"`
}

type TrashItem struct {
	Name     string `json:"name"`
	Original string `json:"original"`
	Deleted  string `json:"deleted,omitempty"`
}

type Drive struct {
	Object      string   `json:"object"`
	Label       string   `json:"label"`
	MountPoints []string `json:"mount_points,omitempty"`
	Removable   bool     `json:"removable"`
	Locked      bool     `json:"locked"`
}

type FilesService interface {
	Search(context.Context, string, int) ([]FileHit, error)
	Read(context.Context, string, int64) ([]byte, error)
	Write(context.Context, string, []byte) error
	List(context.Context, string) ([]FileEntry, error)
	Move(context.Context, []string, string) error
	Copy(context.Context, []string, string) error
	Trash(context.Context, []string) error
	TrashList(context.Context) ([]TrashItem, error)
	Restore(context.Context, string) error
	EmptyTrash(context.Context) error
	Reveal(context.Context, string) error
	Open(context.Context, string, string) error
	Drives(context.Context) ([]Drive, error)
	Mount(context.Context, string) (string, error)
	Unmount(context.Context, string) error
	Eject(context.Context, string) error
}

type FilesGroup struct {
	fs FilesService
}

func NewFilesGroup(fs FilesService) *FilesGroup { return &FilesGroup{fs: fs} }

func (g *FilesGroup) Name() string              { return "files" }
func (g *FilesGroup) Resources() []mcp.Resource { return nil }

func (g *FilesGroup) Tools() []mcp.Tool {
	pathScope := map[string]string{"path": "path", "paths": "path", "dest": "path", "dir": "path"}
	return []mcp.Tool{
		{
			Name: "files.search", Description: "Search the file index.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"query": mcp.Str("Search words"), "limit": mcp.Int("Count")}, "query"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Query string `json:"query"`
					Limit uint32 `json:"limit"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				limit := capped(a.Limit, 50, 200)
				hits, err := g.fs.Search(ctx, a.Query, int(limit))
				if err != nil {
					return mcp.Result{}, err
				}
				p := mcp.PolicyOf(ctx)
				out := make([]FileHit, 0, len(hits))
				for _, h := range hits {
					if p.PathAllowed(h.Path) {
						out = append(out, h)
					}
					if len(out) >= int(limit) {
						break
					}
				}
				return mcp.Result{Data: out}, nil
			},
		},
		{
			Name: "files.read", Description: "Read a file as text.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"path": mcp.Str("File path"), "max_bytes": mcp.Int("Byte cap")}, "path"),
			ScopeArgs:   pathScope,
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Path     string `json:"path"`
					MaxBytes int64  `json:"max_bytes"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.MaxBytes <= 0 || a.MaxBytes > 200<<10 {
					a.MaxBytes = 200 << 10
				}
				path := mcp.PolicyOf(ctx).ResolvePath(a.Path)
				if !mcp.PolicyOf(ctx).PathAllowed(path) {
					return mcp.Result{}, mcp.Unknown("path", a.Path)
				}
				data, err := g.fs.Read(ctx, path, a.MaxBytes)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Text: string(data), MimeType: "text/plain"}, nil
			},
		},
		{
			Name: "files.write", Description: "Write text to a file.",
			Effect:      mcp.EffectDestructive,
			InputSchema: mcp.Schema(map[string]any{"path": mcp.Str("File path"), "text": mcp.Str("Content")}, "path", "text"),
			ScopeArgs:   pathScope,
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Path string `json:"path"`
					Text string `json:"text"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				path := mcp.PolicyOf(ctx).ResolvePath(a.Path)
				if !mcp.PolicyOf(ctx).PathAllowed(path) {
					return mcp.Result{}, mcp.Unknown("path", a.Path)
				}
				if err := g.fs.Write(ctx, path, []byte(a.Text)); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"written": path, "bytes": len(a.Text)}}, nil
			},
		},
		{
			Name: "files.list", Description: "List a folder.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"path": mcp.Str("Folder path")}, "path"),
			ScopeArgs:   pathScope,
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Path string `json:"path"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				p := mcp.PolicyOf(ctx)
				path := p.ResolvePath(a.Path)
				if !p.PathAllowed(path) {
					return mcp.Result{}, mcp.Unknown("path", a.Path)
				}
				entries, err := g.fs.List(ctx, path)
				if err != nil {
					return mcp.Result{}, err
				}
				var out []FileEntry
				for _, e := range entries {
					full := strings.TrimRight(path, "/") + "/" + e.Name
					if p.PathAllowed(full) {
						out = append(out, e)
					}
				}
				return mcp.Result{Data: out}, nil
			},
		},
		{
			Name: "files.move", Description: "Move files into a folder.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"paths": mcp.Strings("Sources"), "dest": mcp.Str("Destination folder")}, "paths", "dest"),
			ScopeArgs:   pathScope,
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Paths []string `json:"paths"`
					Dest  string   `json:"dest"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				p := mcp.PolicyOf(ctx)
				paths := make([]string, len(a.Paths))
				for i, path := range a.Paths {
					paths[i] = p.ResolvePath(path)
				}
				dest := p.ResolvePath(a.Dest)
				if err := g.fs.Move(ctx, paths, dest); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"moved": len(paths), "dest": dest}}, nil
			},
		},
		{
			Name: "files.copy", Description: "Copy files into a folder.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"paths": mcp.Strings("Sources"), "dest": mcp.Str("Destination folder")}, "paths", "dest"),
			ScopeArgs:   pathScope,
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Paths []string `json:"paths"`
					Dest  string   `json:"dest"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				p := mcp.PolicyOf(ctx)
				paths := make([]string, len(a.Paths))
				for i, path := range a.Paths {
					paths[i] = p.ResolvePath(path)
				}
				dest := p.ResolvePath(a.Dest)
				if err := g.fs.Copy(ctx, paths, dest); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"copied": len(paths), "dest": dest}}, nil
			},
		},
		{
			Name: "files.trash", Description: "Move files to the trash.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"paths": mcp.Strings("Paths")}, "paths"),
			ScopeArgs:   pathScope,
			Summary: func(raw json.RawMessage) string {
				return "trash files: " + strings.TrimSpace(string(raw))
			},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Paths []string `json:"paths"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				p := mcp.PolicyOf(ctx)
				paths := make([]string, len(a.Paths))
				for i, path := range a.Paths {
					paths[i] = p.ResolvePath(path)
				}
				if err := g.fs.Trash(ctx, paths); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"trashed": len(paths)}}, nil
			},
		},
		{
			Name: "files.trash_list", Description: "List items in the trash.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				items, err := g.fs.TrashList(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				p := mcp.PolicyOf(ctx)
				var out []TrashItem
				for _, it := range items {
					if p.PathAllowed(it.Original) {
						out = append(out, it)
					}
				}
				return mcp.Result{Data: out}, nil
			},
		},
		{
			Name: "files.restore", Description: "Restore an item from the trash by name.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"name": mcp.Str("Trash item name")}, "name"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Name string `json:"name"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				items, err := g.fs.TrashList(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				p := mcp.PolicyOf(ctx)
				for _, it := range items {
					if (it.Name == a.Name || it.Original == a.Name) && p.PathAllowed(it.Original) {
						if err := g.fs.Restore(ctx, it.Name); err != nil {
							return mcp.Result{}, err
						}
						return mcp.Result{Data: map[string]any{"restored": it.Original}}, nil
					}
				}
				return mcp.Result{}, fmt.Errorf("trash item %q not found", a.Name)
			},
		},
		{
			Name: "files.empty_trash", Description: "Empty the trash.",
			Effect:      mcp.EffectDestructive,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				if err := g.fs.EmptyTrash(ctx); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"emptied": true}}, nil
			},
		},
		{
			Name: "files.reveal", Description: "Reveal a path in lys-files.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"path": mcp.Str("Path")}, "path"),
			ScopeArgs:   pathScope,
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Path string `json:"path"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				path := mcp.PolicyOf(ctx).ResolvePath(a.Path)
				if !mcp.PolicyOf(ctx).PathAllowed(path) {
					return mcp.Result{}, mcp.Unknown("path", a.Path)
				}
				if err := g.fs.Reveal(ctx, path); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"revealed": path}}, nil
			},
		},
		{
			Name: "files.open", Description: "Open a path or URI with its default app or a named app.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"target": mcp.Str("File path or URI"), "app": mcp.Str("Desktop app id")}, "target"),
			ScopeArgs:   map[string]string{"target": "path", "app": "app"},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Target string `json:"target"`
					App    string `json:"app"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if !strings.Contains(a.Target, ":") {
					a.Target = mcp.PolicyOf(ctx).ResolvePath(a.Target)
				}
				if err := g.fs.Open(ctx, a.Target, a.App); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"opened": a.Target, "app": a.App}}, nil
			},
		},
		{
			Name: "files.drives", Description: "List removable and mounted drives.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				drives, err := g.fs.Drives(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: drives}, nil
			},
		},
		{
			Name: "files.mount", Description: "Mount a drive by object path.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"object": mcp.Str("UDisks object path")}, "object"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Object string `json:"object"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				at, err := g.fs.Mount(ctx, a.Object)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"mounted_at": at}}, nil
			},
		},
		{
			Name: "files.unmount", Description: "Unmount a drive by object path.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"object": mcp.Str("UDisks object path")}, "object"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Object string `json:"object"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.fs.Unmount(ctx, a.Object); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"unmounted": a.Object}}, nil
			},
		},
		{
			Name: "files.eject", Description: "Eject a removable drive by object path.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"object": mcp.Str("UDisks object path")}, "object"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Object string `json:"object"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.fs.Eject(ctx, a.Object); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"ejected": a.Object}}, nil
			},
		},
	}
}
