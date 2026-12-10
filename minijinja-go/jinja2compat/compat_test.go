// Package jinja2compat compares MiniJinja's rendering against Jinja2's.
//
// The corpus in testdata/cases.json holds templates together with the output
// Jinja2 and Rust MiniJinja produced for them (see gen_cases.py). This test
// renders the same templates with MiniJinja for Go and fails on any difference
// from Jinja2 that is not recorded in knownDivergences, so both new regressions
// and fixed divergences are noticed. Every recorded divergence also states
// whether the Go port shares it with Rust MiniJinja, which is checked as well.
package jinja2compat

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"testing"

	minijinja "github.com/mitsuhiko/minijinja/minijinja-go/v3"
)

type testCase struct {
	Name          string `json:"name"`
	Template      string `json:"template"`
	Jinja2        string `json:"jinja2"`
	Error         bool   `json:"error"`
	Rust          string `json:"rust"`
	RustError     bool   `json:"rust_error"`
	RustErrorKind string `json:"rust_error_kind"`
}

type corpus struct {
	Jinja2Version     string         `json:"jinja2_version"`
	MiniJinjaVersion  string         `json:"minijinja_version"`
	MiniJinjaRevision string         `json:"minijinja_revision"`
	Context           map[string]any `json:"context"`
	Cases             []testCase     `json:"cases"`
}

type kind int

const (
	// shared divergences are MiniJinja's: Rust MiniJinja renders the same as Go.
	shared kind = iota
	// port divergences are the Go port's: Rust MiniJinja renders differently.
	port
)

func (k kind) String() string {
	if k == port {
		return "port"
	}
	return "shared"
}

type divergence struct {
	kind   kind
	reason string
}

// knownDivergences lists every case where MiniJinja for Go does not match
// Jinja2, with the reason. A case that starts matching must be removed from
// this map, and a case whose kind changes must be reclassified.
var knownDivergences = map[string]divergence{
	"args/too-many-positional":       {port, "unexpected filter arguments are ignored where Rust MiniJinja and Jinja2 raise"},
	"args/unknown-kwarg-on-length":   {port, "unexpected filter arguments are ignored where Rust MiniJinja and Jinja2 raise"},
	"bool/abs":                       {shared, "Jinja2 treats booleans as numbers for abs; Rust and Go reject them"},
	"flow/crlf":                      {shared, "Jinja2 normalises CRLF to LF in the lexer, MiniJinja keeps it"},
	"map/dict-function-order":        {port, "mapping keys are sorted, Rust MiniJinja and Jinja2 keep insertion order"},
	"map/first":                      {port, "mapping keys are sorted, Rust MiniJinja and Jinja2 keep insertion order (a Go map in the context has none to keep)"},
	"map/items":                      {port, "mapping keys are sorted, Rust MiniJinja and Jinja2 keep insertion order (a Go map in the context has none to keep)"},
	"map/iterate-order":              {port, "mapping keys are sorted, Rust MiniJinja and Jinja2 keep insertion order (a Go map in the context has none to keep)"},
	"map/list":                       {port, "mapping keys are sorted, Rust MiniJinja and Jinja2 keep insertion order (a Go map in the context has none to keep)"},
	"map/render":                     {port, "mapping keys are sorted, Rust MiniJinja and Jinja2 keep insertion order (a Go map in the context has none to keep)"},
	"map/tojson-cyrillic":            {shared, "tojson keeps non-ASCII characters where Jinja2 escapes them"},
	"map/unpack-in-loop":             {port, "mapping keys are sorted, Rust MiniJinja and Jinja2 keep insertion order (a Go map in the context has none to keep)"},
	"map/urlencode":                  {port, "mapping keys are sorted, Rust MiniJinja and Jinja2 keep insertion order (a Go map in the context has none to keep)"},
	"missing/callable-test":          {shared, "filter or test that exists only in Jinja2"},
	"missing/center":                 {shared, "filter or test that exists only in Jinja2"},
	"missing/filesizeformat":         {port, "filter from minijinja-contrib, which the Go port lacks"},
	"missing/forceescape":            {shared, "filter or test that exists only in Jinja2"},
	"missing/striptags":              {port, "filter from minijinja-contrib, which the Go port lacks"},
	"missing/truncate":               {port, "Go lacks this filter; Rust provides it through minijinja-contrib"},
	"missing/urlize":                 {shared, "filter or test that exists only in Jinja2"},
	"missing/wordcount":              {shared, "wordcount exists only in minijinja-contrib, behind a feature the Python bindings do not enable"},
	"missing/wordwrap":               {port, "Go lacks this filter; Rust provides it through minijinja-contrib"},
	"missing/xmlattr":                {shared, "filter or test that exists only in Jinja2"},
	"num/big-float-render":           {shared, "Jinja2 uses scientific notation where Rust and Go render the full decimal value"},
	"num/float-from-word":            {shared, "without an explicit default Jinja2 returns zero for invalid input, while Rust and Go return errors"},
	"num/int-from-empty-string":      {shared, "without an explicit default Jinja2 returns zero for invalid input, while Rust and Go return errors"},
	"num/int-from-list":              {shared, "without an explicit default Jinja2 returns zero for invalid input, while Rust and Go return errors"},
	"num/int-from-word":              {shared, "without an explicit default Jinja2 returns zero for invalid input, while Rust and Go return errors"},
	"pymethod/dict-get":              {port, "Python methods on plain values need the pycompat callback from minijinja-contrib, which the Go port lacks"},
	"pymethod/dict-get-default":      {port, "Python methods on plain values need the pycompat callback from minijinja-contrib, which the Go port lacks"},
	"pymethod/dict-items":            {port, "Python methods on plain values need the pycompat callback from minijinja-contrib, which the Go port lacks"},
	"pymethod/dict-keys":             {port, "Python methods on plain values need the pycompat callback from minijinja-contrib, which the Go port lacks"},
	"pymethod/str-format-positional": {port, "Python methods on plain values need the pycompat callback from minijinja-contrib, which the Go port lacks"},
	"pymethod/str-format-spec":       {port, "Python methods on plain values need the pycompat callback from minijinja-contrib, which the Go port lacks"},
	"pymethod/str-replace":           {port, "Python methods on plain values need the pycompat callback from minijinja-contrib, which the Go port lacks"},
	"pymethod/str-split":             {port, "Python methods on plain values need the pycompat callback from minijinja-contrib, which the Go port lacks"},
	"pymethod/str-startswith":        {port, "Python methods on plain values need the pycompat callback from minijinja-contrib, which the Go port lacks"},
	"pymethod/str-strip":             {port, "Python methods on plain values need the pycompat callback from minijinja-contrib, which the Go port lacks"},
	"pymethod/str-upper":             {port, "Python methods on plain values need the pycompat callback from minijinja-contrib, which the Go port lacks"},
	"seq/groupby":                    {port, "keys of mappings inside the sequence are sorted, Rust MiniJinja and Jinja2 keep insertion order"},
	"seq/max-attribute":              {port, "keys of context mappings are sorted in Go, while Rust and Jinja2 preserve their input order"},
	"seq/min-attribute":              {port, "keys of context mappings are sorted in Go, while Rust and Jinja2 preserve their input order"},
	"seq/selectattr":                 {port, "keys of mappings inside the sequence are sorted, Rust MiniJinja and Jinja2 keep insertion order"},
	"seq/sort-attribute":             {port, "keys of mappings inside the sequence are sorted, Rust MiniJinja and Jinja2 keep insertion order"},
	"seq/string-is-sequence":         {shared, "strings are not sequences in MiniJinja"},
	"seq/unique-attribute":           {port, "keys of mappings inside the sequence are sorted, Rust MiniJinja and Jinja2 keep insertion order"},
	"str/escape":                     {shared, "Jinja2 escapes quotes as &#34; / &#39;, MiniJinja uses &quot; / &#x27;"},
	"str/escape-quote":               {shared, "Jinja2 escapes quotes as &#34; / &#39;, MiniJinja uses &quot; / &#x27;"},
	"str/printf-operator":            {shared, "the % operator is not implemented for strings (Jinja2 formats printf-style)"},
}

func TestJinja2Compatibility(t *testing.T) {
	raw, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatalf("read corpus: %v", err)
	}
	// numbers stay json.Number so that 1 stays an integer and 1.0 a float,
	// as they are for Jinja2
	var c corpus
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&c); err != nil {
		t.Fatalf("parse corpus: %v", err)
	}
	if len(c.Cases) == 0 {
		t.Fatal("corpus is empty")
	}

	seen := make(map[string]bool, len(c.Cases))
	for _, tc := range c.Cases {
		if seen[tc.Name] {
			t.Fatalf("duplicate case name %q", tc.Name)
		}
		seen[tc.Name] = true

		rendered, renderErr := render(&c, tc.Template)
		matches := same(rendered, renderErr, tc.Jinja2, tc.Error)
		if tc.RustError && tc.RustErrorKind == "" {
			t.Errorf("%s: recorded Rust error has no kind; regenerate the corpus", tc.Name)
			continue
		}
		matchesRust := sameRust(rendered, renderErr, tc)
		known, listed := knownDivergences[tc.Name]

		switch {
		case matches && listed:
			t.Errorf("%s: matches Jinja2 now, drop it from knownDivergences (was: %s)", tc.Name, known.reason)
		case !matches && !listed:
			t.Errorf("%s: %s\n  template:  %q\n  jinja2:    %s\n  rust:      %s\n  minijinja: %s",
				tc.Name, "differs from Jinja2 and is not in knownDivergences", tc.Template,
				describe(tc.Jinja2, tc.Error, nil), describe(tc.Rust, tc.RustError, nil),
				describe(rendered, false, renderErr))
		case listed && known.kind == shared && !matchesRust:
			t.Errorf("%s: differs from Rust MiniJinja now, mark it as %s\n  rust:      %s\n  minijinja: %s",
				tc.Name, port, describe(tc.Rust, tc.RustError, nil), describe(rendered, false, renderErr))
		case listed && known.kind == port && matchesRust:
			t.Errorf("%s: matches Rust MiniJinja now, mark it as %s (was: %s)", tc.Name, shared, known.reason)
		}
	}

	for name := range knownDivergences {
		if !seen[name] {
			t.Errorf("knownDivergences has %q, which is not in the corpus", name)
		}
	}
}

func render(c *corpus, source string) (string, error) {
	env := minijinja.NewEnvironment()
	if err := env.AddTemplate("case", source); err != nil {
		return "", err
	}
	tmpl, err := env.GetTemplate("case")
	if err != nil {
		return "", err
	}
	return tmpl.Render(c.Context)
}

// same reports whether a render matches a reference output. Errors match any
// error: the corpus records which cases fail, not how.
func same(out string, err error, ref string, refIsError bool) bool {
	if refIsError {
		return err != nil
	}
	return err == nil && out == ref
}

// sameRust compares successful output and, when both renders fail, the
// MiniJinja error category.  For example, an unknown filter is not the same
// failure as a filter rejecting its arguments.
func sameRust(out string, err error, tc testCase) bool {
	if !tc.RustError {
		return err == nil && out == tc.Rust
	}
	if err == nil || tc.RustErrorKind == "" {
		return false
	}
	var templateErr *minijinja.Error
	if !errors.As(err, &templateErr) {
		return false
	}
	return rustErrorKinds[templateErr.Kind] == tc.RustErrorKind
}

// Rust's Python bindings expose ErrorKind using its Rust enum name.
var rustErrorKinds = map[minijinja.ErrorKind]string{
	minijinja.ErrSyntax:           "SyntaxError",
	minijinja.ErrUndefinedVar:     "UndefinedError",
	minijinja.ErrUnknownFilter:    "UnknownFilter",
	minijinja.ErrUnknownTest:      "UnknownTest",
	minijinja.ErrUnknownFunction:  "UnknownFunction",
	minijinja.ErrInvalidOperation: "InvalidOperation",
	minijinja.ErrTemplateNotFound: "TemplateNotFound",
	minijinja.ErrBadEscape:        "BadEscape",
	minijinja.ErrUnknownBlock:     "UnknownBlock",
	minijinja.ErrMissingArgument:  "MissingArgument",
	minijinja.ErrTooManyArguments: "TooManyArguments",
	minijinja.ErrBadInclude:       "BadInclude",
	minijinja.ErrOutOfFuel:        "OutOfFuel",
	minijinja.ErrEvalBlock:        "EvalBlock",
	minijinja.ErrUnknownMethod:    "UnknownMethod",
}

func TestSameRust(t *testing.T) {
	tests := []struct {
		name string
		out  string
		err  error
		ref  testCase
		want bool
	}{
		{"same output", "hello", nil, testCase{Rust: "hello"}, true},
		{"different output", "bye", nil, testCase{Rust: "hello"}, false},
		{"matching error", "", minijinja.NewError(minijinja.ErrUnknownFilter, "missing"), testCase{RustError: true, RustErrorKind: "UnknownFilter"}, true},
		{"different error kind", "", minijinja.NewError(minijinja.ErrUnknownFilter, "missing"), testCase{RustError: true, RustErrorKind: "TooManyArguments"}, false},
		{"untyped error", "", errors.New("failed"), testCase{RustError: true, RustErrorKind: "UnknownFilter"}, false},
		{"missing error kind", "", minijinja.NewError(minijinja.ErrUnknownFilter, "missing"), testCase{RustError: true}, false},
		{"unexpected success", "", nil, testCase{RustError: true, RustErrorKind: "UnknownFilter"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sameRust(tt.out, tt.err, tt.ref); got != tt.want {
				t.Errorf("sameRust() = %v, want %v", got, tt.want)
			}
		})
	}
}

func describe(out string, isError bool, err error) string {
	if err != nil {
		return "error: " + err.Error()
	}
	if isError {
		return "error: " + out
	}
	return "output: " + quote(out)
}

func quote(s string) string {
	quoted, _ := json.Marshal(s)
	return string(quoted)
}
