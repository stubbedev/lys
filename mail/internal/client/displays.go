package client

import (
	"slices"

	"github.com/stubbedev/lys/mail/bodyview"
)

const (
	keptDisplays = 8
	// keptBytes is the most memory the layouts of the messages kept beside the
	// one shown hold, and the most their forms do.
	keptBytes = 64 << 20
)

type kept struct {
	id   int64
	open opened
}

func (k kept) formSize() int { return k.open.form.Size() }

func (k kept) layoutSize() int {
	if k.open.doc == nil {
		return 0
	}
	return k.open.doc.LayoutSize()
}

// displays are the messages opened last, the latest at the end. Past
// keptBytes the oldest lose their layouts, to be laid out again from their
// forms, and past that of forms they leave.
type displays struct{ recent []kept }

func (d *displays) at(id int64) int {
	return slices.IndexFunc(d.recent, func(k kept) bool { return k.id == id })
}

// get is message id as it is kept, which is then the one shown.
func (d *displays) get(id int64) (opened, bool) {
	at := d.at(id)
	if at < 0 {
		return opened{}, false
	}
	k := d.recent[at]
	d.recent = append(slices.Delete(d.recent, at, at+1), k)
	d.trim(id)
	return k.open, true
}

// put keeps message id as opened, beside the one shown.
func (d *displays) put(id int64, o opened, shown int64) {
	d.recent = slices.DeleteFunc(d.recent, func(k kept) bool { return k.id == id })
	d.recent = append(d.recent, kept{id: id, open: o})
	if over := len(d.recent) - keptDisplays; over > 0 {
		d.recent = slices.Delete(d.recent, 0, over)
	}
	d.trim(shown)
}

func (d *displays) trim(shown int64) {
	d.pastBudget(kept.layoutSize, shown, func(k *kept) { k.open.doc = nil })
	leaving := map[int64]bool{}
	d.pastBudget(kept.formSize, shown, func(k *kept) { leaving[k.id] = true })
	d.recent = slices.DeleteFunc(d.recent, func(k kept) bool { return leaving[k.id] })
}

// pastBudget gives leave the oldest messages, until those beside the one shown
// are together within keptBytes by size.
func (d *displays) pastBudget(size func(kept) int, shown int64, leave func(*kept)) {
	over := -keptBytes
	for _, k := range d.recent {
		if k.id != shown {
			over += size(k)
		}
	}
	for i := range d.recent {
		if k := &d.recent[i]; over > 0 && k.id != shown {
			over -= size(*k)
			leave(k)
		}
	}
}

// complete gives message id, where it is kept, its form with the remote
// pictures in it.
func (d *displays) complete(id int64, form bodyview.Form) {
	if at := d.at(id); at >= 0 {
		d.recent[at].open.form = form
	}
}
