package mcp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Policy struct {
	Settings Settings
	Home     string
}

func (p Policy) AccountAllowed(account string) bool {
	if account == "" {
		return true
	}
	return !matchAny(account, p.Settings.Mail.Accounts.Deny)
}

func (p Policy) FolderAllowed(folder string) bool {
	if folder == "" {
		return true
	}
	return !matchAny(folder, p.Settings.Mail.Folders.Deny)
}

func (p Policy) AppAllowed(app string) bool {
	if app == "" {
		return true
	}
	return !matchAny(app, p.Settings.Apps.Deny)
}

func expandHome(path, home string) string {
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") && home != "" {
		return filepath.Join(home, path[2:])
	}
	return path
}

func resolvePhysical(path, home string) string {
	path = expandHome(path, home)
	if !filepath.IsAbs(path) {
		abs, err := filepath.Abs(path)
		if err != nil {
			return filepath.Clean(path)
		}
		path = abs
	}
	path = filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	var tail []string
	cur := path
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return path
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			for _, t := range slices.Backward(tail) {
				resolved = filepath.Join(resolved, t)
			}
			return resolved
		}
	}
}

func within(path, denied string) bool {
	if path == denied {
		return true
	}
	return strings.HasPrefix(path, denied+string(filepath.Separator))
}

func (p Policy) pathDenied(path string) bool {
	physical := resolvePhysical(path, p.Home)
	for _, rule := range p.Settings.Files.Paths.Deny {
		denied := resolvePhysical(rule, p.Home)
		if within(physical, denied) {
			return true
		}
	}
	return false
}

func (p Policy) PathAllowed(path string) bool {
	return path == "" || !p.pathDenied(path)
}

func (p Policy) ResolvePath(path string) string {
	path = expandHome(path, p.Home)
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return abs
}

type policyKey struct{}

func WithPolicy(ctx context.Context, p Policy) context.Context {
	return context.WithValue(ctx, policyKey{}, p)
}

func PolicyOf(ctx context.Context) Policy {
	if p, ok := ctx.Value(policyKey{}).(Policy); ok {
		return p
	}
	return Policy{Settings: DefaultSettings(), Home: os.Getenv("HOME")}
}

type UnknownError struct {
	Kind  string
	Value string
}

func (e *UnknownError) Error() string { return "unknown " + e.Kind + ": " + e.Value }

func Unknown(kind, value string) error { return &UnknownError{Kind: kind, Value: value} }

var ErrUnknownTool = errors.New("unknown tool")
