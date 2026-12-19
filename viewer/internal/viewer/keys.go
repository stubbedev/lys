package viewer

import (
	"fmt"
	"log"
	"time"

	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/media"
	"github.com/stubbedev/lys/ui/widget"
)

func (v *Viewer) Key(a app.Accel) bool {
	if v.doc.typing > 0 && !v.whileTyping[a] {
		return false
	}
	act, ok := v.keys[a]
	return ok && act()
}

var whileTyping = []string{"Escape", "F3", "shift+F3", findKey, "ctrl+g", "ctrl+shift+g", outlineKey, fullscreenKey}

type binding struct {
	keys []string
	act  func() bool
}

func (v *Viewer) bindings() map[app.Accel]func() bool {
	d := v.doc
	table := []binding{
		{[]string{"Left"}, func() bool { return d.scrollKey(-1, 0) || v.pan(widget.KeyLeft) || v.step(-1) }},
		{[]string{"Right"}, func() bool { return d.scrollKey(1, 0) || v.pan(widget.KeyRight) || v.step(1) }},
		{[]string{"Up"}, func() bool { return d.scrollKey(0, -1) || v.pan(widget.KeyUp) || v.volume(volumeStep) }},
		{[]string{"Down"}, func() bool { return d.scrollKey(0, 1) || v.pan(widget.KeyDown) || v.volume(-volumeStep) }},
		{[]string{"Prior"}, func() bool { return d.pageStep(-1) || v.view.Page(-1) || v.step(-1) }},
		{[]string{"BackSpace"}, func() bool { return v.step(-1) }},
		{[]string{"Next"}, func() bool { return d.pageStep(1) || v.view.Page(1) || v.step(1) }},
		{[]string{"Home"}, func() bool { return d.firstPage() || v.jump(0) }},
		{[]string{"End"}, func() bool { return d.lastPage() || v.jump(v.files.End()) }},
		{[]string{"space"}, func() bool { return d.scrollScreen() || v.playOrNext() }},
		{[]string{"shift+Left"}, func() bool { return v.seek(-seekStep) }},
		{[]string{"shift+Right"}, func() bool { return v.seek(seekStep) }},
		{[]string{"m"}, v.mute},
		{[]string{loopKey}, v.toggleLoop},
		{[]string{fullscreenKey}, v.toggleFullscreen},
		{[]string{"Escape"}, func() bool { return d.endSearch() || v.leaveFullscreen() }},
		{[]string{trashKey}, func() bool { v.trashCurrent(); return true }},
		{[]string{"ctrl+z"}, v.undoTrash},
		{menuKeys, v.openMenu},
		{[]string{copyKey}, func() bool {
			if !d.copySelection() {
				v.copyPicture()
			}
			return true
		}},
		{[]string{findKey}, d.startSearch},
		{[]string{"F3", "ctrl+g"}, func() bool { return d.findNext(1) }},
		{[]string{"shift+F3", "ctrl+shift+g"}, func() bool { return d.findNext(-1) }},
		{[]string{outlineKey}, d.toggleOutline},
	}
	for k, names := range zoomKeys {
		table = append(table, binding{names, func() bool { return d.zoom(zoomKey(k)) || v.zoom(zoomKey(k)) }})
	}
	keys := make(map[app.Accel]func() bool, 2*len(table))
	for _, b := range table {
		for _, k := range b.keys {
			a := mustAccel(k)
			if _, taken := keys[a]; taken {
				panic(fmt.Sprintf("viewer: %q is bound twice", k))
			}
			keys[a] = b.act
		}
	}
	v.whileTyping = make(map[app.Accel]bool, len(whileTyping))
	for _, k := range whileTyping {
		v.whileTyping[mustAccel(k)] = true
	}
	return keys
}

func mustAccel(k string) app.Accel {
	a, err := app.ParseAccel(k)
	if err != nil {
		panic(fmt.Sprintf("viewer: binding %q: %v", k, err))
	}
	return a
}

func (v *Viewer) picture() *widget.ImageView {
	if r := v.view.Renderer(); r != preview.Image && r != preview.Thumbnail {
		return nil
	}
	return v.view.Picture()
}

func (v *Viewer) pan(k widget.KeyAction) bool {
	p := v.picture()
	if p == nil || p.Fitted() {
		return false
	}
	p.KeyAction(k, 0)
	return true
}

func (v *Viewer) zoom(k zoomKey) bool {
	p := v.picture()
	if p == nil {
		return false
	}
	p.InsertRune(k.picture())
	return true
}

func (v *Viewer) playing(act func(*media.Stream)) bool {
	s := v.view.Stream()
	if s == nil {
		return false
	}
	act(s)
	return true
}

func (v *Viewer) playOrNext() bool {
	return v.playing(func(s *media.Stream) {
		if s.Playing() {
			s.Pause()
			return
		}
		s.Play()
	}) || v.step(1)
}

func (v *Viewer) volume(delta float64) bool {
	return v.playing(func(s *media.Stream) { s.SetVolume(s.Volume() + delta) })
}

func (v *Viewer) mute() bool {
	return v.playing(func(s *media.Stream) { s.SetMuted(!s.Muted()) })
}

func (v *Viewer) seek(delta time.Duration) bool {
	return v.playing(func(s *media.Stream) {
		if !s.Seekable() {
			return
		}
		to := max(s.Position()+delta, 0)
		if d := s.Duration(); d > 0 {
			to = min(to, d)
		}
		if err := s.Seek(to); err != nil {
			log.Printf("viewer: seek to %v: %v", to, err)
		}
	})
}

func (v *Viewer) toggleLoop() bool {
	return v.playing(func(*media.Stream) { widget.Toggle(v.cmd.loop).Activate() })
}

func (v *Viewer) leaveFullscreen() bool {
	if !v.cmd.fullscreen.State() {
		return false
	}
	v.cmd.fullscreen.SetState(false)
	return true
}
