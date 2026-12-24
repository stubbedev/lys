// Package sysfont resolves system fonts through fontscan's CSS font
// selection rules, replacing per-app guesswork. Family matching here
// understands generic families, so "sans-serif" can never resolve to a
// serif face.
//
// The system store is scanned once per process and its coverage map is
// reused for every resolution after that; Fallback builds on it to
// shape mixed-script text (CJK, emoji, Cyrillic in a latin face) by
// picking a covering face per rune instead of drawing .notdef boxes.
package sysfont

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/stubbedev/lys/lib/assetfile"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font/opentype"
	"github.com/stubbedev/lys/lib/third_party/typesetting/fontscan"
	"github.com/stubbedev/lys/lib/third_party/typesetting/language"
	"github.com/stubbedev/lys/ui/internal/uifont"
)

// quietLogger discards fontscan warnings.
type quietLogger struct{}

// Printf implements fontscan.Logger.
func (quietLogger) Printf(string, ...any) {}

// regAspect is the regular aspect every default resolution asks for.
var regAspect = font.Aspect{Style: font.StyleNormal, Weight: font.WeightNormal}

// scanned is what a store's scan finds: the matcher's font map and the
// installed faces by the normalized family fontscan files each under.
type scanned struct {
	fm        *fontscan.FontMap
	installed map[string][]Face
}

// store is a font database: one scan, one typeface per font file. The
// FontMap is stateful (query, script, LRU) and not safe for concurrent
// use, so every lookup holds mu; like render.Typeface, the resolved
// fonts are for single-threaded UI use.
type store struct {
	// scan builds the database; footprints lists the installed faces
	// for the alias index (aliases.go).
	scan       func(ctx context.Context) (scanned, error)
	footprints func(ctx context.Context) ([]fontscan.Footprint, error)

	initMu sync.Mutex
	db     scanned
	err    error

	mu sync.Mutex
	// typefaces holds the typeface of every face the store has handed
	// out, keyed by its file location, whichever path loaded it: a
	// family resolved by name, the matcher, or a fallback chain. A
	// file reached by two paths is parsed and wrapped once.
	typefaces map[fontscan.Location]*render.Typeface
	aliases   aliasIndex
}

func newStore(scan func(context.Context) (scanned, error), footprints func(context.Context) ([]fontscan.Footprint, error)) *store {
	return &store{scan: scan, footprints: footprints, typefaces: map[fontscan.Location]*render.Typeface{}}
}

// system is the process's store over the installed fonts, scanned on
// first use.
var system = newStore(scanSystem, systemFootprints)

func systemFootprints(ctx context.Context) ([]fontscan.Footprint, error) {
	return fontscan.SystemFonts(ctx, quietLogger{}, "")
}

// matcherFamilies are the normalized families only the CSS matcher
// resolves: the generics, which name no face.
var matcherFamilies = func() map[string]bool {
	out := map[string]bool{}
	for _, f := range []string{
		fontscan.SansSerif, fontscan.Serif, fontscan.Monospace, fontscan.Cursive,
		fontscan.Fantasy, fontscan.Math, fontscan.Emoji,
	} {
		out[font.NormalizeFamily(f)] = true
	}
	return out
}()

type embeddedFont struct {
	family string
	data   []byte
}

func (e embeddedFont) location() fontscan.Location {
	return fontscan.Location{File: "embedded:" + e.family}
}

var (
	embeddedSans = embeddedFont{uifont.Family, uifont.Sans}
	embeddedMono = embeddedFont{uifont.MonoFamily, uifont.Mono}

	embeddedFonts = []embeddedFont{embeddedSans, embeddedMono}
)

var (
	sansKey = font.NormalizeFamily(uifont.Family)
	monoKey = font.NormalizeFamily(uifont.MonoFamily)
)

func embeddedFamily(family string) (embeddedFont, bool) {
	switch font.NormalizeFamily(family) {
	case sansKey:
		return embeddedSans, true
	case monoKey:
		return embeddedMono, true
	}
	return embeddedFont{}, false
}

// fontmap scans the store once; the first error sticks. A scan
// cancelled through ctx records nothing, so the next caller scans.
func (s *store) fontmap(ctx context.Context) (*fontscan.FontMap, error) {
	s.initMu.Lock()
	defer s.initMu.Unlock()
	if s.db.fm != nil || s.err != nil {
		return s.db.fm, s.err
	}
	db, err := s.scan(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.err = err
		}
		return nil, err
	}
	s.db = db
	return db.fm, nil
}

// scanSystem scans the installed fonts and registers the embedded ones.
func scanSystem(ctx context.Context) (scanned, error) {
	db := scanned{fm: fontscan.NewFontMap(quietLogger{})}
	err := db.fm.UseSystemFonts(ctx, "")
	if err != nil && !errors.Is(err, fontscan.ErrNoFontDirectories) {
		return scanned{}, fmt.Errorf("sysfont: scan system fonts: %w", err)
	}
	if err == nil {
		footprints, err := systemFootprints(ctx)
		if err != nil {
			return scanned{}, fmt.Errorf("sysfont: index system fonts: %w", err)
		}
		db.installed = indexFamilies(footprints)
	}
	for _, e := range embeddedFonts {
		if err := db.fm.AddFont(opentype.NewMapped(e.data), e.location().File, e.family); err != nil {
			return scanned{}, fmt.Errorf("sysfont: register embedded %s: %w", e.family, err)
		}
	}
	return db, nil
}

// indexFamilies groups footprints by their family.
func indexFamilies(footprints []fontscan.Footprint) map[string][]Face {
	index := make(map[string][]Face, len(footprints))
	for _, fp := range footprints {
		index[fp.Family] = append(index[fp.Family], Face{fp.Location, fp.Aspect})
	}
	return index
}

// lookup resolves family at aspect. An installed family, known to
// the store by that name or by any other it declares (see
// aliasIndex), loads its closest face to aspect directly: the
// matcher filters candidates by the probe rune's coverage, a filter
// symbol faces (color emoji, icon fonts, no latin glyphs) never
// pass, and a family it does not know by that name falls through to
// a substitute it parses only for lookup to discard. Generics, the
// embedded families and families not installed go through the CSS
// matcher, whose fallback rules honor the user's font configuration;
// an empty database errors. A variable face is set to aspect (see
// instantiate).
func (s *store) lookup(family string, aspect font.Aspect) (*render.Typeface, error) {
	tf, err := s.match(family, aspect)
	if err != nil {
		return nil, err
	}
	return instantiate(tf, aspect), nil
}

func (s *store) match(family string, aspect font.Aspect) (*render.Typeface, error) {
	if e, ok := embeddedFamily(family); ok {
		return s.embeddedTypeface(e)
	}
	fm, err := s.fontmap(context.Background())
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if faces := s.installedFaces(family); len(faces) > 0 {
		return s.typefaceAt(fm, closestFace(faces, aspect).Location)
	}
	fm.SetQuery(fontscan.Query{Families: []string{family}, Aspect: aspect})
	fm.SetScript(0)
	face := fm.ResolveFace('x')
	if face == nil {
		return nil, fmt.Errorf("sysfont: no %s face found", family)
	}
	if font.NormalizeFamily(family) == fontscan.Monospace {
		face = monospaced(fm, face, aspect, 'x')
	}
	return s.typeface(fm, face)
}

// installedFaces returns the system faces of family, nil for a family
// the matcher resolves (see matcherFamilies) or one not installed.
// Caller holds s.mu.
func (s *store) installedFaces(family string) []Face {
	key := font.NormalizeFamily(family)
	if matcherFamilies[key] {
		return nil
	}
	if faces := s.db.installed[key]; len(faces) > 0 {
		return faces
	}
	return s.aliasFaces(key)
}

// monospaced keeps face, the store's answer to the monospace generic,
// when it is monospaced, else resolves the embedded mono instead: the
// generic falls through to any face when no family the matcher knows
// as monospace is installed, and text set in monospace must line up.
// Caller holds s.mu.
func monospaced(fm *fontscan.FontMap, face *font.Face, aspect font.Aspect, r rune) *font.Face {
	if face.IsMonospace() {
		return face
	}
	fm.SetQuery(fontscan.Query{Families: []string{uifont.MonoFamily}, Aspect: aspect})
	if mono := fm.ResolveFace(r); mono != nil {
		return mono
	}
	return face
}

func (s *store) embeddedTypeface(e embeddedFont) (*render.Typeface, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	loc := e.location()
	if tf, ok := s.typefaces[loc]; ok {
		return tf, nil
	}
	face, err := parseFace(e.data, loc.File, loc.Index)
	if err != nil {
		return nil, err
	}
	return s.remember(loc, face)
}

// typefaceAt returns the typeface of the system face at loc, parsing
// the file on its first use. A parsed face is handed to fm, filed
// under its own location and description, so a later match or
// fallback that resolves to the same file reuses it instead of
// parsing the file again. Caller holds storeMu.
func (s *store) typefaceAt(fm *fontscan.FontMap, loc fontscan.Location) (*render.Typeface, error) {
	if tf, ok := s.typefaces[loc]; ok {
		return tf, nil
	}
	face, err := faceFromFile(loc.File, loc.Index)
	if err != nil {
		return nil, err
	}
	fm.AddFace(face, loc, face.Describe())
	return s.remember(loc, face)
}

// typeface returns the typeface of face, a face fm resolved, sharing
// the one already handed out for its file. Caller holds storeMu.
func (s *store) typeface(fm *fontscan.FontMap, face *font.Face) (*render.Typeface, error) {
	loc := fm.FontLocation(face.Font)
	if tf, ok := s.typefaces[loc]; ok {
		return tf, nil
	}
	return s.remember(loc, face)
}

// remember wraps face, loaded from loc, and caches the typeface.
// Caller holds s.mu.
func (s *store) remember(loc fontscan.Location, face *font.Face) (*render.Typeface, error) {
	tf, err := render.NewTypeface(face)
	if err != nil {
		return nil, err
	}
	s.typefaces[loc] = tf
	return tf, nil
}

// faceFromFile parses the face at index of a font file (0 for plain
// single-font files) from a read-only mapping, which stays for the
// process: a face reads its tables in place for as long as it lives, so
// glyphs never drawn cost only reclaimable file pages, shared with every
// other process using the font. As with FreeType, a font file truncated
// under a running process faults. The path comes from fontscan's system
// font index, never from user input.
func faceFromFile(path string, index uint16) (*font.Face, error) {
	m, err := assetfile.Map(path, FileLimit)
	if err != nil {
		return nil, fmt.Errorf("sysfont: %w", err)
	}
	face, err := parseFace(m.Bytes(), path, index)
	if err != nil {
		return nil, errors.Join(err, m.Close())
	}
	return face, nil
}

func parseFace(data []byte, path string, index uint16) (*font.Face, error) {
	ft, err := render.ParseFont(data, int(index))
	if err != nil {
		return nil, fmt.Errorf("sysfont: %s: %w", path, err)
	}
	return font.NewFace(ft), nil
}

// FileLimit is the largest font file lys-ui maps.
const FileLimit = 512 << 20

// Sans returns the system's default sans-serif face, resolved with the
// same rules a browser applies to font-family: sans-serif.
func Sans() (*render.Typeface, error) {
	return system.lookup(fontscan.SansSerif, regAspect)
}

// UI returns the face lys-ui's default look is drawn in: Geist,
// embedded in the binary, so every desktop renders the same UI face.
func UI() (*render.Typeface, error) { return system.embeddedTypeface(embeddedSans) }

// UIMono returns the default look's monospace face: Geist Mono,
// embedded beside UI.
func UIMono() (*render.Typeface, error) { return system.embeddedTypeface(embeddedMono) }

// Monospace returns the system's default monospace face.
func Monospace() (*render.Typeface, error) {
	return system.lookup(fontscan.Monospace, regAspect)
}

// Serif returns the system's default serif face.
func Serif() (*render.Typeface, error) {
	return system.lookup(fontscan.Serif, regAspect)
}

// The typefaces FaceFile loaded, by path. A file's mapping lasts as long
// as its typeface, the process, so each path is mapped once.
var (
	faceFilesMu sync.Mutex
	faceFiles   = map[string]*render.Typeface{}
	// faceFileLoad holds one load at a time, with faceFilesMu released.
	faceFileLoad sync.Mutex
)

// FaceFile loads a font file's first face once per path — the @font-face
// loader's entry point for app fonts declared in stylesheets. A file that
// fails to load is tried again by the next call. The path is the
// stylesheet's own src, app input like every stylesheet path. It maps and
// parses the file, so a first load belongs off the UI loop.
func FaceFile(path string) (*render.Typeface, error) {
	if tf, ok := PeekFaceFile(path); ok {
		return tf, nil
	}
	faceFileLoad.Lock()
	defer faceFileLoad.Unlock()
	if tf, ok := PeekFaceFile(path); ok {
		return tf, nil
	}
	face, err := faceFromFile(path, 0)
	if err != nil {
		return nil, err
	}
	tf, err := render.NewTypeface(face)
	if err != nil {
		return nil, fmt.Errorf("sysfont: typeface of %s: %w", path, err)
	}
	faceFilesMu.Lock()
	defer faceFilesMu.Unlock()
	faceFiles[path] = tf
	return tf, nil
}

// PeekFaceFile returns the typeface FaceFile loaded for path, reading
// nothing.
func PeekFaceFile(path string) (*render.Typeface, bool) {
	faceFilesMu.Lock()
	defer faceFilesMu.Unlock()
	tf, ok := faceFiles[path]
	return tf, ok
}

// Warm scans the system font store and parses the embedded faces, so the
// UI loop's first look at a font finds them ready. It belongs off the
// loop, and returns soon after ctx is done, leaving the store to whoever
// asks next. An error sticks for whoever asks next, who reports it.
func Warm(ctx context.Context) { system.warm(ctx) }

func (s *store) warm(ctx context.Context) {
	if _, err := s.fontmap(ctx); ctx.Err() != nil || err != nil {
		return
	}
	_, _ = s.embeddedTypeface(embeddedSans)
	_, _ = s.embeddedTypeface(embeddedMono)
}

// RegularFace is where the face of an installed family closest to its
// regular one lies. A generic, an embedded family or one not installed
// has no such face of its own, and is an error.
func RegularFace(family string) (fontscan.Location, error) { return system.regularFace(family) }

func (s *store) regularFace(family string) (fontscan.Location, error) {
	if _, err := s.fontmap(context.Background()); err != nil {
		return fontscan.Location{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	faces := s.installedFaces(family)
	if len(faces) == 0 {
		return fontscan.Location{}, fmt.Errorf("sysfont: %q is no installed font family", family)
	}
	return closestFace(faces, regAspect).Location, nil
}

// Best resolves the family a widget asks for: any installed family
// name (symbol and emoji faces included, even though they lack latin
// coverage), or a CSS generic - sans-serif, serif, monospace. Size is
// the pixel size the face will shape at; resolution itself is
// size-independent, because outlines scale at shape time and the
// rasterizer scales to the canvas's device scale (see render.Canvas).
// A non-positive size is a caller bug and errors.
func Best(family string, size float64) (*render.Typeface, error) {
	if size <= 0 {
		return nil, fmt.Errorf("sysfont: Best(%q, %v): size must be positive", family, size)
	}
	return system.lookup(family, regAspect)
}

// Variant resolves a bold, italic, or bold-italic face of the same
// family base was resolved from, with the CSS matcher's fallback: a
// family without the requested face returns its closest face, usually
// the regular one. RichLabel wiring compares identity with base and
// downgrades to plain rendering when they match.
func Variant(base *render.Typeface, bold, italic bool) (*render.Typeface, error) {
	aspect := font.Aspect{Style: font.StyleNormal, Weight: font.WeightNormal}
	if bold {
		aspect.Weight = font.WeightBold
	}
	if italic {
		aspect.Style = font.StyleItalic
	}
	tf, err := system.lookup(base.Family(), aspect)
	if err != nil {
		return nil, fmt.Errorf("sysfont: no %s variant (bold=%v, italic=%v) found", base.Family(), bold, italic)
	}
	return tf, nil
}

// instantiate serves a variable face at the requested aspect: the
// store matches a variable family as one face at its default instance,
// so a weight it does not describe is set on the wght axis (and italic
// on ital) - the family's real weight, as GTK renders it, instead of
// the default instance. An italic the family has no face or axis for
// is a synthetic oblique; static faces otherwise return unchanged.
func instantiate(tf *render.Typeface, aspect font.Aspect) *render.Typeface {
	var vs []render.Variation
	desc := tf.Describe().Aspect
	if desc.Weight != aspect.Weight && tf.HasAxis("wght") {
		vs = append(vs, render.Variation{Tag: "wght", Value: float32(aspect.Weight)})
	}
	wantsItalic := aspect.Style == font.StyleItalic && desc.Style != font.StyleItalic
	if wantsItalic && tf.HasAxis("ital") {
		vs = append(vs, render.Variation{Tag: "ital", Value: 1})
	}
	if len(vs) > 0 {
		tf = tf.WithVariations(vs...)
	}
	if wantsItalic && !tf.HasAxis("ital") {
		// No italic face and no ital axis: a synthetic oblique, as CSS
		// synthesizes one by default (font-synthesis: style).
		tf = tf.Oblique()
	}
	return tf
}

// Weighted resolves family at a CSS numeric weight (100-900) and
// style, with the same closest-face fallback as Variant: a family
// without that weight returns its nearest face. Size follows Best.
func Weighted(family string, size float64, weight int, italic bool) (*render.Typeface, error) {
	return system.weighted(family, size, weight, italic)
}

func (s *store) weighted(family string, size float64, weight int, italic bool) (*render.Typeface, error) {
	if size <= 0 {
		return nil, fmt.Errorf("sysfont: Weighted(%q, %v): size must be positive", family, size)
	}
	if weight < 1 || weight > 1000 {
		return nil, fmt.Errorf("sysfont: Weighted(%q): weight %d outside 1-1000", family, weight)
	}
	aspect := font.Aspect{Style: font.StyleNormal, Weight: font.Weight(weight)}
	if italic {
		aspect.Style = font.StyleItalic
	}
	return s.lookup(family, aspect)
}

// fallbackFamilies are the standard Linux fallback families
// fontconfig itself prefers, in order: their proper CJK and color emoji
// glyphs beat whatever else the store's script fallback digs up
// (bitmap-style Unifont, monochrome emoji outlines).
var fallbackFamilies = []string{"Noto Sans CJK JP", "Noto Color Emoji"}

// Fallback returns a chain that shapes with base and, for runes it
// lacks, a face from the system store: the first of base's family and
// the standard fallback families (fallbackFamilies) that covers the
// rune, else the store's own pick for its script. The matcher picks
// from the store's coverage index, so only a face some rune needs is
// ever loaded: text in one script never pulls in a CJK collection or
// an emoji font. Pass the chain anywhere a render.Font is expected; a
// base with full coverage never consults the store. Runes nothing
// covers render .notdef, as before. The face is the one closest to the
// weight base is drawn at, and a variable one is set to it.
//
// The store answers on the chain's own goroutine, so a paint never reads a
// font file; until then the rune shapes with base. listener, nil for none,
// hears the lines that shaped before an answer and the answers that change
// the shaping (render.FallbackListener).
func Fallback(base *render.Typeface, listener render.FallbackListener) *render.Chain {
	return system.fallback(base, listener)
}

func (s *store) fallback(base *render.Typeface, listener render.FallbackListener) *render.Chain {
	families := append([]string{base.Family()}, fallbackFamilies...)
	return render.NewChain(base).WithResolver(func(r rune, weight int) *render.Typeface {
		tf, err := s.fallbackFace(families, r, font.Aspect{Style: font.StyleNormal, Weight: font.Weight(weight)})
		if err != nil {
			return nil
		}
		return tf
	}, listener)
}

// fallbackFace resolves the store's face for r under families at aspect,
// with r's script as the matcher's hint. The face need not cover r: the
// matcher returns an arbitrary face when nothing does.
func (s *store) fallbackFace(families []string, r rune, aspect font.Aspect) (*render.Typeface, error) {
	fm, err := s.fontmap(context.Background())
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	face := resolveRune(fm, families, r, aspect)
	if face == nil {
		return nil, fmt.Errorf("sysfont: no face for %U", r)
	}
	tf, err := s.typeface(fm, face)
	if err != nil {
		return nil, err
	}
	return instantiate(tf, aspect), nil
}

// resolveRune is the matcher's face for r under families at aspect, with
// r's script as its hint: nil only when the store is empty. Caller holds the store's
// mu.
func resolveRune(fm *fontscan.FontMap, families []string, r rune, aspect font.Aspect) *font.Face {
	setQuery(fm, families, r, aspect)
	return fm.ResolveFace(r)
}

// setQuery asks fm for faces of families at aspect, with r's script as its
// hint. Caller holds the store's mu.
func setQuery(fm *fontscan.FontMap, families []string, r rune, aspect font.Aspect) {
	fm.SetQuery(fontscan.Query{Families: families, Aspect: aspect})
	fm.SetScript(language.LookupScript(r))
}

// FallbackFamilies returns the standard Linux fallback family names
// Fallback chains prefer, reporting only the ones installed, in
// preference order. Diagnostics (the doctor block) use it to show
// what mixed-script text falls back to; it loads no face.
func FallbackFamilies() []string {
	fm, err := system.fontmap(context.Background())
	if err != nil {
		return nil
	}
	system.mu.Lock()
	defer system.mu.Unlock()
	var out []string
	for _, fam := range fallbackFamilies {
		if _, ok := fm.FindSystemFont(fam); ok {
			out = append(out, fam)
		}
	}
	return out
}

// familiesOnce caches the enumerated family list: one index re-read
// per process, whatever asks first.
var (
	familiesOnce sync.Once
	familiesList []string
	familiesErr  error
)

// FamilyKey is the key Families lists a family under: name
// normalized the way the matcher normalizes it (lowercased, spaces and
// separators dropped), so "JetBrains Mono" finds "jetbrainsmono".
func FamilyKey(name string) string { return font.NormalizeFamily(name) }

// Families enumerates the system store's installed font families,
// sorted and deduped: the normalized names the matcher - and Best -
// accept, the set a font chooser offers. The store's own scan shares
// the disk index this reads.
func Families() ([]string, error) {
	familiesOnce.Do(func() {
		if _, err := system.fontmap(context.Background()); err != nil {
			familiesErr = err
			return
		}
		footprints, err := system.footprints(context.Background())
		if err != nil {
			familiesErr = fmt.Errorf("sysfont: enumerate families: %w", err)
			return
		}
		seen := make(map[string]bool, len(footprints))
		familiesList = make([]string, 0, len(footprints))
		for _, fp := range footprints {
			if fp.Family == "" || seen[fp.Family] {
				continue
			}
			seen[fp.Family] = true
			familiesList = append(familiesList, fp.Family)
		}
		slices.Sort(familiesList)
	})
	return familiesList, familiesErr
}

// FamilyDisplay returns family's display-cased name, read from one of
// its faces (cached with the face itself); family unchanged when no
// face loads. Chooser rows and previews call this lazily, so a long
// family list never parses more than the faces actually shown.
func FamilyDisplay(family string) string {
	tf, err := system.lookup(family, regAspect)
	if err != nil {
		return family
	}
	return tf.Family()
}
