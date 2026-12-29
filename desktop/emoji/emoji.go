// Package emoji is the emoji there are, with what they are called and found by.
package emoji

import (
	"bytes"
	"compress/gzip"
	"embed"
	"errors"
	"fmt"
	"io"
	"log"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/gvariant"
	libi18n "github.com/stubbedev/lys/lib/i18n"
)

// data holds the emoji tables shell/internal/tools/emojigen writes from
// Unicode's emoji-test.txt and CLDR's annotations (the Unicode License
// v3, UNICODE-LICENSE): English only. The GVariant shape is GTK's
// emoji chooser's, a(aussasasu): per emoji the codepoints (U+1F3FB
// where a skin tone goes; 0, in GTK's tables, a variation selector),
// the English name, the localized name, the English keywords, the
// localized keywords, and the group.
//
//go:embed data/*.data.gz
var data embed.FS

// dataType is the tables' GVariant type.
const dataType = "a(aussasasu)"

// Emoji is one emoji.
type Emoji struct {
	// Glyph is the emoji itself, with no skin tone.
	Glyph string
	// Name is what to call it, localized where there is a translation.
	Name string
	// Keywords are everything the matcher sees beyond the name.
	Keywords []string
	// toned is the glyph with U+1F3FB where a skin tone goes, "" for an
	// emoji that takes none.
	toned string
}

// SkinTone is the Fitzpatrick modifier person and hand emoji take.
type SkinTone uint8

// The skin tones: none (the default yellow), then light to dark.
const (
	ToneNone SkinTone = iota
	ToneLight
	ToneMediumLight
	ToneMedium
	ToneMediumDark
	ToneDark
)

// SkinTones are the five tones an emoji can take, light to dark.
var SkinTones = [...]SkinTone{ToneLight, ToneMediumLight, ToneMedium, ToneMediumDark, ToneDark}

const (
	tonePlaceholder   = 0x1f3fb
	variationSelector = 0xfe0f
	firstEmojiBlock   = 0x1f000
)

// Toneable reports an emoji that takes a skin tone.
func (e Emoji) Toneable() bool { return e.toned != "" }

// WithTone is the glyph in tone t, the plain glyph for an emoji that takes
// none.
func (e Emoji) WithTone(t SkinTone) string {
	if e.toned == "" {
		return e.Glyph
	}
	return applyTone(e.toned, t)
}

// applyTone fills the tone placeholders of template. With no tone a
// placeholder after a character older than the emoji blocks becomes U+FE0F,
// which keeps ☝ an emoji rather than a text symbol, and goes otherwise.
func applyTone(template string, t SkinTone) string {
	var b strings.Builder
	b.Grow(len(template))
	var prev rune
	for _, r := range template {
		if r != tonePlaceholder {
			b.WriteRune(r)
			prev = r
			continue
		}
		switch {
		case t != ToneNone:
			b.WriteRune(tonePlaceholder - 1 + rune(t))
		case prev < firstEmojiBlock:
			b.WriteRune(variationSelector)
		}
	}
	return b.String()
}

// templateFromCodes assembles the glyph from the table's code points,
// which mark where a skin tone goes with U+1F3FB, kept here as the
// placeholder, and may mark a variation selector with 0, as GTK's do,
// which becomes U+FE0F so the emoji renders as emoji rather than
// monochrome text. Values that are not characters (a
// surrogate, past U+10FFFF) are dropped.
func templateFromCodes(codes []uint32) string {
	var b strings.Builder
	for _, c := range codes {
		if c == 0 {
			c = variationSelector
		}
		r := rune(c)
		if c > utf8.MaxRune || !utf8.ValidRune(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// FromCodes is the glyph a table's code points make, with no skin tone.
func FromCodes(codes []uint32) string { return applyTone(templateFromCodes(codes), ToneNone) }

// row is one row of the emoji tables: the code points, and the
// English and the localized name and keywords.
type row struct {
	codes                []uint32
	nameEn, name         string
	keywordsEn, keywords []string
}

// fromRow turns one table row into an Emoji. Both languages' names
// and keywords are matchable; the localized name is the one shown.
func fromRow(r row) (Emoji, bool) {
	template := templateFromCodes(r.codes)
	if template == "" {
		return Emoji{}, false
	}
	e := Emoji{Glyph: applyTone(template, ToneNone)}
	if strings.ContainsRune(template, tonePlaceholder) {
		e.toned = template
	}
	shown := r.name
	if shown == "" {
		shown = r.nameEn
	}
	if shown == "" {
		return Emoji{}, false
	}
	var all []string
	// Compared against what is shown: an untranslated locale shows the
	// English name, which must not also be a keyword.
	if r.nameEn != "" && r.nameEn != shown {
		all = append(all, r.nameEn)
	}
	all = append(all, r.keywords...)
	for _, k := range r.keywordsEn {
		if !slices.Contains(r.keywords, k) {
			all = append(all, k)
		}
	}
	e.Name, e.Keywords = shown, all
	return e, true
}

// languages is the tables to try, in order: each of the desktop's
// languages (libi18n.Languages) widened the way GTK's chooser widens its
// locale, fr_CA.UTF-8 to fr-ca and then fr, and English last.
func languages(getenv func(string) string) []string {
	var tags []string
	add := func(tag string) {
		if !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	for _, locale := range libi18n.Languages(getenv) {
		tag := locale
		if i := strings.IndexAny(tag, ".@"); i >= 0 {
			tag = tag[:i]
		}
		tag = strings.ToLower(strings.ReplaceAll(tag, "_", "-"))
		add(tag)
		if base, _, ok := strings.Cut(tag, "-"); ok {
			add(base)
		}
	}
	add("en")
	return tags
}

// parse reads every row of one table.
func parse(data []byte) ([]Emoji, error) {
	v, err := gvariant.New(dataType, data)
	if err != nil {
		return nil, err
	}
	rows, err := v.Elements()
	if err != nil {
		return nil, err
	}
	out := make([]Emoji, 0, len(rows))
	for i, each := range rows {
		f, err := each.Fields()
		if err != nil {
			return nil, err
		}
		codes, errCodes := f[0].Uint32s()
		nameEn, errNameEn := f[1].Str()
		name, errName := f[2].Str()
		keywordsEn, errKeywordsEn := f[3].Strs()
		keywords, errKeywords := f[4].Strs()
		if err := errors.Join(errCodes, errNameEn, errName, errKeywordsEn, errKeywords); err != nil {
			return nil, fmt.Errorf("row %d: %w", i, err)
		}
		if e, ok := fromRow(row{codes: codes, nameEn: nameEn, name: name, keywordsEn: keywordsEn, keywords: keywords}); ok {
			out = append(out, e)
		}
	}
	return out, nil
}

// Table is the table for the locale getenv reads, widening to
// English, parsed on its first read and kept.
func Table(getenv func(string) string) func() []Emoji {
	return sync.OnceValue(func() []Emoji { return load(getenv) })
}

func load(getenv func(string) string) []Emoji {
	for _, lang := range languages(getenv) {
		f, err := data.Open("data/" + lang + ".data.gz")
		if err != nil {
			continue
		}
		table, err := readGzip(f)
		_ = f.Close()
		if err != nil {
			log.Printf("emoji: the table %s: %v", lang, err)
			continue
		}
		if emojis, err := parse(table); err == nil && len(emojis) > 0 {
			return emojis
		}
	}
	log.Printf("emoji: there is no table")
	return nil
}

func readGzip(r io.Reader) ([]byte, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, zr); err != nil { //nolint:gosec // an embedded table of known size
		return nil, err
	}
	return buf.Bytes(), nil
}
