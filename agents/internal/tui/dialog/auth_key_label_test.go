package dialog

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"

	"github.com/stubbedev/lys/agents/internal/tui/catalog"
	"github.com/stubbedev/lys/agents/internal/tui/common"
	"github.com/stubbedev/lys/agents/internal/tui/keys"
)

func TestAuthDialogsRenderSelectKeyFromKeymap(t *testing.T) {
	com := common.DefaultCommon(nil)
	render := func() map[string]string {
		oauth, _ := NewOAuth(com, catalog.Provider{}, nil)
		oauth.State = OAuthStateDisplay
		oauth.width = 80

		sso, _ := NewAWSSSO(com, "aws sso login")
		sso.SetURL("https://example.com/sso")
		sso.width = 80

		return map[string]string{
			"oauth":   ansi.Strip(oauth.innerDialogContent()),
			"aws_sso": ansi.Strip(sso.innerDialogContent()),
		}
	}

	t.Cleanup(func() { keys.Install(nil) })

	keys.Install(nil)
	for name, view := range render() {
		require.Contains(t, view, "Press enter to", name)
	}

	keys.Install(map[string][]string{"dialog.select": {"ctrl+o"}})
	for name, view := range render() {
		require.Contains(t, view, "Press ctrl+o to", name)
		require.NotContains(t, view, "enter", name)
	}
}
