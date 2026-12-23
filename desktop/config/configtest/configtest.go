// Package configtest reads what code under test asks of the config.
package configtest

import "github.com/stubbedev/lys/desktop/config"

// Written is what changes write over cur, less those that change nothing.
// Each is made of cur, not of the changes before it.
func Written(cur *config.Config, changes []config.Change) []config.Write {
	var writes []config.Write
	for _, c := range changes {
		if value, set := c.To(cur); set {
			writes = append(writes, config.Write{Path: c.Path, Value: value})
		}
	}
	return writes
}
