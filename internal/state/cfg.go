package state

import (
	"encoding/json"
	"math"
	"strings"
)

// Helpers for the layered configuration tree: nested map[string]any values
// as decoded by DecodeJSON (numbers are json.Number) or built from defaults
// (numbers are int or float64).

// CfgGet walks a dotted path through nested maps; def is returned when any
// step is missing, like ladder._g and lg._get_path.
func CfgGet(cfg map[string]any, dotted string, def any) any {
	var node any = cfg
	for _, part := range strings.Split(dotted, ".") {
		m, ok := node.(map[string]any)
		if !ok {
			return def
		}
		next, found := m[part]
		if !found {
			return def
		}
		node = next
	}
	return node
}

// AsInt converts an integral number to int64. Booleans are not numbers,
// matching Python's isinstance(v, int) and not isinstance(v, bool).
func AsInt(v any) (int64, bool) {
	switch t := v.(type) {
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return n, true
		}
		if f, err := t.Float64(); err == nil && f == math.Trunc(f) && !math.IsInf(f, 0) {
			return int64(f), true
		}
	case int:
		return int64(t), true
	case int32:
		return int64(t), true
	case int64:
		return t, true
	case float64:
		if t == math.Trunc(t) && !math.IsInf(t, 0) {
			return int64(t), true
		}
	}
	return 0, false
}

// AsFloat converts any number (not a boolean) to float64.
func AsFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	case int:
		return float64(t), true
	case int32:
		return float64(t), true
	case int64:
		return float64(t), true
	case float64:
		return t, true
	}
	return 0, false
}

// AsString returns v when it is a string.
func AsString(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

// AsStrings returns v when it is a list of strings.
func AsStrings(v any) ([]string, bool) {
	switch t := v.(type) {
	case []string:
		return t, true
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	}
	return nil, false
}

// AsMap returns v when it is an object.
func AsMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

// ValuesEqual compares two decoded JSON values the way Python's == does for
// numbers, strings, lists and dicts (1 equals 1.0; booleans stay distinct).
func ValuesEqual(a, b any) bool {
	return Canon(normalizeNumbers(a)) == Canon(normalizeNumbers(b))
}

func normalizeNumbers(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, item := range t {
			out[k] = normalizeNumbers(item)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = normalizeNumbers(item)
		}
		return out
	case []string:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = item
		}
		return out
	}
	if f, ok := AsFloat(v); ok {
		return f
	}
	return v
}

// CfgIntOr reads an integer config value, returning def when it is missing or
// not an integer.
func CfgIntOr(cfg map[string]any, dotted string, def int64) int64 {
	if n, ok := AsInt(CfgGet(cfg, dotted, nil)); ok {
		return n
	}
	return def
}
