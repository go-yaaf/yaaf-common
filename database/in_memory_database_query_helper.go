package database

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/go-yaaf/yaaf-common/utils/collections"
)

var operators map[QueryOperator]FilterFunction

func init() {
	operators = make(map[QueryOperator]FilterFunction)

	operators[Eq] = eq
	operators[Neq] = neq
	operators[Like] = like
	operators[NotLike] = notLike
	operators[Gt] = gt
	operators[Gte] = gte
	operators[Lt] = lt
	operators[Lte] = lte
	operators[In] = in
	operators[NotIn] = nin
	operators[Between] = between
	operators[Contains] = contains
	operators[NotContains] = notContains
	operators[Empty] = isEmpty
	operators[True] = isTrue
	operators[False] = isFalse
	operators[WithFlag] = withFlag
	operators[WithNoFlag] = withNoFlag
}

// FilterFunction signature of a filter function
type FilterFunction func(raw map[string]any, filter QueryFilter) bool

// Get filter function implementing an operator and a value
func testField(raw map[string]any, filter QueryFilter) bool {
	if !filter.IsActive() {
		return true
	}
	fn, ok := operators[filter.GetOperator()]
	if !ok {
		return false
	}
	return fn(raw, filter)
}

func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int8:
		return float64(n), true
	case int16:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint8:
		return float64(n), true
	case uint16:
		return float64(n), true
	case uint32:
		return float64(n), true
	case uint64:
		return float64(n), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, err == nil
	default:
		f, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprintf("%v", v)), 64)
		return f, err == nil
	}
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case int32:
		return int(n), true
	case float64:
		return int(n), true
	case float32:
		return int(n), true
	default:
		i, err := strconv.Atoi(strings.TrimSpace(fmt.Sprintf("%v", v)))
		return i, err == nil
	}
}

// equal
func eq(raw map[string]any, filter QueryFilter) bool {
	if entityVal, ok := raw[filter.GetField()]; ok {
		v1 := fmt.Sprintf("%v", entityVal)
		v2 := filter.GetStringValue(0)
		return v1 == v2
	} else {
		return false
	}
}

// not equal
func neq(raw map[string]any, filter QueryFilter) bool {
	if entityVal, ok := raw[filter.GetField()]; ok {
		v1 := fmt.Sprintf("%v", entityVal)
		v2 := filter.GetStringValue(0)
		return v1 != v2
	} else {
		return false
	}
}

// like
func like(raw map[string]any, filter QueryFilter) bool {
	entityVal, ok := raw[filter.GetField()]
	if !ok {
		return false
	}
	v1 := fmt.Sprintf("%v", entityVal)
	v2 := filter.GetStringValue(0)

	if strings.HasSuffix(v2, "*") {
		return strings.HasPrefix(v1, v2[:len(v2)-1])
	} else if strings.HasPrefix(v2, "*") {
		return strings.HasSuffix(v1, v2[1:])
	} else {
		return strings.Contains(v1, v2)
	}
}

// notKike
func notLike(raw map[string]any, filter QueryFilter) bool {
	return !like(raw, filter)
}

// Greater than
func gt(raw map[string]any, filter QueryFilter) bool {
	entityVal, ok := raw[filter.GetField()]
	if !ok {
		return false
	}
	v1 := fmt.Sprintf("%v", entityVal)
	v2 := filter.GetStringValue(0)

	n1, e1 := strconv.ParseFloat(v1, 64)
	n2, e2 := strconv.ParseFloat(v2, 64)

	if e1 != nil || e2 != nil {
		return false
	} else {
		return n1 > n2
	}
}

// less than
func lt(raw map[string]any, filter QueryFilter) bool {
	entityVal, ok := raw[filter.GetField()]
	if !ok {
		return false
	}
	v1 := fmt.Sprintf("%v", entityVal)
	v2 := filter.GetStringValue(0)

	n1, e1 := strconv.ParseFloat(v1, 64)
	n2, e2 := strconv.ParseFloat(v2, 64)

	if e1 != nil || e2 != nil {
		return false
	} else {
		return n1 < n2
	}
}

// Greater than or equal
func gte(raw map[string]any, filter QueryFilter) bool {
	entityVal, ok := raw[filter.GetField()]
	if !ok {
		return false
	}
	v1 := fmt.Sprintf("%v", entityVal)
	v2 := filter.GetStringValue(0)

	n1, e1 := strconv.ParseFloat(v1, 64)
	n2, e2 := strconv.ParseFloat(v2, 64)

	if e1 != nil || e2 != nil {
		return false
	} else {
		return n1 >= n2
	}
}

// less than or equal
func lte(raw map[string]any, filter QueryFilter) bool {
	entityVal, ok := raw[filter.GetField()]
	if !ok {
		return false
	}
	v1 := fmt.Sprintf("%v", entityVal)
	v2 := filter.GetStringValue(0)

	n1, e1 := strconv.ParseFloat(v1, 64)
	n2, e2 := strconv.ParseFloat(v2, 64)

	if e1 != nil || e2 != nil {
		return false
	} else {
		return n1 <= n2
	}
}

// in (value should be an array)
func in(raw map[string]any, filter QueryFilter) bool {
	entityVal, ok := raw[filter.GetField()]
	if !ok {
		return false
	}

	v1 := fmt.Sprintf("%v", entityVal)

	for _, val := range filter.GetValues() {
		v2 := fmt.Sprintf("%v", val)
		if v1 == v2 {
			return true
		}
	}

	return false
}

// not in (value should be an array)
func nin(raw map[string]any, filter QueryFilter) bool {
	return !in(raw, filter)
}

// array field contains the tested value
func contains(raw map[string]any, filter QueryFilter) bool {
	entityVal, ok := raw[filter.GetField()]
	if !ok {
		return false
	}

	v1 := filter.GetStringValue(0)

	// Test for int array field
	if arr, ok := entityVal.([]int); ok {
		val, e := strconv.Atoi(v1)
		if e != nil {
			return false
		}
		return collections.Include[int](arr, val)
	}

	// Test for string array field
	if arr, ok := entityVal.([]string); ok {
		return collections.Include(arr, v1)
	}

	// Test for JSON-unmarshalled []any array field
	if arr, ok := entityVal.([]any); ok {
		f1, f1OK := toFloat64(v1)
		for _, elem := range arr {
			if fmt.Sprintf("%v", elem) == v1 {
				return true
			}
			if f1OK {
				if fe, feOK := toFloat64(elem); feOK && fe == f1 {
					return true
				}
			}
		}
	}
	return false
}

// array field does not contain the tested value
func notContains(raw map[string]any, filter QueryFilter) bool {
	return !contains(raw, filter)
}

// between checks that a numeric field is within [val1, val2] inclusive.
func between(raw map[string]any, filter QueryFilter) bool {
	entityVal, ok := raw[filter.GetField()]
	if !ok {
		return false
	}

	t0, ok0 := toFloat64(entityVal)
	n1, ok1 := toFloat64(filter.GetStringValue(0))
	n2, ok2 := toFloat64(filter.GetStringValue(1))
	if !ok0 || !ok1 || !ok2 {
		return false
	}
	return n1 <= t0 && t0 <= n2
}

// isEmpty - field has no value
func isEmpty(raw map[string]any, filter QueryFilter) bool {
	entityVal, ok := raw[filter.GetField()]
	if !ok {
		return false
	}
	if entityVal == nil {
		return true
	} else {
		v1 := fmt.Sprintf("%v", entityVal)
		return len(v1) == 0
	}
}

// isTrue - boolean field is true
func isTrue(raw map[string]any, filter QueryFilter) bool {
	entityVal, ok := raw[filter.GetField()]
	if !ok {
		return false
	}
	if entityVal == nil {
		return false
	} else {
		v1 := fmt.Sprintf("%v", entityVal)
		return v1 == "true"
	}
}

// isFalse - boolean field is false
func isFalse(raw map[string]any, filter QueryFilter) bool {
	entityVal, ok := raw[filter.GetField()]
	if !ok {
		return false
	}
	if entityVal == nil {
		return true
	} else {
		v1 := fmt.Sprintf("%v", entityVal)
		return v1 == "false"
	}
}

// withFlag - a field of type integer representing bit flags include a flag or set of flags
func withFlag(raw map[string]any, filter QueryFilter) bool {
	entityVal, ok := raw[filter.GetField()]
	if !ok {
		return false
	}

	n1, ok1 := toInt(entityVal)
	n2, ok2 := toInt(filter.GetStringValue(0))
	if !ok1 || !ok2 {
		return false
	}
	return (n1 & n2) == n2
}

// withNoFlag - a field of type integer representing bit flags does not include a flag or set of flags
func withNoFlag(raw map[string]any, filter QueryFilter) bool {
	entityVal, ok := raw[filter.GetField()]
	if !ok {
		return false
	}

	n1, ok1 := toInt(entityVal)
	n2, ok2 := toInt(filter.GetStringValue(0))
	if !ok1 || !ok2 {
		return false
	}
	return (n1 & n2) == 0
}

// endregion
