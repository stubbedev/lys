package onerender

import "testing"

func TestEveryRepeatOfAPartHasAnItemIDOfItsOwn(t *testing.T) {
	const repeats = 70_000
	for name, sub := range map[string]func(i int) int{
		"numbered":     func(i int) int { return i },
		"all the same": func(int) int { return 0 },
	} {
		t.Run(name, func(t *testing.T) {
			q := &painter{l: &DisplayList{}, salt: 5}
			new(paintPool).begin(q, 2)
			seen := make(map[ItemID]bool, repeats)
			for i := range repeats {
				id := q.uid(1, partText, sub(i))
				if id == 0 || seen[id] {
					t.Fatalf("repeat %d has item id %#x, which is none or an earlier one's", i, id)
				}
				seen[id] = true
			}
			if other := q.uid(2, partText, 0); seen[other] {
				t.Errorf("another node's item has the id %#x of one of the first node's", other)
			}
		})
	}
}

func TestARepaintGivesEachItemTheIDItHad(t *testing.T) {
	pool := new(paintPool)
	paint := func() []ItemID {
		q := &painter{l: &DisplayList{}}
		pool.begin(q, 1)
		var ids []ItemID
		for i := range 70_000 {
			ids = append(ids, q.uid(1, partSelection, i%3))
		}
		return ids
	}
	first := paint()
	for i, id := range paint() {
		if id != first[i] {
			t.Fatalf("painted again, item %d has the id %#x, want %#x as before", i, id, first[i])
		}
	}
}
