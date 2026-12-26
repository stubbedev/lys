package appicons

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/testbuild"
)

func app(id string) Window { return Window{AppID: id, HasAppID: true} }

func TestResolveUnprefixedMatchesAppID(t *testing.T) {
	user := map[string]string{"*firefox*": "user-firefox"}
	if got := NewResolver(user, Default, "fb").Resolve(app("org.mozilla.firefox")); got != "user-firefox" {
		t.Errorf("got %q", got)
	}
}

func TestResolveAppPrefixMatchesAppID(t *testing.T) {
	user := map[string]string{"app:*firefox*": "user-firefox"}
	if got := NewResolver(user, Default, "fb").Resolve(app("org.mozilla.firefox")); got != "user-firefox" {
		t.Errorf("got %q", got)
	}
}

func TestResolveTitlePrefixMatchesTitle(t *testing.T) {
	user := map[string]string{"title:*YouTube*": "yt"}
	w := Window{AppID: "firefox", HasAppID: true, Title: "Music - YouTube", HasTitle: true}
	if got := NewResolver(user, Default, "fb").Resolve(w); got != "yt" {
		t.Errorf("got %q", got)
	}
	// A title pattern never matches the app id.
	if got := NewResolver(map[string]string{"title:YouTube": "yt"}, Default, "fb").Resolve(app("YouTube")); got == "yt" {
		t.Error("title: pattern matched the app id")
	}
}

func TestResolveTitleTakesPriorityOverApp(t *testing.T) {
	user := map[string]string{"app:firefox": "app-icon", "title:*Docs*": "title-icon"}
	w := Window{AppID: "firefox", HasAppID: true, Title: "Docs", HasTitle: true}
	if got := NewResolver(user, Default, "fb").Resolve(w); got != "title-icon" {
		t.Errorf("got %q", got)
	}
}

func TestResolveFallsBack(t *testing.T) {
	if got := NewResolver(nil, Default, "fb").Resolve(app("zz-unknown-app")); got != "fb" {
		t.Errorf("got %q", got)
	}
	if got := NewResolver(map[string]string{"*": "any"}, Default, "fb").Resolve(Window{}); got != "fb" {
		t.Errorf("missing app id: got %q, want the fallback", got)
	}
}

func TestResolveBuiltinDefaultAndUserOverride(t *testing.T) {
	if got := NewResolver(nil, Default, "fb").Resolve(app("firefox")); got != symbolic.LogoFirefox {
		t.Errorf("builtin: got %q", got)
	}
	if got := NewResolver(map[string]string{"firefox": "mine"}, Default, "fb").Resolve(app("firefox")); got != "mine" {
		t.Errorf("user override: got %q", got)
	}
	// The builtin table is case-sensitive.
	if got := NewResolver(nil, Default, "fb").Resolve(app("Firefox")); got == symbolic.LogoFirefox {
		t.Error("builtin matched with different case")
	}
}

func TestResolverAnswersARepeatedWindowWithoutAllocating(t *testing.T) {
	r := NewResolver(map[string]string{"app:*kitty*": "cat", "*vim*": "vim"}, Default, "fb")
	w := app("firefox")
	if got := r.Resolve(w); got != symbolic.LogoFirefox {
		t.Fatalf("got %q", got)
	}
	if allocs := testbuild.AllocsPerRun(100, func() { r.Resolve(w) }); allocs != 0 {
		t.Errorf("a repeated window allocates %v times, want 0", allocs)
	}
	r.resolved[w] = "memoized"
	if got := r.Resolve(w); got != "memoized" {
		t.Errorf("a repeated window resolved again to %q instead of the memoized answer", got)
	}
	if got := r.Resolve(app("kitty")); got != "cat" {
		t.Errorf("another window = %q, want cat", got)
	}
}

func TestResolverFollowsTitlesOnlyWithTitlePatterns(t *testing.T) {
	titled := Window{AppID: "firefox", HasAppID: true, Title: "Music - YouTube", HasTitle: true}
	plain := Window{AppID: "firefox", HasAppID: true, Title: "Docs", HasTitle: true}
	r := NewResolver(map[string]string{"title:*YouTube*": "yt"}, Default, "fb")
	if got := r.Resolve(titled); got != "yt" {
		t.Errorf("titled = %q, want yt", got)
	}
	if got := r.Resolve(plain); got != symbolic.LogoFirefox {
		t.Errorf("another title of the same app = %q, want the app's icon", got)
	}
	r = NewResolver(map[string]string{"firefox": "fox"}, Default, "fb")
	r.Resolve(titled)
	r.Resolve(plain)
	if len(r.resolved) != 1 {
		t.Errorf("without title patterns two titles of one app memoize %d answers, want 1", len(r.resolved))
	}
}

func TestResolverMemoStaysBounded(t *testing.T) {
	r := NewResolver(map[string]string{"title:*YouTube*": "yt"}, Default, "fb")
	for i := range 3 * resolvedLimit {
		w := Window{AppID: "firefox", HasAppID: true, Title: fmt.Sprintf("tab %d", i), HasTitle: true}
		if got := r.Resolve(w); got != symbolic.LogoFirefox {
			t.Fatalf("title %d = %q", i, got)
		}
		if len(r.resolved) > resolvedLimit {
			t.Fatalf("memo holds %d answers, over the %d limit", len(r.resolved), resolvedLimit)
		}
	}
	if got := r.Resolve(Window{AppID: "firefox", HasAppID: true, Title: "YouTube", HasTitle: true}); got != "yt" {
		t.Errorf("after the memo started over = %q, want yt", got)
	}
}

func TestHasTitlePatterns(t *testing.T) {
	if !HasTitlePatterns(map[string]string{"app:x": "a", "title:*y*": "b"}) {
		t.Error("a title: key not seen")
	}
	if HasTitlePatterns(map[string]string{"app:title:x": "a", "x": "b"}) || HasTitlePatterns(nil) {
		t.Error("a map without title: keys follows titles")
	}
}
