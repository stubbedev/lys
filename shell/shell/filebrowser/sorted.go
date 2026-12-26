package filebrowser

import "slices"

// withoutAt drops the elements at the ascending indices gone from list, in
// place, and counts the elements it moved.
func withoutAt[T any](list []T, gone []int) (kept []T, moved int) {
	if len(gone) == 0 {
		return list, 0
	}
	n := gone[0]
	for i, at := range gone {
		end := len(list)
		if i+1 < len(gone) {
			end = gone[i+1]
		}
		n += copy(list[n:], list[at+1:end])
	}
	clear(list[n:])
	return list[:n], n - gone[0]
}

// mergeSorted merges batch into list, both sorted by compare, in place
// from the back, an element of batch after the equal ones of list, and
// counts the elements it moved.
func mergeSorted[T any](list, batch []T, compare func(a, b T) int) (merged []T, moved int) {
	end := len(list)
	list = slices.Grow(list, len(batch))[:len(list)+len(batch)]
	for i, x := range slices.Backward(batch) {
		at, _ := slices.BinarySearchFunc(list[:end], x, func(have, x T) int {
			if compare(have, x) <= 0 {
				return -1
			}
			return 1
		})
		moved += copy(list[at+i+1:], list[at:end])
		list[at+i] = x
		end = at
	}
	return list, moved
}
