package widget

type quantum[T comparable] struct{ shown T }

func (q *quantum[T]) moved(v T) bool {
	if v == q.shown {
		return false
	}
	q.shown = v
	return true
}
