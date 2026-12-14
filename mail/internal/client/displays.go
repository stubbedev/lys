package client

import "slices"

const keptDisplays = 8

type displayKey struct {
	id     int64
	remote bool
}

type kept struct {
	key  displayKey
	open opened
}

type displays struct{ recent []kept }

func (d *displays) get(id int64, remote bool) (opened, bool) {
	at := slices.IndexFunc(d.recent, func(k kept) bool { return k.key == displayKey{id, remote} })
	if at < 0 {
		return opened{}, false
	}
	k := d.recent[at]
	d.recent = append(slices.Delete(d.recent, at, at+1), k)
	return k.open, true
}

func (d *displays) put(id int64, remote bool, o opened) []string {
	var dropped []string
	d.recent = slices.DeleteFunc(d.recent, func(k kept) bool {
		if k.key.id != id {
			return false
		}
		if k.open.path != o.path {
			dropped = append(dropped, k.open.path)
		}
		return true
	})
	d.recent = append(d.recent, kept{key: displayKey{id, remote}, open: o})
	for len(d.recent) > keptDisplays {
		dropped = append(dropped, d.recent[0].open.path)
		d.recent = slices.Delete(d.recent, 0, 1)
	}
	return dropped
}

func (d *displays) holds(path string) bool {
	return slices.ContainsFunc(d.recent, func(k kept) bool { return k.open.path == path })
}

func (r *reader) keep(id int64, remote bool, o opened) {
	for _, path := range r.shown.put(id, remote, o) {
		r.discard(path)
	}
}
