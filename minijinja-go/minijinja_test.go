package minijinja

import (
	"context"
	"iter"
	"math"
	"math/big"
	"strings"
	"testing"

	"github.com/mitsuhiko/minijinja/minijinja-go/v3/value"
)

func TestVersion(t *testing.T) {
	if Version == "" {
		t.Error("Version should not be empty")
	}
}

func TestBasicRender(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString("Hello {{ name }}!")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{"name": "World"})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "Hello World!" {
		t.Errorf("expected 'Hello World!', got %q", result)
	}
}

func TestVariableTypes(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString("{{ str }} {{ num }} {{ float }} {{ bool }} {{ none }} {{ false }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{
		"str":   "hello",
		"num":   42,
		"float": 3.14,
		"bool":  true,
	})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "hello 42 3.14 True None False" {
		t.Errorf("expected Jinja2 primitive rendering, got %q", result)
	}

	tmpl, err = env.TemplateFromNamedString("test.html", "{{ none }}|{{ true }}|{{ false }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	result, err = tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != "None|True|False" {
		t.Errorf("expected Jinja2 primitive rendering with autoescaping, got %q", result)
	}
}

func TestDottedIntegerLookup(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString("{{ [1, 2].0 }} {{ [1, 2].1 }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "1 2" {
		t.Errorf("expected '1 2', got %q", result)
	}
}

func TestChainedComparisons(t *testing.T) {
	tests := []struct {
		template string
		ctx      map[string]any
		expect   string
	}{
		{`{{ x not in y != z }}`, map[string]any{"x": "foo", "y": "bar", "z": "foo"}, "True"},
		{`{{ x not in y != y }}`, map[string]any{"x": "foo", "y": "bar"}, "False"},
		{`{{ lhs != rhs != lhs }}`, map[string]any{"lhs": 1, "rhs": 2}, "True"},
		{`{{ needle in haystack in seq }}`, map[string]any{"needle": "o", "haystack": "foo", "seq": []string{"foo"}}, "True"},
		{`{{ needle in haystack == true }}`, map[string]any{"needle": "f", "haystack": "foo"}, "False"},
	}

	for _, test := range tests {
		env := NewEnvironment()
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(test.ctx)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expect {
			t.Errorf("expected %q for %q, got %q", test.expect, test.template, result)
		}
	}

	env := NewEnvironment()
	counter := 0
	env.AddFunction("inc", func(state *State, args []Value, kwargs map[string]Value) (Value, error) {
		counter++
		return value.FromInt(int64(counter)), nil
	})

	tmpl, err := env.TemplateFromString(`{{ 0 < inc() < 2 }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != "True" || counter != 1 {
		t.Errorf("expected True and one inc() call, got result=%q counter=%d", result, counter)
	}

	tmpl, err = env.TemplateFromString(`{{ 2 < inc() < fail() }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	result, err = tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != "False" || counter != 2 {
		t.Errorf("expected False and one additional inc() call, got result=%q counter=%d", result, counter)
	}
}

func TestForLoop(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString("{% for item in items %}{{ item }}{% endfor %}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{
		"items": []string{"a", "b", "c"},
	})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "abc" {
		t.Errorf("expected 'abc', got %q", result)
	}
}

func TestLoopLocalsDoNotPersistBetweenIterations(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString("{% for x in [1, 2] %}{% if loop.first %}{% set y = x %}{% endif %}[{{ y }}]{% endfor %}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "[1][]" {
		t.Errorf("expected '[1][]', got %q", result)
	}
}

func TestForLoopWithIndex(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString("{% for item in items %}{{ loop.index }}:{{ item }} {% endfor %}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{
		"items": []string{"a", "b", "c"},
	})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "1:a 2:b 3:c " {
		t.Errorf("expected '1:a 2:b 3:c ', got %q", result)
	}
}

func TestForLoopElse(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString("{% for item in items %}{{ item }}{% else %}empty{% endfor %}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{
		"items": []string{},
	})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "empty" {
		t.Errorf("expected 'empty', got %q", result)
	}
}

func TestIfCondition(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString("{% if show %}visible{% endif %}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{"show": true})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != "visible" {
		t.Errorf("expected 'visible', got %q", result)
	}

	result, err = tmpl.Render(map[string]any{"show": false})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != "" {
		t.Errorf("expected '', got %q", result)
	}
}

func TestIfElse(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString("{% if show %}yes{% else %}no{% endif %}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{"show": true})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != "yes" {
		t.Errorf("expected 'yes', got %q", result)
	}

	result, err = tmpl.Render(map[string]any{"show": false})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != "no" {
		t.Errorf("expected 'no', got %q", result)
	}
}

func TestIfElif(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString("{% if x == 1 %}one{% elif x == 2 %}two{% else %}other{% endif %}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	tests := []struct {
		x        int
		expected string
	}{
		{1, "one"},
		{2, "two"},
		{3, "other"},
	}

	for _, test := range tests {
		result, err := tmpl.Render(map[string]any{"x": test.x})
		if err != nil {
			t.Fatalf("render error: %v", err)
		}
		if result != test.expected {
			t.Errorf("x=%d: expected %q, got %q", test.x, test.expected, result)
		}
	}
}

func TestArithmetic(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{"{{ 1 + 2 }}", "3"},
		{"{{ 10 - 3 }}", "7"},
		{"{{ 4 * 5 }}", "20"},
		{"{{ 10 / 4 }}", "2.5"},
		{"{{ 10 // 4 }}", "2"},
		{"{{ 7 // -3 }}", "-3"},
		{"{{ 10 % 3 }}", "1"},
		{"{{ -7 % 3 }}", "2"},
		{"{{ 7 % -3 }}", "-2"},
		{"{{ -7.0 % 3.0 }}", "2.0"},
		{"{{ 2 ** 3 }}", "8"},
		{"{{ -5 }}", "-5"},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

func TestComparisons(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{"{{ 1 == 1 }}", "True"},
		{"{{ 1 != 2 }}", "True"},
		{"{{ 1 < 2 }}", "True"},
		{"{{ 2 > 1 }}", "True"},
		{"{{ 1 <= 1 }}", "True"},
		{"{{ 2 >= 2 }}", "True"},
		{"{{ 1 == 2 }}", "False"},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

func TestLogicalOperators(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{"{{ true and true }}", "True"},
		{"{{ true and false }}", "False"},
		{"{{ false or true }}", "True"},
		{"{{ false or false }}", "False"},
		{"{{ 7 and 0 }}", "0"},
		{"{{ 0 and 7 }}", "0"},
		{"{{ 0 or 7 }}", "7"},
		{"{{ 7 or 0 }}", "7"},
		{"{{ not true }}", "False"},
		{"{{ not false }}", "True"},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

func TestDivisionByZeroErrors(t *testing.T) {
	for _, source := range []string{"{{ 1 / 0 }}", "{{ -1 / 0 }}", "{{ 0 / 0 }}"} {
		tmpl, err := NewEnvironment().TemplateFromString(source)
		if err != nil {
			t.Fatalf("parse error for %q: %v", source, err)
		}
		if _, err := tmpl.Render(nil); err == nil {
			t.Errorf("expected render error for %q", source)
		}
	}
}

func TestReplaceCountErrors(t *testing.T) {
	for _, tc := range []struct{ source, err string }{
		{`{{ "aaa"|replace("a", "b", "2") }}`, "cannot convert string to i64"},
		{`{{ "aaa"|replace("a", "b", 2.5) }}`, "cannot convert number to i64"},
		{`{{ "aaa"|replace("a", "b", 9999999999999999999999) }}`, "cannot convert number to i64"},
		{`{{ "aaa"|replace("a", "b", 2, 3) }}`, "too many arguments"},
		{`{{ "aaa"|replace("a", "b", 1, count=2) }}`, "unknown keyword argument 'count'"},
		{`{{ "aaa"|replace("a", "b", foo=2) }}`, "unknown keyword argument 'foo'"},
	} {
		tmpl, err := NewEnvironment().TemplateFromString(tc.source)
		if err != nil {
			t.Fatalf("parse error for %q: %v", tc.source, err)
		}
		if _, err := tmpl.Render(nil); err == nil || !strings.Contains(err.Error(), tc.err) {
			t.Errorf("expected error %q for %q, got %v", tc.err, tc.source, err)
		}
	}
}

func TestRepeatedSequenceSizeLimit(t *testing.T) {
	tmpl, err := NewEnvironment().TemplateFromString("{{ [0] * 2**30 }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	_, err = tmpl.Render(nil)
	if err == nil || !strings.Contains(err.Error(), "repeated sequence is too large") {
		t.Fatalf("unexpected render error: %v", err)
	}
}

func TestStringConcat(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString("{{ 'hello' ~ ' ' ~ 'world' }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "hello world" {
		t.Errorf("expected 'hello world', got %q", result)
	}
}

func TestFilters(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{"{{ 'hello'|upper }}", "HELLO"},
		{"{{ 'HELLO'|lower }}", "hello"},
		{"{{ 'hello'|capitalize }}", "Hello"},
		{"{{ '  hello  '|trim }}", "hello"},
		{"{{ [1,2,3]|length }}", "3"},
		{"{{ [1,2,3]|first }}", "1"},
		{"{{ [1,2,3]|last }}", "3"},
		{"{{ [3,1,2]|sort|join(',') }}", "1,2,3"},
		{"{{ [1,2,3]|join('-') }}", "1-2-3"},
		{"{{ 'hello'|replace('l','x') }}", "hexxo"},
		{"{{ 5|abs }}", "5"},
		{"{{ -5|abs }}", "5"},
		{"{{ 3.7|int }}", "3"},
		{"{{ 3|float }}", "3.0"},
		{"{{ 2.5|round }}", "2.0"},
		{"{{ 2.675|round(2) }}", "2.67"},
		{"{{ -2.5|round }}", "-2.0"},
		{"{{ 250.0|round(-2) }}", "200.0"},
		{"{{ 350.0|round(-2) }}", "400.0"},
		{"{{ 9.5e22|round(-22) }}", "90000000000000000000000.0"},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

// Like in Rust, int, float and round work on integers outside the 64-bit
// range, and int converts floats like `f as i128`.
func TestNumberFiltersBeyondInt64(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{"{{ 18446744073709551616|int }}", "18446744073709551616"},
		{"{{ -9223372036854775809|int }}", "-9223372036854775809"},
		{"{{ 1e20|int }}", "100000000000000000000"},
		{"{{ -1e20|int }}", "-100000000000000000000"},
		{"{{ 1e300|int }}", "170141183460469231731687303715884105727"},
		{"{{ -1e300|int }}", "-170141183460469231731687303715884105728"},
		{"{{ '99999999999999999999'|int }}", "99999999999999999999"},
		{"{{ 'ffffffffffffffffff'|int(base=16) }}", "4722366482869645213695"},
		{"{{ '170141183460469231731687303715884105728'|int }}", "170141183460469231731687303715884105727"},
		{"{{ '1e20'|int }}", "100000000000000000000"},
		{"{{ '1e400'|int }}", "170141183460469231731687303715884105727"},
		{"{{ 'nan'|int }}", "0"},
		{"{{ 18446744073709551616|float }}", "18446744073709552000.0"},
		{"{{ 18446744073709551616|float(default=1) }}", "18446744073709552000.0"},
		{"{{ '1e400'|float }}", "inf"},
		{"{{ '-NaN'|float }}", "NaN"},
		{"{{ '1_000'|float(default='invalid') }}", "1000.0"},
		{"{{ '1__000'|float(default='invalid') }}", "invalid"},
		{"{{ '0x1p3'|float(default='invalid') }}", "invalid"},
		{"{{ '1_000'|int(default='invalid') }}", "1000"},
		{"{{ '1__000'|int(default='invalid') }}", "invalid"},
		{"{{ '0x1p3'|int(default='invalid') }}", "invalid"},
		{"{{ 18446744073709551616|round }}", "18446744073709551616"},
		{"{{ 18446744073709551616|round(-1) }}", "18446744073709551620"},
		{"{{ 18446744073709551615|round(-1, 'floor') }}", "18446744073709551610"},
	}
	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Errorf("render error for %q: %v", test.template, err)
		} else if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}

	// Rounding past the i128 range or rounding values outside of it fails
	// like in Rust.
	for _, source := range []string{
		"{{ 170141183460469231731687303715884105727|round(-1) }}",
		"{{ 170141183460469231731687303715884105728|round(-1, 'floor') }}",
	} {
		tmpl, err := env.TemplateFromString(source)
		if err != nil {
			t.Fatalf("parse error: %v", err)
		}
		if result, err := tmpl.Render(nil); err == nil {
			t.Errorf("%q: expected an error, got %q", source, result)
		}
	}
}

func TestCompareNoneAndUndefined(t *testing.T) {
	env := NewEnvironment()

	// Like in Rust, none and undefined are equal to themselves when ordered.
	for _, test := range []struct {
		template string
		expected string
	}{
		{"{{ none < none }}", "False"},
		{"{{ none <= none }}", "True"},
		{"{{ none > none }}", "False"},
		{"{{ none >= none }}", "True"},
		{"{{ undefined_var < undefined_var }}", "False"},
		{"{{ undefined_var <= other_var }}", "True"},
		{"{{ undefined_var >= other_var }}", "True"},
		{"{{ none is lt(none) }}", "False"},
		{"{{ none is le(none) }}", "True"},
		{"{{ undefined_var is ge(other_var) }}", "True"},
		{"{{ undefined_var < none }}", "True"},
		{"{{ none < undefined_var }}", "False"},
	} {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Errorf("render error for %q: %v", test.template, err)
		} else if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

func TestSliceAndRangeIntegerArguments(t *testing.T) {
	env := NewEnvironment()

	for _, test := range []struct {
		template string
		expected string
	}{
		{"{{ [1, 2, 3][1.0:] }}", "[2, 3]"},
		{"{{ [1, 2, 3][none:] }}", "[1, 2, 3]"},
		{"{{ [1, 2, 3][true:] }}", "[2, 3]"},
		{"{{ range(2.0)|list }}", "[0, 1]"},
		{"{{ range(true)|list }}", "[0]"},
		{"{{ range(1, 5, none)|list }}", "[1, 2, 3, 4]"},
		{"{{ range(0, none)|list }}", "[]"},
		{"{{ range(3, undefined_var)|list }}", "[0, 1, 2]"},
		// integers near the int64 limits are not converted through floats
		{"{{ [1, 2, 3][:9223372036854775807] }}", "[1, 2, 3]"},
		{"{{ [1, 2, 3][9223372036854775807:] }}", "[]"},
		{"{{ range(9223372036854775800, 9223372036854775803)|list }}",
			"[9223372036854775800, 9223372036854775801, 9223372036854775802]"},
		// steps and bounds near the int64 limits do not overflow
		{"{{ [1, 2, 3][1::9223372036854775807] }}", "[2]"},
		{"{{ range(3)[1::9223372036854775807]|list }}", "[1]"},
		{"{{ [1, 2, 3][::-9223372036854775808] }}", "[3]"},
		{`{{ "abc"[::-9223372036854775807] }}`, "c"},
		{`{{ "äbc"[::-9223372036854775808] }}`, "c"},
		{"{{ range(0, -5, -9223372036854775808)|list }}", "[0]"},
		{"{{ range(9223372036854775807, -1, -4611686018427387904)|list }}",
			"[9223372036854775807, 4611686018427387903]"},
		{"{{ range(-9223372036854775808, 9223372036854775807, 4611686018427387904)|list }}",
			"[-9223372036854775808, -4611686018427387904, 0, 4611686018427387904]"},
	} {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Errorf("render error for %q: %v", test.template, err)
		} else if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}

	// Like in Rust, values that do not convert to an integer fail instead of
	// being ignored.
	for _, test := range []struct {
		template string
		message  string
	}{
		{"{{ [1, 2, 3][1.5:] }}", "cannot convert number to i64"},
		{`{{ [1, 2, 3]["a":] }}`, "cannot convert string to i64"},
		{`{{ "abc"[:1.5] }}`, "cannot convert number to i64"},
		{"{{ [1, 2, 3][::1e30] }}", "cannot convert number to i64"},
		{"{{ [1, 2, 3][:1e19] }}", "cannot convert number to i64"},
		{"{{ [1, 2, 3][18446744073709551616:] }}", "cannot convert number to i64"},
		{"{{ range(1.5)|list }}", "cannot convert number to isize"},
		{`{{ range("a")|list }}`, "cannot convert string to isize"},
		{"{{ range(none)|list }}", "cannot convert none to isize"},
		{"{{ range(1e30)|list }}", "cannot convert number to isize"},
		{"{{ range(0, 1e30, 1e29)|list }}", "cannot convert number to isize"},
		{"{{ range(1, 2, 3, 4)|list }}", "too many arguments"},
		{"{{ range()|list }}", "missing argument"},
		{"{{ range(stop=3)|list }}", "cannot convert map to isize"},
		{"{{ range(3, step=2)|list }}", "cannot convert map to isize"},
		{"{{ range(1, 2, 3, step=1)|list }}", "too many arguments"},
		{"{{ range(0, 5, 0)|list }}", "cannot create range with step of 0"},
		{"{{ range(9223372036854775807, -9223372036854775808, -1)|list }}", "range has too many elements"},
		{"{{ [1, 2, 3][undefined_var:] }}", "cannot convert undefined to i64"},
		{"{{ [1, 2, 3][:undefined_var] }}", "cannot convert undefined to i64"},
		{"{{ [1, 2, 3][::undefined_var] }}", "cannot convert undefined to i64"},
		{"{{ [1, 2, 3][::0] }}", "cannot slice by step size of 0"},
	} {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		_, err = tmpl.Render(nil)
		if err == nil || !strings.Contains(err.Error(), test.message) {
			t.Errorf("%q: expected error containing %q, got %v", test.template, test.message, err)
		}
	}
}

func TestIndentAndTojsonWidthArguments(t *testing.T) {
	env := NewEnvironment()

	for _, test := range []struct {
		template string
		expected string
	}{
		{`{{ "a\nb"|indent(none) }}`, "a\n    b"},
		{`{{ "a\nb"|indent(true) }}`, "a\n b"},
		{`{{ "a\nb"|indent(2.0) }}`, "a\n  b"},
		// Like in Jinja2, a string is used as the indentation.
		{`{{ "a\nb"|indent("x") }}`, "a\nxb"},
		{`{{ "a\nb"|indent(width="x", first=true) }}`, "xa\nxb"},
		{`{{ [1]|tojson(indent=none) }}`, "[1]"},
		{`{{ [1, 2]|tojson(false) }}`, "[1, 2]"},
		{`{{ [1, 2]|tojson(true) }}`, "[\n  1,\n  2\n]"},
		{`{{ [1, 2]|tojson(0) }}`, "[\n1,\n2\n]"},
		{`{{ {"args": ["one", "two"]}|tojson(indent=0) }}`, "{\n\"args\": [\n\"one\",\n\"two\"\n]\n}"},
		{`{{ [1]|tojson(indent=2) }}`, "[\n  1\n]"},
	} {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Errorf("render error for %q: %v", test.template, err)
		} else if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}

	// Like in Rust, widths must convert to usize.  A negative width used to
	// panic in strings.Repeat.
	for _, test := range []struct {
		template string
		message  string
	}{
		{`{{ "a\nb"|indent(-1) }}`, "cannot convert number to usize"},
		{`{{ "a\nb"|indent(width=-1) }}`, "cannot convert number to usize"},
		{`{{ "a\nb"|indent(2.5) }}`, "cannot convert number to usize"},
		{`{{ [1]|tojson(-1) }}`, "cannot convert number to usize"},
		{`{{ [1]|tojson(indent=-1) }}`, "cannot convert number to usize"},
		{`{{ [1]|tojson(indent="x") }}`, "cannot convert string to usize"},
	} {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%q panicked: %v", test.template, p)
				}
			}()
			_, err = tmpl.Render(nil)
			if err == nil || !strings.Contains(err.Error(), test.message) {
				t.Errorf("%q: expected error containing %q, got %v", test.template, test.message, err)
			}
		}()
	}
}

func TestPositionalSortArgumentErrors(t *testing.T) {
	env := NewEnvironment()

	// Like in Rust, an argument passed both by position and by keyword, too
	// many positional arguments and unknown keyword arguments fail.
	for _, test := range []struct {
		template string
		message  string
	}{
		{`{{ [2, 1]|sort(true, reverse=false) }}`, "unknown keyword argument 'reverse'"},
		{`{{ [2, 1]|sort(true, false, none, 1) }}`, "too many arguments"},
		{`{{ {"a": 1}|dictsort(true, case_sensitive=false) }}`, "unknown keyword argument 'case_sensitive'"},
		{`{{ {"a": 1}|dictsort(true, "key", false, 1) }}`, "too many arguments"},
		{`{{ ["b", "A"]|unique(true, case_sensitive=false) }}`, "unknown keyword argument 'case_sensitive'"},
		{`{{ ["b", "A"]|min(true, none, 1) }}`, "too many arguments"},
		{`{{ ["b", "A"]|max(false, "x", attribute="y") }}`, "unknown keyword argument 'attribute'"},
	} {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		_, err = tmpl.Render(nil)
		if err == nil || !strings.Contains(err.Error(), test.message) {
			t.Errorf("%q: expected error containing %q, got %v", test.template, test.message, err)
		}
	}
}

func TestNumberTestsBeyondInt64(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{"{{ 18446744073709551616 is even }}", "True"},
		{"{{ 18446744073709551616 is odd }}", "False"},
		{"{{ 18446744073709551617 is even }}", "False"},
		{"{{ 18446744073709551617 is odd }}", "True"},
		{"{{ -18446744073709551617 is odd }}", "True"},
		{"{{ 18446744073709551616 is integer }}", "True"},
		{"{{ 18446744073709551616 is int }}", "True"},
	}
	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Errorf("render error for %q: %v", test.template, err)
		} else if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

func TestCompareMaps(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{`{{ {"a": 1} < {"a": 2} }}`, "True"},
		{`{{ {"a": 2} > {"a": 1} }}`, "True"},
		{`{{ {"a": 1} < {"b": 0} }}`, "True"},
		{`{{ {"b": 1, "a": 2} < {"a": 2, "c": 0} }}`, "True"},
		{`{{ {"a": 1} < {"a": 1, "b": 0} }}`, "True"},
		{`{{ {} < {"a": 1} }}`, "True"},
		{`{{ {"a": 1} <= {"a": 1} }}`, "True"},
		{`{{ {"a": none} < {"a": 1} }}`, "True"},
		{`{{ [{"b": 1}, {"a": 1}]|sort }}`, "[{'a': 1}, {'b': 1}]"},
	}
	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Errorf("render error for %q: %v", test.template, err)
		} else if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

func TestRoundNonFiniteWithNegativePrecision(t *testing.T) {
	tmpl, err := NewEnvironment().TemplateFromString(
		"{{ positive|round(-309) }}|{{ negative|round(-309) }}",
	)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	result, err := tmpl.Render(map[string]any{
		"positive": math.Inf(1),
		"negative": math.Inf(-1),
	})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != "inf|-inf" {
		t.Fatalf("unexpected result: %q", result)
	}

	tmpl, err = NewEnvironment().TemplateFromString("{{ value|round(-308) }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if _, err := tmpl.Render(map[string]any{"value": 1.7e308}); err == nil {
		t.Fatal("expected overflowing round to fail")
	}
}

func TestDefaultFilter(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		ctx      map[string]any
		expected string
	}{
		{"{{ x|default('fallback') }}", nil, "fallback"},
		{"{{ x|default('fallback') }}", map[string]any{"x": "value"}, "value"},
		{"{{ x|d('fallback') }}", nil, "fallback"},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(test.ctx)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

func TestTests(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		ctx      map[string]any
		expected string
	}{
		{"{{ x is defined }}", map[string]any{"x": 1}, "True"},
		{"{{ y is defined }}", map[string]any{"x": 1}, "False"},
		{"{{ x is undefined }}", map[string]any{"x": 1}, "False"},
		{"{{ y is undefined }}", map[string]any{"x": 1}, "True"},
		{"{{ none is none }}", nil, "True"},
		{"{{ 1 is none }}", nil, "False"},
		{"{{ 3 is odd }}", nil, "True"},
		{"{{ 4 is even }}", nil, "True"},
		{"{{ 10 is divisibleby(5) }}", nil, "True"},
		{"{{ 10 is divisibleby(3) }}", nil, "False"},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(test.ctx)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

func TestUpperAndLowerRejectNonStrings(t *testing.T) {
	tmpl, err := NewEnvironment().TemplateFromString(
		`{{ missing is upper }}|{{ 1 is upper }}|{{ missing is lower }}|{{ 1 is lower }}|{{ "FOO 1" is upper }}|{{ "foo 1" is lower }}|{{ "" is upper }}|{{ "Aǅ" is upper }}|{{ "aǅ" is lower }}`,
	)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != "False|False|False|False|True|True|False|False|False" {
		t.Fatalf("unexpected result: %q", result)
	}
}

func TestStringFiltersConvertNonStrings(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{`{{ true|upper }}`, `TRUE`},
		{`{{ none|lower }}`, `none`},
		{`{{ [1, "a"]|upper }}`, `[1, 'A']`},
		{`{{ {"A": "B"}|capitalize }}`, `{'a': 'b'}`},
		{`{{ {"a b": "c"}|title }}`, `{'a B': 'c'}`},
		{`{{ 1.5|replace(".", ",") }}`, `1,5`},
		{`{{ 12345|replace("3", "-") }}`, `12-45`},
		{`{{ "a1b1"|replace(1, "X") }}`, `aXbX`},
		{`{{ "a1b1"|replace("1", 2) }}`, `a2b2`},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

func TestStringFiltersRejectStrictUndefined(t *testing.T) {
	env := NewEnvironment()
	assertRender(t, env, `[{{ missing|upper }}|{{ missing|capitalize }}|{{ missing|replace("a", "b") }}]`, nil, "[||]")

	for _, behavior := range []UndefinedBehavior{UndefinedStrict, UndefinedSemiStrict} {
		env := NewEnvironment()
		env.SetUndefinedBehavior(behavior)
		for _, source := range []string{
			`{{ missing|upper }}`,
			`{{ missing|lower }}`,
			`{{ missing|capitalize }}`,
			`{{ missing|title }}`,
			`{{ missing|replace("a", "b") }}`,
			`{{ "a"|replace(missing, "b") }}`,
			`{{ "a"|replace("a", missing) }}`,
		} {
			assertRenderErrorKind(t, env, source, nil, ErrUndefinedVar)
		}
	}
}

func TestSliceAndContainsOnIterables(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{`{{ range(5)[:2] }}`, `[0, 1]`},
		{`{{ range(5)[::2] }}`, `[0, 2, 4]`},
		{`{{ range(2, 10, 3)[1:] }}`, `[5, 8]`},
		{`{{ ([1, 2, 3]|reverse)[:2] }}`, `[3, 2]`},
		{`{% for i in range(10)[2:5] %}{{ i }}{% endfor %}`, `234`},
		{`{{ range(5)[:2] is sequence }}`, `False`},
		{`{{ 3 in range(5) }}`, `True`},
		{`{{ 2 in range(1, 5, 2) }}`, `False`},
		{`{{ 2 in ([1, 2]|reverse) }}`, `True`},
		{`{{ 3 not in range(3) }}`, `True`},
		{`{{ none[:2] }}|{{ missing[:2] }}`, `[]|[]`},
		{`{{ [range(2), range(5)[3:]] }}`, `[[0, 1], [3, 4]]`},
		{`{{ range(5)[:2]|tojson }}`, `[0, 1]`},
		{`{{ range(2)|pprint }}`, "[\n    0,\n    1,\n]"},
		{`{{ range(5)[:2] == [0, 1] }}|{{ range(2) == range(2) }}|{{ range(2) == (0, 1) }}`, `True|True|False`},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

func TestConcatenateIterables(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{`{{ range(2) + [5] }}`, `[0, 1, 5]`},
		{`{{ [5] + range(2) }}`, `[5, 0, 1]`},
		{`{{ range(2) + range(1) }}`, `[0, 1, 0]`},
		{`{{ ([1, 2]|reverse) + [3] }}`, `[2, 1, 3]`},
		{`{{ (range(2) + [5]) is sequence }}|{{ (range(2) + [5])|length }}`, `False|3`},
		{`{% for i in range(2) + [5] %}{{ i }}{% endfor %}`, `015`},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}

	for _, source := range []string{`{{ range(2) + (1,) }}`, `{{ range(2) + "ab" }}`, `{{ range(2) + {"a": 1} }}`} {
		if _, err := renderString(env, source, nil); err == nil {
			t.Errorf("expected error for %q", source)
		}
	}
}

func TestNoneIsAnEmptyIterable(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{`{{ none|sort }}`, `[]`},
		{`{{ none|unique }}`, `[]`},
		{`{{ none|select }}`, `[]`},
		{`{{ none|reject }}`, `[]`},
		{`{{ none|map("upper") }}`, `[]`},
		{`{{ none|groupby("x") }}`, `[]`},
		{`{{ none|join(",") }}`, ``},
		{`{{ none|urlencode }}`, ``},
		{`{{ none is iterable }}`, `True`},
		{`{% for x in none|sort %}{{ x }}{% else %}empty{% endfor %}`, `empty`},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

func TestNumberTestsCoerceLikeRust(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{`{{ true is odd }}`, `True`},
		{`{{ false is even }}`, `True`},
		{`{{ true is even }}`, `False`},
		{`{{ 10 is divisibleby(true) }}`, `True`},
		{`{{ true is divisibleby(1) }}`, `True`},
		{`{{ 6.5 is divisibleby(0.5) }}`, `True`},
		{`{{ 7 is divisibleby(2.0) }}`, `False`},
		{`{{ "10" is divisibleby(5) }}`, `False`},
		{`{{ "10" is divisibleby(0) }}`, `False`},
		{`{{ 340282366920938463463374607431768211455 is divisibleby(5) }}`, `True`},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

// Like `%` and like in Rust and Jinja2, dividing a number by zero fails.
func TestDivisibleByZero(t *testing.T) {
	env := NewEnvironment()
	for _, src := range []string{
		`{{ 10 is divisibleby(0) }}`,
		`{{ 10 is divisibleby(0.0) }}`,
		`{{ 10 is divisibleby(false) }}`,
		`{{ 10.5 is divisibleby(0) }}`,
		`{{ 340282366920938463463374607431768211455 is divisibleby(0) }}`,
	} {
		tmpl, err := env.TemplateFromString(src)
		if err != nil {
			t.Fatalf("parse error for %q: %v", src, err)
		}
		result, err := tmpl.Render(nil)
		if err == nil {
			t.Errorf("%q: expected an error, got %q", src, result)
		} else if !strings.Contains(err.Error(), "invalid operation") {
			t.Errorf("%q: expected an invalid operation, got %v", src, err)
		}
	}
}

func TestTrimLikeRust(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{`{{ 5|trim|length }}`, `1`},
		{`{{ true|trim("T") }}`, `rue`},
		{`{{ 12345|trim("15") }}`, `234`},
		{"{{ \"\u00a0x\u2003\"|trim }}", `x`},
		{"{{ \"\vx\f\"|trim }}", `x`},
		{`{{ "  x  "|trim }}`, `x`},
		{`{{ "xxaxx"|trim("x") }}`, `a`},
		{`{{ "11x11"|trim(1) }}`, `x`},
		{`{{ "TxT"|trim(true) }}`, `x`},
		{`{{ "  x  "|trim(none) }}`, `x`},
		{`{{ "  x  "|trim(undefined) }}`, `x`},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

func TestUndefinedIsAnEmptyIterableInFilters(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{`{{ undefined|sort }}`, `[]`},
		{`{{ undefined|unique }}`, `[]`},
		{`{{ undefined|select }}`, `[]`},
		{`{{ undefined|map("upper") }}`, `[]`},
		{`{{ undefined|batch(2)|list }}`, `[]`},
		{`{{ undefined|groupby("x") }}`, `[]`},
		{`{{ undefined|selectattr("x") }}`, `[]`},
		{`{{ undefined|rejectattr("x") }}`, `[]`},
		{`{{ undefined|first is undefined }}`, `True`},
		{`{{ undefined|last is undefined }}`, `True`},
		{`{{ undefined|reverse|list }}`, `[]`},
		{`{{ undefined|length }}|{{ undefined|count }}`, `0|0`},
		{`{{ undefined|items|list }}`, `[]`},
		{`{{ undefined|join(",") }}`, ``},
		{`{{ none|batch(2)|list }}`, `[]`},
		{`{{ none|selectattr("x") }}`, `[]`},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}

	// Strict undefined behavior still rejects iterating an undefined value.
	strict := NewEnvironment()
	strict.SetUndefinedBehavior(UndefinedStrict)
	tmpl, err := strict.TemplateFromString(`{{ undefined|sort }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if _, err := tmpl.Render(nil); err == nil {
		t.Errorf("expected an error for undefined|sort with strict undefined behavior")
	}

	// Like in Rust and Jinja2, join and groupby reject undefined values with
	// strict undefined behavior too.
	for _, source := range []string{`{{ undefined|join }}`, `{{ undefined|groupby("x") }}`} {
		tmpl, err = strict.TemplateFromString(source)
		if err != nil {
			t.Fatalf("parse error: %v", err)
		}
		if _, err := tmpl.Render(nil); err == nil {
			t.Errorf("expected an error for %s with strict undefined behavior", source)
		}
	}
}

func TestBatchLikeRust(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{`{{ [1, 2, 3]|batch(2) }}`, `[[1, 2], [3]]`},
		{`{{ [1, 2, 3]|batch(2, 0) }}`, `[[1, 2], [3, 0]]`},
		{`{{ [1, 2, 3]|batch(2, none) }}`, `[[1, 2], [3]]`},
		{`{{ [1, 2, 3]|batch(true) }}`, `[[1], [2], [3]]`},
		{`{{ none|batch(2) }}`, `[]`},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}

	for _, source := range []string{
		`{{ 5|batch(2) }}`,
		`{{ [1, 2, 3]|batch(0) }}`,
		`{{ [1, 2, 3]|batch(-1) }}`,
		`{{ [1, 2, 3]|batch("2") }}`,
		`{{ [1, 2, 3]|batch() }}`,
		`{{ [1, 2, 3]|batch(2, 0, 1) }}`,
	} {
		tmpl, err := env.TemplateFromString(source)
		if err != nil {
			t.Fatalf("parse error for %q: %v", source, err)
		}
		if _, err := tmpl.Render(nil); err == nil {
			t.Errorf("expected an error for %q", source)
		}
	}
}

func TestFiltersRejectUnsupportedValuesLikeRust(t *testing.T) {
	env := NewEnvironment()

	mapObj := value.MakeObjectMap(func() iter.Seq[value.Value] {
		return func(yield func(value.Value) bool) {
			_ = yield(value.FromString("b")) && yield(value.FromString("a"))
		}
	}, func(key value.Value) value.Value {
		s, _ := key.AsString()
		return value.FromString(s + "!")
	})
	ctx := map[string]any{
		"obj":      mapObj,
		"big":      value.FromBigInt(new(big.Int).Neg(new(big.Int).Lsh(big.NewInt(1), 100))),
		"min_i128": value.FromBigInt(new(big.Int).Neg(new(big.Int).Lsh(big.NewInt(1), 127))),
	}

	tests := []struct {
		template string
		expected string
	}{
		{`{{ {"a": 1}|length }}`, `1`},
		{`{{ "abc"|count }}`, `3`},
		{`{{ {"b": 1, "a": 2}|first }}`, `b`},
		{`{{ ""|first is undefined }}`, `True`},
		{`{{ range(3)|first }}`, `0`},
		{`{{ "abc"|last }}`, `c`},
		{`{{ (1, 2)|last }}`, `2`},
		{`{{ range(3)|last }}`, `2`},
		{`{{ {"b": 1, "a": 2}|last }}`, `a`},
		{`{{ obj|last }}`, `a`},
		{`{{ obj|reverse|list }}`, `['a', 'b']`},
		{`{{ -2|abs }}`, `2`},
		{`{{ -2.0|abs }}`, `2.0`},
		{`{{ -0.0|abs }}`, `0.0`},
		{`{{ (-9223372036854775807 - 1)|abs }}`, `9223372036854775808`},
		{`{{ (-9223372036854775807 - 10)|abs }}`, `9223372036854775817`},
		{`{{ {"b": 1, "a": 2}|dictsort }}`, `[('a', 2), ('b', 1)]`},
		{`{{ {"b": 1, "a": 2}|items }}`, `[('b', 1), ('a', 2)]`},
		{`{{ obj|items }}`, `[('b', 'b!'), ('a', 'a!')]`},
		{`{{ obj|dictsort }}`, `[('a', 'a!'), ('b', 'b!')]`},
		{`{{ "a b"|split }}`, `['a', 'b']`},
		{`{{ "a b c"|split(none, 0) }}`, `['a b c']`},
		{`{{ "  a b c "|split(none, 0) }}`, `['a b c ']`},
		{"{{ \"a\u00a0b\"|split(none, 1) }}", `['a', 'b']`},
		{`{{ "aéz"|split("") }}`, `['', 'a', 'é', 'z', '']`},
		{`{{ "aéz"|split("", 0) }}`, `['aéz']`},
		{`{{ "aéz"|split("", 1) }}`, `['', 'aéz']`},
		{`{{ "aéz"|split("", 3) }}`, `['', 'a', 'é', 'z']`},
		{`{{ "aéz"|split("", 4) }}`, `['', 'a', 'é', 'z', '']`},
		{`{{ ""|split("") }}`, `['', '']`},
		{`{{ ""|split("", 0) }}`, `['']`},
		{`{{ "a\nb"|lines }}`, `['a', 'b']`},
		{`{{ {"a": 1}|attr("a") }}`, `1`},
		{`{{ [1, 2]|attr(0) }}`, `1`},
		{`{{ "abc"|attr(1) }}`, `b`},
		{`{{ [1, 2]|attr("0") is undefined }}`, `True`},
		{`{{ none|attr("x") is undefined }}`, `True`},
		{`{{ 5|attr("x") is undefined }}`, `True`},
		// groups are (grouper, list) sequences that also have attributes
		{`{% for g in [{"a": 1}]|groupby("a") %}{{ g|last }}|{{ g|attr("grouper") }}|{{ g["list"] }}|{{ g|attr(0) }}|{{ g is sequence }}|{{ g[:1] }}{% endfor %}`, `[{'a': 1}]|1|[{'a': 1}]|1|True|[1]`},
		// chains of mixed values are iterables
		{`{{ [1, 2]|chain([3], none)|last }}|{{ [1, 2]|chain([3], none) is iterable }}`, `3|True`},
		{`{{ [1]|chain("ab") }}|{{ {"a": 1}|chain([2])|string }}|{{ [1]|chain("ab")|list }}`, `<iterator>|<iterator>|[1, 'a', 'b']`},
		// namespaces are maps
		{`{% set ns = namespace(b=1, a=2) %}{{ ns|items }}|{{ ns|dictsort }}|{{ ns|length }}|{{ ns|first }}|{% for k in ns %}{{ k }}{% endfor %}`, `[('a', 2), ('b', 1)]|[('a', 2), ('b', 1)]|2|a|ab`},
		// big integers
		{`{{ big|abs }}|{{ big < 0 }}|{{ big == big }}|{{ (big|abs) > 1.5 }}`, `1267650600228229401496703205376|True|True|True`},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(ctx)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}

	for _, test := range []struct {
		template string
		message  string
	}{
		{`{{ 5|length }}`, "cannot calculate length of value of type number"},
		{`{{ none|count }}`, "cannot calculate length of value of type none"},
		{`{{ 5|first }}`, "cannot get first item from value"},
		{`{{ none|first }}`, "cannot get first item from value"},
		{`{{ true|last }}`, "cannot get last item from value"},
		{`{{ none|reverse }}`, "cannot reverse values of type none"},
		{`{{ 42|reverse }}`, "cannot reverse values of type number"},
		{`{{ true|reverse }}`, "cannot reverse values of type bool"},
		{`{{ true|abs }}`, "cannot get absolute value"},
		{`{{ none|abs }}`, "cannot get absolute value"},
		{`{{ undefined|abs }}`, "cannot get absolute value"},
		{`{{ "1"|abs }}`, "cannot get absolute value"},
		{`{{ 5|dictsort }}`, "cannot convert value into pair list"},
		{`{{ [1]|dictsort }}`, "cannot convert value into pair list"},
		{`{{ undefined|dictsort }}`, "cannot convert value into pair list"},
		{`{{ 5|items }}`, "cannot convert value into pairs"},
		{`{{ [1]|items }}`, "cannot convert value into pairs"},
		{`{{ none|items }}`, "cannot convert value into pairs"},
		{`{{ 5|lines }}`, "value is not a string"},
		{`{{ none|lines }}`, "value is not a string"},
		{`{{ 5|split }}`, "value is not a string"},
		{`{{ true|split }}`, "value is not a string"},
		{`{{ undefined|split }}`, "value is not a string"},
		{`{{ undefined|attr("x") }}`, "undefined value"},
		{`{{ {"a": 1}|attr }}`, "missing argument"},
		{`{{ {"a": 1}|attr("a", "b") }}`, "too many arguments"},
		{`{{ min_i128|abs }}`, "overflow on abs"},
	} {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		_, err = tmpl.Render(ctx)
		if err == nil {
			t.Errorf("expected an error for %q", test.template)
		} else if !strings.Contains(err.Error(), test.message) {
			t.Errorf("%q: expected error containing %q, got %v", test.template, test.message, err)
		}
	}
}

func TestSliceLikeRust(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{`{{ [1, 2, 3]|slice(2) }}`, `[[1, 2], [3]]`},
		{`{{ [1, 2, 3]|slice(2, 0) }}`, `[[1, 2], [3, 0]]`},
		{`{{ [1, 2, 3, 4]|slice(2, 0) }}`, `[[1, 2, 0], [3, 4, 0]]`},
		{`{{ []|slice(2, 0) }}`, `[[0], [0]]`},
		{`{{ [1, 2, 3]|slice(2, none) }}`, `[[1, 2], [3]]`},
		{`{{ [1, 2, 3]|slice(true) }}`, `[[1, 2, 3]]`},
		{`{{ undefined|slice(2) }}`, `[[], []]`},
		{`{{ none|slice(2) }}`, `[[], []]`},
		{`{{ none|slice(2, 0) }}`, `[[0], [0]]`},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}

	for _, source := range []string{
		`{{ [1, 2, 3]|slice(0) }}`,
		`{{ [1, 2, 3]|slice(-1) }}`,
		`{{ [1, 2, 3]|slice("2") }}`,
		`{{ [1, 2, 3]|slice() }}`,
		`{{ [1, 2, 3]|slice(2, 0, 1) }}`,
	} {
		tmpl, err := env.TemplateFromString(source)
		if err != nil {
			t.Fatalf("parse error for %q: %v", source, err)
		}
		if _, err := tmpl.Render(nil); err == nil {
			t.Errorf("expected an error for %q", source)
		}
	}

	// Strict undefined behavior still rejects slicing an undefined value,
	// but not a silent undefined value.
	strict := NewEnvironment()
	strict.SetUndefinedBehavior(UndefinedStrict)
	tmpl, err := strict.TemplateFromString(`{{ undefined|slice(2) }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if _, err := tmpl.Render(nil); err == nil {
		t.Errorf("expected an error for undefined|slice(2) with strict undefined behavior")
	}
	tmpl, err = strict.TemplateFromString(`{{ (42 if false)|slice(2) }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != "[[], []]" {
		t.Errorf("expected %q, got %q", "[[], []]", result)
	}
}

func TestSliceRejectsKeywordArguments(t *testing.T) {
	for _, behavior := range []UndefinedBehavior{UndefinedLenient, UndefinedStrict, UndefinedSemiStrict} {
		env := NewEnvironment()
		env.SetUndefinedBehavior(behavior)
		for _, source := range []string{
			`{{ [1, 2, 3]|slice(2, foo=1) }}`,
			`{{ [1, 2, 3]|slice(2, fill_with=0) }}`,
			`{{ [1, 2, 3]|slice(2, 0, foo=1) }}`,
			`{{ [1, 2, 3]|slice(count=2) }}`,
		} {
			assertRenderErrorKind(t, env, source, nil, ErrTooManyArguments)
		}
	}
}

func TestUndefinedIsASequence(t *testing.T) {
	tmpl, err := NewEnvironment().TemplateFromString(
		"{{ missing is iterable }}|{{ missing is sequence }}",
	)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != "True|True" {
		t.Fatalf("unexpected result: %q", result)
	}
}

func TestBooleansAreNumbers(t *testing.T) {
	tmpl, err := NewEnvironment().TemplateFromString(
		`{{ true is number }}|{{ [true, 1]|select("number")|list }}|{{ [true, true]|sum }}`,
	)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != "True|[True, 1]|2" {
		t.Fatalf("unexpected result: %q", result)
	}
}

func TestBooleansCompareLikeNumbers(t *testing.T) {
	tmpl, err := NewEnvironment().TemplateFromString(
		`{{ true < 1 }}|{{ 0 < true }}|{{ [3, true, 0]|sort }}|{{ [true, 1.0, 1]|unique }}|` +
			`{{ ["1", 1]|unique }}|{{ [[1], [true]]|unique }}`,
	)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != "False|True|[0, True, 3]|[True]|['1', 1]|[[1]]" {
		t.Fatalf("unexpected result: %q", result)
	}
}

func TestOperatorAliasTests(t *testing.T) {
	env := NewEnvironment()

	aliases := []string{
		"equalto",
		"==",
		"ne",
		"!=",
		"lessthan",
		"<",
		"le",
		"<=",
		"greaterthan",
		">",
		"ge",
		">=",
	}

	for _, alias := range aliases {
		tmpl, err := env.TemplateFromString("{{ '" + alias + "' is test }}")
		if err != nil {
			t.Fatalf("parse error for %q: %v", alias, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %q: %v", alias, err)
		}
		if result != "True" {
			t.Errorf("alias %q: expected \"True\", got %q", alias, result)
		}
	}
}

func TestInOperator(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		ctx      map[string]any
		expected string
	}{
		{"{{ 'a' in 'abc' }}", nil, "True"},
		{"{{ 'd' in 'abc' }}", nil, "False"},
		{"{{ 1 in [1,2,3] }}", nil, "True"},
		{"{{ 4 in [1,2,3] }}", nil, "False"},
		{"{{ 1 in 'a1' }}", nil, "True"},
		{"{{ 2.5 in 'x2.5' }}", nil, "True"},
		{"{{ none in 'None' }}", nil, "True"},
		{"{{ true in 'True' }}", nil, "True"},
		{"{{ [1] in '[1]' }}", nil, "True"},
		{"{{ 1 in 'abc'|safe }}", nil, "False"},
		{"{{ 1 not in 'a1' }}", nil, "False"},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(test.ctx)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

func TestAttributeAccess(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString("{{ user.name }} is {{ user.age }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{
		"user": map[string]any{
			"name": "Alice",
			"age":  30,
		},
	})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "Alice is 30" {
		t.Errorf("expected 'Alice is 30', got %q", result)
	}
}

func TestIndexAccess(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString("{{ items[0] }} {{ items[1] }} {{ items[-1] }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{
		"items": []string{"a", "b", "c"},
	})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "a b c" {
		t.Errorf("expected 'a b c', got %q", result)
	}
}

func TestRangeFunction(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{"{% for i in range(3) %}{{ i }}{% endfor %}", "012"},
		{"{% for i in range(1, 4) %}{{ i }}{% endfor %}", "123"},
		{"{% for i in range(0, 6, 2) %}{{ i }}{% endfor %}", "024"},
		{"{% for i in range(0, 0) %}{{ i }}{% else %}empty{% endfor %}", "empty"},
		{"{% if range(0, 0) %}truthy{% else %}falsy{% endif %}", "falsy"},
		{"{{ range(0, 0) is iterable }}", "True"},
		{"{{ range(0, 0)|list }}", "[]"},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

func TestSetStatement(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString("{% set x = 5 %}{{ x }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "5" {
		t.Errorf("expected '5', got %q", result)
	}
}

func TestWithBlock(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString("{% with x = 5, y = 10 %}{{ x + y }}{% endwith %}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "15" {
		t.Errorf("expected '15', got %q", result)
	}
}

func TestTernaryExpression(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString("{{ 'yes' if x else 'no' }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{"x": true})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != "yes" {
		t.Errorf("expected 'yes', got %q", result)
	}

	result, err = tmpl.Render(map[string]any{"x": false})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != "no" {
		t.Errorf("expected 'no', got %q", result)
	}
}

func TestHTMLEscaping(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromNamedString("test.html", "{{ content }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{"content": "<script>alert('xss')</script>"})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if !strings.Contains(result, "&lt;") {
		t.Errorf("expected HTML escaping, got %q", result)
	}
}

func TestSafeFilter(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromNamedString("test.html", "{{ content|safe }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{"content": "<b>bold</b>"})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "<b>bold</b>" {
		t.Errorf("expected '<b>bold</b>', got %q", result)
	}
}

func TestMacro(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString(`{% macro greet(name) %}Hello {{ name }}!{% endmacro %}{{ greet("World") }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "Hello World!" {
		t.Errorf("expected 'Hello World!', got %q", result)
	}
}

func TestMacroWithDefault(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString(`{% macro greet(name="Guest") %}Hello {{ name }}!{% endmacro %}{{ greet() }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "Hello Guest!" {
		t.Errorf("expected 'Hello Guest!', got %q", result)
	}
}

func TestInclude(t *testing.T) {
	env := NewEnvironment()
	err := env.AddTemplate("header.html", "Header: {{ title }}")
	if err != nil {
		t.Fatalf("add template error: %v", err)
	}

	tmpl, err := env.TemplateFromString(`{% include "header.html" %}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{"title": "Welcome"})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "Header: Welcome" {
		t.Errorf("expected 'Header: Welcome', got %q", result)
	}
}

func TestTuples(t *testing.T) {
	tmpl, err := NewEnvironment().TemplateFromString(`{{ () }}|{{ (1,) }}|{{ (1, 2) }}|{{ (1, 2)[1:] }}|{{ (1,) + (2,) }}|{{ (1,) * 2 }}|{{ (1,) == [1] }}`)
	if err != nil {
		t.Fatal(err)
	}
	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatal(err)
	}
	if expected := `()|(1,)|(1, 2)|(2,)|(1, 2)|(1, 1)|False`; result != expected {
		t.Fatalf("expected %q, got %q", expected, result)
	}
}

func TestSlicing(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		expected string
	}{
		{"{{ 'hello'[1:3] }}", "el"},
		{"{{ 'hello'[:3] }}", "hel"},
		{"{{ 'hello'[2:] }}", "llo"},
		{"{{ [1,2,3,4,5][1:4] }}", "[2, 3, 4]"},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

func TestDictLiteral(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString(`{{ {'a': 1, 'b': 2}.a }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "1" {
		t.Errorf("expected '1', got %q", result)
	}
}

func TestNestedForLoop(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString(`{% for row in rows %}{% for col in row %}{{ col }}{% endfor %},{% endfor %}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{
		"rows": [][]int{{1, 2}, {3, 4}},
	})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "12,34," {
		t.Errorf("expected '12,34,', got %q", result)
	}
}

func TestForLoopFilter(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString(`{% for x in items if x > 2 %}{{ x }}{% endfor %}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{
		"items": []int{1, 2, 3, 4, 5},
	})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "345" {
		t.Errorf("expected '345', got %q", result)
	}
}

// --- Template Inheritance Tests ---

func TestTemplateExtends(t *testing.T) {
	env := NewEnvironment()
	err := env.AddTemplate("base.html", `<html>{% block content %}default{% endblock %}</html>`)
	if err != nil {
		t.Fatalf("add template error: %v", err)
	}

	tmpl, err := env.TemplateFromString(`{% extends "base.html" %}{% block content %}Hello World{% endblock %}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "<html>Hello World</html>" {
		t.Errorf("expected '<html>Hello World</html>', got %q", result)
	}
}

func TestTemplateExtendsWithSuper(t *testing.T) {
	env := NewEnvironment()
	err := env.AddTemplate("base.html", `{% block content %}BASE{% endblock %}`)
	if err != nil {
		t.Fatalf("add template error: %v", err)
	}

	tmpl, err := env.TemplateFromString(`{% extends "base.html" %}{% block content %}{{ super() }}:CHILD{% endblock %}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "BASE:CHILD" {
		t.Errorf("expected 'BASE:CHILD', got %q", result)
	}
}

func TestTemplateExtendsMultipleLevels(t *testing.T) {
	env := NewEnvironment()
	err := env.AddTemplate("base.html", `[{% block content %}BASE{% endblock %}]`)
	if err != nil {
		t.Fatalf("add template error: %v", err)
	}
	err = env.AddTemplate("middle.html", `{% extends "base.html" %}{% block content %}MIDDLE{% endblock %}`)
	if err != nil {
		t.Fatalf("add template error: %v", err)
	}

	tmpl, err := env.TemplateFromString(`{% extends "middle.html" %}{% block content %}CHILD{% endblock %}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "[CHILD]" {
		t.Errorf("expected '[CHILD]', got %q", result)
	}
}

func TestTemplateExtendsWithVariable(t *testing.T) {
	env := NewEnvironment()
	err := env.AddTemplate("base.html", `Hello {% block name %}World{% endblock %}!`)
	if err != nil {
		t.Fatalf("add template error: %v", err)
	}

	tmpl, err := env.TemplateFromString(`{% extends "base.html" %}{% block name %}{{ name }}{% endblock %}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{"name": "Alice"})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "Hello Alice!" {
		t.Errorf("expected 'Hello Alice!', got %q", result)
	}
}

func TestRequiredBlockErrorsWithoutOverride(t *testing.T) {
	env := NewEnvironment()
	if err := env.AddTemplate("page.txt", `before[{% block body required %}{% endblock %}]after`); err != nil {
		t.Fatalf("add template error: %v", err)
	}
	if err := env.AddTemplate("issue.txt", `{% extends "page.txt" %}`); err != nil {
		t.Fatalf("add template error: %v", err)
	}

	for _, name := range []string{"page.txt", "issue.txt"} {
		tmpl, err := env.GetTemplate(name)
		if err != nil {
			t.Fatalf("get template error: %v", err)
		}
		_, err = tmpl.Render(nil)
		if err == nil || !strings.Contains(err.Error(), "Required block 'body' not found") {
			t.Fatalf("expected required block error for %s, got %v", name, err)
		}
	}
}

func TestRequiredBlockCanBeOverriddenAcrossInheritance(t *testing.T) {
	env := NewEnvironment()
	if err := env.AddTemplate("page.txt", `before[{% block body required %}{% endblock %}]after`); err != nil {
		t.Fatalf("add template error: %v", err)
	}
	if err := env.AddTemplate("issue.txt", `{% extends "page.txt" %}`); err != nil {
		t.Fatalf("add template error: %v", err)
	}
	if err := env.AddTemplate("bug_report.txt", `{% extends "issue.txt" %}{% block body %}Provide steps to demonstrate the bug.{% endblock %}`); err != nil {
		t.Fatalf("add template error: %v", err)
	}

	tmpl, err := env.GetTemplate("bug_report.txt")
	if err != nil {
		t.Fatalf("get template error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "before[Provide steps to demonstrate the bug.]after" {
		t.Fatalf("unexpected render result: %q", result)
	}
}

func TestIntermediateRequiredBlockCountsAsOverride(t *testing.T) {
	env := NewEnvironment()
	if err := env.AddTemplate("page.txt", `before[{% block body required %}{% endblock %}]after`); err != nil {
		t.Fatalf("add template error: %v", err)
	}
	if err := env.AddTemplate("issue.txt", `{% extends "page.txt" %}{% block body required %} {% endblock %}`); err != nil {
		t.Fatalf("add template error: %v", err)
	}
	if err := env.AddTemplate("bug_report.txt", `{% extends "issue.txt" %}`); err != nil {
		t.Fatalf("add template error: %v", err)
	}

	for _, name := range []string{"issue.txt", "bug_report.txt"} {
		tmpl, err := env.GetTemplate(name)
		if err != nil {
			t.Fatalf("get template error: %v", err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %s: %v", name, err)
		}
		if result != "before[ ]after" {
			t.Fatalf("unexpected render result for %s: %q", name, result)
		}
	}
}

func TestRequiredBlockValidation(t *testing.T) {
	env := NewEnvironment()

	if _, err := env.TemplateFromString(`{% block body required %}x{% endblock %}`); err == nil || !strings.Contains(err.Error(), "Required blocks can only contain comments or whitespace") {
		t.Fatalf("expected required block validation error, got %v", err)
	}

	if _, err := env.TemplateFromString(`{% block body scoped required %}{% endblock %}`); err != nil {
		t.Fatalf("expected scoped required to parse, got %v", err)
	}

	if _, err := env.TemplateFromString(`{% block body required scoped %}{% endblock %}`); err == nil {
		t.Fatalf("expected bad modifier order to fail")
	}
}

// --- Import Tests ---

func TestImport(t *testing.T) {
	env := NewEnvironment()
	err := env.AddTemplate("forms.html", `{% macro input(name) %}<input name="{{ name }}">{% endmacro %}`)
	if err != nil {
		t.Fatalf("add template error: %v", err)
	}

	tmpl, err := env.TemplateFromString(`{% import "forms.html" as forms %}{{ forms.input("test") }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != `<input name="test">` {
		t.Errorf("expected '<input name=\"test\">', got %q", result)
	}
}

func TestFromImport(t *testing.T) {
	env := NewEnvironment()
	err := env.AddTemplate("forms.html", `{% macro input(name) %}<input name="{{ name }}">{% endmacro %}{% macro button(text) %}<button>{{ text }}</button>{% endmacro %}`)
	if err != nil {
		t.Fatalf("add template error: %v", err)
	}

	tmpl, err := env.TemplateFromString(`{% from "forms.html" import input, button %}{{ input("test") }}{{ button("Click") }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != `<input name="test"><button>Click</button>` {
		t.Errorf("expected '<input name=\"test\"><button>Click</button>', got %q", result)
	}
}

func TestFromImportWithAlias(t *testing.T) {
	env := NewEnvironment()
	err := env.AddTemplate("forms.html", `{% macro input(name) %}<input name="{{ name }}">{% endmacro %}`)
	if err != nil {
		t.Fatalf("add template error: %v", err)
	}

	tmpl, err := env.TemplateFromString(`{% from "forms.html" import input as inp %}{{ inp("test") }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != `<input name="test">` {
		t.Errorf("expected '<input name=\"test\">', got %q", result)
	}
}

// --- Loop Recursion Tests ---

func TestLoopRecursion(t *testing.T) {
	env := NewEnvironment()
	// The recursive loop re-applies the loop body to nested children
	tmpl, err := env.TemplateFromString(`{% for item in items recursive %}{{ item.name }}{% if item.children %}({{ loop(item.children) }}){% endif %}{% endfor %}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{
		"items": []map[string]any{
			{"name": "A", "children": []map[string]any{
				{"name": "A1", "children": nil},
				{"name": "A2", "children": nil},
			}},
			{"name": "B", "children": nil},
		},
	})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "A(A1A2)B" {
		t.Errorf("expected 'A(A1A2)B', got %q", result)
	}
}

// --- Advanced Filters Tests ---

func TestTojsonFilter(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		ctx      map[string]any
		expected string
	}{
		{`{{ value|tojson }}`, map[string]any{"value": "hello"}, `"hello"`},
		{`{{ value|tojson }}`, map[string]any{"value": 42}, `42`},
		{`{{ value|tojson }}`, map[string]any{"value": []int{1, 2, 3}}, `[1, 2, 3]`},
		{`{{ value|tojson }}`, map[string]any{"value": map[string]any{"a": 1}}, `{"a": 1}`},
		{`{{ value|tojson }}`, map[string]any{"value": 1.0}, `1.0`},
		{`{{ value|tojson }}`, map[string]any{"value": []any{0.0, -2.0, 2.5, 3}}, `[0.0, -2.0, 2.5, 3]`},
		{`{{ value|tojson(indent=2) }}`, map[string]any{"value": map[string]any{"a": 100.0}}, "{\n  \"a\": 100.0\n}"},
		{`{{ value|tojson }}`, map[string]any{"value": 1e15}, `1000000000000000.0`},
		{`{{ value|tojson }}`, map[string]any{"value": 1.5e16}, `1.5e+16`},
		{`{{ value|tojson }}`, map[string]any{"value": 0.00001}, `0.00001`},
		{`{{ value|tojson }}`, map[string]any{"value": 2.5e-7}, `2.5e-7`},
		{`{{ value|tojson }}`, map[string]any{"value": math.Inf(1)}, `null`},
		{`{{ value|tojson }}`, map[string]any{"value": math.NaN()}, `null`},
		{`{{ value|tojson }}`, map[string]any{"value": math.Copysign(0, -1)}, `-0.0`},
		{`{{ 9223372036854775808|tojson }}`, nil, `9223372036854775808`},
		{`{{ -9223372036854775809|tojson }}`, nil, `-9223372036854775809`},
		{`{{ [170141183460469231731687303715884105727]|tojson }}`, nil, `[170141183460469231731687303715884105727]`},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(test.ctx)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

func TestUrlencodeFilter(t *testing.T) {
	env := NewEnvironment()

	tests := []struct {
		template string
		ctx      map[string]any
		expected string
	}{
		{`{{ value|urlencode }}`, map[string]any{"value": "hello world"}, `hello%20world`},
		{`{{ value|urlencode }}`, map[string]any{"value": "a=b&c=d"}, `a%3Db%26c%3Dd`},
	}

	for _, test := range tests {
		tmpl, err := env.TemplateFromString(test.template)
		if err != nil {
			t.Fatalf("parse error for %q: %v", test.template, err)
		}
		result, err := tmpl.Render(test.ctx)
		if err != nil {
			t.Fatalf("render error for %q: %v", test.template, err)
		}
		if result != test.expected {
			t.Errorf("%q: expected %q, got %q", test.template, test.expected, result)
		}
	}
}

// --- Callable Objects Tests ---

func TestCallableObject(t *testing.T) {
	env := NewEnvironment()

	// Add a cycler that actually works as a callable
	tmpl, err := env.TemplateFromString(`{% set c = cycler("odd", "even") %}{{ c.next() }} {{ c.next() }} {{ c.next() }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "odd even odd" {
		t.Errorf("expected 'odd even odd', got %q", result)
	}
}

func TestCyclerLikeJinja2(t *testing.T) {
	env := NewEnvironment()
	// the outputs of Jinja2 3.1.6, and of Rust
	for _, tc := range []struct{ tmpl, want string }{
		{`{% set c = cycler(1, 2, 3) %}{{ c.current }}{{ c.next() }}{{ c.current }}{{ c.next() }}{{ c.current }}`, "11223"},
		{`{% set c = cycler("a", "b") %}{{ c.next() }}{% do c.reset() %}{{ c.next() }}{{ c.current }}`, "aab"},
		{`{% set c = cycler("odd", "even") %}{{ c.next() }} {{ c.next() }} {{ c.next() }}`, "odd even odd"},
		{`{% set c = cycler("ab") %}{{ c.next() }}{{ c.next() }}`, "abab"},
		// unlike in Jinja2, a single list or iterable is taken as the values
		{`{% set c = cycler([1, 2]) %}{{ c.next() }}{{ c.next() }}{{ c.next() }}`, "121"},
		{`{% set c = cycler(range(2)) %}{{ c.next() }}{{ c.next() }}{{ c.next() }}`, "010"},
	} {
		tmpl, err := env.TemplateFromString(tc.tmpl)
		if err != nil {
			t.Fatalf("parse error: %v", err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %q: %v", tc.tmpl, err)
		}
		if result != tc.want {
			t.Errorf("%q: expected %q, got %q", tc.tmpl, tc.want, result)
		}
	}
	for _, tc := range []struct{ tmpl, want string }{
		{`{{ cycler() }}`, "at least one value required"},
		{`{{ cycler(1, 2).next(1) }}`, "too many arguments"},
		{`{{ cycler(1, 2).reset(1) }}`, "too many arguments"},
	} {
		tmpl, err := env.TemplateFromString(tc.tmpl)
		if err != nil {
			t.Fatalf("parse error: %v", err)
		}
		if _, err := tmpl.Render(nil); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: expected error %q, got %v", tc.tmpl, tc.want, err)
		}
	}
}

func TestJoinerCallable(t *testing.T) {
	env := NewEnvironment()

	tmpl, err := env.TemplateFromString(`{% set j = joiner(", ") %}{% for item in items %}{{ j() }}{{ item }}{% endfor %}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{
		"items": []string{"a", "b", "c"},
	})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "a, b, c" {
		t.Errorf("expected 'a, b, c', got %q", result)
	}
}

// --- Namespace Tests ---

func TestNamespace(t *testing.T) {
	env := NewEnvironment()

	tmpl, err := env.TemplateFromString(`{% set ns = namespace(count=0) %}{% for i in range(3) %}{% set ns.count = ns.count + 1 %}{% endfor %}{{ ns.count }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "3" {
		t.Errorf("expected '3', got %q", result)
	}
}

func TestRecursiveNamespaceRenderingErrors(t *testing.T) {
	env := NewEnvironment()
	env.SetDebug(true)

	cases := []string{
		`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = [ns] %}{{ ns }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = {'x': ns} %}{{ ns }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = (ns,) %}{{ ns }}`,
		`{% set a = namespace(n=1) %}{% set b = namespace(n=2) %}{% set a.b = b %}{% set b.a = a %}{{ a }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = [ns]|reverse %}{{ ns }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = [ns] * 2 %}{{ ns }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns|chain({'b': 2}) }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = [ns]|chain([1]) %}{{ ns }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = [ns] + [1] %}{{ ns }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = [ns]|groupby('a') %}{{ ns }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns|string }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns|pprint }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns|tojson }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns|escape }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns|upper }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns|urlencode }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ '%s'|format(ns) }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns ~ '' }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ [ns]|join }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns in 'abc' }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ 'abc' is containing(ns) }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ 'abc'|trim(ns) }}`,
		`{% set ns = namespace(a=1) %}{% set ns.me = [ns][:] %}{{ ns }}`,
	}

	for _, source := range cases {
		tmpl, err := env.TemplateFromString(source)
		if err != nil {
			t.Fatalf("parse error for %s: %v", source, err)
		}
		_, err = tmpl.Render(nil)
		if err == nil {
			t.Fatalf("expected error for %s, got nil", source)
		}
		if !strings.Contains(err.Error(), "recursive") {
			t.Errorf("expected recursive error for %s, got: %v", source, err)
		}
	}

	// HTML and JSON autoescaping paths.
	for _, name := range []string{"test.html", "test.json"} {
		tmpl, err := env.TemplateFromNamedString(name, `{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns }}`)
		if err != nil {
			t.Fatalf("parse error for %s: %v", name, err)
		}
		if _, err := tmpl.Render(nil); err == nil {
			t.Fatalf("expected error for %s, got nil", name)
		}
	}

	// With fuel enabled.
	fueled := NewEnvironment()
	fuel := uint64(1_000_000)
	fueled.SetFuel(&fuel)
	tmpl, err := fueled.TemplateFromString(`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if _, err := tmpl.Render(nil); err == nil {
		t.Fatal("expected error with fuel enabled, got nil")
	}

	// Deeply nested non-cyclic values fail cleanly at the depth limit.
	deepTmpl, err := env.TemplateFromString(`{% set ns = namespace(v=1) %}{% for i in range(200) %}{% set ns.v = [ns.v] %}{% endfor %}{{ ns }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	_, err = deepTmpl.Render(nil)
	if err == nil || !strings.Contains(err.Error(), "recursion limit exceeded") {
		t.Fatalf("expected recursion limit error, got: %v", err)
	}
}

func TestRecursiveNamespaceNonRenderingOperations(t *testing.T) {
	env := NewEnvironment()

	cases := []struct {
		source string
		want   string
	}{
		{`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns.me.a }}`, "1"},
		{`{% set ns = namespace(a=1) %}{% set pair = [ns, ns] %}{{ pair }}`, "[{'a': 1}, {'a': 1}]"},
		{`{% set ns = namespace(a=1) %}{% set pair = [ns, ns] %}{{ pair|tojson }}`, `[{"a": 1}, {"a": 1}]`},
		{`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns == ns }}`, "True"},
		{`{% set a = namespace(x=1) %}{% set a.me = a %}{% set b = namespace(x=1) %}{% set b.me = b %}{{ a == b }}`, "True"},
		{`{% set a = namespace(x=1) %}{% set a.me = a %}{% set b = namespace(x=2) %}{% set b.me = b %}{{ a == b }}|{{ a < b }}`, "False|True"},
		{`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ {ns: 1}|length }}`, "1"},
		{`{% set a = namespace(x=1) %}{% set a.me = {a: 1} %}{% set b = namespace(x=1) %}{% set b.me = {b: 1} %}{{ a == b }}|{{ {a: 1, b: 2}|length }}`, "True|1"},
		{`{% set a = namespace(x=1) %}{% set b = namespace(x=2) %}{% set a.me = {a: 1, b: 2} %}{% set b.me = {a: 1, b: 2} %}{{ a < b }}|{{ [b, a]|sort|length }}|{{ [a, b]|unique|length }}`, "True|2|2"},
	}

	for _, tc := range cases {
		tmpl, err := env.TemplateFromString(tc.source)
		if err != nil {
			t.Fatalf("parse error for %s: %v", tc.source, err)
		}
		got, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %s: %v", tc.source, err)
		}
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.source, got, tc.want)
		}
	}

	dbgTmpl, err := env.TemplateFromString(`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ debug(ns) }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	dbgOut, err := dbgTmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if !strings.Contains(dbgOut, "{...}") {
		t.Errorf("expected debug output to contain {...}, got %q", dbgOut)
	}

	stateDbgTmpl, err := env.TemplateFromString(`{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ debug() }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	stateDbgOut, err := stateDbgTmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if !strings.Contains(stateDbgOut, "{...}") {
		t.Errorf("expected debug() output to contain {...}, got %q", stateDbgOut)
	}

	stateTmpl, err := env.TemplateFromString(`{% set ns = namespace(a=1) %}{% set ns.me = ns %}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	state, err := stateTmpl.EvalToState(nil)
	if err != nil {
		t.Fatalf("eval error: %v", err)
	}
	ns := state.Lookup("ns")
	if got := ns.String(); got != "{'a': 1, 'me': {...}}" {
		t.Errorf("ns.String() = %q, want %q", got, "{'a': 1, 'me': {...}}")
	}
	if got := ns.Repr(); got != "{'a': 1, 'me': {...}}" {
		t.Errorf("ns.Repr() = %q, want %q", got, "{'a': 1, 'me': {...}}")
	}
	if _, err := ns.TryString(); err == nil {
		t.Error("expected ns.TryString() to fail on cyclic namespace")
	}

	// Custom MapGetter + ObjectReprMap objects with custom String() keep their String().
	custom := value.FromObject(&customMapStringer{data: map[string]value.Value{"a": value.FromInt(1)}})
	if got, err := custom.TryString(); err != nil || got != "custom-map-string" {
		t.Errorf("custom.TryString() = (%q, %v), want (%q, nil)", got, err, "custom-map-string")
	}

	// Non-comparable concrete Object types must not panic during identity checks.
	nc1 := value.FromObject(nonComparableMapObj{data: map[string]value.Value{"a": value.FromInt(1)}})
	nc2 := value.FromObject(nonComparableMapObj{data: map[string]value.Value{"a": value.FromInt(1)}})
	if !nc1.Equal(nc2) {
		t.Error("expected equal non-comparable objects to compare equal")
	}
}

type customMapStringer struct {
	data map[string]value.Value
}

func (c *customMapStringer) GetAttr(name string) value.Value { return c.data[name] }
func (c *customMapStringer) ObjectRepr() value.ObjectRepr    { return value.ObjectReprMap }
func (c *customMapStringer) Map() map[string]value.Value     { return c.data }
func (c *customMapStringer) String() string                  { return "custom-map-string" }

type nonComparableMapObj struct {
	data map[string]value.Value
}

func (n nonComparableMapObj) GetAttr(name string) value.Value { return n.data[name] }
func (n nonComparableMapObj) ObjectRepr() value.ObjectRepr    { return value.ObjectReprMap }
func (n nonComparableMapObj) Map() map[string]value.Value     { return n.data }

// --- Context Tests ---

func TestRenderCtx(t *testing.T) {
	env := NewEnvironment()

	// Add a function that accesses the context
	type ctxKey string
	env.AddFunction("get_value", func(state *State, args []Value, kwargs map[string]Value) (Value, error) {
		ctx := state.Context()
		if v, ok := ctx.Value(ctxKey("test")).(string); ok {
			return value.FromString(v), nil
		}
		return value.FromString("not found"), nil
	})

	tmpl, err := env.TemplateFromString(`{{ get_value() }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	// Test with context value
	ctx := context.WithValue(context.Background(), ctxKey("test"), "hello from context")
	result, err := tmpl.RenderCtx(ctx, nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "hello from context" {
		t.Errorf("expected 'hello from context', got %q", result)
	}

	// Test without context value (using Render)
	result2, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result2 != "not found" {
		t.Errorf("expected 'not found', got %q", result2)
	}
}

func TestStateAccessors(t *testing.T) {
	env := NewEnvironment()

	var capturedState *State
	env.AddFunction("capture_state", func(state *State, args []Value, kwargs map[string]Value) (Value, error) {
		capturedState = state
		return value.FromString("ok"), nil
	})

	tmpl, err := env.TemplateFromNamedString("test.html", `{{ capture_state() }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	ctx := context.Background()
	_, err = tmpl.RenderCtx(ctx, nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	// Test State accessors
	if capturedState.Name() != "test.html" {
		t.Errorf("expected template name 'test.html', got %q", capturedState.Name())
	}

	if capturedState.Env() != env {
		t.Error("State.Env() should return the environment")
	}

	if capturedState.Context() != ctx {
		t.Error("State.Context() should return the context")
	}

	if capturedState.AutoEscape() != AutoEscapeHTML {
		t.Error("State.AutoEscape() should be HTML for .html files")
	}
}

// --- One-Shot Iterator Tests ---

func TestOneShotIterator(t *testing.T) {
	env := NewEnvironment()

	// Create a one-shot iterator
	iter := value.MakeOneShotIterator(func(yield func(value.Value) bool) {
		for i := 0; i < 5; i++ {
			if !yield(value.FromInt(int64(i))) {
				return
			}
		}
	})

	env.AddGlobal("one_shot", iter)

	// Test that it can be iterated
	tmpl, err := env.TemplateFromString(`{% for item in one_shot %}[{{ item }}]{% endfor %}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	expected := "[0][1][2][3][4]"
	if result != expected {
		t.Errorf("expected %q, got %q", expected, result)
	}

	// Test that loop.length is unknown (uses default)
	iter2 := value.MakeOneShotIterator(func(yield func(value.Value) bool) {
		for i := 0; i < 3; i++ {
			if !yield(value.FromInt(int64(i))) {
				return
			}
		}
	})

	env2 := NewEnvironment()
	env2.AddGlobal("one_shot", iter2)

	tmpl2, err := env2.TemplateFromString(`{% for item in one_shot %}- {{ item }}: {{ loop.length|default("?") }}
{% endfor %}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result2, err := tmpl2.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	expected2 := `- 0: ?
- 1: ?
- 2: ?
`
	if result2 != expected2 {
		t.Errorf("expected %q, got %q", expected2, result2)
	}
}

func TestOneShotIteratorPartialConsumption(t *testing.T) {
	env := NewEnvironment()

	// Create a one-shot iterator - must create fresh for each test
	makeIter := func() value.Value {
		return value.MakeOneShotIterator(func(yield func(value.Value) bool) {
			for i := 0; i < 5; i++ {
				if !yield(value.FromInt(int64(i))) {
					return
				}
			}
		})
	}

	// Test partial consumption with break, then continue
	env.AddGlobal("one_shot", makeIter())

	tmpl, err := env.TemplateFromString(
		`{% for item in one_shot %}{{ item }}{% if item == 1 %}{% break %}{% endif %}{% endfor %}` +
			`|{% for item in one_shot %}{{ item }}{% endfor %}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	// First loop: 0, 1 (then break)
	// Second loop: 2, 3, 4 (remaining items)
	expected := "01|234"
	if result != expected {
		t.Errorf("expected %q, got %q", expected, result)
	}
}

func TestOneShotIteratorConsumed(t *testing.T) {
	env := NewEnvironment()

	// Create a one-shot iterator
	iter := value.MakeOneShotIterator(func(yield func(value.Value) bool) {
		for i := 0; i < 3; i++ {
			if !yield(value.FromInt(int64(i))) {
				return
			}
		}
	})

	env.AddGlobal("one_shot", iter)

	// Test that second iteration yields nothing after full consumption
	tmpl, err := env.TemplateFromString(
		`{% for item in one_shot %}{{ item }}{% endfor %}` +
			`|{% for item in one_shot %}{{ item }}{% endfor %}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	// First loop: 0, 1, 2
	// Second loop: nothing (consumed)
	expected := "012|"
	if result != expected {
		t.Errorf("expected %q, got %q", expected, result)
	}
}

func TestOneShotIteratorString(t *testing.T) {
	env := NewEnvironment()

	iter := value.MakeOneShotIterator(func(yield func(value.Value) bool) {
		yield(value.FromInt(1))
	})

	env.AddGlobal("one_shot", iter)

	tmpl, err := env.TemplateFromString(`{{ one_shot }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "<iterator>" {
		t.Errorf("expected '<iterator>', got %q", result)
	}
}

func TestTitleFilterWordBoundaries(t *testing.T) {
	// Word boundaries follow Jinja2: whitespace and one of - ( { [ <
	cases := []struct{ input, expected string }{
		{"hello world", "Hello World"},
		{"don't stop believing", "Don't Stop Believing"},
		{"foo_bar.baz", "Foo_bar.baz"},
		{"the bIrd, is The:word", "The Bird, Is The:word"},
		{"foo (bar) [baz] {qux} <quux>", "Foo (Bar) [Baz] {Qux} <Quux>"},
		{"foo-bar", "Foo-Bar"},
	}
	for _, c := range cases {
		tmpl, err := NewEnvironment().TemplateFromString(`{{ x|title }}`)
		if err != nil {
			t.Fatal(err)
		}
		result, err := tmpl.Render(map[string]any{"x": c.input})
		if err != nil {
			t.Fatal(err)
		}
		if result != c.expected {
			t.Errorf("title(%q) = %q, want %q", c.input, result, c.expected)
		}
	}
}
