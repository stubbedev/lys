// Package greeterlocale is the greeter domain's messages: the login
// screen's labels, in the desktop's language.
package greeterlocale

import (
	"embed"
	"io/fs"

	"github.com/stubbedev/lys/desktop/i18n"
)

//go:embed all:locales
var locales embed.FS

// Assets is every locale's greeter messages, one lys-greeter.ftl each.
func Assets() i18n.Assets {
	own, err := fs.Sub(locales, "locales")
	if err != nil {
		panic(err)
	}
	return i18n.NewFileAssets(own, "lys-greeter.ftl")
}

// Desktop is the loader for the desktop's language.
var Desktop = i18n.Lazy(Assets())
