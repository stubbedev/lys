package rowid

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
)

func TestParseTakesAKnownSourceAndAnEntry(t *testing.T) {
	id, err := Parse("files//home/me/a b.txt")
	if err != nil || id != New(config.SearchFiles, "/home/me/a b.txt") {
		t.Fatalf("Parse = %q, %v", id, err)
	}
	for _, bad := range []string{"", "apps", "apps/", "/firefox.desktop", "nosuch/firefox.desktop"} {
		if id, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) = %q, want an error", bad, id)
		}
	}
}

func TestARefIsOneWordThatReadsBackAsItsRow(t *testing.T) {
	for _, id := range []ID{
		New(config.SearchApps, "firefox.desktop"),
		New(config.SearchFiles, "/home/me/a b%20c.txt"),
		New(config.SearchBrowserTabs, "tab:s:1:2"),
		New(config.SearchClipboard, "line\tbreak\nhere"),
	} {
		ref := id.Ref()
		if strings.ContainsAny(ref, " \t\n") || strings.Count(ref, "/") != 1 {
			t.Errorf("%q.Ref() = %q: not one word with one separator", id, ref)
		}
		back, err := ParseRef(ref)
		if err != nil || back != id {
			t.Errorf("ParseRef(%q) = %q, %v, want %q", ref, back, err, id)
		}
	}
	if got := New(config.SearchApps, "firefox.desktop").Ref(); got != "apps/firefox.desktop" {
		t.Errorf("an app's Ref = %q, want it unchanged", got)
	}
}

func TestParseRefRefusesWhatNoRefIs(t *testing.T) {
	for _, bad := range []string{"apps", "files//home/me", "apps/%zz", "nosuch/x", "apps/"} {
		if id, err := ParseRef(bad); err == nil {
			t.Errorf("ParseRef(%q) = %q, want an error", bad, id)
		}
	}
}

func TestALinkRunsTheRowItNames(t *testing.T) {
	id := New(config.SearchFiles, "/home/me/a b.txt")
	link := id.URL()
	if link != "lys-launcher://run/files/%2Fhome%2Fme%2Fa%20b.txt" {
		t.Fatalf("URL = %q", link)
	}
	back, err := ParseURL(link)
	if err != nil || back != id {
		t.Fatalf("ParseURL(%q) = %q, %v", link, back, err)
	}
	if back, err := ParseURL("lys-launcher://run/apps/firefox.desktop"); err != nil || back != New(config.SearchApps, "firefox.desktop") {
		t.Fatalf("an app's link = %q, %v", back, err)
	}
}

func TestParseURLRefusesEveryOtherLink(t *testing.T) {
	for _, bad := range []string{
		"https://run/apps/firefox.desktop",
		"lys-launcher://open/apps/firefox.desktop",
		"lys-launcher://run:80/apps/firefox.desktop",
		"lys-launcher://me@run/apps/firefox.desktop",
		"lys-launcher://run/apps/firefox.desktop?x=1",
		"lys-launcher://run/apps/firefox.desktop?",
		"lys-launcher://run/apps/firefox.desktop#top",
		"lys-launcher:run/apps/firefox.desktop",
		"lys-launcher://run",
		"lys-launcher://run/",
		"lys-launcher://run/apps",
		"lys-launcher://run/nosuch/x",
		"lys-launcher://run/files//home/me",
		"lys-launcher://run/apps/%zz",
		"apps/firefox.desktop",
	} {
		if id, err := ParseURL(bad); err == nil {
			t.Errorf("ParseURL(%q) = %q, want an error", bad, id)
		}
	}
}

func TestATargetIsAnIDOrALink(t *testing.T) {
	id := New(config.SearchFiles, "/home/me/a b.txt")
	for _, target := range []string{string(id), id.URL()} {
		if got, err := ParseTarget(target); err != nil || got != id {
			t.Errorf("ParseTarget(%q) = %q, %v; want %q", target, got, err, id)
		}
	}
	for _, bad := range []string{"", "apps", "lys-launcher://open/apps/x", "https://run/apps/x"} {
		if got, err := ParseTarget(bad); err == nil {
			t.Errorf("ParseTarget(%q) = %q, want an error", bad, got)
		}
	}
}
