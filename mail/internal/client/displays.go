package client

import "slices"

const keptDisplays = 8

type kept struct {
	id   int64
	open opened
}

type displays struct{ recent []kept }

func (d *displays) get(id int64) (opened, bool) {
	at := slices.IndexFunc(d.recent, func(k kept) bool { return k.id == id })
	if at < 0 {
		return opened{}, false
	}
	k := d.recent[at]
	d.recent = append(slices.Delete(d.recent, at, at+1), k)
	return k.open, true
}

func (d *displays) put(id int64, o opened) {
	d.recent = slices.DeleteFunc(d.recent, func(k kept) bool { return k.id == id })
	d.recent = append(d.recent, kept{id: id, open: o})
	if over := len(d.recent) - keptDisplays; over > 0 {
		d.recent = slices.Delete(d.recent, 0, over)
	}
}
