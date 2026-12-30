package textsearch

import (
	"database/sql"
	"path/filepath"
	"slices"
	"testing"
	"unicode"

	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// indexed is a database with texts, each a title and, after a bar, a body.
func indexed(t testing.TB, texts ...string) *sql.DB {
	t.Helper()
	db, err := sqlitedb.Open(t.Context(), sqlitedb.Config{Path: filepath.Join(t.TempDir(), "texts.db"), Migrations: []sqlitedb.Migration{{Schema: `
		CREATE VIRTUAL TABLE texts USING fts5 (title, body, ` + Option + `);`}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	list, err := sqlitedb.List(texts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Write.Exec(`INSERT INTO texts (rowid, title, body)
		SELECT key + 1, substr(value, 1, instr(value, ' | ')), substr(value, instr(value, ' | ') + 3) FROM json_each(?)`, list); err != nil {
		t.Fatal(err)
	}
	return db.Write
}

// lateLetters is where the letters begin that Unicode has got since the
// tokenizer was written.
const lateLetters = 0x0528

func TestTheTokenizerFindsEveryLetterAsItWasWritten(t *testing.T) {
	unknown := []rune{'Ǡ', 'ǡ', 'Ϳ'}
	var letters []rune
	var texts []string
	for r := rune(1); r < lateLetters; r++ {
		if slices.Contains(unknown, r) || !isLetter(r) && !isAccent(r) {
			continue
		}
		letters, texts = append(letters, r), append(texts, " | x"+string(r)+"y")
	}
	db := indexed(t, texts...)
	for i, r := range letters {
		var found bool
		err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM texts WHERE texts MATCH ? AND rowid = ?)`, Parse(texts[i][3:], LastBegins).Match(), i+1).Scan(&found)
		if err != nil || !found {
			t.Errorf("%U %c is not found: %v", r, r, err)
		}
	}
}

func TestLettersAreCompared(t *testing.T) {
	for r, want := range map[rune]rune{'A': 'a', 'z': 'z', '7': '7', 'É': 'e', 'ộ': 'o', 'ø': 'ø', 'Æ': 'æ', 'Й': 'й', 'Σ': 'σ', '한': '한'} {
		if got := plain(r); got != want || unicode.IsUpper(got) {
			t.Errorf("%c is compared as %c, want %c", r, got, want)
		}
	}
}
