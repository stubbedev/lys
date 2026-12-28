package agentsapi

import (
	"encoding/json"
	"fmt"
)

// tagged is how a value of a sum type travels: its kind beside it.
type tagged struct {
	Kind  string          `json:"kind"`
	Value json.RawMessage `json:"value"`
}

func encodeTagged(kind string, value any) ([]byte, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return json.Marshal(tagged{Kind: kind, Value: data})
}

// variants decode the value of each kind of the sum type T.
type variants[T any] map[string]func(json.RawMessage) (T, error)

func (v variants[T]) decode(what string, data []byte) (T, error) {
	var none T
	var t tagged
	if err := json.Unmarshal(data, &t); err != nil {
		return none, fmt.Errorf("read %s: %w", what, err)
	}
	decode, ok := v[t.Kind]
	if !ok {
		return none, fmt.Errorf("read %s: unknown kind %q", what, t.Kind)
	}
	value, err := decode(t.Value)
	if err != nil {
		return none, fmt.Errorf("read %s of kind %q: %w", what, t.Kind, err)
	}
	return value, nil
}
