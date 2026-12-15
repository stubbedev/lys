package spell

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// misspelled is a word the basic dictionary corrects.
const misspelled = "recieve" //nolint:misspell // the misspelling is what is corrected

// open reads the testdata dictionary name.
func open(t *testing.T, name string) *Dictionary {
	t.Helper()
	d, err := Open(Installed{Name: name, Aff: filepath.Join("testdata", name+affSuffix), Dic: filepath.Join("testdata", name+dicSuffix)})
	if err != nil {
		t.Fatalf("open %s: %v", name, err)
	}
	return d
}

func TestOpenNamesTheDictionary(t *testing.T) {
	if got := open(t, "basic").Name(); got != "basic" {
		t.Errorf("Name() = %q", got)
	}
	d, err := Parse(strings.NewReader(""), strings.NewReader("1\nword\n"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Name() != "" {
		t.Errorf("a parsed dictionary is named %q", d.Name())
	}
}

func TestCheckReadsWordsAffixesAndCase(t *testing.T) {
	d := open(t, "basic")
	for word, want := range map[string]bool{
		"hello": true, "Hello": true, "HELLO": true, " hello ": true, "hel\u00adlo": true,
		"try": true, "tried": true, "tryed": false, "trys": false,
		"work": true, "worked": true, "rework": true, "reworked": true, "workable": false,
		"kind": true, "unkind": true, "unworked": false,
		"walk": true, "walked": true, "unwalk": true, "unwalked": false, "walks": false,
		"drink": true, "drinkable": true, "drinkables": true, "drinks": false,
		"receive": true, "receives": true,
		"foo": false, "fooed": true,
		"bar": false, "bars": false,
		"NASA": true, "nasa": false, "Nasa": false,
		"Paris": true, "PARIS": true, "paris": false,
		"iPhone": true, "iphone": false, "IPhone": false,
		"graph": true, "either/or": true, "/usr": true,
		"ofcompound": false, "a": true, "": false, "helo": false, "hello world": false,
	} {
		if got := d.Check(word); got != want {
			t.Errorf("Check(%q) = %v, want %v", word, got, want)
		}
	}
}

func TestCheckReadsOtherEncodingsAndFlagTypes(t *testing.T) {
	for _, c := range []struct {
		dict      string
		good, bad []string
	}{
		{"iso", []string{"café", "cafés", "naïve", "Café"}, []string{"cafe", "naïves", "caf\xe9"}},
		{"long", []string{"make", "makes", "remake", "remakes"}, []string{"remakess", "Aa", "makeAa"}},
		{"num", []string{"think", "thinks", "thinking", "thinkings"}, []string{"thinkss", "thinkingss", "1"}},
	} {
		d := open(t, c.dict)
		for _, w := range c.good {
			if !d.Check(w) {
				t.Errorf("%s: Check(%q) = false", c.dict, w)
			}
		}
		for _, w := range c.bad {
			if d.Check(w) {
				t.Errorf("%s: Check(%q) = true", c.dict, w)
			}
		}
	}
}

// FLAG holds for the whole affix file, the flags named before it
// included, as Hunspell reads it (nl_NL names KEEPCASE first).
func TestFlagAppliesToFlagsNamedBeforeIt(t *testing.T) {
	d, err := Parse(strings.NewReader("KEEPCASE Kc\nFLAG long\nSFX Aa Y 1\nSFX Aa 0 s .\n"), strings.NewReader("2\nmake/Aa\nMHz/Kc\n"))
	if err != nil {
		t.Fatal(err)
	}
	for word, want := range map[string]bool{"makes": true, "MHz": true, "MHZ": false, "mhz": false} {
		if got := d.Check(word); got != want {
			t.Errorf("Check(%q) = %v, want %v", word, got, want)
		}
	}
}

func TestSuggestOrdersAndBoundsCorrections(t *testing.T) {
	d := open(t, "basic")
	for _, c := range []struct {
		word  string
		first string
	}{
		{misspelled, "receive"},
		{"fone", "phone"},
		{"alot", "a lot"},
		{"Helo", "Hello"},
		{"HELO", "HELLO"},
		{"wrk", "work"},
		{"hellp", "hello"},
		{"drinkhello", "drink hello"},
		{"Pariss", "Paris"},
	} {
		got := d.Suggest(c.word, 5)
		if len(got) == 0 || got[0] != c.first {
			t.Errorf("Suggest(%q) = %q, want %q first", c.word, got, c.first)
		}
		if len(got) > 5 {
			t.Errorf("Suggest(%q) gave %d, past its limit", c.word, len(got))
		}
		if len(slices.Compact(slices.Clone(got))) != len(got) {
			t.Errorf("Suggest(%q) = %q repeats one", c.word, got)
		}
	}
	for _, word := range []string{"hello", "Hello", "", strings.Repeat("x", maxSuggestRunes+1)} {
		if got := d.Suggest(word, 5); got != nil {
			t.Errorf("Suggest(%q) = %q, want none", word, got)
		}
	}
	if got := d.Suggest(misspelled, 0); got != nil {
		t.Errorf("a limit of 0 suggested %q", got)
	}
	if got := d.Suggest("shiit", 10); slices.Contains(got, "shit") {
		t.Errorf("Suggest offered a NOSUGGEST word: %q", got)
	}
	if !d.Check("shit") {
		t.Error("a NOSUGGEST word is not accepted")
	}
	if got := d.Suggest("bar", 10); slices.Contains(got, "bar") {
		t.Errorf("Suggest offered a forbidden word: %q", got)
	}
}

func TestSuggestDoesNotSplitUnderNoSplitSugs(t *testing.T) {
	d, err := Parse(strings.NewReader("NOSPLITSUGS\nTRY a\n"), strings.NewReader("2\ngood\nday\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Suggest("goodday", 5); slices.Contains(got, "good day") {
		t.Errorf("NOSPLITSUGS suggested %q", got)
	}
	d, err = Parse(strings.NewReader("TRY a\n"), strings.NewReader("2\ngood\nday\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Suggest("goodday", 5); !slices.Contains(got, "good day") {
		t.Errorf("without NOSPLITSUGS, Suggest = %q", got)
	}
}

func TestParseRefusesMalformedFiles(t *testing.T) {
	for _, c := range []struct {
		name, aff, dic, want string
	}{
		{"unknown SET", "SET FOO-9\n", "1\nx\n", `SET "FOO-9"`},
		{"cross product", "SET UTF-8\nSFX A X 1\nSFX A 0 s .\n", "1\nx\n", "line 2"},
		{"short class", "SFX A Y 2\nSFX A 0 s .\n", "1\nx\n", "1 more lines"},
		{"other class", "SFX A Y 1\nSFX B 0 s .\n", "1\nx\n", "line 2"},
		{"count", "SFX A Y many\n", "1\nx\n", "line 1"},
		{"condition", "SFX A Y 1\nSFX A 0 s [ab\n", "1\nx\n", "[ without ]"},
		{"flag type", "FLAG wide\n", "1\nx\n", `FLAG "wide"`},
		{"odd long flag", "FLAG long\n", "1\nx/ABC\n", "line 2"},
		{"numeric flag", "FLAG num\n", "1\nx/1,0\n", "line 2"},
		{"alias", "AF 1\nAF A\n", "1\nx/2\n", "alias"},
		{"word count", "", "many\nx\n", "word count"},
		{"empty dictionary", "", "", "empty"},
		{"not UTF-8", "SET UTF-8\n", "1\n\xff\n", "UTF-8"},
		{"REP", "REP 1\nREP f\n", "1\nx\n", "line 2"},
	} {
		_, err := Parse(strings.NewReader(c.aff), strings.NewReader(c.dic))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err %v, want one saying %q", c.name, err, c.want)
		}
	}
}

func TestOpenRefusesFilesPastTheirBound(t *testing.T) {
	affMax, dicMax := affMaxBytes, dicMaxBytes
	t.Cleanup(func() { affMaxBytes, dicMaxBytes = affMax, dicMax })
	affMaxBytes, dicMaxBytes = 16, 1024
	dir := t.TempDir()
	d := Installed{Name: "x", Aff: filepath.Join(dir, "x.aff"), Dic: filepath.Join(dir, "x.dic")}
	write(t, d.Aff, "SET UTF-8\nTRY abcdefghij\n")
	write(t, d.Dic, "1\nword\n")
	if _, err := Open(d); err == nil || !strings.Contains(err.Error(), d.Aff) || !strings.Contains(err.Error(), "larger than 16 bytes") {
		t.Errorf("an affix file past its bound: %v", err)
	}
	write(t, d.Aff, "SET UTF-8\n")
	if _, err := Open(d); err != nil {
		t.Errorf("an affix file within its bound: %v", err)
	}
	dicMaxBytes = 4
	if _, err := Open(d); err == nil || !strings.Contains(err.Error(), d.Dic) {
		t.Errorf("a dictionary file past its bound: %v", err)
	}
	if _, err := Open(Installed{Name: "gone", Aff: filepath.Join(dir, "gone.aff"), Dic: d.Dic}); err == nil {
		t.Error("a missing affix file opened")
	}
}

// write puts text in path.
func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
