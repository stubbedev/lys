package digest

import (
	"cmp"
	"slices"

	"github.com/stubbedev/lys/contacts/contactsapi"
)

// Relative is a card as it is told whose it is.
type Relative struct {
	ID     int64
	Key    contactsapi.CardID
	Book   int64
	Traits []Trait
}

func (r Relative) shares(o Relative, kinds ...contactsapi.Likeness) bool {
	return slices.ContainsFunc(r.Traits, func(t Trait) bool { return slices.Contains(kinds, t.Kind) && slices.Contains(o.Traits, t) })
}

// one reports two cards that are certainly of one person: those of two address
// books that agree in the name and in an address or a number.
func (r Relative) one(o Relative) bool {
	return r.Book != o.Book && r.shares(o, contactsapi.SameName) && r.shares(o, contactsapi.SameEmail, contactsapi.SamePhone)
}

// Link is what the user said of two cards: that they are of one person, or that
// they are not.
type Link struct {
	A, B     contactsapi.CardID
	Together bool
}

// People are which cards are one person: what the user said before what the cards
// say, and never two of which the user said that they are apart. Each is in the
// order of cards.
func People(cards []Relative, links []Link) [][]Relative {
	at := make(map[contactsapi.CardID]int, len(cards))
	of := make([]int, len(cards))
	members := make([][]int, len(cards))
	for i, c := range cards {
		at[c.Key], of[i], members[i] = i, i, []int{i}
	}
	apart := map[[2]int]bool{}
	var said [][2]int
	for _, l := range links {
		a, okA := at[l.A]
		b, okB := at[l.B]
		if !okA || !okB {
			continue
		}
		pair := [2]int{min(a, b), max(a, b)}
		if l.Together {
			said = append(said, pair)
		} else {
			apart[pair] = true
		}
	}
	join := func(a, b int) {
		p, q := of[a], of[b]
		if p == q {
			return
		}
		for _, x := range members[p] {
			for _, y := range members[q] {
				if apart[[2]int{min(x, y), max(x, y)}] {
					return
				}
			}
		}
		p, q = min(p, q), max(p, q)
		for _, x := range members[q] {
			of[x] = p
		}
		members[p] = append(members[p], members[q]...)
		members[q] = nil
	}
	slices.SortFunc(said, func(a, b [2]int) int { return cmp.Or(a[0]-b[0], a[1]-b[1]) })
	for _, p := range said {
		join(p[0], p[1])
	}
	alike := map[Trait][]int{}
	for i, c := range cards {
		for _, t := range c.Traits {
			if t.Kind != contactsapi.SameName {
				continue
			}
			for _, o := range alike[t] {
				if c.one(cards[o]) {
					join(o, i)
				}
			}
			alike[t] = append(alike[t], i)
		}
	}
	var out [][]Relative
	for _, m := range members {
		if len(m) == 0 {
			continue
		}
		slices.Sort(m)
		person := make([]Relative, len(m))
		for i, x := range m {
			person[i] = cards[x]
		}
		out = append(out, person)
	}
	return out
}
