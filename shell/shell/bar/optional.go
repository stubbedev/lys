package bar

// present is v when ok, else nil: a comma-ok read as an optional.
func present[T any](v T, ok bool) *T {
	if !ok {
		return nil
	}
	return &v
}
