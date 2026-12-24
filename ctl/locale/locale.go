package locale

import (
	"embed"
	"io/fs"
	"sync"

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

var (
	desktopOnce, englishOnce sync.Once
	desktop, english         *i18n.Loader
)

func Desktop() *i18n.Loader {
	desktopOnce.Do(func() { desktop = load(i18n.RequestedLanguages()) })
	return desktop
}

func English() *i18n.Loader {
	englishOnce.Do(func() { english = load([]i18n.LangID{i18n.Fallback}) })
	return english
}

func load(languages []i18n.LangID) *i18n.Loader {
	l, err := i18n.Select(Assets(), languages)
	if err != nil {
		panic(err)
	}
	return l
}
