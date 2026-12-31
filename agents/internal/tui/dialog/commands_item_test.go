package dialog

import (
	"testing"

	"charm.land/bubbles/v2/key"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stubbedev/lys/agents/internal/tui/styles"
)

// TestCommandItemIsPickerItem pins the shared picker row contract: a
// command exposes its action as the value, its title as the label and
// its shortcut hint as the right column.
func TestCommandItemIsPickerItem(t *testing.T) {
	t.Parallel()

	sty := styles.CharmtonePantera()
	var item PickerItem = NewCommandItem(&sty, "new_session", "New Session", ActionNewSession{}).
		WithShortcut(key.NewBinding(key.WithKeys("ctrl+n"), key.WithHelp("ctrl+n", "new session")))

	assert.Equal(t, "New Session", item.Label())
	assert.Equal(t, "ctrl+n", item.RightLabel())
	_, ok := item.Value().(ActionNewSession)
	require.True(t, ok, "a command's value is its action, got %T", item.Value())
}
