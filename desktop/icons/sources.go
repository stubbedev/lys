package icons

import (
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/icons/iconname"
)

// CustomPrefix marks user-imported icons.
const CustomPrefix = "cm"

// OwnPrefix marks the icons lys draws itself, which no source
// publishes: they are installed from lys's bundle only.
const OwnPrefix = "lys"

// Source is one icon CDN.
type Source struct {
	DisplayName string
	CLIName     string
	Prefix      string
	Description string
	Website     string
	urlPattern  string
	pinned      map[string]string
}

// PinnedRelease is the source release slug is fetched from when the
// latest release dropped it: the last release that has it. ok is false
// for a slug fetched from the latest release.
func (s Source) PinnedRelease(slug string) (release string, ok bool) {
	release, ok = s.pinned[slug]
	return release, ok
}

// CDNURL is the icon's download URL.
func (s Source) CDNURL(slug string) string {
	release, ok := s.PinnedRelease(slug)
	if !ok {
		release = "latest"
	}
	return strings.NewReplacer("{release}", release, "{slug}", slug).Replace(s.urlPattern)
}

// IconName is "<prefix>-<slug>".
func (s Source) IconName(slug string) string { return s.Prefix + "-" + slug }

// InstalledName is the name an installed icon goes by (and its file
// stem): "<prefix>-<slug>-symbolic".
func (s Source) InstalledName(slug string) string { return iconname.Symbolic(s.IconName(slug)) }

// The sources, one per CDN icon set.
var (
	Tabler = Source{
		DisplayName: "Tabler Icons (Outline)", CLIName: "tabler", Prefix: "tb",
		Description: "UI icons with outline/stroke style (home, settings, bell)",
		Website:     "https://tabler.io/icons",
		urlPattern:  "https://unpkg.com/@tabler/icons@{release}/icons/outline/{slug}.svg",
	}
	TablerFilled = Source{
		DisplayName: "Tabler Icons (Filled)", CLIName: "tabler-filled", Prefix: "tbf",
		Description: "UI icons with solid/filled style (home, settings, bell)",
		Website:     "https://tabler.io/icons",
		urlPattern:  "https://unpkg.com/@tabler/icons@{release}/icons/filled/{slug}.svg",
	}
	SimpleIcons = Source{
		DisplayName: "Simple Icons", CLIName: "simple-icons", Prefix: "si",
		Description: "Brand and app logos (firefox, spotify, github)",
		Website:     "https://simpleicons.org",
		urlPattern:  "https://unpkg.com/simple-icons@{release}/icons/{slug}.svg",
		pinned:      map[string]string{"microsoft": "12.4.0", "microsoftoutlook": "12.4.0", "slack": "15.22.0", "yahoo": "9.21.0"},
	}
	Material = Source{
		DisplayName: "Material Design", CLIName: "material", Prefix: "md",
		Description: "Google Material Design icons",
		Website:     "https://fonts.google.com/icons",
		urlPattern:  "https://cdn.jsdelivr.net/npm/@material-symbols/svg-400/outlined/{slug}.svg",
	}
	Lucide = Source{
		DisplayName: "Lucide Icons", CLIName: "lucide", Prefix: "ld",
		Description: "Alternative UI icons, Feather fork (home, settings, bell)",
		Website:     "https://lucide.dev/icons",
		urlPattern:  "https://unpkg.com/lucide-static@{release}/icons/{slug}.svg",
	}
)

// Sources are all sources, in listing order.
var Sources = []Source{Tabler, TablerFilled, SimpleIcons, Material, Lucide}

// SourceByCLIName looks a source up by its CLI name.
func SourceByCLIName(name string) (Source, error) {
	for _, s := range Sources {
		if s.CLIName == name {
			return s, nil
		}
	}
	names := make([]string, len(Sources))
	for i, s := range Sources {
		names[i] = s.CLIName
	}
	return Source{}, &InvalidSourceError{Name: name, Available: strings.Join(names, ", ")}
}

// The origins of icons that no source has.
const (
	OwnOrigin    = "lys"
	CustomOrigin = "imported"
)

// Origins are what Origin says: the CLI names of the sources, then lys
// itself and the user's imports.
func Origins() []string {
	names := make([]string, 0, len(Sources)+2)
	for _, s := range Sources {
		names = append(names, s.CLIName)
	}
	return append(names, OwnOrigin, CustomOrigin)
}

// Origin is where the prefix of an icon's name says it is from, empty
// for a name without a known one.
func Origin(name string) string {
	prefix, _, _ := strings.Cut(name, "-")
	at := slices.Index(AllPrefixes(), prefix)
	if at < 0 {
		return ""
	}
	return Origins()[at]
}

// AllPrefixes are the source prefixes, then lys's own and the custom one.
func AllPrefixes() []string {
	out := make([]string, 0, len(Sources)+2)
	for _, s := range Sources {
		out = append(out, s.Prefix)
	}
	return append(out, OwnPrefix, CustomPrefix)
}
