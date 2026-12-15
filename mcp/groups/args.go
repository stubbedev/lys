package groups

import (
	"encoding/json"
	"fmt"
)

func decode[T any](raw json.RawMessage) (T, error) {
	var v T
	if len(raw) == 0 {
		return v, nil
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, fmt.Errorf("invalid arguments: %w", err)
	}
	return v, nil
}

func capped(limit, def, max uint32) uint32 {
	if limit == 0 {
		limit = def
	}
	if limit > max {
		return max
	}
	return limit
}

func mustID(id int64) error {
	if id == 0 {
		return fmt.Errorf("id is required")
	}
	return nil
}
