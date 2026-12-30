package textsearch

import (
	"fmt"
	"strings"
)

// Reindex is the SQL that makes an FTS5 table anew that keeps none of its
// texts (contentless_delete), with its columns: it finds what it found, and
// keeps the first letters of its words too, by which a search for the
// beginning of many does not read each of them. The texts are put together
// again from the index itself, which knows every word and where it is.
func Reindex(table string, columns ...string) string {
	texts := make([]string, len(columns))
	for i, column := range columns {
		texts[i] = fmt.Sprintf(`group_concat(term, ' ' ORDER BY offset) FILTER (WHERE col = '%s') AS %[1]s`, column)
	}
	return fmt.Sprintf(`
	CREATE VIRTUAL TABLE temp.indexed_words USING fts5vocab(main, %[1]s, instance);
	CREATE TEMP TABLE indexed_texts AS SELECT doc, %[3]s FROM temp.indexed_words GROUP BY doc;
	DROP TABLE temp.indexed_words;
	DROP TABLE main.%[1]s;
	CREATE VIRTUAL TABLE main.%[1]s USING fts5 (
		%[2]s,
		content = '', contentless_delete = 1,
		`+Option+`, prefix = '1'
	);
	INSERT INTO main.%[1]s (rowid, %[2]s) SELECT doc, %[2]s FROM temp.indexed_texts;
	DROP TABLE temp.indexed_texts;`, table, strings.Join(columns, ", "), strings.Join(texts, ", "))
}
