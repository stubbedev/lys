package i18n

import (
	"testing"
	"testing/fstest"
)

func TestFileAssetsLoadTheOneFileOfEachLocale(t *testing.T) {
	tree := fstest.MapFS{
		"en-US/app.ftl": {Data: []byte("x = en\n")},
		"fr/app.ftl":    {Data: []byte("x = fr\n")},
		"fr/_other.ftl": {Data: []byte("x = partial\n")},
		"de/other.ftl":  {Data: []byte("x = de\n")},
	}
	assets := NewFileAssets(tree, "app.ftl")
	available, err := assets.Available()
	if err != nil || langs(available) != "en-US,fr" {
		t.Fatalf("available = %v, %v; want en-US,fr", available, err)
	}
	l, err := Select(assets, []LangID{MustLangID("fr-FR")})
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Get("x"); got != "fr" {
		t.Errorf("fr x = %q", got)
	}
	l, err = Select(assets, []LangID{MustLangID("de")})
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Get("x"); got != "en" {
		t.Errorf("a locale without the file falls back: %q", got)
	}
	if _, err := Select(NewFileAssets(tree, "nope.ftl"), []LangID{MustLangID("fr")}); err == nil {
		t.Error("a tree without the file loaded")
	}
}
