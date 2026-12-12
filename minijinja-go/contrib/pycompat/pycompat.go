// Package pycompat provides opt-in Python-style methods for MiniJinja values.
//
// Install UnknownMethodCallback on an environment explicitly:
//
//	env.SetUnknownMethodCallback(pycompat.UnknownMethodCallback)
//
// Supported string methods include upper, lower, strip, replace, split,
// splitlines, count, find, startswith, endswith, join and format. Mapping
// get/keys/values/items and sequence count are also provided. Mapping views
// are materialized as iterable snapshots. To limit allocations, str.format
// rejects widths or precisions greater than 10,000,000.
package pycompat

import (
	"fmt"

	minijinja "github.com/mitsuhiko/minijinja/minijinja-go/v3"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/internal/fuel"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/value"
)

// UnknownMethodCallback implements selected Python methods for strings,
// mappings and sequences. It returns value.ErrUnknownMethod for other methods,
// leaving normal method resolution intact.
func UnknownMethodCallback(state *minijinja.State, val value.Value, method string, args []value.Value, kwargs map[string]value.Value) (value.Value, error) {
	switch val.Kind() {
	case value.KindString:
		return stringMethod(state, val, method, args, kwargs)
	case value.KindMap:
		return mapMethod(state, val, method, args, kwargs)
	case value.KindSeq:
		return sequenceMethod(state, val, method, args, kwargs)
	default:
		return value.Undefined(), value.ErrUnknownMethod
	}
}

func checkArgs(args []value.Value, kwargs map[string]value.Value, min, max int) error {
	if len(kwargs) != 0 || len(args) > max {
		return minijinja.NewError(minijinja.ErrTooManyArguments, "too many arguments")
	}
	if len(args) < min {
		return minijinja.NewError(minijinja.ErrMissingArgument, "missing argument")
	}
	return nil
}

// Typed Rust arguments encounter the keyword-argument map as an argument
// before checking for extras; it cannot be converted to a string or number.
func checkTypedArgs(args []value.Value, kwargs map[string]value.Value, min, max int) error {
	if len(kwargs) != 0 && len(args) < max {
		return minijinja.NewError(minijinja.ErrInvalidOperation, "unexpected keyword arguments")
	}
	return checkArgs(args, kwargs, min, max)
}

func stringArg(v value.Value) (string, error) {
	if s, ok := v.AsString(); ok {
		return s, nil
	}
	return "", minijinja.NewError(minijinja.ErrInvalidOperation, "value is not a string")
}

func optionalInt(v value.Value, fallback int64) (int64, error) {
	if v.IsNone() || v.IsUndefined() {
		return fallback, nil
	}
	if b, ok := v.AsBool(); ok {
		if b {
			return 1, nil
		}
		return 0, nil
	}
	if n, ok := v.AsInt(); ok {
		return n, nil
	}
	return 0, minijinja.NewError(minijinja.ErrInvalidOperation, "expected an integer")
}

func sequenceMethod(state *minijinja.State, val value.Value, method string, args []value.Value, kwargs map[string]value.Value) (value.Value, error) {
	if method != "count" {
		return value.Undefined(), value.ErrUnknownMethod
	}
	if err := checkArgs(args, kwargs, 1, 1); err != nil {
		return value.Undefined(), err
	}
	items, err := fuel.Of(state).Items(val)
	if err != nil {
		return value.Undefined(), err
	}
	var count int64
	for _, item := range items {
		if item.Equal(args[0]) {
			count++
		}
	}
	return value.FromInt(count), nil
}

func mapMethod(state *minijinja.State, val value.Value, method string, args []value.Value, kwargs map[string]value.Value) (value.Value, error) {
	switch method {
	case "get":
		if err := checkArgs(args, kwargs, 1, 2); err != nil {
			return value.Undefined(), err
		}
		if m, ok := val.Raw().(*value.Map); ok {
			if found, exists := m.Get(args[0]); exists {
				return found, nil
			}
		} else if m, ok := val.Raw().(map[string]value.Value); ok {
			if k, ok := args[0].AsString(); ok {
				if found, exists := m[k]; exists {
					return found, nil
				}
			}
		} else if found := val.GetItem(args[0]); !found.IsUndefined() {
			return found, nil
		}
		if len(args) == 2 {
			return args[1], nil
		}
		return value.None(), nil
	case "keys", "values", "items":
		if err := checkArgs(args, kwargs, 0, 0); err != nil {
			return value.Undefined(), err
		}
		items, err := fuel.Of(state).Items(val)
		if err != nil {
			return value.Undefined(), err
		}
		if err := fuel.Of(state).Ensure(fuel.CostOf(len(items), fuel.SlotCost)); err != nil {
			return value.Undefined(), err
		}
		result := make([]value.Value, len(items))
		for i, key := range items {
			switch method {
			case "keys":
				result[i] = key
			case "values":
				result[i] = val.GetItem(key)
			case "items":
				if err := fuel.Of(state).Consume(2 * fuel.SlotCost); err != nil {
					return value.Undefined(), err
				}
				result[i] = value.FromTuple([]value.Value{key, val.GetItem(key)})
			}
		}
		// Rust exposes dict views as iterables rather than sequences.
		return value.FromIterator(value.NewIterator("dict_"+method, result)), nil
	default:
		return value.Undefined(), value.ErrUnknownMethod
	}
}

func invalidMethodArg(method, detail string) error {
	return minijinja.NewError(minijinja.ErrInvalidOperation, fmt.Sprintf("%s %s", method, detail))
}
