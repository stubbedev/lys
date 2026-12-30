package settings

import (
	"context"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// apiKey is where the API key of a service is kept in the Secret Service.
type apiKey struct {
	label      string
	attributes map[string]string
}

func aiProviderKey(id string) apiKey {
	return apiKey{config.AIProviderKeyLabel(id), config.AIProviderKeyAttributes(id)}
}

func agentSearchKey(p config.AgentSearchProvider) apiKey {
	return apiKey{config.AgentSearchKeyLabel(p), config.AgentSearchKeyAttributes(p)}
}

// apiKeyField is an entry an API key is written into, and its row in a dialog.
func (k *kit) apiKeyField() (*widget.Entry, *settingRow) {
	const label = "settings-launcher-ai-api-key"
	key := k.passwordEntry(label)
	return key, dialogField(k.row(locale.T().Get(label), ""), key).withTrailing(k.revealButton(key))
}

func (k *kit) storeAPIKey(at apiKey, key []byte) error {
	return k.withKeyring(func(ctx context.Context, c *client.Client) error { return c.Store(ctx, at.label, at.attributes, key) })
}

func (k *kit) deleteAPIKey(at apiKey) error {
	return k.withKeyring(func(ctx context.Context, c *client.Client) error { return c.Delete(ctx, at.attributes) })
}

func (k *kit) holdsAPIKey(at apiKey) (held bool, err error) {
	err = k.withKeyring(func(ctx context.Context, c *client.Client) error {
		held, err = c.Holds(ctx, at.attributes)
		return err
	})
	return held, err
}

func (k *kit) withKeyring(do func(context.Context, *client.Client) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), aiProviderKeyInputTimeout)
	defer cancel()
	c, release, err := k.keyring(ctx)
	if err != nil {
		return err
	}
	defer release()
	return do(ctx, c)
}
