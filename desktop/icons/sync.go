package icons

import (
	"context"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/resources"
)

// This file finds every icon name a config references and
// installs the ones missing on disk.

// Provenance is where a missing icon is installed from.
type Provenance uint8

const (
	// FromImport is a user-imported cm- icon: it exists only where it was
	// imported, so it cannot be installed automatically.
	FromImport Provenance = iota
	// FromBundle is an icon lys bundles: it is copied from the bundle,
	// offline and exactly as lys ships it. lys's animated icons and its
	// own lys- icons exist nowhere else.
	FromBundle
	// FromCDN is fetched from its source's CDN and converted.
	FromCDN
)

func (p Provenance) String() string { return [...]string{"import", "bundle", "cdn"}[p] }

// MissingIcon is a referenced icon not on disk.
type MissingIcon struct {
	Name string
	From Provenance
	// Source is the CLI name of the CDN source to fetch from, set only
	// for FromCDN.
	Source string
	Slug   string
}

// SyncFailure is one icon that errored, as "<source>/<slug>".
type SyncFailure struct {
	Name  string
	Error string
}

// SyncSummary is a sync outcome.
type SyncSummary struct {
	Installed []string
	Failed    []SyncFailure
	Skipped   []string
}

// ScanStrings adds every icon name found in text to into: text is split
// on characters that cannot be in an icon name and each chunk shaped
// like <known-prefix>-<slug>-symbolic is kept (scan_string).
func ScanStrings(text string, into map[string]bool) {
	chunks := strings.FieldsFunc(text, notIconNameChar)
	for _, chunk := range chunks {
		if _, ok := classify(chunk); ok {
			into[chunk] = true
		}
	}
}

// QuotedNames are the icon names text holds as whole double-quoted
// strings, shaped like <known-prefix>-<slug>-symbolic, in the order they
// appear.
func QuotedNames(text string) []string {
	parts := strings.Split(text, `"`)
	if len(parts) < 3 {
		return nil
	}
	var names []string
	for _, part := range parts[1 : len(parts)-1] {
		if strings.ContainsFunc(part, notIconNameChar) {
			continue
		}
		if _, ok := classify(part); ok {
			names = append(names, part)
		}
	}
	return names
}

// ScanValue walks a config value in the parsed shape (config.Service
// Value: map[string]any tables, []any arrays) and scans every string
// leaf (walk_value).
func ScanValue(v any, into map[string]bool) {
	switch t := v.(type) {
	case string:
		ScanStrings(t, into)
	case []any:
		for _, item := range t {
			ScanValue(item, into)
		}
	case map[string]any:
		for _, child := range t {
			ScanValue(child, into)
		}
	}
}

func notIconNameChar(r rune) bool {
	return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_'
}

// classify parses <prefix>-<slug>-symbolic with a
// non-empty slug and a known prefix; Source is empty for lys's own
// prefix, whose icons only exist in its bundle, and for the custom
// prefix, whose icons only exist where they were imported.
func classify(name string) (MissingIcon, bool) {
	stripped, ok := strings.CutSuffix(name, "-symbolic")
	if !ok {
		return MissingIcon{}, false
	}
	prefix, slug, ok := strings.Cut(stripped, "-")
	if !ok || slug == "" {
		return MissingIcon{}, false
	}
	icon := MissingIcon{Name: name, Slug: slug}
	if prefix == OwnPrefix {
		icon.From = FromBundle
		return icon, true
	}
	for _, s := range Sources {
		if s.Prefix == prefix {
			icon.From, icon.Source = FromCDN, s.CLIName
			if Bundled(name) {
				icon.From, icon.Source = FromBundle, ""
			}
			return icon, true
		}
	}
	return icon, prefix == CustomPrefix
}

// Bundled reports whether lys bundles the icon name.
func Bundled(name string) bool {
	_, err := fs.Stat(resources.Icons, bundledPath(name))
	return err == nil
}

func bundledPath(name string) string { return path.Join(resources.IconsDir, name+".svg") }

// Referenced is the icon names a config value mentions, in the shape
// ScanValue takes.
func Referenced(config any) map[string]bool {
	names := map[string]bool{}
	ScanValue(config, names)
	return names
}

// Missing is the referenced icons that are not installed, in name order.
func (m *Manager) Missing(referenced map[string]bool) ([]MissingIcon, error) {
	files, err := filesIn(m.roots())
	if err != nil {
		return nil, err
	}
	installed := make(map[string]bool, len(files))
	for name := range files {
		installed[name] = true
	}
	return FindMissing(referenced, installed), nil
}

// FindMissing is find_missing: the referenced names not installed that
// classify, in name order.
func FindMissing(referenced, installed map[string]bool) []MissingIcon {
	var out []MissingIcon
	for _, name := range slices.Sorted(maps.Keys(referenced)) {
		if installed[name] {
			continue
		}
		if icon, ok := classify(name); ok {
			out = append(out, icon)
		}
	}
	return out
}

// InstallMissing installs every icon it can: bundled ones from the
// bundle, the rest one batch per CDN source in source-name order; cm-
// icons are skipped.
func InstallMissing(ctx context.Context, missing []MissingIcon, m *Manager) SyncSummary {
	var summary SyncSummary
	bySource := map[string][]string{}
	for _, icon := range missing {
		switch icon.From {
		case FromImport:
			summary.Skipped = append(summary.Skipped, icon.Name)
		case FromBundle:
			if err := m.InstallBundled(icon.Name); err != nil {
				summary.Failed = append(summary.Failed, SyncFailure{Name: "bundle/" + icon.Slug, Error: err.Error()})
				continue
			}
			summary.Installed = append(summary.Installed, icon.Name)
		case FromCDN:
			bySource[icon.Source] = append(bySource[icon.Source], icon.Slug)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(bySource)) {
		slugs := bySource[name]
		fail := func(msg string) {
			for _, slug := range slugs {
				summary.Failed = append(summary.Failed, SyncFailure{Name: name + "/" + slug, Error: msg})
			}
		}
		source, err := SourceByCLIName(name)
		if err != nil {
			fail(err.Error())
			continue
		}
		result, err := m.Install(ctx, source, slugs)
		if err != nil {
			fail(err.Error())
			continue
		}
		summary.Installed = append(summary.Installed, result.Installed...)
		for _, f := range result.Failed {
			summary.Failed = append(summary.Failed, SyncFailure{Name: name + "/" + f.Slug, Error: f.Error})
		}
	}
	return summary
}
