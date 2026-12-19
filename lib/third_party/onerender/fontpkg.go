package onerender

import (
	"context"
	"sort"
	"sync"
)

// PackageKind says how a [FontPackage]'s faces take part in font selection.
type PackageKind uint8

// The kinds of font package.
const (
	// PackageDefault faces are the base set: the fonts generic keywords and
	// common names (Arial, Times New Roman, Calibri) resolve to.
	PackageDefault PackageKind = iota
	// PackageOptional faces add a script, or CJK or emoji coverage. Their
	// families can be named in font-family, and they come after the default
	// faces in character fallback, so they supply only what those lack.
	PackageOptional
	// PackageFallback faces are used by character only: no alias or
	// generic keyword selects them. Their exact family name still does, as
	// an installed font is matched by name.
	PackageFallback
)

// FontPackageFile is one font file of a package, byte for byte as released.
type FontPackageFile struct {
	// Name is the file name; two packages shipping a file of one name
	// register it once.
	Name string
	// Data is the font file; a collection registers every face in it.
	Data []byte
}

// FontPackage is a set of font files a data module ships.
type FontPackage struct {
	// Name identifies the package ("noto-arabic"); registering a name twice
	// keeps the later package.
	Name  string
	Kind  PackageKind
	Files []FontPackageFile
}

var pkgRegistry struct {
	mu   sync.Mutex
	pkgs []FontPackage
}

// RegisterFontPackage adds a font package to the process-wide registry. Font
// data modules call it from init, so importing a module for its side effect
// is all a program does to make its fonts available to [NewRegisteredFonts].
// It is safe for concurrent use.
//
// The registry is process-wide state, as for image.RegisterFormat: link font
// packages from the main program only. A library that imports one changes
// what every other caller of [NewRegisteredFonts] gets, so a library builds
// its set with [NewFonts] and the package's Package function instead.
func RegisterFontPackage(p FontPackage) {
	pkgRegistry.mu.Lock()
	defer pkgRegistry.mu.Unlock()
	for i := range pkgRegistry.pkgs {
		if pkgRegistry.pkgs[i].Name == p.Name {
			pkgRegistry.pkgs[i] = p
			return
		}
	}
	pkgRegistry.pkgs = append(pkgRegistry.pkgs, p)
}

// RegisteredFontPackages returns the registered packages in the order
// [NewRegisteredFonts] adds them: default packages, then optional ones, then
// fallback-only ones, each group by name, whatever the registration order.
func RegisteredFontPackages() []FontPackage {
	pkgRegistry.mu.Lock()
	out := append([]FontPackage(nil), pkgRegistry.pkgs...)
	pkgRegistry.mu.Unlock()
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// NewRegisteredFonts returns a [Fonts] holding every registered package: what
// the program linked, so the result changes when an import is added. With
// nothing imported it is empty. Libraries should build their set with
// [NewFonts].
func NewRegisteredFonts() *Fonts {
	f := &Fonts{}
	for _, p := range RegisteredFontPackages() {
		f.AddPackage(p)
	}
	return f
}

// NewFonts returns a [Fonts] holding exactly the packages given, in the order
// given, without consulting the process-wide registry. A library uses it to
// get the same fonts whatever else the host program imports; the registry
// belongs to the main program. A package that fails to load is skipped, as
// [Fonts.AddPackage] does; use that method to see the error.
func NewFonts(pkgs ...FontPackage) *Fonts {
	f := &Fonts{}
	for _, p := range pkgs {
		f.AddPackage(p)
	}
	return f
}

// AddPackage registers the faces of every file of p according to its kind. A
// file already added under the same name is skipped, so a package that ships
// a file another one does is harmless. It returns the number of faces added
// and the first error; a bad file does not stop the others.
func (f *Fonts) AddPackage(p FontPackage) (int, error) {
	var first error
	n := 0
	for _, file := range p.Files {
		if f.files[file.Name] {
			continue
		}
		var k int
		var err error
		switch p.Kind {
		case PackageFallback:
			k, err = f.AddFallback(file.Data)
		case PackageOptional:
			k, err = f.add(context.Background(), file.Data, FaceOptions{}, false, true)
		default:
			k, err = f.Add(file.Data)
		}
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		if f.files == nil {
			f.files = map[string]bool{}
		}
		f.files[file.Name] = true
		n += k
	}
	return n, first
}
