package notification

import (
	tea "charm.land/bubbletea/v2"

	"github.com/stubbedev/lys/lib/desktopnotify"
)

// NativeBackend sends notifications to the notification daemon of the session.
type NativeBackend struct {
	send func(desktopnotify.Notice)
}

// NewNativeBackend creates a new native notification backend.
func NewNativeBackend() *NativeBackend { return &NativeBackend{send: desktopnotify.Notify} }

// Send implements Backend.
func (b *NativeBackend) Send(n Notification) tea.Cmd {
	return func() tea.Msg {
		b.send(desktopnotify.Notice{AppName: appName, Summary: n.Title, Body: n.Message, Icon: icon})
		return nil
	}
}

const (
	appName = "lys"
	icon    = "dev.stubbe.lys.Agents"
)
