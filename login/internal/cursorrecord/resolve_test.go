package cursorrecord

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
)

func TestResolve(t *testing.T) {
	t.Setenv("XCURSOR_THEME", "EnvTheme")
	t.Setenv("XCURSOR_SIZE", "18")
	g := config.DefaultsLogin().Greeter
	if got := Resolve(g, Cursor{Theme: "Detected"}); got != (Cursor{Theme: "Detected", Size: 18}) {
		t.Errorf("matching the session, detection then the environment: %+v", got)
	}
	g.CursorTheme, g.CursorSize = "Configured", 48
	if got := Resolve(g, Cursor{Theme: "Detected", Size: 30}); got != (Cursor{Theme: "Detected", Size: 30}) {
		t.Errorf("matching the session, the session over the config: %+v", got)
	}
	if got := Resolve(g, Cursor{}); got != (Cursor{Theme: "EnvTheme", Size: 18}) {
		t.Errorf("matching a session that named nothing, the environment over the config: %+v", got)
	}
	g.MatchCursor = false
	if got := Resolve(g, Cursor{Theme: "Detected", Size: 30}); got != (Cursor{Theme: "Configured", Size: 48}) {
		t.Errorf("not matching the session, the config wins: %+v", got)
	}
	g.CursorTheme = ""
	if got := Resolve(g, Cursor{Theme: "Detected", Size: 30}); got != (Cursor{Theme: "EnvTheme", Size: 48}) {
		t.Errorf("not matching, an empty theme is the system's: %+v", got)
	}
	t.Setenv("XCURSOR_SIZE", "")
	t.Setenv("HYPRCURSOR_SIZE", "36")
	if got := Resolve(config.DefaultsLogin().Greeter, Cursor{}); got != (Cursor{Theme: "EnvTheme", Size: 36}) {
		t.Errorf("without XCURSOR_SIZE, the environment's HYPRCURSOR_SIZE: %+v", got)
	}
	t.Setenv("XCURSOR_THEME", "../etc")
	if got := Resolve(config.DefaultsLogin().Greeter, Cursor{}); got != (Cursor{Size: 24}) {
		t.Errorf("an environment theme that is no directory name: %+v, want it ignored", got)
	}
	t.Setenv("XCURSOR_THEME", "")
	t.Setenv("HYPRCURSOR_SIZE", "")
	if got := Resolve(config.DefaultsLogin().Greeter, Cursor{}); got != (Cursor{Size: 24}) {
		t.Errorf("nothing anywhere: %+v, want the 24px size default", got)
	}
}
