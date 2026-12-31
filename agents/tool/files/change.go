package files

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/checkpoint"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/toolname"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/mcp"
)

const (
	maxWrite = 2 << 20
	maxDiff  = 256 << 10
)

type writeArgs struct {
	Path    string `json:"file_path" doc:"The file, absolute or from the workspace."`
	Content string `json:"content" doc:"All that the file is to hold."`
}

func (f files) write() tool.Tool {
	return tool.Define(tool.Spec{
		Name: toolname.Write, Description: "Write a whole file, new or in place of what it held. " +
			"Directories on the way are made. A file there already must have been read first; to change a part of one, edit it.",
		Public: mcp.Public{Arguments: []string{"file_path"}},
	}, func(_ context.Context, args writeArgs) (tool.Plan, error) {
		path, err := f.resolve(args.Path)
		if err != nil {
			return tool.Plan{}, err
		}
		if len(args.Content) > maxWrite {
			return tool.Plan{}, fmt.Errorf("the content is %d bytes long, more than %d", len(args.Content), maxWrite)
		}
		return f.changing("agents-write", path, func(ctx context.Context) (draft, error) {
			before, err := f.current(path)
			if err != nil {
				return draft{}, err
			}
			if before.exists {
				if err := f.unchanged(ctx, path, before, true); err != nil {
					return draft{}, err
				}
			}
			return draft{before: before, text: args.Content, same: "holds this already."}, nil
		}), nil
	})
}

// draft is a file as a call would leave it.
type draft struct {
	before content
	text   string
	// notes are what the model is told of how it came to be, and same is what
	// it is told of a file that is so already.
	notes []string
	same  string
}

func (d draft) detail(path string) agentsapi.Detail {
	changed := diff.Lines(d.before.text, d.text)
	removed, added := changed.Counts()
	detail := agentsapi.Detail{Path: path, Diff: changed.Unified(diffContext), Added: added, Removed: removed}
	if len(detail.Diff) > maxDiff {
		detail.Diff = ""
	}
	return detail
}

// changing is a call that changes the file at path to what drafted makes of
// it, which it does once for the user to see and again when it runs.
func (f files) changing(message, path string, drafted func(ctx context.Context) (draft, error)) tool.Plan {
	return tool.Plan{
		Action: f.act(message, path), Claims: []tool.Claim{f.bounds.WriteClaim(path)},
		Shows: func(ctx context.Context) (agentsapi.Detail, error) {
			d, err := drafted(ctx)
			if err != nil {
				return agentsapi.Detail{}, err
			}
			return d.detail(path), nil
		},
		Run: func(ctx context.Context, _ func(string)) (tool.Output, error) {
			defer f.lock(path)()
			d, err := drafted(ctx)
			switch {
			case err != nil:
				return tool.Output{Detail: agentsapi.Detail{Path: path}}, err
			case d.before.exists && d.text == d.before.text:
				return tool.Output{Text: strings.Join(append(d.notes, f.shown(path)+" "+d.same), "\n"), Detail: agentsapi.Detail{Path: path}}, nil
			}
			return f.put(ctx, path, d)
		},
	}
}

// content is what a file holds before it is changed.
type content struct {
	exists bool
	text   string
	own    atomicfile.Ownership
}

func (f files) current(path string) (content, error) {
	data, err := load(path)
	if errors.Is(err, fs.ErrNotExist) {
		return content{}, nil
	}
	if err != nil {
		return content{}, err
	}
	if err := isText(path, data); err != nil {
		return content{}, err
	}
	file, err := os.Open(path)
	if err != nil {
		return content{}, err
	}
	defer file.Close()
	own, err := atomicfile.OwnershipOf(file)
	if err != nil {
		return content{}, fmt.Errorf("read the owner and mode of %s: %w", path, err)
	}
	return content{exists: true, text: string(data), own: own}, nil
}

// unchanged refuses a change of a file that is not as the model saw it, and
// with must of one it never did.
func (f files) unchanged(ctx context.Context, path string, now content, must bool) error {
	seen, err := f.place.Host.Seen(ctx, path)
	switch {
	case err != nil:
		return err
	case seen == "" && must:
		return fmt.Errorf("%s was not read yet; read it first", f.shown(path))
	case seen != "" && seen != checkpoint.Digest([]byte(now.text)):
		return fmt.Errorf("%s changed since it was read; read it again", f.shown(path))
	}
	return nil
}

// diffContext is how many lines that stayed are kept about each change, most of
// which show only when they are asked for.
const diffContext = 25

// put writes a file whole, which the model then has seen, and says what
// changed, before the notes.
func (f files) put(ctx context.Context, path string, d draft) (tool.Output, error) {
	out, err := f.save(path, d)
	if err != nil {
		return tool.Output{}, err
	}
	if err := f.place.Host.SetSeen(ctx, path, checkpoint.Digest([]byte(d.text))); err != nil {
		return tool.Output{}, err
	}
	out.Text = strings.Join(append([]string{out.Text}, d.notes...), "\n")
	return out, nil
}

// save writes a file whole and says what changed.
func (f files) save(path string, d draft) (tool.Output, error) {
	var err error
	if d.before.exists {
		err = atomicfile.WriteFileOwned(path, []byte(d.text), d.before.own)
	} else if err = os.MkdirAll(filepath.Dir(path), 0o755); err == nil { //nolint:gosec // A project is as open as the umask of its user lets it be.
		err = atomicfile.WriteFile(path, []byte(d.text), 0o644)
	}
	if err != nil {
		return tool.Output{}, fmt.Errorf("write %s: %w", path, err)
	}
	if f.place.Wrote != nil {
		f.place.Wrote(path, checkpoint.Digest([]byte(d.text)))
	}
	detail, verb := d.detail(path), "Changed"
	if !d.before.exists {
		verb = "Created"
	}
	said := fmt.Sprintf("%s %s: %s added, %d removed.", verb, f.shown(path), count(detail.Added, "line"), detail.Removed)
	return tool.Output{Text: said, Detail: detail}, nil
}

type replacement struct {
	Old string `json:"old_string" doc:"The text to replace, exactly as it is in the file and there only once. Empty in the first edit creates the file."`
	New string `json:"new_string" doc:"The text to put in its place."`
	All bool   `json:"replace_all,omitempty" doc:"Replace every occurrence."`
}

type editArgs struct {
	Path  string        `json:"file_path" doc:"The file, absolute or from the workspace."`
	Edits []replacement `json:"edits" doc:"The replacements, each made in what the one before it left."`
}

const (
	maxNew    = 1 << 20
	maxGrowth = 4
	minNew    = 64 << 10
)

func (f files) edit() tool.Tool {
	return tool.Define(tool.Spec{
		Name: toolname.Edit, Description: "Replace text in a file. Give enough lines around the text that it is there only once. " +
			"Edits that match are made though others do not; the result says which.",
		Public: mcp.Public{Arguments: []string{"file_path"}},
	}, func(_ context.Context, args editArgs) (tool.Plan, error) {
		path, err := f.resolve(args.Path)
		if err != nil {
			return tool.Plan{}, err
		}
		if err := checkEdits(args.Edits); err != nil {
			return tool.Plan{}, err
		}
		return f.changing("agents-edit", path, func(ctx context.Context) (draft, error) { return f.apply(ctx, path, args.Edits) }), nil
	})
}

func checkEdits(edits []replacement) error {
	if len(edits) == 0 {
		return errors.New("there are no edits")
	}
	for i, e := range edits {
		switch {
		case e.Old == "" && i > 0:
			return fmt.Errorf("edit %d has no old_string; only the first one may create a file", i+1)
		case e.Old == e.New:
			return fmt.Errorf("edit %d changes nothing: old_string and new_string are the same", i+1)
		}
	}
	return nil
}

func (f files) apply(ctx context.Context, path string, edits []replacement) (draft, error) {
	before, err := f.current(path)
	if err != nil {
		return draft{}, err
	}
	creates := edits[0].Old == ""
	switch {
	case creates && before.exists:
		return draft{}, fmt.Errorf("%s exists; give an old_string, or write it whole", f.shown(path))
	case !creates && !before.exists:
		return draft{}, f.missing(path)
	}
	if before.exists {
		if err := f.unchanged(ctx, path, before, false); err != nil {
			return draft{}, err
		}
	}
	seen, err := f.place.Host.Seen(ctx, path)
	if err != nil {
		return draft{}, err
	}
	text, most := before.text, maxNew
	if before.exists {
		most = min(maxNew, max(minNew, maxGrowth*len(before.text)))
	}
	var notes []string
	failed := 0
	for i, e := range edits {
		next, note, err := e.apply(text, seen != "" || creates)
		if err == nil && len(next)-len(text) > most {
			err = fmt.Errorf("it would add %d bytes, more than %d", len(next)-len(text), most)
		}
		if err != nil {
			failed++
			notes = append(notes, fmt.Sprintf("Edit %d was not made: %v", i+1, err))
			continue
		}
		if text = next; note != "" {
			notes = append(notes, fmt.Sprintf("Edit %d: %s", i+1, note))
		}
	}
	if failed == len(edits) {
		return draft{}, errors.New(strings.Join(notes, "\n"))
	}
	return draft{before: before, text: text, notes: notes, same: "is as it was."}, nil
}

const (
	lineEnd    = "\n"
	windowsEnd = "\r\n"
)

// apply makes one edit. Known is a file the model has read: in another it
// may only replace a text that is there once, as it is.
func (e replacement) apply(text string, known bool) (next, note string, err error) {
	if e.Old == "" {
		return e.New, "", nil
	}
	if strings.Contains(text, windowsEnd) && !strings.Contains(e.Old, windowsEnd) {
		e.Old = strings.ReplaceAll(e.Old, lineEnd, windowsEnd)
		e.New = strings.ReplaceAll(strings.ReplaceAll(e.New, windowsEnd, lineEnd), lineEnd, windowsEnd)
	}
	n := strings.Count(text, e.Old)
	switch {
	case n == 1:
		return strings.Replace(text, e.Old, e.New, 1), "", nil
	case !known:
		return "", "", errors.New("the file was not read yet; read it first")
	case n > 1 && e.All:
		return strings.ReplaceAll(text, e.Old, e.New), fmt.Sprintf("replaced %d times", n), nil
	case n > 1:
		return "", "", fmt.Errorf("the text is there %d times; give more of the lines around it, or set replace_all", n)
	}
	return e.reindent(text)
}

// reindent makes an edit whose text is there once but for its indentation,
// and gives the new text the indentation of the file.
func (e replacement) reindent(text string) (next, note string, err error) {
	lines := strings.SplitAfter(text, lineEnd)
	old := Lines(strings.ReplaceAll(e.Old, windowsEnd, lineEnd))
	at, found := 0, 0
	for i := 0; i+len(old) <= len(lines); i++ {
		if sameLines(lines[i:i+len(old)], old) {
			at = i
			found++
		}
	}
	switch {
	case found > 1:
		return "", "", fmt.Errorf("the text is not there as it is, but %d times with another indentation; give it as it is", found)
	case found == 0:
		return "", "", notThere(lines, old)
	}
	from, to := "", ""
	for i, line := range old {
		if strings.TrimSpace(line) != "" {
			from, to = indentation(line), indentation(lines[at+i])
			break
		}
	}
	var out strings.Builder
	for line := range strings.Lines(e.New) {
		if rest, ok := strings.CutPrefix(line, from); ok && strings.TrimSpace(line) != "" {
			line = to + rest
		}
		out.WriteString(line)
	}
	replaced := strings.Join(lines[at:at+len(old)], "")
	if fresh := out.String(); fresh != "" && !strings.HasSuffix(fresh, lineEnd) && strings.HasSuffix(replaced, lineEnd) {
		out.WriteString(replaced[len(strings.TrimRight(replaced, "\r\n")):])
	}
	return strings.Join(lines[:at], "") + out.String() + strings.Join(lines[at+len(old):], ""), "the text was there with another indentation, which the new text was given", nil
}

func indentation(line string) string { return line[:len(line)-len(strings.TrimLeft(line, " \t"))] }

func sameLines(lines, old []string) bool {
	some := false
	for i, line := range old {
		want := strings.TrimSpace(line)
		if strings.TrimSpace(lines[i]) != want {
			return false
		}
		some = some || want != ""
	}
	return some
}

// maxShown is how many lines of a file an edit that matches nothing shows,
// and maxCompared how many it looks at.
const (
	maxShown    = 12
	maxCompared = 50_000
)

// notThere shows the part of the file that is most like old.
func notThere(lines, old []string) error {
	words := map[string]bool{}
	for _, line := range old {
		if line = strings.TrimSpace(line); line != "" {
			words[line] = true
			for word := range strings.FieldsSeq(line) {
				words[word] = true
			}
		}
	}
	lines = lines[:min(len(lines), maxCompared)]
	scores := make([]int, len(lines)+1)
	for i, line := range lines {
		scores[i+1] = scores[i]
		if line = strings.TrimSpace(line); words[line] {
			scores[i+1] += len(line)
		}
		for word := range strings.FieldsSeq(line) {
			if words[word] {
				scores[i+1] += len(word)
			}
		}
	}
	best, at, span := 0, 0, min(len(old), maxShown, len(lines))
	for i := 0; i+span <= len(lines); i++ {
		if score := scores[i+span] - scores[i]; score > best {
			best, at = score, i
		}
	}
	if best == 0 {
		return errors.New("the text is not in the file, and nothing in it is like it")
	}
	return fmt.Errorf("the text is not in the file; most like it is\n%s", Section(strings.Join(lines, ""), at, span))
}

// Change is a file that another tool changes: what it held when the change
// was made up, and what it is to hold.
type Change struct{ Path, Before, After string }

// Preview shows what a change makes of its file.
func (c Change) Preview() agentsapi.Detail {
	return draft{before: content{exists: true, text: c.Before}, text: c.After}.detail(c.Path)
}

// Rewrite makes changes of files that are there, all or, when one of them
// does not hold what it did any more, none.
func (k *Files) Rewrite(ctx context.Context, place tool.Place, changes []Change) (tool.Output, error) {
	f := files{Files: k, place: place, bounds: NewBounds(place, k.env)}
	changes = slices.SortedFunc(slices.Values(changes), func(a, b Change) int { return strings.Compare(a.Path, b.Path) })
	drafts := make([]draft, len(changes))
	for i, c := range changes {
		defer f.lock(c.Path)()
		now, err := f.current(c.Path)
		if err != nil {
			return tool.Output{}, err
		}
		if !now.exists || now.text != c.Before {
			return tool.Output{}, fmt.Errorf("%s changed in the meantime, and nothing was written", f.shown(c.Path))
		}
		drafts[i] = draft{before: now, text: c.After}
	}
	var said []string
	var detail agentsapi.Detail
	for i, c := range changes {
		seen, err := f.place.Host.Seen(ctx, c.Path)
		if err != nil {
			return tool.Output{Text: strings.Join(said, "\n")}, err
		}
		var out tool.Output
		if seen == checkpoint.Digest([]byte(c.Before)) {
			out, err = f.put(ctx, c.Path, drafts[i])
		} else {
			out, err = f.save(c.Path, drafts[i])
		}
		if err != nil {
			return tool.Output{Text: strings.Join(said, "\n")}, err
		}
		said = append(said, out.Text)
		detail.Changed = append(detail.Changed, out.Detail.Changes()...)
		detail.Added += out.Detail.Added
		detail.Removed += out.Detail.Removed
		if len(changes) == 1 {
			detail = out.Detail
		}
	}
	return tool.Output{Text: strings.Join(said, "\n"), Detail: detail}, nil
}
