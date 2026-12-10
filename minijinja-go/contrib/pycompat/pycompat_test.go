package pycompat

import (
	"errors"
	"iter"
	"testing"

	minijinja "github.com/mitsuhiko/minijinja/minijinja-go/v3"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/value"
)

func render(t *testing.T, env *minijinja.Environment, source string, context any) (string, error) {
	t.Helper()
	tmpl, err := env.TemplateFromString(source)
	if err != nil {
		return "", err
	}
	return tmpl.Render(context)
}

func environment() *minijinja.Environment {
	env := minijinja.NewEnvironment()
	env.SetUnknownMethodCallback(UnknownMethodCallback)
	return env
}

func TestOptIn(t *testing.T) {
	env := minijinja.NewEnvironment()
	if _, err := render(t, env, `{{ 'foo'.upper() }}`, nil); err == nil {
		t.Fatal("method unexpectedly enabled")
	}
	env.SetUnknownMethodCallback(UnknownMethodCallback)
	if got, err := render(t, env, `{{ 'foo'.upper() }}`, nil); err != nil || got != "FOO" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := render(t, env, `{{ 'foo'.unknown() }}`, nil); err == nil {
		t.Fatal("unknown method unexpectedly succeeded")
	}
}

func TestStringMethods(t *testing.T) {
	tests := []struct{ expr, want string }{
		{`'foo'.upper()`, "FOO"}, {`'FoO'.lower()`, "foo"}, {`'ß'.upper()`, "SS"},
		{`' foo '.strip()`, "foo"}, {`'!foo?!!!'.strip('!?')`, "foo"},
		{`'!!!foo?!!!'.rstrip('!?')`, "!!!foo"}, {`'!!!foo?!!!'.lstrip('!?')`, "foo?!!!"},
		{`'foobar'.islower()`, "True"}, {`'FOOBAR'.isupper()`, "True"},
		{`'42'.islower()`, "False"}, {`'42'.isupper()`, "False"}, {`''.isspace()`, "False"},
		{`' \n'.isspace()`, "True"}, {`'abc'.isalpha()`, "True"}, {`'abc123'.isalnum()`, "True"},
		{`'123'.isdigit()`, "True"}, {`'Ⅻ'.isnumeric()`, "True"}, {`'abc%@#'.isascii()`, "True"},
		{`'ёж'.isascii()`, "False"}, {`'foobar'.replace('o', 'x')`, "fxxbar"},
		{`'foobar'.replace('o', 'x', 1)`, "fxobar"}, {`'abc'.replace('', '-', 2)`, "-a-bc"},
		{`'foo bar'.title()`, "Foo Bar"}, {`'foo bar'.capitalize()`, "Foo bar"},
		{`'foo barooo'.count('oo')`, "2"}, {`'abc'.count('')`, "4"},
		{`'foo barooo'.find('oo')`, "1"}, {`'foo barooo'.rfind('oo')`, "8"},
		{`'über über'.find('er')`, "2"}, {`'über über'.rfind('ü')`, "5"},
		{`'not found'.find('x')`, "-1"}, {`'foobarbaz'.startswith(('foo', 'bar'))`, "True"},
		{`'foobarbaz'.endswith(('baz', 'bar'))`, "True"}, {`'bar'.startswith(('foo', 'baz'))`, "False"},
		{`'|'.join([1, 2, 3])`, "1|2|3"}, {`','.join(none)`, ""},
		{`'a b c'.split() == ['a', 'b', 'c']`, "True"},
		{`'a  b  c'.split(none, 1) == ['a', 'b  c']`, "True"},
		{`'abcbd'.split('b', 1) == ['a', 'cbd']`, "True"},
		{`'ab'.split('') == ['', 'a', 'b', '']`, "True"},
		{`'ab'.split('', 1) == ['', 'ab']`, "True"},
		{`'a\nb\r\nc'.splitlines() == ['a', 'b', 'c']`, "True"},
		{`'a\nb\r\nc'.splitlines(true) == ['a\n', 'b\r\n', 'c']`, "True"},
		{`'a\x0bb\x0cc\x1cd\x85e'.splitlines() == ['a','b','c','d','e']`, "True"},
		{`'\n\r\n'.splitlines() == ['', '']`, "True"},
		{`''.splitlines() == []`, "True"},
	}
	for _, tt := range tests {
		t.Run(tt.expr, func(t *testing.T) {
			got, err := render(t, environment(), "{{ "+tt.expr+" }}", nil)
			if err != nil || got != tt.want {
				t.Fatalf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestMapAndSequenceMethods(t *testing.T) {
	for _, expr := range []string{
		`{'x': 42}.keys()|list == ['x']`, `{'x': 42}.values()|list == [42]`,
		`{'x': 42}.items()|list == [('x', 42)]`, `{'x': 42}.get('x') == 42`,
		`{'x': 42}.get('y') is none`, `{'x': 42}.get('y', 47) == 47`,
		`{'items': 'FIELD', 'x': 42}.items()|list == [('items', 'FIELD'), ('x', 42)]`,
		`[1, 2, 2, 3].count(2) == 2`,
		`{'x': 42}.keys() is not sequence`,
		`{'x': 42}.keys()[0] == 'x'`,
	} {
		t.Run(expr, func(t *testing.T) {
			got, err := render(t, environment(), "{{ "+expr+" }}", nil)
			if err != nil || got != "True" {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}

func TestMethodErrors(t *testing.T) {
	for _, expr := range []string{
		`'abc'.upper(1)`, `'abc'.split(1, 2)`, `'abc'.startswith(1)`,
		`'abc'.replace('a')`, `'abc'.replace('a', 'b', 999999999999)`,
		`{'x': 42}.get()`, `[1].count()`, `'abc'.missing()`,
	} {
		t.Run(expr, func(t *testing.T) {
			if got, err := render(t, environment(), "{{ "+expr+" }}", nil); err == nil {
				t.Fatalf("got %q, want error", got)
			}
		})
	}
}

func TestMethodSafety(t *testing.T) {
	env := environment()
	env.SetAutoEscapeFunc(func(string) minijinja.AutoEscape { return minijinja.AutoEscapeHTML })
	for _, tt := range []struct{ src, want string }{
		{`{{ (x|safe).upper() }}`, `&lt;B&gt;`},
		{`{{ (x|safe).capitalize() }}`, `<b>`},
		{`{{ (x|safe).split(' ')[0] }}`, `<b>`},
	} {
		got, err := render(t, env, tt.src, map[string]any{"x": "<b>"})
		if err != nil || got != tt.want {
			t.Errorf("%s: got %q, %v; want %q", tt.src, got, err, tt.want)
		}
	}
}

func TestMethodsRespectFuel(t *testing.T) {
	env := environment()
	amount := uint64(10000)
	env.SetFuel(&amount)
	for _, source := range []string{
		`{{ ('a' * 1000).replace('a', 'b' * 1000) }}`,
		`{{ ('x' * 100).join(range(10000)) }}`,
	} {
		_, err := render(t, env, source, nil)
		var te *minijinja.Error
		if !errors.As(err, &te) || te.Kind != minijinja.ErrOutOfFuel {
			t.Errorf("%s: want out of fuel, got %v", source, err)
		}
	}
	if got, err := render(t, env, `{{ 'abc'.replace('b', 'xx') }}`, nil); err != nil || got != "axxc" {
		t.Fatalf("got %q, %v", got, err)
	}
}

// endlessPrefixes checks that prefix matching can stop an unbounded host iterator.
type endlessPrefixes struct{ prefix string }

func (e endlessPrefixes) GetAttr(string) value.Value   { return value.Undefined() }
func (e endlessPrefixes) ObjectRepr() value.ObjectRepr { return value.ObjectReprIterable }
func (e endlessPrefixes) Iterate() iter.Seq[value.Value] {
	return func(yield func(value.Value) bool) {
		for yield(value.FromString(e.prefix)) {
		}
	}
}

func TestPrefixStopsIterating(t *testing.T) {
	env := environment()
	amount := uint64(100)
	env.SetFuel(&amount)
	got, err := render(t, env, `{{ 'hello'.startswith(prefixes) }}`, map[string]any{"prefixes": value.FromObject(endlessPrefixes{prefix: "h"})})
	if err != nil || got != "True" {
		t.Fatalf("got %q, %v; want True", got, err)
	}
	_, err = render(t, env, `{{ 'hello'.startswith(prefixes) }}`, map[string]any{"prefixes": value.FromObject(endlessPrefixes{prefix: "z"})})
	var te *minijinja.Error
	if !errors.As(err, &te) || te.Kind != minijinja.ErrOutOfFuel {
		t.Fatalf("want out of fuel, got %v", err)
	}
}

func TestKeywordArgumentErrors(t *testing.T) {
	for _, tt := range []struct {
		expr string
		kind minijinja.ErrorKind
	}{
		{`'abc'.split(sep='b')`, minijinja.ErrInvalidOperation},
		{`'abc'.replace(old='a', new='b')`, minijinja.ErrInvalidOperation},
		{`'abc'.split('a', maxsplit=1)`, minijinja.ErrInvalidOperation},
		{`'abc'.upper(foo=1)`, minijinja.ErrTooManyArguments},
		{`{'x':1}.get(key='x')`, minijinja.ErrTooManyArguments},
		{`'abc'.startswith(prefix='a')`, minijinja.ErrTooManyArguments},
	} {
		t.Run(tt.expr, func(t *testing.T) {
			_, err := render(t, environment(), "{{ "+tt.expr+" }}", nil)
			var te *minijinja.Error
			if !errors.As(err, &te) || te.Kind != tt.kind {
				t.Fatalf("got %v; want %v", err, tt.kind)
			}
		})
	}
}
