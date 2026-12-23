package cursorrecord

import (
	"errors"
	"io/fs"
	"log"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/xdg"
)

// Recorded is the cursor uid's last session recorded under
// records; none when it left no record or the record cannot be read,
// which is logged.
func Recorded(records string, uid uint32) Cursor {
	c, err := Read(records, uid)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("greeter: %v", err)
		}
		return Cursor{}
	}
	return c
}

// Resolve is the cursor the greeter shows. With match-cursor on:
// what the last session showed (detected), the XCURSOR_* environment,
// then cursor-theme and cursor-size. With it off: cursor-theme and
// cursor-size, an empty theme leaving the environment's. The theme may
// stay "".
func Resolve(g config.LoginGreeterConfig, detected Cursor) Cursor {
	configured := Cursor{Theme: g.CursorTheme, Size: g.CursorSize}
	env, _, err := FromEnv(xdg.OS)
	if err != nil {
		log.Printf("greeter: the environment's cursor: %v", err)
	}
	resolved := configured.Or(env)
	if g.MatchCursor {
		resolved = detected.Or(env).Or(configured)
	}
	resolved.Size = max(resolved.Size, 1)
	return resolved
}
