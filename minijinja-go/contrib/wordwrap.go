package contrib

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	minijinja "github.com/mitsuhiko/minijinja/minijinja-go/v3"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/internal/fuel"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/value"
)

// Wordwrap wraps each paragraph to a width, using the same optimal-fit
// penalties and approximate character widths as Rust's default wordwrap.
func Wordwrap(state minijinja.FilterState, val value.Value, args []value.Value, kwargs map[string]value.Value) (value.Value, error) {
	bound, present, err := bindArgs(args, kwargs, "width", "break_long_words", "wrapstring", "break_on_hyphens")
	if err != nil {
		return value.Undefined(), err
	}
	width, err := optionalNonnegative(bound[0], present[0], 79)
	if err != nil {
		return value.Undefined(), err
	}
	breakLong, err := optionalBool(bound[1], present[1], true)
	if err != nil {
		return value.Undefined(), err
	}
	separator, err := optionalString(bound[2], present[2], "\n")
	if err != nil {
		return value.Undefined(), err
	}
	breakHyphens, err := optionalBool(bound[3], present[3], true)
	if err != nil {
		return value.Undefined(), err
	}
	text, _ := val.AsString()
	if strings.TrimSpace(text) == "" {
		return value.FromString(""), nil
	}
	tracker := fuel.Of(state)
	paragraphCount := strings.Count(text, "\n") + 1
	if err := tracker.Ensure(fuel.CostOf(paragraphCount, fuel.SlotCost)); err != nil {
		return value.Undefined(), err
	}
	if err := tracker.Consume(fuel.CostOf(paragraphCount, fuel.ItemCost)); err != nil {
		return value.Undefined(), err
	}
	var out strings.Builder
	paragraphs := strings.Split(text, "\n")
	// Rust str.lines omits the last empty line and removes CR from CRLF.
	if strings.HasSuffix(text, "\n") {
		paragraphs = paragraphs[:len(paragraphs)-1]
	}
	for i, paragraph := range paragraphs {
		if i < len(paragraphs)-1 || strings.HasSuffix(text, "\n") {
			paragraph = strings.TrimSuffix(paragraph, "\r")
		}
		if i > 0 {
			if err := wrapAppend(&out, separator, tracker); err != nil {
				return value.Undefined(), err
			}
		}
		if strings.TrimSpace(paragraph) == "" {
			continue
		}
		lines, err := wrapParagraph(paragraph, width, breakLong, breakHyphens, tracker)
		if err != nil {
			return value.Undefined(), err
		}
		for j, line := range lines {
			if j > 0 {
				if err := wrapAppend(&out, separator, tracker); err != nil {
					return value.Undefined(), err
				}
			}
			if err := wrapAppend(&out, line, tracker); err != nil {
				return value.Undefined(), err
			}
		}
	}
	return value.FromString(out.String()), nil
}

func wrapAppend(out *strings.Builder, s string, tracker *fuel.Tracker) error {
	if len(s) > math.MaxInt-out.Len() {
		return minijinja.NewError(minijinja.ErrInvalidOperation, "wordwrap result is too large")
	}
	if err := tracker.Ensure(fuel.CostOf(out.Len()+len(s), fuel.ByteCost)); err != nil {
		return err
	}
	out.WriteString(s)
	return nil
}

type wrapWord struct {
	text, space string
	width       int
}

// wrapParagraph follows minijinja-contrib's handling of leading whitespace,
// then applies the textwrap word splitting and optimal line breaks.
func wrapParagraph(p string, width int, breakLong, breakHyphens bool, tracker *fuel.Tracker) ([]string, error) {
	rest := strings.TrimLeftFunc(p, isASCIIWhitespace)
	indent := p[:len(p)-len(rest)]
	indentWidth := wrapDisplayWidth(indent)
	if breakLong && indent != "" && indentWidth < width {
		end := strings.IndexFunc(rest, isASCIIWhitespace)
		if end < 0 {
			end = len(rest)
		}
		word := rest[:end]
		fragment := word
		if breakHyphens {
			for i := 1; i+1 < len(word); i++ {
				if isHyphenPoint(word, i) {
					fragment = word[:i+1]
					break
				}
			}
		}
		if wrapDisplayWidth(fragment) > width {
			remaining := width - indentWidth
			cut := 0
			for offset := 0; offset < len(fragment); {
				r, size := utf8.DecodeRuneInString(fragment[offset:])
				w := wrapDisplayWidth(string(r))
				if w > remaining {
					break
				}
				remaining -= w
				offset += size
				cut = offset
			}
			if cut > 0 {
				lines, err := wrapText(rest[cut:], width, breakLong, breakHyphens, tracker)
				if err != nil {
					return nil, err
				}
				return append([]string{p[:len(indent)+cut]}, lines...), nil
			}
		}
	}
	lines, err := wrapText(p, width, breakLong, breakHyphens, tracker)
	if err != nil {
		return nil, err
	}
	if len(lines) > 1 && strings.TrimFunc(lines[0], isASCIIWhitespace) == "" {
		lines = lines[1:]
	}
	return lines, nil
}
func isASCIIWhitespace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\v' || r == '\f'
}

// wrapText's fast path, word fragments and wrapping policy are adapted from
// textwrap 0.16.2 (MIT); see third_party/textwrap-LICENSE.
func wrapText(p string, width int, breakLong, breakHyphens bool, tracker *fuel.Tracker) ([]string, error) {
	if len(p) < width {
		return []string{strings.TrimRight(p, " ")}, nil
	}
	words := make([]wrapWord, 0)
	appendWord := func(word wrapWord) error {
		if err := tracker.Consume(fuel.ItemCost); err != nil {
			return err
		}
		if err := tracker.Ensure(fuel.CostOf(len(words)+1, 128)); err != nil {
			return err
		}
		words = append(words, word)
		return nil
	}
	// Only ASCII spaces delimit words, and each word owns trailing spaces.
	start := 0
	inSpace := false
	for i, r := range p {
		if inSpace && r != ' ' {
			if err := wrapToken(p[start:i], width, breakLong, breakHyphens, appendWord); err != nil {
				return nil, err
			}
			start = i
		}
		inSpace = r == ' '
	}
	if start < len(p) {
		if err := wrapToken(p[start:], width, breakLong, breakHyphens, appendWord); err != nil {
			return nil, err
		}
	}
	if len(words) == 0 {
		return []string{""}, nil
	}
	ends, err := optimalWrap(words, width, tracker)
	if err != nil {
		return nil, err
	}
	lines := make([]string, 0, len(ends))
	start = 0
	for _, end := range ends {
		var line strings.Builder
		for i := start; i < end; i++ {
			if err := wrapAppend(&line, words[i].text, tracker); err != nil {
				return nil, err
			}
			if i+1 < end {
				if err := wrapAppend(&line, words[i].space, tracker); err != nil {
					return nil, err
				}
			}
		}
		lines = append(lines, line.String())
		start = end
	}
	return lines, nil
}

func wrapToken(token string, width int, breakLong, breakHyphens bool, appendWord func(wrapWord) error) error {
	text := strings.TrimRight(token, " ")
	space := token[len(text):]
	start := 0
	if breakHyphens {
		for i := 1; i+1 < len(text); i++ {
			if !isHyphenPoint(text, i) {
				continue
			}
			end := i + 1
			if err := wrapFragment(text[start:end], "", width, breakLong, appendWord); err != nil {
				return err
			}
			start = end
		}
	}
	return wrapFragment(text[start:], space, width, breakLong, appendWord)
}
func wrapFragment(text, space string, width int, breakLong bool, appendWord func(wrapWord) error) error {
	w := wrapDisplayWidth(text)
	if !breakLong || w <= width {
		return appendWord(wrapWord{text, space, w})
	}
	start, current := 0, 0
	for i := 0; i < len(text); {
		next, cw := wrapNextWidth(text, i)
		if cw > 0 && current > 0 && current+cw > width {
			if err := appendWord(wrapWord{text[start:i], "", current}); err != nil {
				return err
			}
			start = i
			current = cw
		} else {
			current += cw
		}
		i = next
	}
	if start < len(text) {
		return appendWord(wrapWord{text[start:], space, current})
	}
	return nil
}
func isHyphenPoint(word string, i int) bool {
	if word[i] != '-' {
		return false
	}
	before, _ := utf8.DecodeLastRuneInString(word[:i])
	after, _ := utf8.DecodeRuneInString(word[i+1:])
	return wrapAlnum(before) && wrapAlnum(after)
}
func wrapAlnum(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || (unicode.Properties["Other_Alphabetic"] != nil && unicode.Is(unicode.Properties["Other_Alphabetic"], r))
}

// Without textwrap's optional unicode-width feature, code points below U+1100
// are width one and the rest width two. ANSI CSI/OSC escapes have zero width.
func wrapDisplayWidth(s string) int {
	w := 0
	for i := 0; i < len(s); {
		next, n := wrapNextWidth(s, i)
		w += n
		i = next
	}
	return w
}
func wrapNextWidth(s string, i int) (int, int) {
	r, size := utf8.DecodeRuneInString(s[i:])
	j := i + size
	if r == '\x1b' {
		if j >= len(s) {
			return j, 0
		}
		next, n := utf8.DecodeRuneInString(s[j:])
		j += n
		switch next {
		case '[':
			for j < len(s) {
				c, n := utf8.DecodeRuneInString(s[j:])
				j += n
				if c >= 0x40 && c <= 0x7e {
					break
				}
			}
		case ']':
			last := rune(']')
			for j < len(s) {
				c, n := utf8.DecodeRuneInString(s[j:])
				j += n
				if c == '\a' || (c == '\\' && last == '\x1b') {
					break
				}
				last = c
			}
		}
		return j, 0
	}
	if r < 0x1100 {
		return j, 1
	}
	return j, 2
}
