package config

import (
	"log"
	"strings"
)

func migrate(tree any) any {
	return migrateMovedKeys(migrateNightlightCoordinates(migrateLogin(migrateAIProviders(tree))))
}

const nightlightPath = "modules.nightlight"

// migrateNightlightCoordinates moves the night light's former latitude
// and longitude keys into its location, warning once. A location already
// set wins, and 0, 0, which older default configs spell out, is dropped
// as the unset value it was. A tree without the old keys is returned as
// it is; one with them is copied, never changed in place.
func migrateNightlightCoordinates(tree any) any {
	modules, _ := lookup(tree, "modules")
	section, ok := lookup(modules, "nightlight")
	if !ok {
		return tree
	}
	latitude, hasLatitude := lookup(section, "latitude")
	longitude, hasLongitude := lookup(section, "longitude")
	if !hasLatitude && !hasLongitude {
		return tree
	}
	moved := plainCopy(section)
	delete(moved, "latitude")
	delete(moved, "longitude")
	lat, latNumber := asFloat(latitude)
	lon, lonNumber := asFloat(longitude)
	switch {
	case hasPath(section, "location"):
		log.Printf("config: %s.latitude and longitude are ignored: %s.location is set", nightlightPath, nightlightPath)
	case latNumber && lonNumber && lat == 0 && lon == 0:
		log.Printf("config: %s.latitude and longitude of 0, 0 are dropped; the location follows the time zone", nightlightPath)
	default:
		place := map[string]any{}
		if hasLatitude {
			place["latitude"] = latitude
		}
		if hasLongitude {
			place["longitude"] = longitude
		}
		moved["location"] = place
		log.Printf("config: %s.latitude and longitude moved to %s.location; rename them in the config", nightlightPath, nightlightPath)
	}
	out := plainCopy(tree)
	setPlain(out, nightlightPath, moved)
	return out
}

const aiProvidersPath = "launcher.search.ai.providers"

// migrateAIProviders turns the former list shape of
// launcher.search.ai.providers into the registry keyed by provider id:
// name becomes the key, kind becomes type, url becomes base-url and model
// becomes default-model plus a one-model list. A providers already keyed by
// id is left as it is; the tree is copied, never changed in place.
func migrateAIProviders(tree any) any {
	providers, ok := PathValue(tree, aiProvidersPath)
	if !ok {
		return tree
	}
	list, ok := providers.([]any)
	if !ok {
		if _, _, isTable := tableEntries(providers); isTable {
			return tree
		}
		return tree
	}
	registry := make(map[string]any, len(list))
	changed := false
	for i, item := range list {
		entry := plainCopy(item)
		name, _ := entry["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" {
			log.Printf("config: %s[%d] has no name and is dropped", aiProvidersPath, i)
			changed = true
			continue
		}
		if _, duplicate := registry[name]; duplicate {
			log.Printf("config: %s[%d] repeats provider %q and is dropped", aiProvidersPath, i, name)
			changed = true
			continue
		}
		delete(entry, "name")
		if kind, ok := entry["kind"]; ok {
			delete(entry, "kind")
			if _, has := entry["type"]; !has {
				entry["type"] = kind
			}
		}
		if u, ok := entry["url"]; ok {
			delete(entry, "url")
			if _, has := entry["base-url"]; !has {
				entry["base-url"] = u
			}
		}
		if raw, ok := entry["model"]; ok {
			delete(entry, "model")
			if model, ok := raw.(string); ok {
				model = strings.TrimSpace(model)
				if model != "" {
					if _, has := entry["default-model"]; !has {
						entry["default-model"] = model
					}
					if _, has := entry["models"]; !has {
						entry["models"] = []any{map[string]any{"id": model}}
					}
				}
			}
		}
		registry[name] = entry
		changed = true
	}
	if !changed {
		return tree
	}
	out := plainCopy(tree)
	setPlain(out, aiProvidersPath, registry)
	log.Printf("config: %s was a list; it is now keyed by provider id", aiProvidersPath)
	return out
}
