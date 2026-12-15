package bar

import (
	"log"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/ui/app"

	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/shellipc"
)

// launcherHotkeys keeps a global shortcut registered for each row of
// launcher.search.hotkeys, by the row's Ref, which lys-wm binds as
// `global dev.stubbe.lys.shell:<ref>`; a press runs the row. It lives on
// the loop goroutine.
type launcherHotkeys struct {
	register shortcutRegistrar
	run      func(rowid.ID)
	live     map[rowid.ID]*launcherHotkey
}

// launcherHotkey is one row's shortcut: nil until the registration
// answers, and wanted until the config drops the row.
type launcherHotkey struct {
	shortcut *app.GlobalShortcut
	wanted   bool
}

// newLauncherHotkeys registers through register and runs a row pressed
// through run.
func newLauncherHotkeys(register shortcutRegistrar, run func(rowid.ID)) *launcherHotkeys {
	return &launcherHotkeys{register: register, run: run, live: map[rowid.ID]*launcherHotkey{}}
}

// configure registers the rows of hotkeys not registered yet and drops
// those no longer among them; a row that names no row is logged.
func (h *launcherHotkeys) configure(hotkeys []config.LauncherHotkey) {
	keep := make(map[rowid.ID]bool, len(hotkeys))
	for _, hk := range hotkeys {
		id, err := rowid.Parse(hk.Row)
		if err != nil {
			log.Printf("launcher: hotkey: %v", err)
			continue
		}
		keep[id] = true
		if _, ok := h.live[id]; !ok {
			h.add(id, hk.Title)
		}
	}
	for id, hk := range h.live {
		if !keep[id] {
			h.drop(id, hk)
		}
	}
}

// add registers id's shortcut, described by title.
func (h *launcherHotkeys) add(id rowid.ID, title string) {
	hk := &launcherHotkey{wanted: true}
	h.live[id] = hk
	h.register(id.Ref(), shellipc.AppID, title, "", func(pressed bool, _ uint64) {
		if pressed {
			h.run(id)
		}
	}, func(s *app.GlobalShortcut, err error) {
		if err != nil {
			log.Printf("launcher: hotkey %s: %v", id, err)
			if h.live[id] == hk {
				delete(h.live, id)
			}
			return
		}
		if !hk.wanted {
			s.Destroy()
			return
		}
		hk.shortcut = s
	})
}

// drop unregisters id's shortcut, or, while it is being registered, has
// it unregistered once it is.
func (h *launcherHotkeys) drop(id rowid.ID, hk *launcherHotkey) {
	delete(h.live, id)
	hk.wanted = false
	if hk.shortcut != nil {
		hk.shortcut.Destroy()
	}
}

// stop unregisters every shortcut.
func (h *launcherHotkeys) stop() {
	for id, hk := range h.live {
		h.drop(id, hk)
	}
}
