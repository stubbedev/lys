package index

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/sqlitedb/sqlitedbtest"
	"github.com/stubbedev/lys/notes/digest"
	"github.com/stubbedev/lys/notes/notesapi"
)

func opened(t *testing.T, path string) *Index {
	t.Helper()
	x, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = x.Close() })
	return x
}

func apply(t *testing.T, x *Index, c Change) {
	t.Helper()
	if err := x.Apply(t.Context(), c); err != nil {
		t.Fatal(err)
	}
}

func note(id notesapi.ID, at int64, text string) Note {
	return Note{ID: id, Stamp: "s" + string(id), Modified: time.Unix(0, at), Digest: digest.Of([]byte(text))}
}

// filled is an index of five notes.
func filled(t *testing.T) *Index {
	t.Helper()
	x := opened(t, filepath.Join(t.TempDir(), "index.db"))
	apply(t, x, Change{Put: []Note{
		note("a.md", 1, "# Bank\n\ncall the bank #work"),
		note("b.md", 2, "---\npinned: true\n---\n# Trip\n\nto the café ![](p.png) #home #work"),
		note("in/c.md", 3, "# Cafeteria\n\nmenu"),
		note("in/d.md", 3, "# Menu\n\nnothing to do with a bank"),
		note("in/deep/e.md", 4, ""),
	}, Folders: []string{"empty", "in", "in/deep"}})
	return x
}

func ids(entries []notesapi.Entry) string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = string(e.ID)
	}
	return strings.Join(out, " ")
}

func TestList(t *testing.T) {
	x := filled(t)
	for _, tc := range []struct {
		name  string
		view  notesapi.View
		after notesapi.Place
		limit int
		want  string
	}{
		{"all", notesapi.View{Kind: notesapi.All}, notesapi.Place{}, 9, "in/deep/e.md in/d.md in/c.md b.md a.md"},
		{"the first", notesapi.View{Kind: notesapi.All}, notesapi.Place{}, 2, "in/deep/e.md in/d.md"},
		{"those after", notesapi.View{Kind: notesapi.All}, notesapi.Place{Modified: 3, ID: "in/d.md"}, 2, "in/c.md b.md"},
		{"the last ones", notesapi.View{Kind: notesapi.All, Since: 3}, notesapi.Place{}, 9, "in/deep/e.md in/d.md in/c.md"},
		{"pinned", notesapi.View{Kind: notesapi.Pinned}, notesapi.Place{}, 9, "b.md"},
		{"in a folder", notesapi.View{Kind: notesapi.Within, Name: "in"}, notesapi.Place{}, 9, "in/d.md in/c.md"},
		{"in none", notesapi.View{Kind: notesapi.Within}, notesapi.Place{}, 9, "b.md a.md"},
		{"of a tag", notesapi.View{Kind: notesapi.Tagged, Name: "work"}, notesapi.Place{}, 9, "b.md a.md"},
		{"of a tag, those after", notesapi.View{Kind: notesapi.Tagged, Name: "work"}, notesapi.Place{Modified: 2, ID: "b.md"}, 9, "a.md"},
		{"of no tag", notesapi.View{Kind: notesapi.Tagged, Name: "wor"}, notesapi.Place{}, 9, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := x.List(t.Context(), tc.view, tc.after, tc.limit)
			if err != nil || ids(got) != tc.want {
				t.Errorf("the notes are %s, %v, want %s", ids(got), err, tc.want)
			}
		})
	}
	if _, err := x.List(t.Context(), notesapi.View{Kind: "other"}, notesapi.Place{}, 9); err == nil {
		t.Error("a view of no kind was listed")
	}
}

func TestSearchFindsTheBeginningsOfWords(t *testing.T) {
	x := filled(t)
	for words, want := range map[string]string{
		"bank": "a.md in/d.md", "cafe": "in/c.md b.md", "CAFÉ": "in/c.md b.md", "the ba": "a.md", "ank": "", "": "", `"`: "", "NOT bank": "in/d.md", "OR": "",
		`"the bank"`: "a.md", `"bank the"`: "", "bank -the": "in/d.md", "-bank": "",
	} {
		if got, err := x.Search(t.Context(), words, 9); err != nil || ids(got) != want {
			t.Errorf("%q finds %q, %v, want %q", words, ids(got), err, want)
		}
	}
	apply(t, x, Change{Put: []Note{note("z.md", 9, "# Same"), note("y.md", 8, "# Same"), note("x.md", 7, "# Same")}})
	if got, err := x.Search(t.Context(), "same", 2); err != nil || ids(got) != "z.md y.md" {
		t.Errorf("of those that are as good it finds %q, %v, want the first that came", ids(got), err)
	}
	if got, err := x.Search(t.Context(), "bank", 1); err != nil || ids(got) != "a.md" {
		t.Errorf("the best is %q, %v", ids(got), err)
	}
}

func TestALinkMeansTheNoteAtItsIDOrElseThoseOfItsName(t *testing.T) {
	x := opened(t, filepath.Join(t.TempDir(), "index.db"))
	apply(t, x, Change{Put: []Note{
		note("plan.md", 1, "# The Plan"),
		note("work/plan.md", 2, "# Work plan\n\nafter [this](../plan.md)"),
		note("20261215.md", 3, "# Été  à Nice\n\n[[the plan]], [[Plan]] and [again](lys:note/plan.md)"),
		note("a.md", 4, "[[été à nice]], [[A]], [gone](old/20261215.md), [web](https://example.org/plan.md) ![](plan.md)"),
		note("b.md", 5, "[work](work/plan.md) `[[a]]`"),
	}})
	for _, tc := range []struct {
		link notesapi.Link
		want string
	}{
		{notesapi.LinkNamed("Plan"), "work/plan.md plan.md"},
		{notesapi.LinkNamed("plan"), "plan.md"},
		{notesapi.LinkNamed("the  PLAN"), "plan.md"},
		{notesapi.LinkNamed("work/plan"), "work/plan.md"},
		{notesapi.LinkNamed("ÉTÉ à nice"), "20261215.md"},
		{notesapi.LinkNamed("nothing"), ""},
		{notesapi.LinkTo("work/plan.md"), "work/plan.md"},
		{notesapi.LinkTo("moved/20261215.md"), "20261215.md"},
	} {
		if got, err := x.Linked(t.Context(), tc.link, 9); err != nil || ids(got) != tc.want {
			t.Errorf("%+v means %q, %v, want %q", tc.link, ids(got), err, tc.want)
		}
	}
	for id, want := range map[notesapi.ID]string{
		"plan.md": "20261215.md work/plan.md", "work/plan.md": "b.md 20261215.md", "20261215.md": "a.md", "a.md": "", "b.md": "", "none.md": "",
	} {
		if got, err := x.LinksTo(t.Context(), id, 9); err != nil || ids(got) != want {
			t.Errorf("%s is linked from %q, %v, want %q", id, ids(got), err, want)
		}
	}
	if got, err := x.LinksTo(t.Context(), "plan.md", 1); err != nil || ids(got) != "20261215.md" {
		t.Errorf("the last one is %q, %v", ids(got), err)
	}
	apply(t, x, Change{Gone: []notesapi.ID{"20261215.md", "plan.md"}})
	if got, err := x.LinksTo(t.Context(), "work/plan.md", 9); err != nil || ids(got) != "b.md" {
		t.Errorf("without the others it is linked from %q, %v", ids(got), err)
	}
}

func TestEntry(t *testing.T) {
	x := filled(t)
	got, err := x.Entry(t.Context(), "b.md")
	want := notesapi.Entry{ID: "b.md", Title: "Trip", Excerpt: "to the café #home #work", Picture: "p.png", Tags: []string{"home", "work"}, Pinned: true, Modified: 2}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("it is %+v, %v, want %+v", got, err, want)
	}
	if _, err := x.Entry(t.Context(), "c.md"); !errors.Is(err, notesapi.ErrNoSuchNote) {
		t.Errorf("no note: %v", err)
	}
}

func TestApplyChangesWhatChanged(t *testing.T) {
	x := filled(t)
	apply(t, x, Change{Put: []Note{note("a.md", 9, "# Now\n\n#home")}, Gone: []notesapi.ID{"b.md", "none.md"}})
	if got, err := x.List(t.Context(), notesapi.View{Kind: notesapi.All}, notesapi.Place{}, 9); err != nil || ids(got) != "a.md in/deep/e.md in/d.md in/c.md" {
		t.Errorf("the notes are %s, %v", ids(got), err)
	}
	if got, err := x.Search(t.Context(), "call", 9); err != nil || len(got) != 0 {
		t.Errorf("what is no longer in a note finds %s, %v", ids(got), err)
	}
	if got, err := x.Tags(t.Context()); err != nil || !reflect.DeepEqual(got, []notesapi.Tag{{Name: "home", Notes: 1}}) {
		t.Errorf("the tags are %+v, %v", got, err)
	}
	want := []notesapi.Folder{{Path: "empty"}, {Path: "in", Notes: 2}, {Path: "in/deep", Notes: 1}}
	if got, err := x.Folders(t.Context()); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("the folders are %+v, %v", got, err)
	}
	apply(t, x, Change{Folders: []string{}})
	if got, err := x.Folders(t.Context()); err != nil || len(got) != 0 {
		t.Errorf("the folders are %+v, %v", got, err)
	}
	stamps, err := x.Stamps(t.Context())
	if err != nil || len(stamps) != 4 || stamps["a.md"] != "sa.md" {
		t.Errorf("the stamps are %v, %v", stamps, err)
	}
}

func TestAnIndexThatIsGoneOrBrokenIsMadeAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "in", "index.db")
	for name, spoil := range map[string]func() error{
		"gone":           func() error { return os.Remove(path) },
		"no database":    func() error { return os.WriteFile(path, []byte(strings.Repeat("no database", 1000)), 0o600) },
		"of a later lys": func() error { return later(path) },
	} {
		t.Run(name, func(t *testing.T) {
			x, err := Open(t.Context(), path)
			if err != nil {
				t.Fatal(err)
			}
			apply(t, x, Change{Put: []Note{note("a.md", 1, "a")}})
			if err := x.Close(); err != nil {
				t.Fatal(err)
			}
			if err := spoil(); err != nil {
				t.Fatal(err)
			}
			x = opened(t, path)
			if stamps, err := x.Stamps(t.Context()); err != nil || len(stamps) != 0 {
				t.Errorf("it knows %v, %v", stamps, err)
			}
			apply(t, x, Change{Put: []Note{note("a.md", 1, "a")}})
			if err := x.Close(); err != nil {
				t.Fatal(err)
			}
			if err := remove(path); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestEveryQueryUsesItsIndex(t *testing.T) {
	x := opened(t, filepath.Join(t.TempDir(), "index.db"))
	var notes []Note
	var folders []string
	for i := range 5000 {
		text := fmt.Sprintf("# Note %d\n\n#tag%d some words, [[note %d]] and [one](%d.md)", i, i%50, i/2, i%40)
		if i%100 == 0 {
			text = "---\npinned: true\n---\n" + text
		}
		notes = append(notes, note(notesapi.ID(fmt.Sprintf("folder%d/%d.md", i%40, i)), int64(i), text))
	}
	for i := range 40 {
		folders = append(folders, fmt.Sprintf("folder%d", i))
	}
	apply(t, x, Change{Put: notes, Folders: folders})
	if _, err := x.db.Write.ExecContext(t.Context(), `ANALYZE`); err != nil {
		t.Fatal(err)
	}
	const tagsOf = "SEARCH t USING COVERING INDEX tags_by_note (note=?)"
	for name, tt := range map[string]struct {
		query string
		args  []any
		uses  []string
	}{
		"all":    {allSQL, []any{0, 4000, "", 50}, []string{"SEARCH n USING INDEX notes_by_time (modified>? AND (modified,name)<(?,?))", tagsOf}},
		"pinned": {pinnedSQL, []any{0, 4000, "", 50}, []string{"SEARCH n USING INDEX notes_pinned (modified>? AND (modified,name)<(?,?))", tagsOf}},
		"within": {withinSQL, []any{0, 4000, "", 50, "folder3"}, []string{"SEARCH n USING INDEX notes_by_folder (folder=? AND modified>? AND (modified,name)<(?,?))", tagsOf}},
		"tagged": {taggedSQL, []any{0, 4000, "", 50, "tag3"}, []string{"SEARCH g USING PRIMARY KEY (tag=? AND modified>? AND (modified,name)<(?,?))", "SEARCH n USING INTEGER PRIMARY KEY (rowid=?)", tagsOf}},
		"search": {searchSQL, []any{`"some"*`, 50}, []string{"SCAN words VIRTUAL TABLE INDEX 0:M2", "SEARCH n USING INTEGER PRIMARY KEY (rowid=?)", tagsOf}},
		"known":  {knownSQL, []any{"note 3", 50}, []string{"SEARCH g USING PRIMARY KEY (known=?)", "SEARCH n USING INTEGER PRIMARY KEY (rowid=?)", tagsOf}},
		"links to": {linksToSQL, []any{"folder3/3.md", 50}, []string{
			"SEARCH t USING COVERING INDEX notes_by_name (name=?)", "SEARCH k USING COVERING INDEX names_by_note (note=?)", "SEARCH l USING PRIMARY KEY (known=?)",
			"SEARCH o USING COVERING INDEX notes_by_name (name=?)", "SEARCH n USING INTEGER PRIMARY KEY (rowid=?)", tagsOf,
		}},
		"entry":      {entrySQL, []any{"folder3/3.md"}, []string{"SEARCH n USING INDEX notes_by_name (name=?)", tagsOf}},
		"drop":       {dropSQL, []any{`["folder3/3.md"]`}, []string{"SEARCH notes USING COVERING INDEX notes_by_name (name=?)"}},
		"folders":    {foldersSQL, nil, []string{"SCAN f", "SEARCH n USING COVERING INDEX notes_by_folder (folder=?)"}},
		"every tag":  {tagsSQL, nil, []string{"SCAN tags"}},
		"add folder": {foldersAddSQL, []any{`["a"]`}, []string{"SCAN json_each VIRTUAL TABLE"}},
	} {
		t.Run(name, func(t *testing.T) {
			plan := sqlitedbtest.Plan(t, x.db.Read, tt.query, tt.args...)
			for _, uses := range tt.uses {
				if !strings.Contains(plan, uses) {
					t.Errorf("the plan has no %q:\n%s", uses, plan)
				}
			}
			if strings.Contains(plan, "TEMP B-TREE") && name != "links to" && name != "search" || strings.Contains(plan, "SCAN n") && name != "drop" {
				t.Errorf("it sorts or reads every note:\n%s", plan)
			}
		})
	}
}

// An index of a digest that said something else forgets its notes, for the
// service to read them again.
func TestAnIndexOfAnotherDigestIsReadAnew(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.db")
	db, err := sqlitedb.Open(t.Context(), sqlitedb.Config{Path: path, Migrations: migrations()[:1]})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Write.ExecContext(t.Context(), "INSERT INTO notes (name, folder, stamp, modified, title, excerpt, picture, pinned) VALUES (?, ?, ?, ?, ?, ?, ?, ?)", "a.md", "", "sa.md", 1, "Bank", "call the bank", "", false); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	x := opened(t, path)
	if stamps, err := x.Stamps(t.Context()); err != nil || len(stamps) != 0 {
		t.Errorf("it has %v, %v", stamps, err)
	}
	if found, err := x.Search(t.Context(), "bank", 9); err != nil || len(found) != 0 {
		t.Errorf("it finds %v, %v", found, err)
	}
	apply(t, x, Change{Put: []Note{note("a.md", 1, "# Bank\n\ncall the bank")}})
	if found, err := x.Search(t.Context(), "bank", 9); err != nil || ids(found) != "a.md" {
		t.Errorf("read again it finds %v, %v", found, err)
	}
}

func TestAnOlderIndexFindsEveryNoteStill(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.db")
	db, err := sqlitedb.Open(t.Context(), sqlitedb.Config{Path: path, Migrations: sqlitedbtest.Before(t, migrations(), `prefix = '1'`)})
	if err != nil {
		t.Fatal(err)
	}
	x := over(db)
	apply(t, x, Change{Put: []Note{note("a.md", 1, "# Bank\n\ncall the bank"), note("b.md", 2, "# Trip\n\nto the café by the bank")}})
	changes := 0
	for range 2 {
		if err := x.Close(); err != nil {
			t.Fatal(err)
		}
		x = opened(t, path)
		for words, want := range map[string]string{"b": "a.md b.md", "cafe": "b.md", `"the bank"`: "a.md b.md", "oven": ""} {
			if got, err := x.Search(t.Context(), words, 9); err != nil || ids(got) != want {
				t.Errorf("%q finds %q, %v, want %q", words, ids(got), err, want)
			}
		}
		if stamps, err := x.Stamps(t.Context()); err != nil || len(stamps) != 2 {
			t.Errorf("it knows %v, %v: the notes are read again", stamps, err)
		}
		was := changes
		if changes = sqlitedbtest.SchemaChanges(t, x.db.Read); was != 0 && was != changes {
			t.Error("a second start makes the index again")
		}
	}
}

func TestFindGoesOnWhereThereIsTooLittle(t *testing.T) {
	x := filled(t)
	apply(t, x, Change{Put: []Note{note("f.md", 5, "# Reise\n\nmit der Sparkassenbank")}})
	for _, tc := range []struct {
		words, want, instead string
		limit                int
	}{
		{"bank", "a.md in/d.md f.md", "", 9},
		{"bank", "a.md in/d.md", "", 2},
		{"bnak", "a.md in/d.md", "bank", 9},
		{"kassen", "f.md", "", 9},
		{"zebra", "", "", 9},
		{"", "", "", 9},
	} {
		found, err := x.Find(t.Context(), tc.words, tc.limit)
		if err != nil || ids(found.Entries) != tc.want || found.Instead != tc.instead {
			t.Errorf("%q finds %q with %q instead, %v, want %q with %q", tc.words, ids(found.Entries), found.Instead, err, tc.want, tc.instead)
		}
	}
	if found, err := x.Search(t.Context(), "bnak", 9); err != nil || len(found) > 0 {
		t.Errorf("a search as typed finds %q, %v", ids(found), err)
	}
}
