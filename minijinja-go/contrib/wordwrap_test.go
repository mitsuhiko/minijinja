package contrib

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"math/rand"
	"os"
	"strings"
	"testing"

	minijinja "github.com/mitsuhiko/minijinja/minijinja-go/v3"
)

func TestWordwrap(t *testing.T) {
	tests := []struct{ text, source, want string }{
		{"This is a long piece of text that should be wrapped at a specific width.", `{{ text|wordwrap(20) }}`, "This is a long piece\nof text that should\nbe wrapped at a\nspecific width."},
		{"This is a test of custom wrap strings.", `{{ text|wordwrap(width=10,wrapstring=' <br> ') }}`, "This is <br> a test <br> of custom <br> wrap <br> strings."},
		{"First paragraph.\n\nSecond paragraph.", `{{ text|wordwrap(20) }}`, "First paragraph.\n\nSecond paragraph."},
		{"ThisIsAVeryLongWordThatShouldBeBroken", `{{ text|wordwrap(10) }}`, "ThisIsAVer\nyLongWordT\nhatShouldB\neBroken"},
		{"ThisIsAVeryLongWordThatShouldBeBroken", `{{ text|wordwrap(10, false) }}`, "ThisIsAVeryLongWordThatShouldBeBroken"},
		{"This-is-a-hyphenated-word", `{{ text|wordwrap(10, true, '|') }}`, "This-is-a-|hyphenated|-word"},
		{"This-is-a-hyphenated-word", `{{ text|wordwrap(10, false, none, false) }}`, "This-is-a-hyphenated-word"},
		{"abc", `{{ text|wordwrap(0) }}`, "a\nb\nc"},
		{"a\r\nb\r\n", `{{ text|wordwrap(20) }}`, "a\nb"},
		{"  abcdefghi", `{{ text|wordwrap(4) }}`, "  ab\ncdef\nghi"},
		{" \t \n", `{{ text|wordwrap }}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.source+"/"+tt.text, func(t *testing.T) {
			got, err := render(t, testEnv(), tt.source, map[string]any{"text": tt.text})
			if err != nil || got != tt.want {
				t.Fatalf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestWordwrapRustCorpus(t *testing.T) {
	data, err := os.ReadFile("testdata/wordwrap-rust.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Revision string `json:"revision"`
		Cases    []struct {
			ID  int            `json:"id"`
			Src string         `json:"src"`
			Ctx map[string]any `json:"ctx"`
			Out string         `json:"out"`
		} `json:"cases"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&corpus); err != nil {
		t.Fatal(err)
	}
	if len(corpus.Cases) < 100 || corpus.Revision == "" {
		t.Fatal("incomplete reference corpus")
	}
	for _, tt := range corpus.Cases {
		got, err := render(t, testEnv(), tt.Src, tt.Ctx)
		if err != nil || got != tt.Out {
			t.Errorf("case %d: got %q, %v; Rust: %q, context: %#v", tt.ID, got, err, tt.Out, tt.Ctx)
		}
	}
}

func TestWordwrapFuel(t *testing.T) {
	env := testEnv()
	amount := uint64(1000)
	env.SetFuel(&amount)
	for _, tt := range []struct{ text, source string }{
		{strings.Repeat("a ", 10000), `{{ text|wordwrap(15) }}`},
		{strings.Repeat("a\n", 10000) + "x", `{{ text|wordwrap(15) }}`},
		{"a b c d e f g h", `{{ text|wordwrap(1, true, sep) }}`},
	} {
		_, err := render(t, env, tt.source, map[string]any{"text": tt.text, "sep": strings.Repeat("x", 100000)})
		var te *minijinja.Error
		if !errors.As(err, &te) || te.Kind != minijinja.ErrOutOfFuel {
			t.Errorf("want out of fuel, got %v", err)
		}
	}
}

func TestOptimalWrapMatchesBruteForce(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for trial := 0; trial < 500; trial++ {
		n := 1 + rng.Intn(35)
		width := 1 + rng.Intn(40)
		words := make([]wrapWord, n)
		for i := range words {
			words[i] = wrapWord{width: rng.Intn(10), space: strings.Repeat(" ", rng.Intn(4))}
		}
		ends, err := optimalWrap(words, width, nil)
		if err != nil {
			t.Fatal(err)
		}
		positions := make([]float64, n+1)
		for i, w := range words {
			positions[i+1] = positions[i] + float64(w.width+len(w.space))
		}
		cost := func(i, j int) float64 {
			w := positions[j] - positions[i] - float64(len(words[j-1].space))
			c := 1000.0
			switch {
			case w > float64(width):
				c += (w - float64(width)) * 2500
			case j < n:
				g := float64(width) - w
				c += g * g
			case i+1 == j && w < float64(width)/4:
				c += 25
			}
			return c
		}
		best := make([]float64, n+1)
		for j := 1; j <= n; j++ {
			best[j] = math.Inf(1)
			for i := 0; i < j; i++ {
				best[j] = math.Min(best[j], best[i]+cost(i, j))
			}
		}
		actual := 0.0
		start := 0
		for _, end := range ends {
			actual += cost(start, end)
			start = end
		}
		if start != n || actual != best[n] {
			t.Fatalf("trial %d width=%d: got %v cost %v, best %v", trial, width, ends, actual, best[n])
		}
	}
}

func TestWordwrapSafetyAndErrors(t *testing.T) {
	env := testEnv()
	env.SetAutoEscapeFunc(func(string) minijinja.AutoEscape { return minijinja.AutoEscapeHTML })
	got, err := render(t, env, `{{ text|safe|wordwrap(4, true, '<br>') }}`, map[string]any{"text": "<b> abc"})
	if err != nil || got != "&lt;b&gt;&lt;br&gt;abc" {
		t.Fatalf("got %q, %v", got, err)
	}
	for _, source := range []string{
		`{{ 'hello'|wordwrap(10, width=20) }}`,
		`{{ 'hello'|wordwrap(10, true, '', true, 1) }}`,
		`{{ 'hello'|wordwrap(width=-1) }}`,
		`{{ 'hello'|wordwrap(unexpected=1) }}`,
	} {
		if got, err := render(t, testEnv(), source, nil); err == nil {
			t.Errorf("%s: expected error, got %q", source, got)
		}
	}
}

func TestWordwrapInvalidUTF8DoesNotPanic(t *testing.T) {
	_, err := render(t, testEnv(), `{{ text|wordwrap(4) }}`, map[string]any{"text": " \xffabcdef"})
	if err != nil {
		t.Fatal(err)
	}
}
