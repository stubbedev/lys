package config

import (
	"log"
	"reflect"
	"sync"
)

// keyMove is a key a section reads under another name now: from moved
// to to, its value through convert (nil keeps it as it is).
type keyMove struct {
	from, to string
	convert  func(any) any
}

// barSpacingMoves are the former bar gaps, each moved to the spacing
// that replaced it. The group module gap comes before the button gap,
// so where both are set the gap between a group's modules is kept.
var barSpacingMoves = []keyMove{
	{"module-gap", "group-spacing", nil},
	{"button-group-module-gap", "module-spacing", nil},
	{"button-gap", "module-spacing", buttonGapSpacing},
}

// buttonGapSpacing is a former button gap as a module spacing: the
// button gap's multiplier counted half a rem, a spacing's counts a
// whole one; a pixel length stays as it is.
func buttonGapSpacing(v any) any {
	switch n := v.(type) {
	case float64:
		return n / 2
	case int64:
		return float64(n) / 2
	}
	return v
}

// labelShowMove is a module's former label-show switch, moved to the
// label mode it means.
var labelShowMove = keyMove{"label-show", "label", func(v any) any {
	if show, ok := v.(bool); ok {
		return string(labelModeOf(show))
	}
	return v
}}

// migrateMovedKeys moves the bar's former gaps and the former label-show
// switch of every module with a label mode.
func migrateMovedKeys(tree any) any {
	tree = moveKeys(tree, "bar", barSpacingMoves)
	for _, path := range labelModeSections() {
		tree = moveKeys(tree, path, []keyMove{labelShowMove})
	}
	return tree
}

// labelModeSections are the paths of the modules sections carrying a
// label mode, under every key the section loads from.
var labelModeSections = sync.OnceValue(func() []string {
	var paths []string
	for _, f := range fieldsOf(typeOf[ModulesConfig]()) {
		if f.typ.Kind() != reflect.Struct {
			continue
		}
		if label, ok := fieldByKey(f.typ, "label"); !ok || label.typ != reflect.TypeFor[LabelMode]() {
			continue
		}
		for _, key := range f.keys {
			paths = append(paths, "modules."+key)
		}
	}
	return paths
})

// moveKeys moves the keys of the section at path that moves names,
// warning once per key. A key whose new name is set already keeps the
// value set there, which warns too. A tree without the old keys is
// returned as it is; one with them is copied, never changed in place.
func moveKeys(tree any, path string, moves []keyMove) any {
	section, ok := PathValue(tree, path)
	if !ok {
		return tree
	}
	var moved map[string]any
	for _, mv := range moves {
		v, ok := lookup(section, mv.from)
		if !ok {
			continue
		}
		if moved == nil {
			moved = plainCopy(section)
		}
		delete(moved, mv.from)
		if _, set := moved[mv.to]; set {
			log.Printf("config: %s.%s is ignored: %s.%s is set", path, mv.from, path, mv.to)
			continue
		}
		if mv.convert != nil {
			v = mv.convert(v)
		}
		moved[mv.to] = v
		log.Printf("config: %s.%s moved to %s.%s; rename it in the config", path, mv.from, path, mv.to)
	}
	if moved == nil {
		return tree
	}
	out := plainCopy(tree)
	setPlain(out, path, moved)
	return out
}
