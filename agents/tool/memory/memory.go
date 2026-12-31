// Package memory is the tool that keeps notes from one session for later
// ones. A note steers every session it is shown in, so the user is asked
// before one is kept, and no secret is.
package memory

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/internal/secret"
	"github.com/stubbedev/lys/agents/store"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/toolname"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/textsearch"
	"github.com/stubbedev/lys/mcp"
)

const (
	ruleRead  = "memory_read"
	ruleWrite = "memory_write"

	maxTitle   = 120
	maxContent = 16 << 10
	maxFound   = 8
	// maxIndex is how long the titles are that a session begins with, half
	// of it for each scope.
	maxIndex = 4_000
)

// Store keeps the memories.
type Store interface {
	SetMemory(ctx context.Context, m store.Memory) (id string, err error)
	UseMemory(ctx context.Context, id, scope string) (store.Memory, error)
	DeleteMemory(ctx context.Context, id, scope string) (title string, err error)
	Memories(ctx context.Context, scope string) ([]store.Memory, error)
	FindMemories(ctx context.Context, scope string, query textsearch.Query, most int) ([]store.Memory, error)
}

type action string

const (
	actionSave   action = "save"
	actionRead   action = "read"
	actionSearch action = "search"
	actionList   action = tool.ActionList
	actionDelete action = "delete"
)

const (
	scopeProject = "project"
	scopeGlobal  = "global"
)

var categories = []string{"user", "feedback", "project", "reference"}

type args struct {
	Action   action `json:"action" enum:"save,read,search,list,delete" doc:"save keeps a note, in place of the one with the same title. read gives one whole, by its id."`
	ID       string `json:"id,omitempty" doc:"The note to read or delete."`
	Title    string `json:"title,omitempty" doc:"What the note to save is about, in a line. Later sessions see it and decide by it whether to read the note."`
	Content  string `json:"content,omitempty" doc:"What the note says."`
	Category string `json:"category,omitempty" enum:"user,feedback,project,reference" doc:"What it is of: the user and what they like, how they want the work done, the project, or where something is found. project unless given."`
	Scope    string `json:"scope,omitempty" enum:"project,global" doc:"Where it holds: in this project, unless given, or in all."`
	Pinned   bool   `json:"pinned,omitempty" doc:"Show it before the others, and keep it when there are too many."`
	Query    string `json:"query,omitempty" doc:"The words to search for."`
}

type memory struct {
	store Store
	place tool.Place
	now   func() time.Time
	newID func() string
}

// Kit makes the tool over what store holds.
func Kit(held Store, now func() time.Time, newID func() string) tool.Kit {
	return func(_ context.Context, place tool.Place) (tool.Set, error) {
		return tool.Set{Tools: []tool.Tool{memory{held, place, now, newID}.tool()}}, nil
	}
}

func (m memory) tool() tool.Tool {
	return tool.Define(tool.Spec{
		Name: toolname.Memory, Description: "Notes that later sessions see: what the user prefers, how they corrected you, and what of a project is not found in its files. " +
			"Save such a thing when you learn it, never a secret, nor what the code or its history says. A note may be old: check what it says before you rely on it.",
		Public: mcp.Public{Arguments: []string{"action"}},
	}, m.plan)
}

func (m memory) plan(_ context.Context, a args) (tool.Plan, error) {
	project, err := Project(m.place.Workspace, m.place.Trusted())
	if err != nil {
		return tool.Plan{}, fmt.Errorf("tell which project this is: %w", err)
	}
	reads := func(message string, do func(ctx context.Context) (string, error), more ...i18n.Arg) tool.Plan {
		return tool.Plan{Action: locale.Text(message, more...), Claims: []tool.Claim{{Rule: ruleRead, Effect: op.Read}}, Run: said(do)}
	}
	switch a.Action {
	case actionSave:
		return m.save(a, project)
	case actionRead:
		return reads("agents-memory-read", func(ctx context.Context) (string, error) {
			held, err := m.store.UseMemory(ctx, a.ID, project)
			return fmt.Sprintf("%s\n(%s, %s)\n\n%s", held.Title, held.Category, held.Updated.Format(time.DateOnly), held.Content), err
		}, i18n.Str("id", a.ID)), nil
	case actionSearch:
		query := textsearch.Parse(a.Query, textsearch.LastBegins)
		if query.Empty() {
			return tool.Plan{}, errors.New("an empty search: it needs a word to look for")
		}
		return reads("agents-memory-search", func(ctx context.Context) (string, error) {
			found, err := m.store.FindMemories(ctx, project, query, maxFound)
			return listed(found, "No note has these words."), err
		}, i18n.Str("query", a.Query)), nil
	case actionList:
		return reads("agents-memory-list", func(ctx context.Context) (string, error) {
			of, everywhere, err := both(ctx, m.store, project)
			return listed(append(of, everywhere...), "There are no notes."), err
		}), nil
	case actionDelete:
		return tool.Plan{
			Action: locale.Text("agents-memory-delete", i18n.Str("id", a.ID)), Claims: []tool.Claim{writes()},
			Run: said(func(ctx context.Context) (string, error) {
				title, err := m.store.DeleteMemory(ctx, a.ID, project)
				return "Deleted: " + title, err
			}),
		}, nil
	}
	return tool.Plan{}, fmt.Errorf("there is no action %q", a.Action)
}

func said(do func(ctx context.Context) (string, error)) func(context.Context, func(string)) (tool.Output, error) {
	return func(ctx context.Context, _ func(string)) (tool.Output, error) {
		text, err := do(ctx)
		if err != nil {
			return tool.Output{}, err
		}
		return tool.Output{Text: text}, nil
	}
}

func (m memory) save(a args, project string) (tool.Plan, error) {
	a.Title, a.Content = strings.Join(strings.Fields(a.Title), " "), strings.TrimSpace(a.Content)
	if a.Category == "" {
		a.Category = "project"
	}
	switch {
	case a.Title == "" || a.Content == "":
		return tool.Plan{}, errors.New("a note needs a title and a content")
	case utf8.RuneCountInString(a.Title) > maxTitle:
		return tool.Plan{}, fmt.Errorf("the title is longer than %d characters", maxTitle)
	case len(a.Content) > maxContent:
		return tool.Plan{}, fmt.Errorf("the content is %d bytes long, more than %d", len(a.Content), maxContent)
	case !slices.Contains(categories, a.Category):
		return tool.Plan{}, fmt.Errorf("there is no category %q", a.Category)
	}
	note := store.Memory{Category: a.Category, Pinned: a.Pinned, Scope: project}
	message := "agents-memory-save"
	switch a.Scope {
	case "", scopeProject:
	case scopeGlobal:
		note.Scope, message = "", "agents-memory-save-global"
	default:
		return tool.Plan{}, fmt.Errorf("there is no scope %q", a.Scope)
	}
	scrubber := secret.New(m.place.Environ)
	var inTitle, inContent bool
	note.Title, inTitle = scrubber.Scrub(a.Title)
	note.Content, inContent = scrubber.Scrub(a.Content)
	return tool.Plan{
		Action: locale.Text(message, i18n.Str("title", note.Title), i18n.Str("content", note.Content)),
		Claims: []tool.Claim{writes()},
		Run: said(func(ctx context.Context) (string, error) {
			note.ID, note.Updated = m.newID(), m.now()
			made := note.ID
			id, err := m.store.SetMemory(ctx, note)
			if err != nil {
				return "", err
			}
			text := "Saved as " + id + "."
			if id != made {
				text = "Saved in place of what " + id + " said."
			}
			if inTitle || inContent {
				text += " What looked like a secret was left out."
			}
			like, err := m.store.FindMemories(ctx, project, textsearch.Words(note.Title), maxFound)
			like = slices.DeleteFunc(like, func(other store.Memory) bool { return other.ID == id })
			if err == nil && len(like) > 0 {
				text += " These are like it; delete what it makes needless:\n" + listed(like, "")
			}
			return text, err
		}),
	}, nil
}

func both(ctx context.Context, held Store, project string) (of, everywhere []store.Memory, err error) {
	if of, err = held.Memories(ctx, project); err == nil {
		everywhere, err = held.Memories(ctx, "")
	}
	return of, everywhere, err
}

func entry(m store.Memory) string {
	where := scopeProject
	if m.Scope == "" {
		where = scopeGlobal
	}
	return fmt.Sprintf("%s: %s (%s, %s)", m.ID, m.Title, m.Category, where)
}

func listed(found []store.Memory, none string) string {
	if len(found) == 0 {
		return none
	}
	lines := make([]string, len(found))
	for i, m := range found {
		lines[i] = entry(m)
	}
	return strings.Join(lines, "\n")
}

// Index is what a session in the project at root is told at its beginning of
// the notes there are, "" for none.
func Index(ctx context.Context, held Store, root string, trusted bool) (string, error) {
	project, err := Project(root, trusted)
	if err != nil {
		return "", fmt.Errorf("tell which project %s is: %w", root, err)
	}
	of, everywhere, err := both(ctx, held, project)
	if err != nil || len(of)+len(everywhere) == 0 {
		return "", err
	}
	first, left := fitting(of, maxIndex/2)
	second, more := fitting(everywhere, maxIndex-len(first))
	if more > 0 {
		first, left = fitting(of, maxIndex-len(second))
	}
	text := "Notes from earlier sessions, by their titles. Read one with the memory tool when it bears on the work:\n" + first + second
	if left+more > 0 {
		text += fmt.Sprintf("(%d more are found by a search)\n", left+more)
	}
	return strings.TrimSpace(text), nil
}

// fitting are the first of the notes in at most most bytes, and how many are
// left out.
func fitting(notes []store.Memory, most int) (string, int) {
	var out strings.Builder
	for i, m := range notes {
		line := "- " + entry(m) + "\n"
		if out.Len()+len(line) > most {
			return out.String(), len(notes) - i
		}
		out.WriteString(line)
	}
	return out.String(), 0
}

// writes is that notes are kept or deleted.
func writes() tool.Claim {
	return tool.Claim{Rule: ruleWrite, Effect: op.Destructive, Allows: locale.Text("agents-always-notes")}
}
