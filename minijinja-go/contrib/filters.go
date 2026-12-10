package contrib

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	minijinja "github.com/mitsuhiko/minijinja/minijinja-go/v3"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/filters"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/internal/fuel"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/value"
)

// Pluralize selects a singular or plural suffix based on a value or its length.
func Pluralize(_ minijinja.FilterState, val value.Value, args []value.Value, kwargs map[string]value.Value) (value.Value, error) {
	if len(kwargs) != 0 {
		return value.Undefined(), minijinja.NewError(minijinja.ErrTooManyArguments, "pluralize does not accept keyword arguments")
	}
	bound, present, err := bindArgs(args, nil, "singular", "plural")
	if err != nil {
		return value.Undefined(), err
	}
	var singular bool
	if n, ok := val.Len(); ok {
		singular = n == 1
	} else if b, ok := val.AsBool(); ok {
		singular = b
	} else if n, ok := val.AsInt(); ok {
		singular = n == 1
	} else {
		return value.Undefined(), minijinja.NewError(minijinja.ErrInvalidOperation, fmt.Sprintf("pluralize requires an integer or value with a length, got %s", val.Kind()))
	}
	idx, fallback := 1, "s"
	if singular {
		idx, fallback = 0, ""
	}
	if !present[idx] || bound[idx].IsNone() || bound[idx].IsUndefined() {
		return value.FromString(fallback), nil
	}
	return bound[idx], nil
}

// Filesizeformat formats a number of bytes using decimal or binary prefixes.
func Filesizeformat(_ minijinja.FilterState, val value.Value, args []value.Value, kwargs map[string]value.Value) (value.Value, error) {
	bound, present, err := bindArgs(args, kwargs, "binary")
	if err != nil {
		return value.Undefined(), err
	}
	binary, err := optionalBool(bound[0], present[0], false)
	if err != nil {
		return value.Undefined(), err
	}
	n, ok := val.AsFloat()
	if !ok && val.Kind() == value.KindNumber {
		// Large integers use a separate representation and cannot be read with
		// AsFloat. Rust converts them to f64 for this filter as well.
		var err error
		n, err = strconv.ParseFloat(val.String(), 64)
		ok = err == nil || math.IsInf(n, 0)
	}
	if !ok {
		return value.Undefined(), minijinja.NewError(minijinja.ErrInvalidOperation, "filesizeformat requires a number")
	}
	if n == 1 {
		return value.FromString("1 Byte"), nil
	}
	prefixes := []string{"kB", "MB", "GB", "TB", "PB", "EB", "ZB", "YB"}
	base := 1000.0
	if binary {
		base = 1024
		prefixes = []string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB", "ZiB", "YiB"}
	}
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	if n < base {
		return value.FromString(sign + strconv.FormatFloat(n, 'f', -1, 64) + " Bytes"), nil
	}
	if math.IsNaN(n) {
		return value.FromString("NaN " + prefixes[len(prefixes)-1]), nil
	}
	if math.IsInf(n, 1) {
		return value.FromString(sign + "inf " + prefixes[len(prefixes)-1]), nil
	}
	n /= base
	for i, prefix := range prefixes {
		if n < base || i == len(prefixes)-1 {
			return value.FromString(fmt.Sprintf("%s%.1f %s", sign, n, prefix)), nil
		}
		n /= base
	}
	panic("unreachable")
}

// Truncate shortens a string while optionally keeping complete words.
func Truncate(state minijinja.FilterState, val value.Value, args []value.Value, kwargs map[string]value.Value) (value.Value, error) {
	// Positional arguments are decoded before the Rust implementation checks
	// the input; keyword arguments are decoded only for a non-empty input.
	if val.IsNone() || val.IsUndefined() {
		pos, present, err := bindArgs(args, nil, "length", "killwords", "end", "leeway")
		if err != nil {
			return value.Undefined(), err
		}
		if _, err = optionalNonnegative(pos[0], present[0], 255); err != nil {
			return value.Undefined(), err
		}
		if _, err = optionalBool(pos[1], present[1], false); err != nil {
			return value.Undefined(), err
		}
		if _, err = optionalNonnegative(pos[3], present[3], 5); err != nil {
			return value.Undefined(), err
		}
		return value.FromString(""), nil
	}
	bound, present, err := bindArgs(args, kwargs, "length", "killwords", "end", "leeway")
	if err != nil {
		return value.Undefined(), err
	}
	s, ok := val.AsString()
	if !ok {
		return value.Undefined(), minijinja.NewError(minijinja.ErrInvalidOperation, fmt.Sprintf("expected string, got %s", val.Kind()))
	}
	length, err := optionalNonnegative(bound[0], present[0], 255)
	if err != nil {
		return value.Undefined(), err
	}
	killwords, err := optionalBool(bound[1], present[1], false)
	if err != nil {
		return value.Undefined(), err
	}
	end, err := optionalString(bound[2], present[2], "...")
	if err != nil {
		return value.Undefined(), err
	}
	leeway := 5
	if state != nil {
		if n, err := optionalNonnegative(state.Lookup("TRUNCATE_LEEWAY"), true, 5); err == nil {
			leeway = n
		}
	}
	leeway, err = optionalNonnegative(bound[3], present[3], leeway)
	if err != nil {
		return value.Undefined(), err
	}
	endLen := utf8.RuneCountInString(end)
	if length < endLen {
		return value.Undefined(), minijinja.NewError(minijinja.ErrInvalidOperation, fmt.Sprintf("expected length >= %d, got %d", endLen, length))
	}
	count := utf8.RuneCountInString(s)
	if count <= length || count-length <= leeway {
		return val, nil
	}
	part := prefixRunes(s, length-endLen)
	if !killwords {
		if i := strings.LastIndexByte(part, ' '); i >= 0 {
			part = part[:i]
		}
	}
	endSafe := present[2] && bound[2].IsSafe()
	if val.IsSafe() || endSafe {
		if !val.IsSafe() {
			escaped, err := filters.FilterEscape(state, value.FromString(part), nil, nil)
			if err != nil {
				return value.Undefined(), err
			}
			part, _ = escaped.AsString()
		}
		if !endSafe {
			escaped, err := filters.FilterEscape(state, value.FromString(end), nil, nil)
			if err != nil {
				return value.Undefined(), err
			}
			end, _ = escaped.AsString()
		}
		if err := fuel.Of(state).Ensure(fuel.CostOf(saturatingAdd(len(part), len(end)), fuel.ByteCost)); err != nil {
			return value.Undefined(), err
		}
		return value.FromSafeString(part + end), nil
	}
	if err := fuel.Of(state).Ensure(fuel.CostOf(saturatingAdd(len(part), len(end)), fuel.ByteCost)); err != nil {
		return value.Undefined(), err
	}
	return value.FromString(part + end), nil
}

func prefixRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

func saturatingAdd(a, b int) int {
	if a > math.MaxInt-b {
		return math.MaxInt
	}
	return a + b
}

// Wordcount counts runs of letters, numbers and underscores.
func Wordcount(_ minijinja.FilterState, val value.Value, args []value.Value, kwargs map[string]value.Value) (value.Value, error) {
	if _, _, err := bindArgs(args, kwargs); err != nil {
		return value.Undefined(), err
	}
	s, _ := val.AsString()
	var count int64
	inWord := false
	for _, r := range s {
		word := unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_'
		if word && !inWord {
			count++
		}
		inWord = word
	}
	return value.FromInt(count), nil
}
