// Package browser opens addresses in the user's apps.
package browser

import "github.com/stubbedev/lys/desktop/opener"

// OpenURL opens url in the app that the user has for it.
func OpenURL(url string) error { return opener.OpenOnce(url, "") }
