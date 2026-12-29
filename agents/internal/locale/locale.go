// Package locale is what the agents ask the user to allow, in the desktop's language.
package locale

import (
	"embed"
	"io/fs"

	"github.com/stubbedev/lys/desktop/i18n"
)

//go:embed all:locales
var locales embed.FS

func Assets() i18n.Assets {
	own, err := fs.Sub(locales, "locales")
	if err != nil {
		panic(err)
	}
	return i18n.NewAssets(own)
}

var loader = i18n.Lazy(Assets())

// Text is a message in the desktop's language. It has no isolation marks, as
// a terminal shows it too.
func Text(id string, args ...i18n.Arg) string { return i18n.Unisolated(loader().Get(id, args...)) }
