package contrib

import (
	"errors"
	"math"
	"strings"
	"testing"

	minijinja "github.com/mitsuhiko/minijinja/minijinja-go/v3"
)

func render(t *testing.T, env *minijinja.Environment, source string, ctx any) (string, error) {
	t.Helper()
	tmpl, err := env.TemplateFromString(source)
	if err != nil {
		return "", err
	}
	return tmpl.Render(ctx)
}

func testEnv() *minijinja.Environment {
	env := minijinja.NewEnvironment()
	AddToEnvironment(env)
	return env
}

func TestFiltersAreOptIn(t *testing.T) {
	env := minijinja.NewEnvironment()
	if _, err := render(t, env, `{{ 1024|filesizeformat }}`, nil); err == nil {
		t.Fatal("contrib filter was available before registration")
	}
	AddToEnvironment(env)
	if got, err := render(t, env, `{{ 1024|filesizeformat }}`, nil); err != nil || got != "1.0 kB" {
		t.Fatalf("after registration got %q, %v", got, err)
	}
}

func TestContribFilters(t *testing.T) {
	tests := []struct {
		source  string
		context any
		want    string
	}{
		{`{{ n|pluralize }}`, map[string]any{"n": 0}, "s"},
		{`{{ n|pluralize }}`, map[string]any{"n": 1}, ""},
		{`{{ n|pluralize('y', 'ies') }}`, map[string]any{"n": 2}, "ies"},
		{`{{ n|pluralize(none, 'es') }}`, map[string]any{"n": 2}, "es"},
		{`{{ n|pluralize('y', 'ies') }}`, map[string]any{"n": []int{1}}, "y"},
		{`{{ 0.5|filesizeformat }}`, nil, "0.5 Bytes"},
		{`{{ n|filesizeformat }}`, map[string]any{"n": 1e-12}, "0.000000000001 Bytes"},
		{`{{ n|filesizeformat }}`, map[string]any{"n": math.Inf(1)}, "inf YB"},
		{`{{ n|filesizeformat(true) }}`, map[string]any{"n": math.Inf(-1)}, "-inf YiB"},
		{`{{ n|filesizeformat }}`, map[string]any{"n": math.NaN()}, "NaN YB"},
		{`{{ 1|filesizeformat }}`, nil, "1 Byte"},
		{`{{ -1|filesizeformat }}`, nil, "-1 Bytes"},
		{`{{ 1024|filesizeformat }}`, nil, "1.0 kB"},
		{`{{ 1024|filesizeformat(true) }}`, nil, "1.0 KiB"},
		{`{{ 1024|filesizeformat(binary=true) }}`, nil, "1.0 KiB"},
		{`{{ 1024|filesizeformat(none, binary=true) }}`, nil, "1.0 KiB"},
		{`{{ 1000|filesizeformat(binary=true) }}`, nil, "1000 Bytes"},
		{`{{ (1024*1024*1024)|filesizeformat }}`, nil, "1.1 GB"},
		{`{{ (1024*1024*1024*1024*1024*1024*1024*1024)|filesizeformat }}`, nil, "1.2 YB"},
		{`{{ text|truncate(10) }}`, map[string]any{"text": "Lorem Ipsum is simply dummy text."}, "Lorem..."},
		{`{{ text|truncate(10, true) }}`, map[string]any{"text": "Lorem Ipsum is simply dummy text."}, "Lorem I..."},
		{`{{ text|truncate(10, true, '') }}`, map[string]any{"text": "Lorem Ipsum is simply dummy text."}, "Lorem Ipsu"},
		{`{{ text|truncate(10, false, '***', 0) }}`, map[string]any{"text": "Fifteen chars !"}, "Fifteen***"},
		{`{{ text|truncate(length=7, leeway=0, end='') }}`, map[string]any{"text": "Hello 👋 World"}, "Hello"},
		{`{{ text|truncate(length=7, leeway=0, end='', killwords=true) }}`, map[string]any{"text": "Hello 👋 World"}, "Hello 👋"},
		{`{{ text|truncate(10) }}`, map[string]any{"text": "Fifteen chars !"}, "Fifteen chars !"},
		{`{{ text|truncate(10) }}`, map[string]any{"text": "Fifteen chars !", "TRUNCATE_LEEWAY": 0}, "Fifteen..."},
		{`{{ none|truncate }}`, nil, ""},
		{`{{ none|truncate(unknown=42) }}`, nil, ""},
		{`{{ 'hello world'|truncate(none, length=5, leeway=0) }}`, nil, "he..."},
		{`{{ 'hello world'|truncate(5, false, none, end='!', leeway=0) }}`, nil, "hell!"},
		{`{{ text|wordcount }}`, map[string]any{"text": "Hello world! How are you?"}, "5"},
		{`{{ text|wordcount }}`, map[string]any{"text": "hello-again@world! It's_me!"}, "5"},
		{`{{ text|wordcount }}`, map[string]any{"text": "helloाworld"}, "2"},
		{`{{ text|striptags }}`, map[string]any{"text": " <b>One &amp; two</b> "}, "One & two"},
		{`{{ none|striptags }}`, nil, "None"},
		{`{{ [1, 2]|striptags }}`, nil, "[1, 2]"},
	}
	for _, tt := range tests {
		t.Run(tt.source+"/"+tt.want, func(t *testing.T) {
			got, err := render(t, testEnv(), tt.source, tt.context)
			if err != nil || got != tt.want {
				t.Fatalf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestTruncatePreservesSafety(t *testing.T) {
	env := testEnv()
	env.SetAutoEscapeFunc(func(string) minijinja.AutoEscape { return minijinja.AutoEscapeHTML })
	tests := []struct {
		source string
		want   string
	}{
		{`{{ text|safe|truncate(12, true, '<i>', 0) }}`, `Hello <b>&lt;i&gt;`},
		{`{{ unsafe|truncate(10, true, end|safe, 0) }}`, `&lt;b&gt;Hell<i>`},
		{`{{ text|safe|truncate(100) }}`, `Hello <b>World</b>`},
	}
	ctx := map[string]any{"text": "Hello <b>World</b>", "unsafe": "<b>Hello World</b>", "end": "<i>"}
	for _, tt := range tests {
		got, err := render(t, env, tt.source, ctx)
		if err != nil || got != tt.want {
			t.Errorf("%s: got %q, %v; want %q", tt.source, got, err, tt.want)
		}
	}
}

func TestContribArgumentErrors(t *testing.T) {
	for _, source := range []string{
		`{{ 2|pluralize(1, 2, 3) }}`,
		`{{ 0.5|pluralize }}`,
		`{{ 1024|filesizeformat(foo=true) }}`,
		`{{ 1024|filesizeformat(true, binary=true) }}`,
		`{{ 'hello'|truncate(10, length=20) }}`,
		`{{ 'hello'|truncate(10, true, '', 0, 1) }}`,
		`{{ none|truncate(10, true, '', 0, 1) }}`,
		`{{ none|truncate('not-a-number') }}`,
		`{{ 'hello'|truncate(length=1) }}`,
		`{{ 'hello'|truncate(length=-1) }}`,
		`{{ 'hello'|wordcount(1) }}`,
		`{{ 'hello'|striptags(extra=1) }}`,
	} {
		t.Run(source, func(t *testing.T) {
			if got, err := render(t, testEnv(), source, nil); err == nil {
				t.Fatalf("expected error, got %q", got)
			}
		})
	}
}

func TestStripTags(t *testing.T) {
	for _, tt := range []struct{ input, want string }{
		{"   <a> Hello </a>   ", "Hello"},
		{"Hello &amp World!&gt;", "Hello & World!>"},
		{"Hello &amp; World!&gt;", "Hello & World!>"},
		{"Hello &amp< World!&gt;", "Hello &"},
		{"<!-- <a href='x'>blah</a> -->haha", "haha"},
		{"AT&T<!-- a > b -->ok", "AT&Tok"},
		{"AT&T <!-- a > b -->ok", "AT&T ok"},
		{"Hello W&ouml;rld", "Hello Wörld"},
		{"a&nbsp;b", "a b"},
		{"This is &amp&amp&amp; x", "This is &&& x"},
		{"This is &unknown<a>b", "This is &unknownb"},
		{"This is &unknown", "This is &unknown"},
		{"This is &unknown;", "This is &unknown;"},
		{"This is &unknown x", "This is &unknown x"},
		{"This is &unknown; x", "This is &unknown; x"},
		{"&notareal;", "&notareal;"},
		{"&#x1F600; &#65;", "😀 A"},
		{"&#x110000;", "&#x110000;"},
		{"&semi;", ";"},
	} {
		if got := stripTags(tt.input); got != tt.want {
			t.Errorf("stripTags(%q) = %q; want %q", tt.input, got, tt.want)
		}
	}
}

func TestTruncateRespectsFuel(t *testing.T) {
	env := testEnv()
	amount := uint64(100)
	env.SetFuel(&amount)
	_, err := render(t, env, `{{ text|truncate(5000, true, '', 0) }}`, map[string]any{"text": strings.Repeat("x", 10000)})
	var templateErr *minijinja.Error
	if !errors.As(err, &templateErr) || templateErr.Kind != minijinja.ErrOutOfFuel {
		t.Fatalf("expected out of fuel, got %v", err)
	}
}
