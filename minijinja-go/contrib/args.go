package contrib

import (
	"fmt"
	"math"

	minijinja "github.com/mitsuhiko/minijinja/minijinja-go/v3"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/value"
)

// bindArgs binds arguments without modifying the caller's keyword map.
func bindArgs(args []value.Value, kwargs map[string]value.Value, names ...string) ([]value.Value, []bool, error) {
	if len(args) > len(names) {
		return nil, nil, minijinja.NewError(minijinja.ErrTooManyArguments, "too many arguments")
	}
	bound := make([]value.Value, len(names))
	present := make([]bool, len(names))
	for i, arg := range args {
		bound[i], present[i] = arg, true
	}
	for name, arg := range kwargs {
		idx := -1
		for i, n := range names {
			if n == name {
				idx = i
				break
			}
		}
		// In Rust the optional positional parameter is resolved before the
		// keyword argument. A positional none/undefined means "not supplied".
		if idx < 0 || (present[idx] && !bound[idx].IsNone() && !bound[idx].IsUndefined()) {
			return nil, nil, minijinja.NewError(minijinja.ErrTooManyArguments, fmt.Sprintf("unexpected or duplicate keyword argument %q", name))
		}
		bound[idx], present[idx] = arg, true
	}
	return bound, present, nil
}

func optionalBool(v value.Value, present bool, fallback bool) (bool, error) {
	if !present || v.IsNone() || v.IsUndefined() {
		return fallback, nil
	}
	if b, ok := v.AsBool(); ok {
		return b, nil
	}
	return false, minijinja.NewError(minijinja.ErrInvalidOperation, "expected a boolean")
}

func optionalString(v value.Value, present bool, fallback string) (string, error) {
	if !present || v.IsNone() || v.IsUndefined() {
		return fallback, nil
	}
	if s, ok := v.AsString(); ok {
		return s, nil
	}
	return "", minijinja.NewError(minijinja.ErrInvalidOperation, "expected a string")
}

func optionalNonnegative(v value.Value, present bool, fallback int) (int, error) {
	if !present || v.IsNone() || v.IsUndefined() {
		return fallback, nil
	}
	if b, ok := v.AsBool(); ok {
		if b {
			return 1, nil
		}
		return 0, nil
	}
	if n, ok := v.AsInt(); ok && n >= 0 && uint64(n) <= uint64(math.MaxInt) {
		return int(n), nil
	}
	return 0, minijinja.NewError(minijinja.ErrInvalidOperation, "expected a nonnegative integer")
}
