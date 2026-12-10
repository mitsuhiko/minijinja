package contrib

import (
	"html"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	minijinja "github.com/mitsuhiko/minijinja/minijinja-go/v3"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/filters"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/value"
)

// Striptags removes HTML tags and comments, decodes entities and collapses
// whitespace. Named HTML5 entities are supported.
func Striptags(state minijinja.FilterState, val value.Value, args []value.Value, kwargs map[string]value.Value) (value.Value, error) {
	if _, _, err := bindArgs(args, kwargs); err != nil {
		return value.Undefined(), err
	}
	text, err := filters.FilterString(state, val, nil, nil)
	if err != nil {
		return value.Undefined(), err
	}
	s, _ := text.AsString()
	return value.FromString(stripTags(s)), nil
}

type stripState uint8

const (
	stripText stripState = iota
	stripTagStart
	stripTag
	stripEntity
	stripCommentStart1
	stripCommentStart2
	stripComment
	stripCommentEnd1
	stripCommentEnd2
)

func stripTags(s string) string {
	var out, entity strings.Builder
	state := stripText
	lastSpace := false
	push := func(r rune) {
		if unicode.IsSpace(r) {
			if out.Len() > 0 && !lastSpace {
				out.WriteByte(' ')
				lastSpace = true
			}
			return
		}
		out.WriteRune(r)
		lastSpace = false
	}
	writeRaw := func(s string) {
		out.WriteString(s)
		if s != "" {
			lastSpace = false
		}
	}
	process := func(r rune, eof bool) {
		switch state {
		case stripText:
			switch {
			case eof:
			case r == '<':
				state = stripTagStart
			case r == '&':
				entity.Reset()
				state = stripEntity
			default:
				push(r)
			}
		case stripTagStart:
			switch r {
			case '>':
				state = stripText
			case '!':
				state = stripCommentStart1
			default:
				state = stripTag
			}
		case stripTag:
			if r == '>' {
				state = stripText
			}
		case stripCommentStart1:
			if r == '-' {
				state = stripCommentStart2
			} else {
				state = stripTag
			}
		case stripCommentStart2:
			if r == '-' {
				state = stripComment
			} else {
				state = stripTag
			}
		case stripComment:
			if r == '-' {
				state = stripCommentEnd1
			}
		case stripCommentEnd1:
			if r == '-' {
				state = stripCommentEnd2
			} else {
				state = stripComment
			}
		case stripCommentEnd2:
			if r == '>' {
				state = stripText
			} else {
				state = stripComment
			}
		case stripEntity:
			if eof || r == 0 || r == ';' || r == '<' || r == '&' || unicode.IsSpace(r) {
				name := entity.String()
				if decoded, ok := decodeEntity(name); ok {
					for _, c := range decoded {
						push(c)
					}
				} else {
					writeRaw("&" + name)
					if r == ';' && !eof {
						writeRaw(";")
					}
				}
				switch {
				case !eof && r == '<':
					state = stripTagStart
				case !eof && r == '&':
					entity.Reset()
					state = stripEntity
				default:
					if !eof && unicode.IsSpace(r) {
						push(r)
					}
					state = stripText
				}
			} else {
				entity.WriteRune(r)
			}
		}
	}
	for _, r := range s {
		process(r, false)
	}
	process(0, true)
	return strings.TrimRightFunc(out.String(), unicode.IsSpace)
}

func decodeEntity(name string) (string, bool) {
	if strings.HasPrefix(name, "#") {
		digits := name[1:]
		base := 10
		if strings.HasPrefix(digits, "x") || strings.HasPrefix(digits, "X") {
			base, digits = 16, digits[1:]
		}
		n, err := strconv.ParseUint(digits, base, 32)
		if err != nil || n > utf8.MaxRune || !utf8.ValidRune(rune(n)) {
			return "", false
		}
		return string(rune(n)), true
	}
	original := "&" + name + ";"
	decoded := html.UnescapeString(original)
	// UnescapeString accepts a known prefix of an unknown name. MiniJinja
	// only resolves whole entity names, so keep the original in that case.
	if decoded == original || (strings.HasSuffix(decoded, ";") && decoded != ";") {
		return "", false
	}
	return decoded, true
}
