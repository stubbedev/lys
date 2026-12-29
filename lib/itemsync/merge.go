package itemsync

// ConflictKind is how two changes to one item were both kept.
type ConflictKind uint8

const (
	// Copied is an item that was changed on both sides in ways that
	// exclude each other. It holds what the server has, and Copy is a new
	// item that holds the change made here.
	Copied ConflictKind = iota
	// Revived is an item that was changed here and deleted on the server.
	// It is made there anew.
	Revived
	// Restored is an item that was deleted here and changed on the server.
	// It is back.
	Restored
)

// Conflict is an item both sides changed.
type Conflict struct {
	Kind ConflictKind
	ID   ID
	// Copy is the new item of a Copied one.
	Copy ID
}

// result is what became of a record: the records to keep in its place,
// none for an item that is gone.
type result struct {
	keep     []Record
	conflict *Conflict
}

func keep(r *Record) result {
	if r == nil {
		return result{}
	}
	return result{keep: []Record{*r}}
}

// sense is what items mean where they are kept and where they are synced
// with.
type sense struct {
	Rules
	// whole is Partial.Whole, nil for a server that holds all of an item.
	whole func(kept, got Content) (whole Content, owed bool)
}

// senseOf is the sense of items under rules that are synced with remote.
func senseOf(rules Rules, remote Remote) sense {
	if p, ok := remote.(Partial); ok {
		return sense{Rules: rules, whole: p.Whole}
	}
	return sense{Rules: rules}
}

// received is what r is made from once the server holds got of it, and
// whether the server is owed that.
func (s sense) received(r Record, got Content) (whole Content, owed bool) {
	switch {
	case s.whole == nil:
		return got, false
	case r.Base != nil:
		return s.whole(r.Base.Content, got)
	case r.Edit.Sent != nil && r.Edit.Sent.Content != nil:
		return s.whole(*r.Edit.Sent.Content, got)
	}
	return got, false
}

// fresh makes the identity of a new record. The merging functions draw
// from it only for the records they add.
type fresh func() (ID, Name)

// gone is what becomes of r when the server no longer has the item: a
// change made here outlives a deletion there.
func gone(r Record, mint fresh) result {
	if r.Edit == nil || r.Edit.Content == nil {
		return result{}
	}
	_, name := mint()
	revived := Record{ID: r.ID, Name: name, Edit: &Edit{Content: r.Edit.Content, Due: r.Edit.Due}}
	return result{keep: []Record{revived}, conflict: &Conflict{Kind: Revived, ID: r.ID}}
}

// stored is what becomes of r when the server holds item, which it made
// of what was last sent and of nothing else but later changes.
func stored(r Record, item Item, rules sense, mint fresh) result {
	sent := r.Edit.Sent.Content
	if sent == nil {
		return meet(r, item, rules, mint)
	}
	r.Base = &Revision{Content: *sent}
	r = *r.unsent()
	return meet(r, item, rules, mint)
}

// meet is what becomes of r when the server holds item.
func meet(r Record, item Item, rules sense, mint fresh) result {
	whole, owed := rules.received(r, item.Content)
	item.Content = whole
	after := brought(r, item, rules, mint)
	if met := &after.keep[0]; owed && met.Edit == nil {
		met.Edit = &Edit{Content: &whole}
	}
	return after
}

// brought is what becomes of r when the server holds item, which has been
// made whole.
func brought(r Record, item Item, rules sense, mint fresh) result {
	before := r
	r.Ref, r.Base, r.Edit = item.Ref, &item.Revision, nil
	if before.Edit == nil {
		return keep(&r)
	}
	ancestor, certain := origin(before, item, rules)
	remote := item.Content
	due := before.Edit.Due
	untouched := rules.Same(ancestor, remote)
	if before.Edit.Content == nil {
		if untouched {
			r.Edit = &Edit{Due: due}
			return keep(&r)
		}
		return result{keep: []Record{r}, conflict: &Conflict{Kind: Restored, ID: r.ID}}
	}
	local := *before.Edit.Content
	switch {
	case rules.Same(local, remote):
		return keep(&r)
	case untouched:
		r.Edit = &Edit{Content: &local, Due: due}
		return keep(&r)
	case certain && rules.Same(local, ancestor):
		return keep(&r)
	}
	if certain || !rules.Same(local, ancestor) {
		if merged, ok := rules.Merge(ancestor, local, remote); ok {
			if !rules.Same(merged, remote) {
				r.Edit = &Edit{Content: &merged, Due: due}
			}
			return keep(&r)
		}
	}
	id, name := mint()
	own := rules.Copy(local, id)
	return result{
		keep:     []Record{r, {ID: id, Name: name, Edit: &Edit{Content: &own, Due: due}}},
		conflict: &Conflict{Kind: Copied, ID: r.ID, Copy: id},
	}
}

// origin is what both the change of r and the item on the server were
// made from. It is not certain when something was sent and the server
// holds neither that nor what it held before: whether it was made from
// what was sent cannot be told.
func origin(r Record, item Item, rules sense) (ancestor Content, certain bool) {
	sent := r.Edit.Sent
	if sent == nil || sent.Content == nil {
		return r.Base.Content, true
	}
	if r.Base == nil || rules.Same(*sent.Content, item.Content) {
		return *sent.Content, true
	}
	return r.Base.Content, rules.Same(r.Base.Content, item.Content)
}

// adopted is what becomes of r, which turned out to be the item at the
// Ref of twin. The server listed it as a stranger's before it was known
// that its making had succeeded after all. It replaces the twin, unless
// that one was changed here.
func adopted(r, twin Record, rules sense, mint fresh) (after result, replaces bool) {
	switch {
	case twin.Edit == nil:
		return keep(&r), true
	case r.Edit == nil || r.Edit.Content == nil:
		return result{}, false
	}
	_, name := mint()
	own := rules.Copy(*r.Edit.Content, r.ID)
	return keep(&Record{ID: r.ID, Name: name, Edit: &Edit{Content: &own, Due: r.Edit.Due}}), false
}
