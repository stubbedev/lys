package focus

// Window is one window the compositor lists (app.Toplevel): its app id,
// whether it is minimized, and the requests minimizing and restoring it.
type Window interface {
	AppID() string
	Minimized() bool
	Minimize()
	Restore()
}

// Windows is the compositor's window list: the windows, and OnChanged
// calling fn after a window appears, closes or changes, until stop.
type Windows interface {
	List() []Window
	OnChanged(fn func()) (stop func())
}

// Hider is a Blocker over the compositor's window list. The list is
// read and its requests sent on the loop that owns it, which post runs
// work on; Hide and Show may be called from any goroutine.
type Hider struct {
	windows Windows
	post    func(func())
	blocked func(appID string) bool
	stop    func()
}

// NewHider hides windows of windows on the loop post runs work on.
func NewHider(windows Windows, post func(func())) *Hider {
	return &Hider{windows: windows, post: post}
}

// Hide implements Blocker: each window blocked takes is minimized, and
// minimized again whenever it comes back while the block lasts.
func (h *Hider) Hide(blocked func(appID string) bool) {
	h.post(func() {
		h.blocked = blocked
		h.follow(h.hideAll)
		h.hideAll()
	})
}

// Show implements Blocker. A list with no window yet, as a shell just
// started has, is restored once its windows are listed.
func (h *Hider) Show(blocked func(appID string) bool) {
	h.post(func() {
		h.blocked = nil
		h.follow(nil)
		if h.restore(blocked) {
			return
		}
		h.follow(func() {
			if h.restore(blocked) {
				h.follow(nil)
			}
		})
	})
}

// follow runs fn after each change of the list, instead of what it ran
// before; nil runs nothing.
func (h *Hider) follow(fn func()) {
	if h.stop != nil {
		h.stop()
		h.stop = nil
	}
	if fn != nil {
		h.stop = h.windows.OnChanged(fn)
	}
}

// restore brings back the minimized windows blocked takes, false while
// no window is listed.
func (h *Hider) restore(blocked func(appID string) bool) bool {
	listed := h.windows.List()
	for _, w := range listed {
		if w.Minimized() && blocked(w.AppID()) {
			w.Restore()
		}
	}
	return len(listed) > 0
}

// hideAll minimizes every blocked window shown.
func (h *Hider) hideAll() {
	if h.blocked == nil {
		return
	}
	for _, w := range h.windows.List() {
		if !w.Minimized() && h.blocked(w.AppID()) {
			w.Minimize()
		}
	}
}
