package settings

import (
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

var skippedFolderExamples = []string{"Downloads", "Games", "Android", "snap", "go", "bin", "obj", "out", "coverage", "tmp"}

// nameChipsSpec shapes a list of names edited as chips: the names offered,
// the work reading them off the loop, and an entry adding any other, refused
// for the message key problem names.
type nameChipsSpec struct {
	offered     func(k *kit) func() offeredNames
	placeholder string
	addKey      string
	problem     func(name string, listed []string) string
}

// offeredNames are the names a chips list offers, or why they cannot be
// read.
type offeredNames struct {
	names []string
	err   error
}

var fileExcludeRow = nameChipsRow(nameChipsSpec{
	offered: func(*kit) func() offeredNames {
		return func() offeredNames { return offeredNames{names: skippedFolderExamples} }
	},
	placeholder: "settings-folder-name-placeholder",
	addKey:      "settings-folder-name-add",
	problem:     folderNameProblem,
})

func nameChipsRow(spec nameChipsSpec) rowOpt {
	return func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			return newNameChips(k, slotOf[[]string](s), spec)
		}
	}
}

type nameChips struct {
	onBox
	k       *kit
	slot    slot[[]string]
	spec    nameChipsSpec
	offered []string
	chips   *widget.ChoiceChips
	labels  []string
	entry   *widget.Entry
	problem *widget.Label
	unread  *inlineState
}

func newNameChips(k *kit, s slot[[]string], spec nameChipsSpec) *nameChips {
	t := locale.T()
	c := &nameChips{k: k, slot: s, spec: spec}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	c.chips = newChipGroup(k, widget.ChooseMany, nil)
	c.chips.OnChanged = func(i int, on bool) { c.toggle(c.labels[i], on) }
	c.entry = k.entry()
	c.entry.SetPlaceholder(t.Get(spec.placeholder))
	c.entry.SetAccessibleName(t.Get(spec.addKey))
	c.entry.OnActivate = func(string) { c.add() }
	c.problem = k.errorText("")
	c.problem.SetVisible(false)
	c.unread = k.inlineState()
	add := gapBox(widget.Row)
	add.AppendAligned(c.entry, true, widget.AlignCenter)
	add.AppendAligned(k.listAddButton(spec.addKey, c.add), false, widget.AlignCenter)
	c.root.Append(c.chips, false)
	c.root.Append(c.unread.widget(), false)
	c.root.Append(add, false)
	c.root.Append(c.problem, false)
	c.refresh()
	async(k, spec.offered(k), func(o offeredNames) {
		if o.err != nil {
			c.unread.Note(locale.T().Get("settings-names-unread"), o.err)
		}
		c.offered = o.names
		c.refresh()
	})
	return c
}

func (c *nameChips) toggle(name string, on bool) {
	if slices.Contains(c.slot.shown(), name) == on {
		return
	}
	c.slot.change(c, func(names []string) []string {
		if on {
			return append(names, name)
		}
		return slices.DeleteFunc(names, func(n string) bool { return n == name })
	})
	c.refresh()
}

func folderNameProblem(name string, listed []string) string {
	switch {
	case name == "":
		return "settings-folder-name-empty"
	case strings.ContainsRune(name, '/'):
		return "settings-folder-name-slash"
	case slices.Contains(listed, name):
		return "settings-folder-name-listed"
	}
	return ""
}

func (c *nameChips) add() {
	name := strings.TrimSpace(c.entry.Text())
	if key := c.spec.problem(name, c.slot.shown()); key != "" {
		c.problem.SetText(locale.T().Get(key))
		c.problem.SetVisible(true)
		return
	}
	c.problem.SetVisible(false)
	c.slot.change(c, func(names []string) []string { return append(names, name) })
	c.entry.SetText("")
	c.refresh()
}

func (c *nameChips) shown() []string {
	out := slices.Clone(c.offered)
	for _, n := range c.slot.shown() {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func (c *nameChips) refresh() {
	names := c.slot.shown()
	if shown := c.shown(); !slices.Equal(c.labels, shown) {
		c.labels = shown
		setChips(c.k, c.chips, shown)
	}
	markChips(c.chips, func(i int) bool { return slices.Contains(names, c.labels[i]) })
}
