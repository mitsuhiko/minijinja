package pycompat

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"os"
	"strings"
	"testing"

	minijinja "github.com/mitsuhiko/minijinja/minijinja-go/v3"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/value"
)

func TestStringFormat(t *testing.T) {
	tests := []struct{ expr, want string }{
		{`'Hello, {}!'.format('world')`, "Hello, world!"},
		{`'{1} {0} {name}'.format('a','b',name='c')`, "b a c"},
		{`'{a.x}:{b[0]}'.format(a={'x':4},b=[7])`, "4:7"},
		{`'{0:d}:{{boo}}'.format(1)`, "1:{boo}"},
		{`'{:👍<6}'.format('Good')`, "Good👍👍"},
		{`'{:+#08b}'.format(17)`, "+0b10001"},
		{`'{:010,}'.format(123456)`, "00,123,456"},
		{`'{:#014_X}'.format(0x123456)`, "0X00_0012_3456"},
		{`'{:.2f}'.format(2.7)`, "2.70"},
		{`'{:.2e}'.format(2.7)`, "2.70e+00"},
		{`'{:g}'.format(3141593)`, "3.14159e+06"},
		{`'{}'.format(0.00000004)`, "4e-08"},
		{`'{:#}'.format(1e16)`, "1.e+16"},
		{`'{:03c}'.format(128512)`, "00😀"},
		{`'{:.17e}'.format(9007199254740993)`, "9.00719925474099300e+15"},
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

// rustContext preserves JSON integers wider than int64 by constructing the
// same integer Value that the reference received, rather than a float.
func rustContext(v any) any {
	switch x := v.(type) {
	case json.Number:
		if !strings.ContainsAny(string(x), ".eE") {
			if _, err := x.Int64(); err != nil {
				if n, ok := new(big.Int).SetString(string(x), 10); ok {
					return value.FromBigInt(n)
				}
			}
		}
		return x
	case map[string]any:
		for k, item := range x {
			x[k] = rustContext(item)
		}
		return x
	case []any:
		for i, item := range x {
			x[i] = rustContext(item)
		}
		return x
	default:
		return x
	}
}
func TestStringFormatRustCorpus(t *testing.T) {
	data, err := os.ReadFile("testdata/format-rust.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Revision string `json:"revision"`
		Cases    []struct {
			ID   int            `json:"id"`
			Src  string         `json:"src"`
			Ctx  map[string]any `json:"ctx"`
			Out  string         `json:"out"`
			Kind string         `json:"kind"`
		} `json:"cases"`
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := d.Decode(&corpus); err != nil {
		t.Fatal(err)
	}
	if len(corpus.Cases) < 300 || corpus.Revision == "" {
		t.Fatal("incomplete reference corpus")
	}
	kinds := map[minijinja.ErrorKind]string{minijinja.ErrInvalidOperation: "InvalidOperation", minijinja.ErrMissingArgument: "MissingArgument", minijinja.ErrTooManyArguments: "TooManyArguments", minijinja.ErrSyntax: "SyntaxError", minijinja.ErrUndefinedVar: "UndefinedError", minijinja.ErrUnknownMethod: "UnknownMethod"}
	for _, tt := range corpus.Cases {
		got, err := render(t, environment(), tt.Src, rustContext(tt.Ctx))
		kind := ""
		if err != nil {
			var te *minijinja.Error
			if errors.As(err, &te) {
				kind = kinds[te.Kind]
			} else {
				kind = "other"
			}
		}
		if kind != tt.Kind || (err == nil && got != tt.Out) {
			t.Errorf("case %d: got %q (%s), Rust %q (%s); source %q context %#v", tt.ID, got, kind, tt.Out, tt.Kind, tt.Src, tt.Ctx)
		}
	}
}

func TestStringFormatSpecialNumbers(t *testing.T) {
	for _, tt := range []struct {
		number       float64
		format, want string
	}{
		{math.NaN(), "{:+}", "nan"}, {math.NaN(), "{:F}", "NAN"}, {math.NaN(), "{:010}", "0000000nan"},
		{math.Inf(1), "{:+}", "+inf"}, {math.Inf(-1), "{:E}", "-INF"},
		{math.Inf(-1), "{:010}", "-000000inf"}, {math.Copysign(0, -1), "{}", "-0.0"},
		{math.Copysign(0, -1), "{:F}", "-0.000000"}, {math.Copysign(0, -1), "{:G}", "-0"},
	} {
		got, err := render(t, environment(), `{{ f.format(x) }}`, map[string]any{"f": tt.format, "x": tt.number})
		if err != nil || got != tt.want {
			t.Errorf("%q, %v: got %q, %v; want %q", tt.format, tt.number, got, err, tt.want)
		}
	}
}

func TestStringFormatSafetyAndFuel(t *testing.T) {
	env := environment()
	env.SetAutoEscapeFunc(func(string) minijinja.AutoEscape { return minijinja.AutoEscapeHTML })
	got, err := render(t, env, `{{ ('<b>{}</b>'|safe).format('<i>') }}`, nil)
	if err != nil || got != "&lt;b&gt;&lt;i&gt;&lt;&#x2f;b&gt;" {
		t.Fatalf("unexpected HTML %q, %v", got, err)
	}
	amount := uint64(1000)
	env.SetFuel(&amount)
	for _, source := range []string{`{{ '{:1000000}'.format('x') }}`, `{{ '{:.1000000f}'.format(1.0) }}`, `{{ f.format(x) }}`} {
		_, err := render(t, env, source, map[string]any{"f": strings.Repeat("{0}", 10000), "x": "large"})
		var te *minijinja.Error
		if !errors.As(err, &te) || te.Kind != minijinja.ErrOutOfFuel {
			t.Errorf("%s: expected out of fuel, got %v", source, err)
		}
	}
	if _, err := render(t, environment(), `{{ '{:10000001}'.format('x') }}`, nil); err == nil {
		t.Fatal("oversized format width accepted")
	}
}

func FuzzStringFormat(f *testing.F) {
	for _, seed := range []string{"{}", "{foo[0]:#8x}", "{", "}}", string([]byte{0xff, '{', '}'})} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, format string) {
		env := environment()
		fuel := uint64(1000)
		env.SetFuel(&fuel)
		_, _ = render(t, env, `{{ f.format(3, foo=[42]) }}`, map[string]any{"f": format})
	})
}
