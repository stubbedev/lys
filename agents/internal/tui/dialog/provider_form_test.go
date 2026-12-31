package dialog

import (
	"context"
	"fmt"
	"image"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/stretchr/testify/require"

	"github.com/stubbedev/lys/agents/internal/tui/config"
	"github.com/stubbedev/lys/agents/internal/tui/workspace"
)

// silentProviderWorkspace asks a provider that never answers.
type silentProviderWorkspace struct{ workspace.Workspace }

func (silentProviderWorkspace) TestProvider(ctx context.Context, _ config.ProviderConfig) error {
	<-ctx.Done()
	return fmt.Errorf("ask the provider: %w", ctx.Err())
}

// TestProviderFormEscapesTesting pins issue #157: a connection test in
// flight used to swallow every key press, leaving no way out of the
// dialog.
func TestProviderFormEscapesTesting(t *testing.T) {
	t.Parallel()

	d := newProviderFormForTest(t)
	d.status = providerFormTesting

	require.Equal(t, ActionClose{}, d.HandleMsg(tea.KeyPressMsg{Code: tea.KeyEscape}))
}

// TestProviderFormHintsTheEscItRoutes pins the other half of the same
// bug: the status bar used to go blank while testing, so the way out was
// invisible even once it existed.
func TestProviderFormHintsTheEscItRoutes(t *testing.T) {
	t.Parallel()

	d := newProviderFormForTest(t)
	d.status = providerFormTesting

	hints := d.ShortHelp()
	require.Len(t, hints, 1, "a running test leaves one key, so it gets one hint")
	require.Equal(t, d.keyMap.Close.Keys(), hints[0].Keys())
	require.Equal(t, "cancel", hints[0].Help().Desc)
	require.Equal(t, [][]key.Binding{hints}, d.FullHelp())
}

// TestProviderFormHintsEveryKeyItRoutesWhenIdle keeps the idle hints
// honest: moving, testing, saving and leaving are all still routed.
func TestProviderFormHintsEveryKeyItRoutesWhenIdle(t *testing.T) {
	t.Parallel()

	d := newProviderFormForTest(t)
	hints := d.ShortHelp()
	for _, want := range []key.Binding{d.keyMap.Next, d.keyMap.Previous, d.keyMap.Test, d.keyMap.Save, d.keyMap.Close} {
		require.Contains(t, helpDescs(hints), want.Help().Desc)
	}
}

// TestProviderFormClickFocusesTheField pins that the form's list answers
// the pointer like every other picker: its rows are the fields, so a
// click moves the edit to the field it lands on.
func TestProviderFormClickFocusesTheField(t *testing.T) {
	t.Parallel()

	d := newProviderFormForTest(t)
	require.Greater(t, len(d.fields), 1, "the form needs two fields to move between")
	d.Draw(uv.NewScreenBuffer(80, 30), image.Rect(0, 0, 80, 30))
	area := d.listArea()
	require.False(t, area.Empty())

	require.Zero(t, d.focused)
	d.HandleMsg(tea.MouseClickMsg(tea.Mouse{X: area.Min.X, Y: area.Min.Y + 1, Button: tea.MouseLeft}))
	require.Equal(t, 1, d.focused, "the clicked row is the field being edited")
}

// TestProviderTestHasADeadline pins that a provider that never answers
// cannot hold the dialog in the testing state forever.
func TestProviderTestHasADeadline(t *testing.T) {
	// Not parallel: shortens the shared deadline.
	previous := providerTestTimeout
	providerTestTimeout = 50 * time.Millisecond
	t.Cleanup(func() { providerTestTimeout = previous })

	msg, ok := testProviderCmd(silentProviderWorkspace{}, config.ProviderConfig{ID: "test"}, config.ProviderUpdate{}, false)().(providerTestedMsg)
	require.True(t, ok)
	require.Error(t, msg.err)
	require.Contains(t, msg.err.Error(), "timed out", "a test that hangs must fail with the deadline, not hang")
}
