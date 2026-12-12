package pycompat

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	minijinja "github.com/mitsuhiko/minijinja/minijinja-go/v3"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/internal/fuel"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/value"
)

// The format syntax and numeric behavior follow MiniJinja's formatting.rs.
// This implementation handles the str.format style, not the printf filter.
const maxFormatSize = 10_000_000

type formatSpec struct {
	fill             string
	align            byte
	sign             byte
	alternate, zero  bool
	width, precision int // -1 when omitted
	grouping, typ    byte
	location         int
}

type formatParser struct {
	source  string
	pos     int
	tracker *fuel.Tracker
}

func formatError(msg string, args ...any) error {
	return minijinja.NewError(minijinja.ErrInvalidOperation, fmt.Sprintf(msg, args...))
}
func (p *formatParser) has(c byte) bool { return p.pos < len(p.source) && p.source[p.pos] == c }
func (p *formatParser) accept(c byte) bool {
	if p.has(c) {
		p.pos++
		return true
	}
	return false
}
func (p *formatParser) number() (int, bool, error) {
	start := p.pos
	for p.pos < len(p.source) && p.source[p.pos] >= '0' && p.source[p.pos] <= '9' {
		p.pos++
	}
	if p.pos == start {
		return 0, false, nil
	}
	n, err := strconv.ParseUint(p.source[start:p.pos], 10, 64)
	if err != nil || n > uint64(math.MaxInt) {
		return 0, false, formatError("invalid integer in the format string at offset %d", p.pos)
	}
	return int(n), true, nil
}
func identStart(c byte) bool { return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func identNext(c byte) bool  { return identStart(c) || c >= '0' && c <= '9' }
func (p *formatParser) identifier() string {
	start := p.pos
	if p.pos >= len(p.source) || !identStart(p.source[p.pos]) {
		return ""
	}
	p.pos++
	for p.pos < len(p.source) && identNext(p.source[p.pos]) {
		p.pos++
	}
	return p.source[start:p.pos]
}

func (p *formatParser) spec() (formatSpec, error) {
	s := formatSpec{fill: " ", width: -1, precision: -1, location: p.pos}
	if p.pos < len(p.source) {
		r, n := utf8.DecodeRuneInString(p.source[p.pos:])
		if p.pos+n < len(p.source) && strings.ContainsRune("<>^", rune(p.source[p.pos+n])) {
			s.fill = string(r)
			s.align = p.source[p.pos+n]
			p.pos += n + 1
		} else if r == '<' || r == '>' || r == '^' {
			s.align = byte(r)
			p.pos += n
		}
	}
	if p.pos < len(p.source) && strings.ContainsRune("+- ", rune(p.source[p.pos])) {
		s.sign = p.source[p.pos]
		p.pos++
	}
	s.alternate = p.accept('#')
	s.zero = p.accept('0')
	width, found, err := p.number()
	if err != nil {
		return s, err
	}
	if found {
		s.width = width
	} else if s.zero {
		s.zero = false
		s.width = 0
	}
	if p.pos < len(p.source) && (p.source[p.pos] == ',' || p.source[p.pos] == '_') {
		s.grouping = p.source[p.pos]
		p.pos++
	}
	if p.accept('.') {
		n, ok, err := p.number()
		if err != nil {
			return s, err
		}
		if ok {
			s.precision = n
		}
	}
	if p.pos >= len(p.source) {
		return s, formatError("incomplete format spec at offset %d; missing conversion type", p.pos)
	}
	if !p.has('}') {
		if !strings.ContainsRune("bdo xXeEfFgGcs", rune(p.source[p.pos])) || p.source[p.pos] == ' ' {
			return s, formatError("invalid conversion type '%c' in format spec at offset %d", p.source[p.pos], p.pos)
		}
		s.typ = p.source[p.pos]
		p.pos++
	}
	if s.typ == 'c' && (s.sign != 0 || s.alternate || s.grouping != 0) {
		return s, formatError("invalid character format at offset %d", s.location)
	}
	if s.width > maxFormatSize || s.precision > maxFormatSize {
		return s, formatError("format spec at offset %d is too large", s.location)
	}
	return s, nil
}

type formatPath struct {
	attribute bool
	name      string
}
type formatField struct {
	kind     byte
	index    int
	name     string
	path     []formatPath
	spec     formatSpec
	location int
}

func (p *formatParser) field() (formatField, error) {
	f := formatField{location: p.pos}
	p.pos++
	if index, found, err := p.number(); err != nil {
		return f, err
	} else if found {
		f.kind = 'i'
		f.index = index
	} else if name := p.identifier(); name != "" {
		f.kind = 'n'
		f.name = name
	}
	if f.kind != 0 {
		for {
			if p.accept('.') {
				name := p.identifier()
				if name == "" {
					return f, formatError("missing attribute name after '.' in format spec at offset %d", p.pos)
				}
				if err := p.tracker.Consume(fuel.ItemCost); err != nil {
					return f, err
				}
				if err := p.tracker.Ensure(fuel.CostOf(len(f.path)+1, fuel.SlotCost)); err != nil {
					return f, err
				}
				f.path = append(f.path, formatPath{true, name})
			} else if p.accept('[') {
				start := p.pos
				end := strings.IndexByte(p.source[start:], ']')
				if end < 0 {
					return f, formatError("incomplete format key at offset %d", start)
				}
				p.pos = start + end + 1
				if err := p.tracker.Consume(fuel.ItemCost); err != nil {
					return f, err
				}
				if err := p.tracker.Ensure(fuel.CostOf(len(f.path)+1, fuel.SlotCost)); err != nil {
					return f, err
				}
				f.path = append(f.path, formatPath{false, p.source[start : start+end]})
			} else {
				break
			}
		}
	}
	if p.accept(':') {
		var err error
		f.spec, err = p.spec()
		if err != nil {
			return f, err
		}
	} else {
		f.spec = formatSpec{fill: " ", width: -1, precision: -1, location: f.location}
	}
	if !p.accept('}') {
		return f, formatError("missing closing '}' in format spec at offset %d", f.location)
	}
	return f, nil
}

func formatMethod(state *minijinja.State, format string, args []value.Value, kwargs map[string]value.Value) (value.Value, error) {
	tracker := fuel.Of(state)
	p := formatParser{source: format, tracker: tracker}
	var out strings.Builder
	argIndex := 0
	auto, manual := false, false
	appendText := func(s string) error {
		if len(s) > math.MaxInt-out.Len() {
			return formatError("formatted result is too large")
		}
		if err := tracker.Ensure(fuel.CostOf(out.Len()+len(s), fuel.ByteCost)); err != nil {
			return err
		}
		out.WriteString(s)
		return nil
	}
	for p.pos < len(p.source) {
		start := p.pos
		for p.pos < len(p.source) && p.source[p.pos] != '{' && p.source[p.pos] != '}' {
			p.pos++
		}
		if p.pos > start {
			if err := appendText(p.source[start:p.pos]); err != nil {
				return value.Undefined(), err
			}
			continue
		}
		if p.pos+1 < len(p.source) && p.source[p.pos+1] == p.source[p.pos] {
			if err := appendText(p.source[p.pos : p.pos+1]); err != nil {
				return value.Undefined(), err
			}
			p.pos += 2
			continue
		}
		if p.has('}') {
			return value.Undefined(), formatError("invalid single '}' in format string at offset %d", p.pos)
		}
		f, err := p.field()
		if err != nil {
			return value.Undefined(), err
		}
		if err := tracker.Consume(fuel.FormatSpecCost); err != nil {
			return value.Undefined(), err
		}
		var arg value.Value
		switch f.kind {
		case 'i':
			if auto {
				return value.Undefined(), formatError("cannot switch from automatic numbering to manual field specification at offset %d", f.location)
			}
			manual = true
			if f.index >= len(args) {
				return value.Undefined(), formatError("argument not found for format field at offset %d", f.location)
			}
			arg = args[f.index]
		case 'n':
			var ok bool
			arg, ok = kwargs[f.name]
			if !ok {
				return value.Undefined(), formatError("argument not found for format field at offset %d", f.location)
			}
		default:
			if manual {
				return value.Undefined(), formatError("cannot switch from manual field specification to automatic numbering at offset %d", f.location)
			}
			auto = true
			if argIndex >= len(args) {
				return value.Undefined(), formatError("argument not found for format field at offset %d", f.location)
			}
			arg = args[argIndex]
			argIndex++
		}
		for _, part := range f.path {
			if part.attribute {
				arg = arg.GetAttr(part.name)
			} else if index, err := strconv.ParseUint(part.name, 10, 63); err == nil {
				arg = arg.GetItem(value.FromInt(int64(index)))
			} else {
				arg = arg.GetAttr(part.name)
			}
		}
		if f.kind != 0 && arg.IsUndefined() {
			return value.Undefined(), formatError("argument not found for format field at offset %d", f.location)
		}
		// Check size before allocating padding/precision, including multibyte fill.
		minBytes := max(f.spec.width, 0)
		if len(f.spec.fill) > 1 {
			if minBytes > math.MaxInt/len(f.spec.fill) {
				return value.Undefined(), formatError("format result is too large")
			}
			minBytes *= len(f.spec.fill)
		}
		minBytes = max(minBytes, max(f.spec.precision, 0))
		if minBytes > math.MaxInt-out.Len() {
			return value.Undefined(), formatError("formatted result is too large")
		}
		if err := tracker.Ensure(fuel.CostOf(out.Len()+minBytes, fuel.ByteCost)); err != nil {
			return value.Undefined(), err
		}
		formatted, err := f.spec.formatValue(state, arg)
		if err != nil {
			return value.Undefined(), err
		}
		if err := appendText(formatted); err != nil {
			return value.Undefined(), err
		}
	}
	return value.FromString(out.String()), nil
}
