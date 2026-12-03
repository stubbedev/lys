package config

import "testing"

// systray's internal-padding survives the config round trip: set on the
// running service, saved, and read back from the file it wrote.
func TestSystrayInternalPaddingRoundTrips(t *testing.T) {
	dir := t.TempDir()
	svc := Load(dir, DiscardDiagnostics)
	if err := svc.SetByPath("modules.systray.internal-padding", ParseCLIValue("3px")); err != nil {
		t.Fatal(err)
	}
	if err := svc.Save(); err != nil {
		t.Fatal(err)
	}
	if got, want := Load(dir, DiscardDiagnostics).Config().Systray.InternalPadding, Px(3); got != want {
		t.Errorf("reloaded internal-padding = %+v, want %+v", got, want)
	}
}

func TestTrayPatternsAreCaseSensitiveGlobsOverIDAndTitle(t *testing.T) {
	const id, title = "com.discord.Discord", "Discord"
	for _, c := range []struct {
		pattern string
		hidden  bool
	}{
		{"*discord*", true},
		{"Discord", true},
		{"*DISCORD*", false},
		{"slack", false},
	} {
		cfg := SystrayConfig{Blacklist: []string{c.pattern}}
		if got := cfg.Hidden(id, title); got != c.hidden {
			t.Errorf("%q hides %v, want %v", c.pattern, got, c.hidden)
		}
	}
	icon := "x"
	cfg := SystrayConfig{Overrides: []TrayItemOverride{{Name: "nope"}, {Name: "*Discord", Icon: &icon}, {Name: "Discord"}}}
	o, ok := cfg.Override(id, title)
	if !ok || o.Name != "*Discord" {
		t.Errorf("override %+v, %v; want the first match", o, ok)
	}
	if _, ok := cfg.Override("org.slack", "Slack"); ok {
		t.Error("an item no override names has one")
	}
}
