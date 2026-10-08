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
	"os"
	"testing"

	minijinja "github.com/mitsuhiko/minijinja/minijinja-go/v3"
)

type testCase struct {
	Name      string `json:"name"`
	Template  string `json:"template"`
	Jinja2    string `json:"jinja2"`
	Error     bool   `json:"error"`
	Rust      string `json:"rust"`
	RustError bool   `json:"rust_error"`
}

type corpus struct {
	Jinja2Version    string         `json:"jinja2_version"`
	MiniJinjaVersion string         `json:"minijinja_version"`
	Context          map[string]any `json:"context"`
	Cases            []testCase     `json:"cases"`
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
	"args/unknown-kwarg-on-join":     {port, "unexpected filter arguments are ignored where Rust MiniJinja and Jinja2 raise"},
	"args/unknown-kwarg-on-length":   {port, "unexpected filter arguments are ignored where Rust MiniJinja and Jinja2 raise"},
	"bool/abs":                       {port, "abs returns a boolean unchanged where Rust MiniJinja errors and Jinja2 returns 1"},
	"bool/compare-with-int":          {shared, "booleans do not compare like numbers: 1 > true holds"},
	"bool/is-odd":                    {port, "booleans are not numbers for the odd test, Rust MiniJinja treats them as numbers"},
	"bool/multiply-int":              {port, "booleans are not numbers for multiplication, Rust MiniJinja treats them as numbers"},
	"flow/crlf":                      {shared, "Jinja2 normalises CRLF to LF in the lexer, MiniJinja keeps it"},
	"map/dict-function-order":        {port, "mapping keys are sorted, Rust MiniJinja and Jinja2 keep insertion order"},
	"map/first":                      {port, "mapping keys are sorted, Rust MiniJinja and Jinja2 keep insertion order (a Go map in the context has none to keep)"},
	"map/items":                      {port, "mapping keys are sorted, Rust MiniJinja and Jinja2 keep insertion order (a Go map in the context has none to keep)"},
	"map/iterate-order":              {port, "mapping keys are sorted, Rust MiniJinja and Jinja2 keep insertion order (a Go map in the context has none to keep)"},
	"map/list":                       {port, "mapping keys are sorted, Rust MiniJinja and Jinja2 keep insertion order (a Go map in the context has none to keep)"},
	"map/literal-order":              {port, "mapping keys are sorted, Rust MiniJinja and Jinja2 keep insertion order"},
	"map/render":                     {port, "mapping keys are sorted, Rust MiniJinja and Jinja2 keep insertion order (a Go map in the context has none to keep)"},
	"map/tojson-cyrillic":            {shared, "tojson keeps non-ASCII characters where Jinja2 escapes them"},
	"map/unpack-in-loop":             {port, "mapping keys are sorted, Rust MiniJinja and Jinja2 keep insertion order (a Go map in the context has none to keep)"},
	"map/urlencode":                  {port, "mapping keys are sorted, Rust MiniJinja and Jinja2 keep insertion order (a Go map in the context has none to keep)"},
	"missing/callable-test":          {shared, "filter or test that exists only in Jinja2"},
	"missing/center":                 {shared, "filter or test that exists only in Jinja2"},
	"missing/filesizeformat":         {port, "filter from minijinja-contrib, which the Go port lacks"},
	"missing/forceescape":            {shared, "filter or test that exists only in Jinja2"},
	"missing/striptags":              {port, "filter from minijinja-contrib, which the Go port lacks"},
	"missing/truncate":               {shared, "truncate exists only in minijinja-contrib, which takes its arguments by keyword only"},
	"missing/urlize":                 {shared, "filter or test that exists only in Jinja2"},
	"missing/wordcount":              {shared, "wordcount exists only in minijinja-contrib, behind a feature the Python bindings do not enable"},
	"missing/wordwrap":               {shared, "wordwrap exists only in minijinja-contrib, which takes its arguments by keyword only"},
	"missing/xmlattr":                {shared, "filter or test that exists only in Jinja2"},
	"none/length":                    {port, "the length of none is 0 where Rust MiniJinja and Jinja2 raise"},
	"num/float-from-word":            {shared, "float errors on input it cannot parse instead of falling back to 0.0, and takes no default argument"},
	"num/int-from-empty-string":      {shared, "int errors on input it cannot parse instead of falling back to 0, and takes no default or base argument"},
	"num/int-from-list":              {shared, "int errors on input it cannot parse instead of falling back to 0, and takes no default or base argument"},
	"num/int-from-word":              {shared, "int errors on input it cannot parse instead of falling back to 0, and takes no default or base argument"},
	"num/int-overflow":               {port, "int saturates at the i64 maximum where Rust MiniJinja keeps 128-bit integers"},
	"num/int-with-base":              {shared, "int errors on input it cannot parse instead of falling back to 0, and takes no default or base argument"},
	"num/int-with-default":           {shared, "int errors on input it cannot parse instead of falling back to 0, and takes no default or base argument"},
	"num/round-ceil":                 {shared, "round takes no method argument"},
	"num/round-floor":                {shared, "round takes no method argument"},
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
	"seq/join-attribute":             {port, "the attribute argument is ignored, so the result is wrong; Rust MiniJinja rejects it and Jinja2 honours it"},
	"seq/max-attribute":              {port, "the attribute argument is ignored, so the result is wrong; Rust MiniJinja rejects it and Jinja2 honours it"},
	"seq/min-attribute":              {port, "the attribute argument is ignored, so the result is wrong; Rust MiniJinja rejects it and Jinja2 honours it"},
	"seq/repeat-negative":            {shared, "Jinja2 yields an empty sequence for a negative repeat count, MiniJinja errors"},
	"seq/selectattr":                 {port, "keys of mappings inside the sequence are sorted, Rust MiniJinja and Jinja2 keep insertion order"},
	"seq/sort-attribute":             {port, "keys of mappings inside the sequence are sorted, Rust MiniJinja and Jinja2 keep insertion order"},
	"seq/string-is-sequence":         {shared, "strings are not sequences in MiniJinja"},
	"seq/sum-attribute":              {shared, "sum takes no attribute argument"},
	"seq/unique-attribute":           {port, "keys of mappings inside the sequence are sorted, Rust MiniJinja and Jinja2 keep insertion order"},
	"str/escape":                     {shared, "Jinja2 escapes quotes as &#34; / &#39;, MiniJinja uses &quot; / &#x27;"},
	"str/escape-quote":               {shared, "Jinja2 escapes quotes as &#34; / &#39;, MiniJinja uses &quot; / &#x27;"},
	"str/printf-named":               {port, "the format filter ignores keyword arguments for %(name)s specs, Rust MiniJinja supports them"},
	"str/printf-operator":            {shared, "the % operator is not implemented for strings (Jinja2 formats printf-style)"},
	"str/repeat-negative":            {shared, "Jinja2 yields an empty string for a negative repeat count, MiniJinja errors"},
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
		matchesRust := same(rendered, renderErr, tc.Rust, tc.RustError)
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
