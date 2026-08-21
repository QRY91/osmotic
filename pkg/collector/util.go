package collector

import "encoding/json"

// marshalJSON is a helper that marshals v to a JSON string, returning "[]"
// on error.
func marshalJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "[]"
	}
	return string(b)
}
