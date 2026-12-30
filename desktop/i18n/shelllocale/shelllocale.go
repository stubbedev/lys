// Package shelllocale is the shell domain's messages: the bar, its
// dropdowns, the lock screen, the OSD and the notification surfaces, in
// the desktop's language.
package shelllocale

import (
	"embed"
	"io/fs"

	"github.com/stubbedev/lys/desktop/i18n"
)

//go:embed all:locales
var locales embed.FS

// Assets is every locale's shell messages.
func Assets() i18n.Assets {
	own, err := fs.Sub(locales, "locales")
	if err != nil {
		panic(err)
	}
	return i18n.NewAssets(own)
}

// Desktop is the loader for the desktop's language.
var Desktop = i18n.Lazy(Assets())

// T formats a shell message.
func T(id string, args ...i18n.Arg) string { return Desktop().Get(id, args...) }

// InsteadOf says that words were searched for, where nothing has what was
// typed.
func InsteadOf(words string) string { return T("search-instead", i18n.Str("terms", words)) }
