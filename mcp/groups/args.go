package groups

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/mcp"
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

var cursorArg = mcp.Str("next_cursor of the previous page; omit for the first page")

func pageSlice[T any](items []T, limit uint32, cursor string) (mcp.Page[T], error) {
	offset := 0
	if cursor != "" {
		n, err := strconv.Atoi(cursor)
		if err != nil || n < 0 {
			return mcp.Page[T]{}, fmt.Errorf("invalid cursor: %q", cursor)
		}
		offset = n
	}
	if offset >= len(items) {
		return mcp.Page[T]{Items: []T{}}, nil
	}
	end := min(offset+int(limit), len(items))
	page := mcp.Page[T]{Items: items[offset:end]}
	if end < len(items) {
		page.NextCursor = strconv.Itoa(end)
	}
	return page, nil
}

type keyset struct {
	Major int64
	Minor int64
}

const keysetSeparator = ":"

func (k keyset) String() string {
	return strconv.FormatInt(k.Major, 10) + keysetSeparator + strconv.FormatInt(k.Minor, 10)
}

func parseKeyset(cursor string) (keyset, error) {
	if cursor == "" {
		return keyset{}, nil
	}
	major, minor, ok := strings.Cut(cursor, keysetSeparator)
	if !ok {
		return keyset{}, fmt.Errorf("invalid cursor: %q", cursor)
	}
	a, errA := strconv.ParseInt(major, 10, 64)
	b, errB := strconv.ParseInt(minor, 10, 64)
	if errA != nil || errB != nil {
		return keyset{}, fmt.Errorf("invalid cursor: %q", cursor)
	}
	return keyset{Major: a, Minor: b}, nil
}

// keysetNext is the cursor after a full page fetched newest first: the key
// of its last row, or empty when the page came back short and so was the last.
func keysetNext[T any](rows []T, limit uint32, key func(T) keyset) string {
	if len(rows) == 0 || len(rows) < int(limit) {
		return ""
	}
	return key(rows[len(rows)-1]).String()
}
