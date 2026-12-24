// Package settingslocale is the settings domain's messages: the config's
// field labels and common messages, which lys-settings adds its own
// messages to, in the desktop's language or in English.
package settingslocale

import (
	"embed"
	"io/fs"
	"sync"

	"github.com/stubbedev/lys/desktop/i18n"
)

//go:embed all:locales
var locales embed.FS

// Assets is every locale's settings messages.
func Assets() i18n.Assets {
	own, err := fs.Sub(locales, "locales")
	if err != nil {
		panic(err)
	}
	return i18n.NewAssets(own)
}

// Desktop is the loader for the desktop's language.
var Desktop = i18n.Lazy(Assets())

var english = sync.OnceValue(func() *i18n.Loader {
	l, err := i18n.Select(Assets(), []i18n.LangID{i18n.Fallback})
	if err != nil {
		panic("settingslocale: the embedded en-US settings do not load: " + err.Error())
	}
	return l
})

// English is the settings message key in English whatever the user's
// language, for the config's schema and its reference pages.
func English(key string) string {
	l := english()
	if !l.Has(key) {
		panic("settingslocale: the en-US settings have no message " + key)
	}
	return l.Get(key)
}
