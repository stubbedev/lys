package i18n

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

var shipped = langs(Shipped())

// shippedAssets is a catalogue in every shipped language, of files
// partials holding messages messages each: message-<file>-<n>, which
// reads the language's tag and n.
func shippedAssets(files, messages int) Assets {
	m := fstest.MapFS{}
	for _, lang := range Shipped() {
		for f := range files {
			var b strings.Builder
			for n := range messages {
				fmt.Fprintf(&b, "message-%d-%d = %s %d\n", f, n, lang, n)
			}
			m[fmt.Sprintf("%s/_%d.ftl", lang, f)] = &fstest.MapFile{Data: []byte(b.String())}
		}
	}
	return NewAssets(m)
}

func mapAssets(files map[string]string) Assets {
	m := fstest.MapFS{}
	for name, body := range files {
		m[name] = &fstest.MapFile{Data: []byte(body)}
	}
	return NewAssets(m)
}

func TestGapsNameTheLocaleFileAndID(t *testing.T) {
	assets := mapAssets(map[string]string{
		"en-US/_a.ftl": "a = one {\"{cmd}\"}\n    .description = two\nb = three\n-brand = lys\n",
		"en-US/sub/_c.ftl": "c = { $n ->\n    [one] one\n   *[other] { $n } and { $m }\n}\n" +
			"z = { $n ->\n    [one] one\n   *[other] { $n }\n}\n",
		"de/_a.ftl": "a = eins {\"{cmd}\"}\nd = vier\n-brand = lys\n",
		"de/sub/_c.ftl": "c = { $n ->\n    [one] eins\n   *[other] { $n }\n}\n" +
			"z = { $n ->\n    [one] eins\n    [few] wenige\n   *[other] { $n }\n}\n",
		"es/_a.ftl": "a = uno {\"{cmd}\"}\n    .description = dos\nb = tres\n-brand = lys\n",
		"es/sub/_c.ftl": "c = { $n ->\n    [one] uno\n   *[other] { $n } y { $m }\n}\n" +
			"z = { $n ->\n    [one] uno\n    [many] { $n }\n   *[other] { $n }\n}\n",
		"pt-BR/_a.ftl": "a = um {\"{cmd}\"}\n    .description = dois\nb = três\n-brand = lys\n",
		"pt-BR/sub/_c.ftl": "c = { $n ->\n    [one] um\n   *[other] { $n } e { $m }\n}\n" +
			"z = { $n ->\n    [one] um\n   *[other] { $n }\n}\n",
	})
	got, err := assets.Gaps()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		`de: _a.ftl: a.description: missing`,
		`de: _a.ftl: b: missing`,
		`de: _a.ftl: d: not in en-US`,
		`de: sub/_c.ftl: c: placeables [$n], want [$m $n]`,
		`de: sub/_c.ftl: z: variant [few] is no plural category of de`,
		`i18n: catalogue pt-BR has no plural rule set`,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestEnglishOwnPluralKeysAreChecked(t *testing.T) {
	got, err := mapAssets(map[string]string{
		"en-US/_a.ftl": "x = { $n ->\n    [many] many\n   *[other] other\n}\n",
	}).Gaps()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"en-US: _a.ftl: x: variant [many] is no plural category of en-US"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestGapsNameAMessageALineInTheFirstColumnSplits(t *testing.T) {
	got, err := mapAssets(map[string]string{
		"en-US/_a.ftl": "whole = {\n  $n }\nsplit = { NUMBER(\nn: 1) }\nclosed = { $n ->\n   *[other] x\n}\n",
	}).Gaps()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"en-US: _a.ftl: split: a line of it begins in the first column"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestGapsNameACountShownWithoutAPluralSelect(t *testing.T) {
	got, err := mapAssets(map[string]string{
		"en-US/_a.ftl": "bare = { $count } items\n" +
			"selected = { $count ->\n    [one] { $count } item\n   *[other] { $count } items\n}\n" +
			"number = { NUMBER($total) ->\n    [one] { $shown } of { $total } item\n   *[other] { $shown } of { $total } items\n}\n" +
			"nested = { $new ->\n    [one] { $new } message\n   *[other] { $new } messages\n} ({ $count } unread)\n" +
			"other-var = { $count ->\n    [one] one\n   *[other] { $max } of { $count }\n}\n" +
			"unit = { $minutes }m ago\n" +
			"attr = Label\n    .description = { $words } words\n",
		"de/_a.ftl": "bare = { $count ->\n    [one] { $count } Eintrag\n   *[other] { $count } Einträge\n}\n" +
			"selected = { $count } Einträge\n" +
			"number = { NUMBER($total) ->\n    [one] { $shown } von { $total } Eintrag\n   *[other] { $shown } von { $total } Einträgen\n}\n" +
			"nested = { $new ->\n    [one] { $new } Nachricht\n   *[other] { $new } Nachrichten\n} ({ $count ->\n    [one] { $count } ungelesen\n   *[other] { $count } ungelesen\n})\n" +
			"other-var = { $count ->\n    [one] eins\n   *[other] { $max } von { $count }\n}\n" +
			"unit = vor { $minutes } min\n" +
			"attr = Bezeichnung\n    .description = { $words ->\n        [one] { $words } Wort\n       *[other] { $words } Wörter\n    }\n",
	}).Gaps()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"de: _a.ftl: other-var: count $max is shown without a plural select on it",
		"de: _a.ftl: selected: count $count is shown without a plural select on it",
		"en-US: _a.ftl: attr.description: count $words is shown without a plural select on it",
		"en-US: _a.ftl: bare: count $count is shown without a plural select on it",
		"en-US: _a.ftl: nested: count $count is shown without a plural select on it",
		"en-US: _a.ftl: other-var: count $max is shown without a plural select on it",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestGapsNameASliceThatDoesNotParse(t *testing.T) {
	got, err := mapAssets(map[string]string{
		"en-US/_a.ftl": "fine = one\n",
		"de/_a.ftl":    "fine = eins\nbroken = { $n\n",
	}).Gaps()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !strings.HasPrefix(got[0], `de: _a.ftl: does not parse (`) || !strings.Contains(got[0], `broken`) {
		t.Fatalf("got %q, want the de slice that does not parse", got)
	}
	clean, err := mapAssets(map[string]string{"en-US/_a.ftl": "fine = one\n", "de/_a.ftl": "fine = eins\n"}).Gaps()
	if err != nil || len(clean) != 0 {
		t.Fatalf("clean catalogues: %q, %v", clean, err)
	}
}
