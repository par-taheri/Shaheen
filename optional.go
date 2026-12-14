package shaheen

import (
	"bytes"
	"encoding/json"
)

// Optional represents a tri-state JSON field for partial updates (PUT/PATCH)
// without relying on runtime reflection.
//
// It distinguishes among:
//   - Unset (Set == false): field omitted from payload; preserve existing value.
//   - Explicit null (Set == true, Null == true): field explicitly cleared.
//   - Concrete value (Set == true, Null == false): field set to Value.
type Optional[T any] struct {
	Set   bool
	Null  bool
	Value T
}

// Some constructs an Optional with a concrete non-null value.
func Some[T any](v T) Optional[T] {
	return Optional[T]{
		Set:   true,
		Null:  false,
		Value: v,
	}
}

// NullValue constructs an Optional representing an explicit JSON null.
func NullValue[T any]() Optional[T] {
	return Optional[T]{
		Set:  true,
		Null: true,
	}
}

// Unset constructs an Optional representing an omitted JSON field.
func Unset[T any]() Optional[T] {
	return Optional[T]{}
}

// IsZero reports whether the field was omitted, enabling Go's encoding/json
// `omitzero` tag option to skip unset fields while still serializing explicit
// JSON null values.
func (o Optional[T]) IsZero() bool {
	return !o.Set
}

// UnmarshalJSON decodes a JSON value into Optional[T], recording whether the
// field was explicitly set to null or to a concrete value.
func (o *Optional[T]) UnmarshalJSON(data []byte) error {
	o.Set = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		var zero T
		o.Null = true
		o.Value = zero
		return nil
	}

	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	o.Null = false
	o.Value = v
	return nil
}

// MarshalJSON encodes Optional[T] as JSON null when unset or explicitly null,
// or as the underlying Value otherwise.
func (o Optional[T]) MarshalJSON() ([]byte, error) {
	if !o.Set || o.Null {
		return []byte("null"), nil
	}
	return json.Marshal(o.Value)
}
