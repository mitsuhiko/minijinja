package minijinja

import (
	"math"
	"strings"
	"testing"

	"github.com/mitsuhiko/minijinja/minijinja-go/v3/value"
)

func TestFormatFilter(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString(`{{ "%s, %s!"|format(greeting, name) }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{
		"greeting": "Hello",
		"name":     "World",
	})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != "Hello, World!" {
		t.Errorf("expected 'Hello, World!', got %q", result)
	}

	tmplMap, err := env.TemplateFromString(`{{ "%(greet)s, %(name)s!"|format(data) }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err = tmplMap.Render(map[string]any{
		"data": map[string]any{
			"greet": "Hello",
			"name":  "World",
		},
	})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != "Hello, World!" {
		t.Errorf("expected 'Hello, World!', got %q", result)
	}
}

func TestFormatFilterLargePrecision(t *testing.T) {
	tmpl, err := NewEnvironment().TemplateFromString(`{{ "%.65536f"|format(1.0) }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if len(result) != 65538 || !strings.HasPrefix(result, "1.000") || !strings.HasSuffix(result, "00000") {
		t.Fatalf("unexpected formatted result of length %d", len(result))
	}
}

func TestFormatFilterFloatConversions(t *testing.T) {
	ctx := map[string]any{"inf": math.Inf(1), "nan": math.NaN()}
	tests := []struct {
		template string
		expected string
	}{
		{`{{ "%g"|format(123456789) }}`, "1.23457e+08"},
		{`{{ "%G"|format(0.000012345) }}`, "1.2345E-05"},
		{`{{ "%g"|format(12345.678) }}`, "12345.7"},
		{`{{ "%+g"|format(100000) }}`, "+100000"},
		{`{{ "%#g"|format(1) }}`, "1.00000"},
		{`{{ "%g"|format(1e16) }}`, "1e+16"},
		{`{{ "%f|%e|%g"|format(inf, -inf, nan) }}`, "inf|-inf|nan"},
		{`{{ "%F|%E|%G"|format(inf, -inf, nan) }}`, "INF|-INF|NAN"},
		{`{{ "%8.2f|%-8g|%+e|% f"|format(inf, -inf, inf, nan) }}`, "     inf|-inf    |+inf| nan"},
		{`{{ "%08.2f"|format(-inf) }}`, "-0000inf"},
		{`{{ "%.2f|%e|%g"|format(true, false, true) }}`, "1.00|0.000000e+00|1"},
		{`{{ "%.g|%.f|%#.e|%.s|%.d"|format(123456789, 1.5, 1.5, "abc", 7) }}`, "1e+08|2|2.e+00||7"},
	}
	env := NewEnvironment()
	for _, tt := range tests {
		tmpl, err := env.TemplateFromString(tt.template)
		if err != nil {
			t.Fatalf("parse error for %s: %v", tt.template, err)
		}
		result, err := tmpl.Render(ctx)
		if err != nil {
			t.Fatalf("render error for %s: %v", tt.template, err)
		}
		if result != tt.expected {
			t.Errorf("%s: expected %q, got %q", tt.template, tt.expected, result)
		}
	}
}

func TestFormatFilterDynamicWidthAndPrecision(t *testing.T) {
	tests := []struct {
		template string
		expected string
	}{
		{`{{ "%*d"|format(5, 42) }}`, "   42"},
		{`{{ "%*d"|format(-5, 42) }}`, "42   "},
		{`{{ "%0*d"|format(5, 42) }}`, "00042"},
		{`{{ "%0*d"|format(-5, 42) }}`, "42   "},
		{`{{ "%+0*d"|format(-5, 42) }}`, "+42  "},
		{`{{ "%0*d"|format(0, 42) }}`, "42"},
		{`{{ "%*ld"|format(5, 42) }}`, "   42"},
		{`{{ "%*.*Lf"|format(8, 2, 3.14159) }}`, "    3.14"},
		{`{{ "%*d"|format(5, 42, 99) }}`, "   42"},
		{`{{ "%*s"|format(5, "hi") }}`, "   hi"},
		{`{{ "%*s"|format(-5, "hi") }}`, "hi   "},
		{`{{ "%*c"|format(-4, "a") }}`, "a   "},
		{`{{ "%.*f"|format(2, 3.14159) }}`, "3.14"},
		{`{{ "%.*f"|format(-2, 3.7) }}`, "4"},
		{`{{ "%.*s"|format(3, "abcdef") }}`, "abc"},
		{`{{ "%.*s"|format(-2, "abcdef") }}`, ""},
		{`{{ "%.*d"|format(4, 42) }}`, "0042"},
		{`{{ "%.*d"|format(-2, 42) }}`, "42"},
		{`{{ "%*.*f"|format(8, 2, 3.14159) }}`, "    3.14"},
		{`{{ "%*.*f"|format(-8, 2, 3.14159) }}`, "3.14    "},
		{`{{ "%*.*s"|format(-5, -2, "abcdef") }}`, "     "},
		{`{{ "%*d"|format(true, 42) }}`, "42"},
		{`{{ "%*d"|format(false, 42) }}`, "42"},
	}
	env := NewEnvironment()
	for _, tt := range tests {
		tmpl, err := env.TemplateFromString(tt.template)
		if err != nil {
			t.Fatalf("parse error for %s: %v", tt.template, err)
		}
		result, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render error for %s: %v", tt.template, err)
		}
		if result != tt.expected {
			t.Errorf("%s: expected %q, got %q", tt.template, tt.expected, result)
		}
	}

	errCases := []struct {
		template string
		wantErr  string
	}{
		{`{{ "%*d"|format("5", 42) }}`, "* wants int"},
		{`{{ "%.*f"|format(2.5, 3.14) }}`, "* wants int"},
		{`{{ "%*d"|format(42) }}`, "missing an argument"},
		{`{{ "%(k)*d"|format({"k": 42}) }}`, "* wants int"},
		{`{{ "%(k)*d"|format(5, {"k": 42}) }}`, "format argument must be a mapping"},
		{`{{ "%*%"|format(5, 6) }}`, "invalid format verb '%'"},
		{`{{ "%*%"|format(5) }}`, "invalid format verb '%'"},
		{`{{ "%*%"|format() }}`, "invalid format verb '%'"},
		{`{{ "%*5d"|format(1, 2) }}`, "invalid format verb '5'"},
		{`{{ "%*d"|format(5000000000, 42) }}`, "too large"},
		{`{{ "%*d"|format(-5000000000, 42) }}`, "too large"},
		{`{{ "%*d"|format(1e20|int, 42) }}`, "too large"},
	}
	for _, tt := range errCases {
		tmpl, err := env.TemplateFromString(tt.template)
		if err != nil {
			t.Fatalf("parse error for %s: %v", tt.template, err)
		}
		if _, err := tmpl.Render(nil); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
			t.Errorf("%s: expected error containing %q, got %v", tt.template, tt.wantErr, err)
		}
	}

	for _, behavior := range []UndefinedBehavior{UndefinedLenient, UndefinedChainable, UndefinedSemiStrict, UndefinedStrict} {
		e := NewEnvironment()
		e.SetUndefinedBehavior(behavior)
		for _, expr := range []string{`{{ "%*d"|format(undef, 42) }}`, `{{ "%.*f"|format(undef, 3.14) }}`} {
			tmpl, err := e.TemplateFromString(expr)
			if err != nil {
				t.Fatalf("parse error: %v", err)
			}
			_, err = tmpl.Render(nil)
			if err == nil || !strings.Contains(err.Error(), "* wants int") {
				t.Errorf("%s (%v): expected error, got %v", expr, behavior, err)
			}
		}
	}
}

func TestOperatorAliases(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString(`{{ [1,2,3]|select("==", 2)|join(",") }}|{{ [1,2,3]|select("!=", 2)|join(",") }}|{{ [1,2,3]|select("lessthan", 3)|join(",") }}|{{ [1,2,3]|select("greaterthan", 1)|join(",") }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	expected := "2|1,3|1,2|2,3"
	if result != expected {
		t.Errorf("expected %q, got %q", expected, result)
	}
}

func TestTemplateManagementAPIs(t *testing.T) {
	env := NewEnvironment()
	if err := env.AddTemplate("a.txt", "A"); err != nil {
		t.Fatalf("add template error: %v", err)
	}
	if err := env.AddTemplate("b.txt", "B"); err != nil {
		t.Fatalf("add template error: %v", err)
	}

	if len(env.Templates()) != 2 {
		t.Fatalf("expected 2 templates, got %d", len(env.Templates()))
	}

	env.RemoveTemplate("a.txt")
	if _, err := env.GetTemplate("a.txt"); err == nil {
		t.Fatal("expected missing template error")
	}

	env.ClearTemplates()
	if len(env.Templates()) != 0 {
		t.Fatalf("expected 0 templates after clear, got %d", len(env.Templates()))
	}
}

func TestPathJoinCallback(t *testing.T) {
	env := NewEnvironment()
	if err := env.AddTemplate("partials/header.html", "Header"); err != nil {
		t.Fatalf("add template error: %v", err)
	}

	env.SetPathJoinCallback(func(name, parent string) string {
		parts := strings.Split(parent, "/")
		if len(parts) > 0 {
			parts = parts[:len(parts)-1]
		}
		for _, segment := range strings.Split(name, "/") {
			switch segment {
			case ".":
				continue
			case "..":
				if len(parts) > 0 {
					parts = parts[:len(parts)-1]
				}
			default:
				parts = append(parts, segment)
			}
		}
		return strings.Join(parts, "/")
	})

	tmpl, err := env.TemplateFromNamedString("pages/home.html", `{% include "../partials/header.html" %}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if result != "Header" {
		t.Errorf("expected 'Header', got %q", result)
	}
}

func TestAutoEscapeDefaults(t *testing.T) {
	env := NewEnvironment()
	var captured AutoEscape
	env.AddFunction("capture", func(state *State, args []Value, kwargs map[string]Value) (Value, error) {
		captured = state.AutoEscape()
		return value.FromString("ok"), nil
	})

	tmplHTML, err := env.TemplateFromNamedString("page.html.j2", "{{ capture() }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	_, err = tmplHTML.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if !captured.IsHTML() {
		t.Fatalf("expected HTML auto-escape, got %#v", captured)
	}

	tmplJSON, err := env.TemplateFromNamedString("data.json", "{{ capture() }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	_, err = tmplJSON.Render(nil)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if !captured.IsJSON() {
		t.Fatalf("expected JSON auto-escape, got %#v", captured)
	}
}

func TestAutoEscapeJSONRendering(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromNamedString("data.json", "{{ value }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{"value": "hello"})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != `"hello"` {
		t.Fatalf("expected JSON serialized value, got %q", result)
	}
}

func TestAutoEscapeJSONFloats(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromNamedString("data.json", "{{ value }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{"value": []any{1.0, 1.5e16, math.Inf(1), 2}})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != `[1.0,1.5e+16,null,2]` {
		t.Fatalf("unexpected JSON output, got %q", result)
	}
}

func TestAutoEscapeCustomFormatter(t *testing.T) {
	env := NewEnvironment()
	env.SetAutoEscapeFunc(func(name string) AutoEscape {
		return AutoEscapeCustom("custom")
	})

	tmpl, err := env.TemplateFromString("{{ value }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	_, err = tmpl.Render(map[string]any{"value": "hello"})
	if err == nil {
		t.Fatal("expected render error")
	}
	if templErr, ok := err.(*Error); !ok || templErr.Kind != ErrInvalidOperation {
		t.Fatalf("expected invalid operation error, got %v", err)
	}
}

func TestAutoEscapeJSONBlock(t *testing.T) {
	env := NewEnvironment()
	tmpl, err := env.TemplateFromString(`{% autoescape "json" %}{{ value }}{% endautoescape %}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	result, err := tmpl.Render(map[string]any{"value": "hello"})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if result != `"hello"` {
		t.Fatalf("expected JSON serialized value, got %q", result)
	}
}

func TestFuelTracking(t *testing.T) {
	env := NewEnvironment()
	fuel := uint64(5)
	env.SetFuel(&fuel)

	tmpl, err := env.TemplateFromString("Hello {{ name }}!")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	state, err := tmpl.EvalToState(map[string]any{"name": "World"})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	consumed, remaining, ok := state.FuelLevels()
	if !ok {
		t.Fatal("expected fuel tracking to be enabled")
	}
	if consumed == 0 {
		t.Fatal("expected fuel consumption to be tracked")
	}
	if remaining >= fuel {
		t.Fatalf("expected remaining fuel to decrease, got %d", remaining)
	}
}

func TestOutOfFuel(t *testing.T) {
	env := NewEnvironment()
	fuel := uint64(1)
	env.SetFuel(&fuel)
	tmpl, err := env.TemplateFromString("{{ 42 }}")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	_, err = tmpl.Render(nil)
	if err == nil {
		t.Fatal("expected out of fuel error")
	}
	if templErr, ok := err.(*Error); !ok || templErr.Kind != ErrOutOfFuel {
		t.Fatalf("expected out of fuel error, got %v", err)
	}
}

func TestRecursionLimit(t *testing.T) {
	env := NewEnvironment()
	env.SetRecursionLimit(1)
	if err := env.AddTemplate("self.html", `{% include "self.html" %}`); err != nil {
		t.Fatalf("add template error: %v", err)
	}

	tmpl, err := env.GetTemplate("self.html")
	if err != nil {
		t.Fatalf("get template error: %v", err)
	}

	_, err = tmpl.Render(nil)
	if err == nil {
		t.Fatal("expected recursion error")
	}
	if tmplErr, ok := err.(*Error); !ok || tmplErr.Kind != ErrBadInclude {
		t.Fatalf("expected bad include error, got %v", err)
	}
}

func TestDebugMode(t *testing.T) {
	env := NewEnvironment()
	env.SetDebug(true)
	tmpl, err := env.TemplateFromNamedString("debug.html", `{{ "a" + 1 }}`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	_, err = tmpl.Render(nil)
	if err == nil {
		t.Fatal("expected render error")
	}

	templErr, ok := err.(*Error)
	if !ok {
		t.Fatalf("expected template error, got %T", err)
	}
	if templErr.Name != "debug.html" {
		t.Errorf("expected error name to be 'debug.html', got %q", templErr.Name)
	}
	if templErr.Source == "" {
		t.Error("expected error source to be set in debug mode")
	}
}
