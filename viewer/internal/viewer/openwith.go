package viewer

import (
	"slices"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/opener"
)

const AppID = "dev.stubbe.lys.viewer"

func otherApps(r opener.Resolver, mimeType string) []desktopentry.App {
	return slices.DeleteFunc(r.Apps(mimeType), func(a desktopentry.App) bool {
		return a.ID == desktopentry.FileID(AppID)
	})
}
