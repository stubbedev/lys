package i18n

import (
	"io/fs"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// Every message of every catalogue is read as the parser reads it when
// it is given the catalogue whole.
func TestEveryCatalogueIsReadAsTheWholeOfItParses(t *testing.T) {
	for name, assets := range domains {
		locales, err := assets.Available()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, locale := range locales {
			files, err := assets.partials(locale.String())
			if err != nil {
				t.Fatal(err)
			}
			c, err := openCatalogue(files)
			if err != nil {
				t.Fatal(err)
			}
			source, err := assets.Source(locale.String())
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]*entry{}
			for _, e := range parseResource(source).entries {
				if want[e.key()] == nil {
					want[e.key()] = &e
				}
			}
			if len(want) == 0 {
				t.Errorf("%s/%s: no messages", name, locale)
			}
			for key, e := range want {
				if got := c.entry(key); !reflect.DeepEqual(got, e) {
					t.Errorf("%s/%s: %s is read as %+v, want %+v", name, locale, key, got, e)
				}
			}
			for i, s := range c.spans {
				if c.at(i) == unreadable {
					t.Errorf("%s/%s: %q does not parse", name, locale, c.text(s))
				}
			}
		}
	}
}

func catalogueFrom(t *testing.T, files map[string]string) *catalogue {
	t.Helper()
	partials, err := mapAssets(files).partials("en-US")
	if err != nil {
		t.Fatal(err)
	}
	c, err := openCatalogue(partials)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestACatalogueSkipsWhatDoesNotParseAndKeepsAFirstDefinition(t *testing.T) {
	c := catalogueFrom(t, map[string]string{
		"en-US/_a.ftl": "# note\nbroken = { $\nbroken = mended\r\n  again\r\ntwice = first\n\n## group\n-brand = lys\n    .short = l\nlast = no newline",
		"en-US/_b.ftl": "twice = second\n0digit = junk\nbrand = a message\nempty =\n",
	})
	for id, want := range map[string]string{
		"broken": "mended\nagain",
		"twice":  "first",
		"last":   "no newline",
		"brand":  "a message",
	} {
		e := c.message(id)
		if e == nil {
			t.Errorf("no message %s", id)
			continue
		}
		var got strings.Builder
		for _, el := range e.value.elements {
			got.WriteString(el.text)
		}
		if got.String() != want {
			t.Errorf("%s = %q, want %q", id, got.String(), want)
		}
	}
	for _, id := range []string{"absent", "empty", "note", "digit", "-brand", ""} {
		if e := c.message(id); e != nil {
			t.Errorf("message %q = %+v, want none", id, e)
		}
	}
	if e := c.term("brand"); e == nil || !e.term || e.attribute("short") == nil {
		t.Errorf("term brand = %+v, want it with its attribute", e)
	}
	if e := c.term("twice"); e != nil {
		t.Errorf("term twice = %+v, want none", e)
	}
}

func TestAMessageAskedForTwiceIsParsedOnce(t *testing.T) {
	c := catalogueFrom(t, map[string]string{"en-US/_a.ftl": "a = one { $n } two\nb = other\n"})
	const askers = 8
	got := make([]*entry, askers)
	var asking sync.WaitGroup
	for i := range got {
		asking.Go(func() { got[i] = c.message("a") })
	}
	asking.Wait()
	for _, e := range got {
		if e == nil || e != got[0] {
			t.Fatalf("askers got %p and %p", e, got[0])
		}
	}
	testbuild.SkipAllocBudget(t)
	if n := testing.AllocsPerRun(100, func() { c.message("a") }); n != 0 {
		t.Errorf("asking again allocates %v objects", n)
	}
}

// noReaderAt is a tree whose files can only be read through.
type noReaderAt struct{ fs.FS }

type streamed struct{ fs.File }

func (f noReaderAt) Open(name string) (fs.File, error) {
	file, err := f.FS.Open(name)
	return streamed{file}, err
}

func TestACatalogueThatCannotBeReadInPlaceIsAnError(t *testing.T) {
	tree := mapAssets(map[string]string{"en-US/_a.ftl": "a = one\n"}).fsys
	if _, err := openCatalogue([]partial{{noReaderAt{tree}, "en-US/_a.ftl"}}); err == nil {
		t.Error("a file without ReadAt was opened")
	}
	if _, err := openCatalogue([]partial{{tree, "en-US/_none.ftl"}}); err == nil {
		t.Error("a missing file was opened")
	}
}

// A loader holds where its messages lie, not what they say: 20 bytes a
// message for each of its languages, and one open file a partial.
func TestALoaderHoldsNoMessageItWasNotAskedFor(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	assets := domains["shell"]
	langs := []LangID{MustLangID("fr")}
	entries, files := 0, 0
	for _, locale := range []LangID{langs[0], Fallback} {
		read, err := assets.catalogueOf(locale)
		if err != nil {
			t.Fatal(err)
		}
		partials, err := assets.partials(locale.String())
		if err != nil {
			t.Fatal(err)
		}
		entries, files = entries+len(read), files+len(partials)
	}
	held := testbuild.Held(func() *Loader {
		l, err := Select(assets, langs)
		if err != nil {
			t.Fatal(err)
		}
		return l
	})
	if bound := uint64(24*entries + 256*files + 4096); held.Bytes > bound {
		t.Errorf("a loader of %d messages in %d files holds %d B, want at most %d", entries, files, held.Bytes, bound)
	}
}
