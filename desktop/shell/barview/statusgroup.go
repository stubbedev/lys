package barview

import (
	"strconv"

	"github.com/stubbedev/lys/desktop/config"
)

// StatusGroupName is the id the status group the bar forms of adjacent
// status modules carries, for CSS; a second one in the same section
// takes the next free "status-2", "status-3", and so on.
const StatusGroupName = "status"

// StatusGroupItems is items with every run of adjacent status modules
// spanned by one status group: modules of the status icon kind
// (config.StatusModules) that a layout puts next to each other form one
// group by default, and so share its box, its background and the module
// spacing. A status module set apart from the others — on its own, or
// beside a module of another kind — keeps its own spacing, and so does
// a group the layout names, which is kept as it is.
func StatusGroupItems(items []config.BarItem) []config.BarItem {
	taken := make(map[string]bool, len(items))
	for _, item := range items {
		if item.IsGroup() {
			taken[item.Group.Name] = true
		}
	}
	out := make([]config.BarItem, 0, len(items))
	var run []config.BarItem
	flush := func() {
		switch len(run) {
		case 0:
		case 1:
			out = append(out, run[0])
		default:
			out = append(out, config.BarItem{Group: &config.BarGroup{Name: freeStatusName(taken), Modules: run}})
		}
		run = nil
	}
	for _, item := range items {
		if !item.IsGroup() && item.Module.IsStatus() {
			run = append(run, item)
			continue
		}
		flush()
		out = append(out, item)
	}
	flush()
	return out
}

// freeStatusName is the first free status group name, taken marked as
// its own.
func freeStatusName(taken map[string]bool) string {
	name := StatusGroupName
	for i := 2; taken[name]; i++ {
		name = StatusGroupName + "-" + strconv.Itoa(i)
	}
	taken[name] = true
	return name
}
