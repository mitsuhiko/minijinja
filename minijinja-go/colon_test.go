package minijinja

import (
	"testing"

	"github.com/mitsuhiko/minijinja/minijinja-go/v3/syntax"
)

func TestColonBeforeEndOfBlock(t *testing.T) {
	env := NewEnvironment()
	if err := env.AddTemplate("macros.txt", `{% macro m(): %}{{ caller() }}{% endmacro %}`); err != nil {
		t.Fatalf("add template: %v", err)
	}

	render := func(source string) string {
		t.Helper()
		tmpl, err := env.TemplateFromString(source)
		if err != nil {
			t.Fatalf("parse %q: %v", source, err)
		}
		out, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render %q: %v", source, err)
		}
		return out
	}

	for _, tc := range []struct {
		source   string
		expected string
	}{
		{`{% if true: %}Y{% endif %}`, "Y"},
		{`{% if false %}{% elif true: %}E{% endif %}`, "E"},
		{`{% if false %}{% else: %}E{% endif %}`, "E"},
		{`{% for i in [1, 2]: %}{{ i }}{% endfor %}`, "12"},
		{`{% for i in []: %}{% else: %}E{% endfor %}`, "E"},
		{`{% for i in [1] if i recursive: %}{{ i }}{% endfor %}`, "1"},
		{`{% set x: %}x{% endset %}{{ x }}`, "x"},
		{`{% set x | upper: %}x{% endset %}{{ x }}`, "X"},
		{`{% filter upper: %}x{% endfilter %}`, "X"},
		{`{% block b: %}B{% endblock %}`, "B"},
		{`{% autoescape true: %}a{% endautoescape %}`, "a"},
		{`{% from 'macros.txt' import m %}{% call m(): %}C{% endcall %}`, "C"},
	} {
		if got := render(tc.source); got != tc.expected {
			t.Errorf("%q: got %q, want %q", tc.source, got, tc.expected)
		}
	}

	for _, source := range []string{
		`{% if true:: %}{% endif %}`,
		`{% set x: 1 %}`,
		`{% set x = 1: %}`,
		`{% with a = 1: %}{% endwith %}`,
	} {
		if _, err := env.TemplateFromString(source); err == nil {
			t.Errorf("%q: expected a syntax error", source)
		}
	}

	config := syntax.DefaultSyntax()
	config.LineStatementPrefix = "#"
	env.SetSyntax(config)
	got := render("<ul>\n# for href, caption in [('a.html', 'A'), ('b.html', 'B')]:\n  <li>{{ caption }}\n# endfor\n</ul>")
	if want := "<ul>\n  <li>A\n  <li>B\n</ul>"; got != want {
		t.Errorf("line statement: got %q, want %q", got, want)
	}
}
