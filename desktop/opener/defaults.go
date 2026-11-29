package opener

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/portal/permissions"
)

// SetDefaults makes the app of desktop id the default for mimeTypes,
// the one way every lys component sets a default: in the user's
// mimeapps.list (desktopentry.SetDefaults), the source of truth the
// Resolver reads, then as the remembered choice of the portal
// frontend's OpenURI for requester and every requester it remembers
// (permissions.Store.RememberHandler), so what an app opens through the
// portal opens in it without asking. The frontend keys its choices by
// the canonical type, which r's mimetype database names.
func (r Resolver) SetDefaults(ctx context.Context, store permissions.Store, id string, mimeTypes []string, requester string) error {
	if err := desktopentry.SetDefaults(id, mimeTypes); err != nil {
		return err
	}
	if err := store.RememberHandler(ctx, desktopentry.AppIDOf(id), r.canonical(mimeTypes), requester); err != nil {
		return fmt.Errorf("opener: making %s the portal's choice for %s: %w", id, strings.Join(mimeTypes, ", "), err)
	}
	return nil
}

// ResetDefaults undoes the user's choices for mimeTypes: their
// associations in the user's mimeapps.list
// (desktopentry.ResetTypeAssociations), then every requester's choice
// the portal frontend's OpenURI remembers for them, by the canonical
// types of r's mimetype database (permissions.Store.ForgetHandlers),
// so it asks again.
func (r Resolver) ResetDefaults(ctx context.Context, store permissions.Store, mimeTypes []string) error {
	if err := desktopentry.ResetTypeAssociations(mimeTypes); err != nil {
		return err
	}
	if err := store.ForgetHandlers(ctx, r.canonical(mimeTypes)); err != nil {
		return fmt.Errorf("opener: forgetting the portal's choices for %s: %w", strings.Join(mimeTypes, ", "), err)
	}
	return nil
}

// canonical is mimeTypes with their aliases resolved, each once.
func (r Resolver) canonical(mimeTypes []string) []string {
	out := make([]string, 0, len(mimeTypes))
	for _, t := range mimeTypes {
		if c := r.mime.Canonical(t); !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}
