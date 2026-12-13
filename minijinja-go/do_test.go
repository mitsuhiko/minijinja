package minijinja

import (
	"strings"
	"testing"

	"github.com/mitsuhiko/minijinja/minijinja-go/v3/value"
)

func TestDoEvaluatesAnyExpression(t *testing.T) {
	var calls []string
	env := NewEnvironment()
	env.AddFunction("log", func(_ *State, args []value.Value, _ map[string]value.Value) (value.Value, error) {
		msg, ok := args[0].AsString()
		if !ok {
			t.Fatalf("log argument was not a string: %v", args[0])
		}
		calls = append(calls, "log:"+msg)
		return value.None(), nil
	})
	env.AddFunction("a", func(*State, []value.Value, map[string]value.Value) (value.Value, error) {
		calls = append(calls, "a")
		return value.None(), nil
	})
	env.AddFunction("b", func(*State, []value.Value, map[string]value.Value) (value.Value, error) {
		calls = append(calls, "b")
		return value.None(), nil
	})
	env.AddFunction("some_call", func(*State, []value.Value, map[string]value.Value) (value.Value, error) {
		calls = append(calls, "some_call")
		return value.FromString("visible"), nil
	})

	render := func(source string, ctx any) string {
		t.Helper()
		tmpl, err := env.TemplateFromString(source)
		if err != nil {
			t.Fatalf("parse %q: %v", source, err)
		}
		out, err := tmpl.Render(ctx)
		if err != nil {
			t.Fatalf("render %q: %v", source, err)
		}
		return out
	}

	calls = nil
	if got := render(`{% do log("empty") if items == [] %}after`, map[string]any{"items": []any{}}); got != "after" {
		t.Fatalf("conditional output: %q", got)
	}
	if len(calls) != 1 || calls[0] != "log:empty" {
		t.Fatalf("empty items: got %#v", calls)
	}

	calls = nil
	if got := render(`{% do log("empty") if items == [] %}after`, map[string]any{"items": []any{1}}); got != "after" {
		t.Fatalf("false conditional output: %q", got)
	}
	if len(calls) != 0 {
		t.Fatalf("non-empty items called log: %#v", calls)
	}

	calls = nil
	if got := render(`{% do a(), b() %}after`, nil); got != "after" {
		t.Fatalf("tuple output: %q", got)
	}
	if len(calls) != 2 || calls[0] != "a" || calls[1] != "b" {
		t.Fatalf("tuple calls: %#v", calls)
	}

	calls = nil
	if got := render(`{% do some_call() %}after`, nil); got != "after" {
		t.Fatalf("call output: %q", got)
	}
	if len(calls) != 1 || calls[0] != "some_call" {
		t.Fatalf("some_call: %#v", calls)
	}

	if _, err := env.TemplateFromString(`{% do %}after`); err == nil || !strings.Contains(err.Error(), "expected expression") {
		t.Fatalf("empty do: %v", err)
	}
}
