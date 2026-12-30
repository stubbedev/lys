package contentindex

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/sqlitedb/sqlitedbtest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/shell/service/launcher"
)

func openStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenStore(filepath.Join(t.TempDir(), "cache", fileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestAStoreOpensAtTheLatestSchemaAndRefusesALaterOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), fileName)
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	var version int
	if err := s.db.Write.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != len(migrations) {
		t.Fatalf("schema version %d (%v), want %d", version, err, len(migrations))
	}
	if _, err := s.db.Write.Exec(`PRAGMA user_version = 99`); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if s, err := OpenStore(path); err == nil || !strings.Contains(err.Error(), "version 99") {
		if s != nil {
			_ = s.Close()
		}
		t.Errorf("a schema from a later lys-shell opened: %v", err)
	}
}

func TestPutReplacesTextAndTheTotalFollows(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	if err := s.Put(ctx, Files, "/docs", "a.md", Stamp{Mtime: 1, Size: 5}, "first invoice"); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(ctx, Files, "/docs", "a.md", Stamp{Mtime: 2, Size: 6}, "second receipt"); err != nil {
		t.Fatal(err)
	}
	if found, err := s.Search(ctx, Files, "invoice", 10); err != nil || len(found.Hits) != 0 {
		t.Errorf("the replaced text still matches: %v, %v", found, err)
	}
	found, err := s.Search(ctx, Files, "rece", 10)
	hits := found.Hits
	if err != nil || len(hits) != 1 || hits[0].Path != "/docs/a.md" {
		t.Fatalf("a word's start finds %v, %v", hits, err)
	}
	if total, err := s.Total(ctx); err != nil || total != int64(len("second receipt")) {
		t.Errorf("total %d (%v)", total, err)
	}
	if found, _ := s.Search(ctx, Shots, "receipt", 10); len(found.Hits) != 0 {
		t.Errorf("a file's text matched a screenshot search: %v", found)
	}
	if err := s.DropTree(ctx, Files, "/docs"); err != nil {
		t.Fatal(err)
	}
	if total, _ := s.Total(ctx); total != 0 {
		t.Errorf("after forgetting the tree the total is %d", total)
	}
	if text, err := s.Text(ctx, hits[0].ID); err != nil || text != "" {
		t.Errorf("a forgotten document's text %q, %v", text, err)
	}
}

func TestDropTreeKeepsItsNeighbours(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	for _, folder := range []string{"/a/docs", "/a/docs/sub", "/a/docs-old", "/a/docs.bak", "/a"} {
		if err := s.Put(ctx, Files, folder, "x.txt", Stamp{}, "word"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DropTree(ctx, Files, "/a/docs"); err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, d := range mustPage(t, s, Files) {
		left = append(left, d.Folder)
	}
	if want := []string{"/a", "/a/docs-old", "/a/docs.bak"}; strings.Join(left, ",") != strings.Join(want, ",") {
		t.Errorf("left %v, want %v", left, want)
	}
	for _, tc := range []struct {
		dir  string
		want bool
	}{{"/a", true}, {"/a/docs", false}, {"/a/docs-old", true}, {"/b", false}} {
		if got, err := s.HasTree(ctx, Files, tc.dir); err != nil || got != tc.want {
			t.Errorf("HasTree(%s) = %v (%v), want %v", tc.dir, got, err, tc.want)
		}
	}
}

func mustPage(t *testing.T, s *Store, kind Kind) []Doc {
	t.Helper()
	docs, err := s.Page(context.Background(), kind, "", "")
	if err != nil {
		t.Fatal(err)
	}
	return docs
}

func TestASweepPagesThroughEveryDocumentOnce(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	const n = pageRows*2 + 7
	if _, err := s.db.Write.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO documents (kind, folder, name, mtime, size, bytes) SELECT ?, '/f' || (i % 13), 'n' || i, 0, 0, 0 FROM n`, n, Files); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	folder, name := "", ""
	for {
		docs, err := s.Page(ctx, Files, folder, name)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range docs {
			if seen[d.Path()] {
				t.Fatalf("%s paged twice", d.Path())
			}
			seen[d.Path()] = true
		}
		if len(docs) < pageRows {
			break
		}
		folder, name = docs[len(docs)-1].Folder, docs[len(docs)-1].Name
	}
	if len(seen) != n {
		t.Errorf("paged %d documents, want %d", len(seen), n)
	}
}

// planDocuments is how many documents the plans are read against: a
// home directory's worth of text files.
const planDocuments = 50_000

func TestEveryQueryUsesItsIndexAtAHomesSize(t *testing.T) {
	if testbuild.Race {
		t.Skip("seeding the index runs SQLite under the race detector for minutes, and the plans share no memory between goroutines; the test gate checks them")
	}
	s := openStore(t)
	if _, err := s.db.Write.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO documents (kind, folder, name, mtime, size, bytes) SELECT 1 + (i % 50 = 0), '/home/u/d' || (i % 997), 'f' || i || '.md', i, i, 20 FROM n`, planDocuments); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Write.Exec(`INSERT INTO document_text (rowid, body) SELECT id, 'invoice number ' || id || ' due' FROM documents`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Write.Exec(`ANALYZE`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, query string
		args        []any
		want        []string
	}{
		{"put", putSQL, []any{Files, "/x", "y", 1, 1, 1}, nil},
		{"text drop", textDropSQL, []any{1}, []string{"SCAN document_text VIRTUAL TABLE INDEX"}},
		{"text", textSQL, []any{1}, []string{"SCAN document_text VIRTUAL TABLE INDEX"}},
		{"total", totalSQL, nil, []string{"SEARCH totals USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"doc", docSQL, []any{Files, "/home/u/d7", "f7.md"}, []string{"SEARCH documents USING INDEX documents_by_path (kind=? AND folder=? AND name=?)"}},
		{"folder", folderSQL, []any{Files, "/home/u/d7", 100}, []string{"SEARCH documents USING INDEX documents_by_path (kind=? AND folder=?)"}},
		{"in folder", inFolderSQL, []any{Files, "/home/u/d7"}, []string{"SEARCH documents USING COVERING INDEX documents_by_path (kind=? AND folder=?)"}},
		{"under", underSQL, []any{Files, "/home/u/", "/home/u0"}, []string{"SEARCH documents USING COVERING INDEX documents_by_path (kind=? AND folder>? AND folder<?)"}},
		{"page", pageSQL, []any{Files, "/home/u/d7", "f7.md", pageRows}, []string{"SEARCH documents USING INDEX documents_by_path (kind=? AND (folder,name)>(?,?))"}},
		{"drop", dropSQL, []any{`[1,2]`}, []string{"SEARCH documents USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"drop folder", dropFolderSQL, []any{Files, "/home/u/d7", dropBatch}, []string{"SEARCH documents USING COVERING INDEX documents_by_path (kind=? AND folder=?)"}},
		{"drop under", dropUnderSQL, []any{Files, "/home/u/", "/home/u0", dropBatch}, []string{"SEARCH documents USING COVERING INDEX documents_by_path (kind=? AND folder>? AND folder<?)"}},
		{"search", searchSQL, []any{typed("invoice 12").Match(), Files, 20}, []string{"SCAN document_text VIRTUAL TABLE INDEX", "SEARCH d USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"total trigger", `UPDATE totals SET bytes = bytes + 1 WHERE id = 1`, nil, []string{"SEARCH totals USING INTEGER PRIMARY KEY (rowid=?)"}},
	} {
		plan := sqlitedbtest.Plan(t, s.db.Write, tc.query, tc.args...)
		t.Logf("%s:\n%s", tc.name, plan)
		for _, want := range tc.want {
			if !strings.Contains(plan, want) {
				t.Errorf("%s plan lacks %q:\n%s", tc.name, want, plan)
			}
		}
		if strings.Contains(plan, "TEMP B-TREE") {
			t.Errorf("%s plan sorts:\n%s", tc.name, plan)
		}
		for line := range strings.SplitSeq(plan, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "SCAN ") && !strings.Contains(line, "INDEX") && !strings.HasPrefix(line, "SCAN json_each") {
				t.Errorf("%s plan scans a table:\n%s", tc.name, plan)
			}
		}
	}
}

func TestWhatIsFoundByAMistypedWordOrAPartIsMarkedByIt(t *testing.T) {
	ctx, s := t.Context(), openStore(t)
	for name, text := range map[string]string{"a.md": "the invoice", "b.md": "Sommerferien"} {
		if err := s.Put(ctx, Files, "/docs", name, Stamp{Mtime: 1, Size: 5}, text); err != nil {
			t.Fatal(err)
		}
	}
	for typed, want := range map[string]struct {
		instead string
		mark    launcher.PreviewMark
	}{"inovice": {"invoice", launcher.PreviewMark{From: 4, To: 11}}, "ferien": {"", launcher.PreviewMark{From: 6, To: 12}}} {
		found, err := s.Search(ctx, Files, typed, 10)
		if err != nil || len(found.Hits) != 1 || found.Instead != want.instead {
			t.Errorf("%q finds %+v, %v", typed, found, err)
			continue
		}
		text, err := s.Text(ctx, found.Hits[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		if got := lines(found.Hits[0].By, text); len(got) != 1 || !slices.Equal(got[0].Marks, []launcher.PreviewMark{want.mark}) {
			t.Errorf("%q marks %+v, want %+v", typed, got, want.mark)
		}
	}
	if found, err := s.Search(ctx, Shots, "inovice", 10); err != nil || len(found.Hits) > 0 || found.Instead != "" {
		t.Errorf("of another kind it finds %+v, %v", found, err)
	}
}
