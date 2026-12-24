// Package i18n is lys's Fluent localization engine: a loader, bundle
// and parser following i18n-embed 0.16 (FluentLanguageLoader),
// fluent-bundle 0.16 and fluent-syntax 0.12, language negotiation by
// language subtag, and CLDR cardinal plural rules for every language a
// catalogue ships: en-US, de, es, fr, it, nl and pt (European
// Portuguese). It embeds no catalogue: each domain's package embeds its
// own (shelllocale, settingslocale, greeterlocale, and every program's
// locale package), so a program links exactly the catalogues it uses.
//
// A domain negotiates the desktop locale (LANGUAGE, then the first of
// LC_ALL, LC_MESSAGES and LANG) against its embedded locales once, on
// first use (Lazy), with en-US as the always-loaded fallback. Lookups
// fall through the negotiated languages in order; a missing message
// yields i18n-embed's "No localization for id" marker rather than an
// empty string.
//
// A loader formats integers, binary and decimal byte sizes and numeric
// dates and times by the CLDR conventions of its most preferred
// negotiated catalogue (Integer, ByteSize, DecimalByteSize, Time,
// DateTime), for a caller to pass as a string argument.
//
// Interpolated placeables are wrapped in Unicode isolation marks
// (U+2068 ... U+2069) exactly as fluent-bundle does by default, which
// i18n-embed never turns off.
package i18n

import (
	"os"
	"sync"
)

// Shipped is every language each catalogue carries, sorted by name as
// Assets.Available lists them.
func Shipped() []LangID {
	return []LangID{MustLangID("de"), Fallback, MustLangID("es"), MustLangID("fr"), MustLangID("it"), MustLangID("nl"), MustLangID("pt")}
}

// Lazy is the loader of assets for the desktop locale, negotiated on
// its first call. The embedded fallback is validated by tests, so a
// failure to load is a build defect and panics.
func Lazy(assets Assets) func() *Loader {
	return sync.OnceValue(func() *Loader {
		l, err := Select(assets, RequestedLanguages())
		if err != nil {
			panic(err)
		}
		return l
	})
}

// RequestedLanguages is the desktop locale's languages, as every
// domain negotiates them.
func RequestedLanguages() []LangID { return requestedLanguages(os.Getenv) }
