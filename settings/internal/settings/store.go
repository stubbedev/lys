// Package settings is lys-settings: the GUI over lys-shell's and lys-wm's
// configs. Every change is a runtime override over the declared config:
// lys-shell's runtime.yaml through its config package, lys-wm's runtime.yaml
// through its config file (wm.go).
// Pages are data (page.go): rows name config paths, and the editor for
// each comes from the field's type (config.Field) unless the page asks
// for another.
package settings

import (
	"fmt"
	"log"
	"maps"
	"reflect"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/locale"
)

// store is the config the window edits. Every write is a runtime
// override in effect at once and saved off the UI loop. A path inside a
// value struct (animations.osd.enter) edits that field of its leaf: the
// leaf is what the layers hold, so the write is the whole leaf with the
// field changed.
type store struct {
	svc    *config.Service
	writer *config.Writer
}

func newStore(svc *config.Service) store { return store{svc: svc, writer: config.NewWriter(svc)} }

// value is the effective value at path, plain; nil for an unset
// optional.
func (s store) value(path string) any {
	leaf, sub, ok := config.LeafPath(path)
	if !ok {
		log.Printf("settings: %s names no config field", path)
		return nil
	}
	v, err := s.svc.GetByPath(leaf)
	if err != nil {
		if m, ok := config.Field(path); ok && m.Optional {
			return nil // unset: the encoding leaves it out
		}
		log.Printf("settings: %s: %v", path, err)
		return nil
	}
	v = config.Plain(v)
	if sub != "" {
		v, _ = subValue(v, sub)
	}
	return v
}

// subValue is the field at sub inside a plain value struct.
func subValue(v any, sub string) (any, bool) {
	for seg := range strings.SplitSeq(sub, ".") {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		if v, ok = m[seg]; !ok {
			return nil, false
		}
	}
	return v, true
}

// withSub is v (a plain value struct, or none) with the field at sub
// set, or removed for a nil value, copied, never shared.
func withSub(v any, sub string, field any) map[string]any {
	src, _ := v.(map[string]any)
	out := make(map[string]any, len(src)+1)
	maps.Copy(out, src)
	head, rest, nested := strings.Cut(sub, ".")
	switch {
	case nested:
		out[head] = withSub(out[head], rest, field)
	case field == nil:
		delete(out, head)
	default:
		out[head] = field
	}
	return out
}

// set writes a runtime override; a value the field rejects is logged
// and changes nothing.
func (s store) set(path string, v any) error {
	return s.update(path, func() any { return v })
}

// update is set to what next makes of the config that is current, which
// next may read but not change.
func (s store) update(path string, next func() any) error {
	leaf, sub, ok := config.LeafPath(path)
	if !ok {
		return fmt.Errorf("settings: %s names no config field", path)
	}
	if err := s.svc.Update(config.Change{Path: leaf, To: func(*config.Config) (any, bool) {
		if sub == "" {
			return next(), true
		}
		return withSub(s.value(leaf), sub, next()), true
	}}); err != nil {
		log.Printf("settings: set %s: %v", path, err)
		return err
	}
	s.save()
	return nil
}

// reset puts the setting at path back to its default: the runtime
// override drops, and where the config declares another value, an override
// holding the default takes its place.
func (s store) reset(path string) {
	s.dropOverride(path)
	if d := s.defaultValue(path); d != nil && !s.isDefault(path) {
		_ = s.set(path, d)
	}
}

// defaultValue is the built-in value at path, plain; nil for an optional
// field the defaults leave unset.
func (s store) defaultValue(path string) any {
	leaf, sub, ok := config.LeafPath(path)
	if !ok {
		return nil
	}
	d, err := config.DefaultValue(leaf)
	if err != nil {
		return nil
	}
	v := config.Plain(d)
	if sub != "" {
		v, _ = subValue(v, sub)
	}
	return v
}

// isDefault reports whether the setting at path holds its default.
func (s store) isDefault(path string) bool {
	return reflect.DeepEqual(s.value(path), s.defaultValue(path))
}

// dropOverride drops the runtime override at path. For a field of a value
// struct it is with_field_reset: the runtime value takes the
// baseline's field, the baseline being the config's value, else the
// default; without a runtime value there is nothing to drop.
func (s store) dropOverride(path string) {
	leaf, sub, ok := config.LeafPath(path)
	if !ok {
		return
	}
	if sub == "" {
		if _, err := s.svc.ResetByPath(path); err != nil {
			log.Printf("settings: reset %s: %v", path, err)
			return
		}
		s.save()
		return
	}
	var inRuntime bool
	if err := s.svc.Update(config.Change{Path: leaf, To: func(*config.Config) (any, bool) {
		var current any
		if current, inRuntime = s.svc.RuntimeValue(leaf); !inRuntime {
			return nil, false // the field already shows the baseline
		}
		field, _ := subValue(s.baseline(leaf), sub)
		return withSub(current, sub, field), true
	}}); err != nil {
		log.Printf("settings: reset %s: %v", path, err)
		return
	}
	if inRuntime {
		s.save()
	}
}

// baseline is what the config file sets at leaf, else the default.
func (s store) baseline(leaf string) any {
	if v, inConfig := s.svc.ConfigValue(leaf); inConfig {
		return v
	}
	d, _ := config.DefaultValue(leaf)
	return config.Plain(d)
}

// unset clears an optional field (a None). A leaf's runtime override
// drops, which is where a runtime None lands once runtime.yaml
// (which cannot hold one) is read back; a value struct's field leaves
// the struct.
func (s store) unset(path string) {
	if _, sub, _ := config.LeafPath(path); sub != "" {
		_ = s.set(path, nil)
		return
	}
	s.dropOverride(path)
}

// resetAll drops every runtime override (perform_reset_all).
func (s store) resetAll() {
	if err := s.svc.ResetAll(); err != nil {
		log.Printf("settings: reset all: %v", err)
		return
	}
	s.save()
}

func (s store) save() {
	s.writer.Write(nil, func(err error) {
		if err != nil {
			log.Printf("settings: %v", err)
		}
	})
}

// sourceInfo is what a row shows about where its value comes from:
// the badge, its color class and tooltip, and
// whether the reset button is live (the value differs from its default).
type sourceInfo struct {
	label, tooltip, class string
	badge, reset          bool
}

// sourceOf reads the row state for path. A runtime override is
// "custom" without a config value under it and "override" with one;
// a config value equal to the default shows no badge, nor does a custom
// value equal to it. A value struct's field shows its struct's state
// while it is set, nothing while unset.
func sourceOf(s store, path string) sourceInfo {
	leaf, sub, ok := config.LeafPath(path)
	if !ok {
		return sourceInfo{}
	}
	if sub != "" {
		// with_field_source: an unset field is the default's; a set one
		// badges as its struct does.
		if _, set := subValue(s.value(leaf), sub); !set {
			return sourceInfo{}
		}
		path = leaf
	}
	t := locale.T()
	_, inConfig := s.svc.ConfigValue(path)
	switch s.svc.Source(path) {
	case config.SourceDefault:
		return sourceInfo{}
	case config.SourceConfig:
		cv, _ := s.svc.ConfigValue(path)
		if dv, err := config.DefaultValue(path); err == nil && reflect.DeepEqual(cv, config.Plain(dv)) {
			return sourceInfo{}
		}
		return sourceInfo{label: t.Get("settings-source-config"), tooltip: t.Attr("settings-source-config", "description"), class: "info", badge: true}
	case config.SourceRuntime:
		if !inConfig && s.isDefault(path) {
			return sourceInfo{}
		}
		return runtimeSource(inConfig)
	}
	return sourceInfo{}
}

func runtimeSource(inConfig bool) sourceInfo {
	key, class := "settings-source-custom", "success"
	if inConfig {
		key, class = "settings-source-override", "warning"
	}
	t := locale.T()
	return sourceInfo{label: t.Get(key), tooltip: t.Attr(key, "description"), class: class, badge: true}
}

// backend is the config a page's rows edit: lys-shell's through its config
// package, lys-wm's through its config file.
type backend interface {
	field(path string) (config.FieldMeta, bool)
	slot(path string) slot
	reset(path string)
	defaultOf(path string) (any, bool)
	source(path string) sourceInfo
}

// defaultOf is the value a reset leaves at path, false for an optional
// field the defaults leave unset.
func (s store) defaultOf(path string) (any, bool) {
	d := s.defaultValue(path)
	return d, d != nil
}

func (s store) field(path string) (config.FieldMeta, bool) { return config.Field(path) }

func (s store) slot(path string) slot { return pathSlot(s, path) }

// source is the row state at path, the reset live while the value is not
// the default and something can bring it back: an override to drop, or a
// default to write over the config's value.
func (s store) source(path string) sourceInfo {
	info := sourceOf(s, path)
	leaf, _, _ := config.LeafPath(path)
	info.reset = !s.isDefault(path) && (s.defaultValue(path) != nil || s.svc.Source(leaf) == config.SourceRuntime)
	return info
}

// slot is where an editor reads and writes its value: a config path,
// or one item of a list editor (written back with the whole list).
type slot struct {
	get func() any
	set func(any) error
	// unset clears an optional value (store.unset, or the item's key).
	unset func()
}

// pathSlot is the value at a config path.
func pathSlot(s store, path string) slot {
	return slot{get: func() any { return s.value(path) }, set: func(v any) error { return s.set(path, v) }, unset: func() { s.unset(path) }}
}

// text is the slot's value as a string ("" for anything else).
func (s slot) text() string {
	v, _ := s.get().(string)
	return v
}
