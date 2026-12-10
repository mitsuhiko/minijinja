package pycompat

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	minijinja "github.com/mitsuhiko/minijinja/minijinja-go/v3"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/filters"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/internal/fuel"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/value"
)

func stringMethod(state *minijinja.State, val value.Value, method string, args []value.Value, kwargs map[string]value.Value) (value.Value, error) {
	s, _ := val.AsString()
	switch method {
	case "upper", "lower", "title", "capitalize":
		if err := checkArgs(args, kwargs, 0, 0); err != nil {
			return value.Undefined(), err
		}
		var f minijinja.FilterFunc
		switch method {
		case "upper":
			f = filters.FilterUpper
		case "lower":
			f = filters.FilterLower
		case "title":
			f = filters.FilterTitle
		case "capitalize":
			f = filters.FilterCapitalize
		}
		rv, err := f(state, val, nil, nil)
		if err != nil {
			return value.Undefined(), err
		}
		// Rust's capitalize preserves safety; its other string methods return
		// ordinary, unsafe strings.
		if method != "capitalize" {
			text, _ := rv.AsString()
			return value.FromString(text), nil
		}
		return rv, nil
	case "islower", "isupper", "isspace", "isdigit", "isnumeric", "isalnum", "isalpha", "isascii":
		if err := checkArgs(args, kwargs, 0, 0); err != nil {
			return value.Undefined(), err
		}
		return value.FromBool(testString(s, method)), nil
	case "strip", "lstrip", "rstrip":
		if err := checkTypedArgs(args, kwargs, 0, 1); err != nil {
			return value.Undefined(), err
		}
		match := unicode.IsSpace
		if len(args) > 0 && !args[0].IsNone() && !args[0].IsUndefined() {
			chars, err := stringArg(args[0])
			if err != nil {
				return value.Undefined(), err
			}
			tracker := fuel.Of(state)
			if err := tracker.Consume(fuel.CostOf(len(chars), fuel.ByteCost)); err != nil {
				return value.Undefined(), err
			}
			if err := tracker.Ensure(fuel.CostOf(utf8.RuneCountInString(chars), 2*fuel.SlotCost)); err != nil {
				return value.Undefined(), err
			}
			set := make(map[rune]struct{})
			for _, r := range chars {
				set[r] = struct{}{}
			}
			match = func(r rune) bool { _, found := set[r]; return found }
		}
		switch method {
		case "strip":
			s = strings.TrimFunc(s, match)
		case "lstrip":
			s = strings.TrimLeftFunc(s, match)
		case "rstrip":
			s = strings.TrimRightFunc(s, match)
		}
		return value.FromString(s), nil
	case "replace":
		if err := checkTypedArgs(args, kwargs, 2, 3); err != nil {
			return value.Undefined(), err
		}
		old, err := stringArg(args[0])
		if err != nil {
			return value.Undefined(), err
		}
		new, err := stringArg(args[1])
		if err != nil {
			return value.Undefined(), err
		}
		count := int64(-1)
		if len(args) == 3 {
			count, err = optionalInt(args[2], -1)
			if err != nil {
				return value.Undefined(), err
			}
		}
		if count < math.MinInt32 || count > math.MaxInt32 {
			return value.Undefined(), invalidMethodArg(method, "count is outside the i32 range")
		}
		matches := strings.Count(s, old)
		if count >= 0 && count < int64(matches) {
			matches = int(count)
		}
		if len(new) > len(old) {
			delta := len(new) - len(old)
			if matches > (math.MaxInt-len(s))/delta {
				return value.Undefined(), invalidMethodArg(method, "result is too large")
			}
			if err := fuel.Of(state).Ensure(fuel.CostOf(len(s)+matches*delta, fuel.ByteCost)); err != nil {
				return value.Undefined(), err
			}
		}
		return value.FromString(strings.Replace(s, old, new, int(count))), nil
	case "split":
		return splitMethod(state, val, args, kwargs)
	case "splitlines":
		return splitLines(state, s, args, kwargs)
	case "count", "find", "rfind":
		if err := checkTypedArgs(args, kwargs, 1, 1); err != nil {
			return value.Undefined(), err
		}
		what, err := stringArg(args[0])
		if err != nil {
			return value.Undefined(), err
		}
		if method == "count" {
			return value.FromInt(int64(strings.Count(s, what))), nil
		}
		var pos int
		if method == "find" {
			pos = strings.Index(s, what)
		} else {
			pos = strings.LastIndex(s, what)
		}
		if pos < 0 {
			return value.FromInt(-1), nil
		}
		return value.FromInt(int64(utf8.RuneCountInString(s[:pos]))), nil
	case "startswith", "endswith":
		if err := checkArgs(args, kwargs, 1, 1); err != nil {
			return value.Undefined(), err
		}
		check := strings.HasPrefix
		if method == "endswith" {
			check = strings.HasSuffix
		}
		if part, ok := args[0].AsString(); ok {
			return value.FromBool(check(s, part)), nil
		}
		if args[0].Kind() != value.KindSeq && args[0].Kind() != value.KindIterable {
			return value.Undefined(), invalidMethodArg(method, "argument must be a string or sequence")
		}
		matched, err := prefixInSequence(state, args[0], s, method, check)
		if err != nil {
			return value.Undefined(), err
		}
		return value.FromBool(matched), nil
	case "format":
		return formatMethod(state, s, args, kwargs)
	case "join":
		return joinMethod(state, s, args, kwargs)
	default:
		return value.Undefined(), value.ErrUnknownMethod
	}
}

// prefixInSequence stops pulling items as soon as a match is found. In
// particular, host iterators may be infinite and are charged one item at a time.
func prefixInSequence(state *minijinja.State, val value.Value, s, method string, check func(string, string) bool) (bool, error) {
	visit := func(item value.Value) (bool, error) {
		if err := fuel.Of(state).Consume(fuel.ItemCost); err != nil {
			return false, err
		}
		part, ok := item.AsString()
		if !ok {
			return false, invalidMethodArg(method, "sequence must contain only strings")
		}
		if err := fuel.Of(state).Consume(fuel.CostOf(min(len(s), len(part)), fuel.ByteCost)); err != nil {
			return false, err
		}
		return check(s, part), nil
	}
	if obj, ok := val.AsObject(); ok && !fuel.IsMaterialized(val) {
		seq := value.IterateObject(obj)
		if seq == nil {
			return false, invalidMethodArg(method, "argument is not iterable")
		}
		for item := range seq {
			found, err := visit(item)
			if err != nil || found {
				return found, err
			}
		}
		return false, nil
	}
	for _, item := range val.Iter() {
		found, err := visit(item)
		if err != nil || found {
			return found, err
		}
	}
	return false, nil
}

func prop(r rune, name string) bool {
	p := unicode.Properties[name]
	return p != nil && unicode.Is(p, r)
}
func isLower(r rune) bool { return unicode.IsLower(r) || prop(r, "Other_Lowercase") }
func isUpper(r rune) bool { return unicode.IsUpper(r) || prop(r, "Other_Uppercase") }
func isAlpha(r rune) bool { return unicode.IsLetter(r) || prop(r, "Other_Alphabetic") }

func testString(s, method string) bool {
	if method == "isascii" {
		for _, r := range s {
			if r > 127 {
				return false
			}
		}
		return true
	}
	if s == "" {
		return false
	}
	seenCased := false
	for _, r := range s {
		switch method {
		case "islower":
			if isUpper(r) {
				return false
			}
			seenCased = seenCased || isLower(r)
		case "isupper":
			if isLower(r) {
				return false
			}
			seenCased = seenCased || isUpper(r)
		case "isspace":
			if !unicode.IsSpace(r) {
				return false
			}
		case "isdigit", "isnumeric":
			if !unicode.IsNumber(r) {
				return false
			}
		case "isalnum":
			if !isAlpha(r) && !unicode.IsNumber(r) {
				return false
			}
		case "isalpha":
			if !isAlpha(r) {
				return false
			}
		}
	}
	if method == "islower" || method == "isupper" {
		return seenCased
	}
	return true
}

func splitMethod(state *minijinja.State, val value.Value, args []value.Value, kwargs map[string]value.Value) (value.Value, error) {
	if err := checkTypedArgs(args, kwargs, 0, 2); err != nil {
		return value.Undefined(), err
	}
	var sep *string
	if len(args) > 0 && !args[0].IsNone() && !args[0].IsUndefined() {
		text, err := stringArg(args[0])
		if err != nil {
			return value.Undefined(), err
		}
		sep = &text
	}
	maxSplits := int64(-1)
	if len(args) == 2 {
		var err error
		maxSplits, err = optionalInt(args[1], -1)
		if err != nil {
			return value.Undefined(), err
		}
	}
	s, _ := val.AsString()
	if maxSplits > int64(len(s))+1 {
		maxSplits = int64(len(s)) + 1
	}
	if sep == nil || *sep != "" {
		// Check the number of output slots before FilterSplit allocates them.
		parts := 0
		if sep == nil {
			inWord := false
			for _, r := range s {
				if unicode.IsSpace(r) {
					inWord = false
				} else if !inWord {
					parts++
					inWord = true
				}
			}
		} else {
			parts = strings.Count(s, *sep) + 1
		}
		if maxSplits >= 0 && int64(parts) > maxSplits+1 {
			parts = int(maxSplits + 1)
		}
		if err := fuel.Of(state).Ensure(fuel.CostOf(parts, fuel.SlotCost)); err != nil {
			return value.Undefined(), err
		}
		// FilterSplit shares the Rust implementation's whitespace and safety rules.
		splitArgs := []value.Value{value.None(), value.FromInt(maxSplits)}
		if sep != nil {
			splitArgs[0] = value.FromString(*sep)
		}
		return filters.FilterSplit(state, val, splitArgs, nil)
	}
	// Rust's split("") includes both empty boundary strings, unlike Go's.
	limit := maxSplits
	if limit < 0 {
		limit = int64(utf8.RuneCountInString(s)) + 1
	}
	parts := make([]value.Value, 0)
	wrap := func(x string) value.Value {
		if val.IsSafe() {
			return value.FromSafeString(x)
		}
		return value.FromString(x)
	}
	prev, splits := 0, int64(0)
	for offset := range s {
		if splits >= limit {
			break
		}
		if err := fuel.Of(state).Ensure(fuel.CostOf(len(parts)+2, fuel.SlotCost)); err != nil {
			return value.Undefined(), err
		}
		parts = append(parts, wrap(s[prev:offset]))
		prev = offset
		splits++
	}
	if splits < limit {
		parts = append(parts, wrap(s[prev:]))
		prev = len(s)
		splits++
	}
	if err := fuel.Of(state).Ensure(fuel.CostOf(len(parts)+1, fuel.SlotCost)); err != nil {
		return value.Undefined(), err
	}
	parts = append(parts, wrap(s[prev:]))
	return value.FromSlice(parts), nil
}

func splitLines(state *minijinja.State, s string, args []value.Value, kwargs map[string]value.Value) (value.Value, error) {
	if err := checkTypedArgs(args, kwargs, 0, 1); err != nil {
		return value.Undefined(), err
	}
	keep := false
	if len(args) > 0 && !args[0].IsNone() && !args[0].IsUndefined() {
		var ok bool
		keep, ok = args[0].AsBool()
		if !ok {
			return value.Undefined(), invalidMethodArg("splitlines", "requires a boolean")
		}
	}
	parts := []value.Value{}
	start := 0
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		end := i + size
		linebreak := true
		switch r {
		case '\r':
			if end < len(s) && s[end] == '\n' {
				end++
			}
		case '\n', '\v', '\f', '\x1c', '\x1d', '\x1e', '\u0085', '\u2028', '\u2029':
		default:
			linebreak = false
		}
		if linebreak {
			if err := fuel.Of(state).Ensure(fuel.CostOf(len(parts)+1, fuel.SlotCost)); err != nil {
				return value.Undefined(), err
			}
			stop := i
			if keep {
				stop = end
			}
			parts = append(parts, value.FromString(s[start:stop]))
			start = end
		}
		i = end
	}
	if start < len(s) {
		if err := fuel.Of(state).Ensure(fuel.CostOf(len(parts)+1, fuel.SlotCost)); err != nil {
			return value.Undefined(), err
		}
		parts = append(parts, value.FromString(s[start:]))
	}
	return value.FromSlice(parts), nil
}

func joinMethod(state *minijinja.State, sep string, args []value.Value, kwargs map[string]value.Value) (value.Value, error) {
	if err := checkArgs(args, kwargs, 1, 1); err != nil {
		return value.Undefined(), err
	}
	if args[0].IsNone() || args[0].IsUndefined() {
		return value.FromString(""), nil
	}
	items, err := fuel.Of(state).Items(args[0])
	if err != nil {
		return value.Undefined(), err
	}
	if items == nil {
		return value.Undefined(), invalidMethodArg("join", "requires an iterable")
	}
	var out strings.Builder
	for i, item := range items {
		text := item.String()
		if item.Kind() == value.KindSeq || item.Kind() == value.KindMap || item.Kind() == value.KindIterable {
			if err := fuel.Of(state).Consume(fuel.CostOf(len(text), fuel.SerializedByteCost)); err != nil {
				return value.Undefined(), err
			}
		}
		add := len(text)
		if i > 0 {
			if len(sep) > math.MaxInt-add {
				return value.Undefined(), invalidMethodArg("join", "result is too large")
			}
			add += len(sep)
		}
		if out.Len() > math.MaxInt-add {
			return value.Undefined(), invalidMethodArg("join", "result is too large")
		}
		if err := fuel.Of(state).Ensure(fuel.CostOf(out.Len()+add, fuel.ByteCost)); err != nil {
			return value.Undefined(), err
		}
		if i > 0 {
			out.WriteString(sep)
		}
		out.WriteString(text)
	}
	return value.FromString(out.String()), nil
}
