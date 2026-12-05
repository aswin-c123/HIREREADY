package dsa

import (
	"bytes"
	"encoding/json"
	"math"
	"sort"
)

// Equal compares an expected and an actual JSON value under a problem's comparator:
//   exact          deep equality (numbers compared by value, so 1 == 1.0)
//   float          numbers within 1e-5, absolute or relative
//   unordered      the top-level list in any order
//   unordered_deep every list, at every depth, in any order
func Equal(expected, got json.RawMessage, mode string) bool {
	e, err1 := decode(expected)
	g, err2 := decode(got)
	if err1 != nil || err2 != nil {
		return false
	}
	switch mode {
	case "unordered":
		e, g = sortTop(e), sortTop(g)
	case "unordered_deep":
		e, g = sortDeep(e), sortDeep(g)
	}
	return eq(e, g, mode == "float")
}

func decode(raw json.RawMessage) (any, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	err := d.Decode(&v)
	return v, err
}

func eq(a, b any, tol bool) bool {
	switch x := a.(type) {
	case json.Number:
		y, ok := b.(json.Number)
		if !ok {
			return false
		}
		fx, e1 := x.Float64()
		fy, e2 := y.Float64()
		if e1 != nil || e2 != nil {
			return x.String() == y.String()
		}
		if tol {
			return math.Abs(fx-fy) <= 1e-5 || math.Abs(fx-fy) <= 1e-5*math.Max(math.Abs(fx), math.Abs(fy))
		}
		return fx == fy
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !eq(x[i], y[i], tol) {
				return false
			}
		}
		return true
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			if !eq(v, y[k], tol) {
				return false
			}
		}
		return true
	default:
		return a == b
	}
}

func key(v any) string {
	b, _ := json.Marshal(normalizeNumbers(v))
	return string(b)
}

// normalizeNumbers makes 1 and 1.0 sort and compare the same.
func normalizeNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return f
		}
		return x.String()
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = normalizeNumbers(x[i])
		}
		return out
	case map[string]any:
		out := map[string]any{}
		for k, val := range x {
			out[k] = normalizeNumbers(val)
		}
		return out
	}
	return v
}

func sortTop(v any) any {
	arr, ok := v.([]any)
	if !ok {
		return v
	}
	cp := append([]any(nil), arr...)
	sort.SliceStable(cp, func(i, j int) bool { return key(cp[i]) < key(cp[j]) })
	return cp
}

func sortDeep(v any) any {
	arr, ok := v.([]any)
	if !ok {
		return v
	}
	cp := make([]any, len(arr))
	for i := range arr {
		cp[i] = sortDeep(arr[i])
	}
	sort.SliceStable(cp, func(i, j int) bool { return key(cp[i]) < key(cp[j]) })
	return cp
}
