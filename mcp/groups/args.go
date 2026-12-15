package groups

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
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
		return errors.New("id is required")
	}
	return nil
}

func pageSlice[T any](items []T, limit uint32, cursor string) ([]T, string, error) {
	offset := 0
	if cursor != "" {
		n, err := strconv.Atoi(cursor)
		if err != nil || n < 0 {
			return nil, "", fmt.Errorf("invalid cursor: %s", cursor)
		}
		offset = n
	}
	if offset >= len(items) {
		return []T{}, "", nil
	}
	end := min(offset+int(limit), len(items))
	next := ""
	if end < len(items) {
		next = strconv.Itoa(end)
	}
	return items[offset:end], next, nil
}
