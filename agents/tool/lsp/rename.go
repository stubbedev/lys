package lsp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/files"
	"github.com/stubbedev/lys/desktop/i18n"
)

// maxRenamed is how many files a rename may change.
const maxRenamed = 500

// planRename asks a server that runs what a rename changes, so that every
// file is claimed before one is written.
func (s *servers) planRename(ctx context.Context, w wanted, plan tool.Plan, a args, path string) (tool.Plan, error) {
	s.mu.Lock()
	c := s.running[w.key]
	s.mu.Unlock()
	if c == nil || c.ended() {
		return tool.Plan{}, fmt.Errorf("%s does not run yet; look up the references first, and rename then", w.name)
	}
	params, err := s.at(ctx, c, a, path, true)
	if err != nil {
		return tool.Plan{}, err
	}
	params["newName"] = a.Name
	edit, err := ask[workspaceEdit](ctx, c, methodRename, params)
	if err != nil {
		return tool.Plan{}, err
	}
	changes, err := s.changes(edit)
	if err != nil {
		return tool.Plan{}, err
	}
	if len(changes) == 0 {
		return tool.Plan{}, fmt.Errorf("%s finds nothing to rename", w.name)
	}
	names := make([]string, len(changes))
	for i, change := range changes {
		names[i] = s.shown(change.Path)
		plan.Claims = append(plan.Claims, s.bounds.ReadClaim(change.Path), s.bounds.WriteClaim(change.Path))
	}
	plan.Action = locale.Text("agents-lsp-rename", i18n.Str("symbol", a.Symbol), i18n.Str("name", a.Name), i18n.Str("paths", strings.Join(names, "\n")))
	if len(changes) == 1 {
		plan.Shows = func(context.Context) (agentsapi.Detail, error) { return changes[0].Preview(), nil }
	}
	plan.Run = func(ctx context.Context, _ func(string)) (tool.Output, error) {
		return s.files.Rewrite(ctx, s.place, changes)
	}
	return plan, nil
}

// changes is what edit makes of each file, by their paths.
func (s *servers) changes(edit workspaceEdit) ([]files.Change, error) {
	edits := map[string][]textEdit{}
	add := func(uri string, more []textEdit) error {
		path, err := pathOf(uri)
		if err != nil {
			return err
		}
		if path, err = files.Resolve(s.place.Root, path); err != nil {
			return err
		}
		edits[path] = append(edits[path], more...)
		return nil
	}
	for _, change := range edit.DocumentChanges {
		if change.Kind != "" {
			return nil, fmt.Errorf("the rename would also %s a file, which is not done", change.Kind)
		}
		if err := add(change.TextDocument.URI, change.Edits); err != nil {
			return nil, err
		}
	}
	if len(edit.DocumentChanges) == 0 {
		for uri, more := range edit.Changes {
			if err := add(uri, more); err != nil {
				return nil, err
			}
		}
	}
	if len(edits) > maxRenamed {
		return nil, fmt.Errorf("the rename would change %d files, more than %d", len(edits), maxRenamed)
	}
	var out []files.Change
	for _, path := range slices.Sorted(maps.Keys(edits)) {
		if !files.Within(s.place.Root, path) {
			return nil, fmt.Errorf("the rename would change %s, which is not in the workspace", path)
		}
		before, err := files.Text(path)
		if err != nil {
			return nil, err
		}
		after, err := applied(before, edits[path])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.shown(path), err)
		}
		if after != before {
			out = append(out, files.Change{Path: path, Before: before, After: after})
		}
	}
	return out, nil
}

// applied is text with edits made, all of which count in text as it is.
func applied(text string, edits []textEdit) (string, error) {
	type cut struct {
		from, to int
		text     string
	}
	at := offsetsOf(text)
	cuts := make([]cut, len(edits))
	for i, e := range edits {
		from, err := at.at(e.Range.Start)
		if err != nil {
			return "", err
		}
		to, err := at.at(e.Range.End)
		if err != nil {
			return "", err
		}
		cuts[i] = cut{from, to, e.NewText}
	}
	slices.SortStableFunc(cuts, func(a, b cut) int { return cmp.Or(cmp.Compare(a.from, b.from), cmp.Compare(a.to, b.to)) })
	var out strings.Builder
	last := 0
	for _, c := range cuts {
		if c.from < last || c.to < c.from {
			return "", errors.New("the changes of the server overlap")
		}
		out.WriteString(text[last:c.from])
		out.WriteString(c.text)
		last = c.to
	}
	out.WriteString(text[last:])
	return out.String(), nil
}
