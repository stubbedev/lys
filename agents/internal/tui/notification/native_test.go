package notification

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stubbedev/lys/lib/desktopnotify"
)

func TestNativeBackendSendsTheNotice(t *testing.T) {
	t.Parallel()

	var sent []desktopnotify.Notice
	backend := &NativeBackend{send: func(n desktopnotify.Notice) { sent = append(sent, n) }}

	cmd := backend.Send(Notification{Title: "Hello", Message: "World"})
	require.NotNil(t, cmd)
	require.Empty(t, sent, "nothing is sent before the command runs")
	require.Nil(t, cmd())
	require.Equal(t, []desktopnotify.Notice{{AppName: appName, Icon: icon, Summary: "Hello", Body: "World"}}, sent)
}
