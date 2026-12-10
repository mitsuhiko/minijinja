package pycompat

import (
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf8"

	minijinja "github.com/mitsuhiko/minijinja/minijinja-go/v3"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/filters"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/internal/fuel"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/value"
)

func (s formatSpec) formatValue(state *minijinja.State, val value.Value) (string, error) {
	if b, ok := val.AsBool(); ok {
		treatAsInt := s.align != 0 || s.sign == '+' || s.alternate || s.zero || s.width >= 0 || s.precision >= 0
		if s.typ == 's' {
			return "", formatError("bool cannot be formatted in string format")
		}
		if s.typ == 0 && !treatAsInt {
			if b {
				return s.padding("True", '<'), nil
			}
			return s.padding("False", '<'), nil
		}
		n := big.NewInt(0)
		if b {
			n.SetInt64(1)
		}
		return s.integer(n)
	}
	if val.Kind() == value.KindNumber && !val.IsActualFloat() {
		n, ok := new(big.Int).SetString(val.String(), 10)
		if !ok {
			return "", formatError("invalid integer")
		}
		return s.integer(n)
	}
	if val.IsActualFloat() {
		f, _ := val.AsFloat()
		return s.floating(f)
	}
	if val.IsUndefined() {
		return s.text("")
	}
	// Use the same serialization accounting as the built-in string filter.
	if val.Kind() == value.KindSeq || val.Kind() == value.KindMap || val.Kind() == value.KindIterable {
		if n, ok := val.Len(); ok {
			if err := fuel.Of(state).Ensure(fuel.CostOf(n, fuel.SlotCost)); err != nil {
				return "", err
			}
		}
	}
	text, err := filters.FilterString(state, val, nil, nil)
	if err != nil {
		return "", err
	}
	return s.text(text.String())
}

func (s formatSpec) padding(text string, defaultAlign byte) string {
	count := utf8.RuneCountInString(text)
	if s.width <= count {
		return text
	}
	padding := s.width - count
	align := s.align
	if align == 0 {
		align = defaultAlign
	}
	fill := s.fill
	if fill == "" {
		fill = " "
	}
	switch align {
	case '<':
		return text + strings.Repeat(fill, padding)
	case '^':
		left := padding / 2
		return strings.Repeat(fill, left) + text + strings.Repeat(fill, padding-left)
	default:
		return strings.Repeat(fill, padding) + text
	}
}
func (s formatSpec) text(text string) (string, error) {
	if s.typ != 0 && s.typ != 's' {
		return "", formatError("string cannot be formatted with this conversion type")
	}
	if s.precision >= 0 {
		n := s.precision
		for i := range text {
			if n == 0 {
				text = text[:i]
				break
			}
			n--
		}
	}
	return s.padding(text, '<'), nil
}

func groupDigits(text string, separator byte, size int) string {
	if separator == 0 || len(text) <= size {
		return text
	}
	var b strings.Builder
	first := len(text) % size
	if first == 0 {
		first = size
	}
	b.Grow(len(text) + (len(text)-1)/size)
	b.WriteString(text[:first])
	for i := first; i < len(text); i += size {
		b.WriteByte(separator)
		b.WriteString(text[i : i+size])
	}
	return b.String()
}
func (s formatSpec) groupDecimal(num string) string {
	if s.grouping == 0 {
		return num
	}
	if i := strings.IndexByte(num, '.'); i >= 0 {
		return groupDigits(num[:i], s.grouping, 3) + num[i:]
	}
	if i := strings.IndexAny(num, "eE"); i >= 0 {
		return groupDigits(num[:i], s.grouping, 3) + num[i:]
	}
	return groupDigits(num, s.grouping, 3)
}
func (s formatSpec) groupBinary(num string) (string, error) {
	if s.grouping == ',' {
		return "", formatError("',' cannot be specified with non-decimal format")
	}
	return groupDigits(num, s.grouping, 4), nil
}
func (s formatSpec) zeroPadding(num string, width int) string {
	if s.grouping == 0 {
		return strings.Repeat("0", width) + num
	}
	groupWidth := 3
	if s.grouping == '_' && strings.ContainsRune("boxX", rune(s.typ)) {
		groupWidth = 4
	}
	firstSep := strings.IndexByte(num, s.grouping)
	if dot := strings.IndexByte(num, '.'); dot >= 0 && (firstSep < 0 || dot < firstSep) {
		firstSep = dot
	}
	if firstSep < 0 {
		firstSep = strings.IndexAny(num, "eE")
	}
	if firstSep < 0 {
		firstSep = len(num)
	}
	prefix, suffix := num[:firstSep], num[firstSep:]
	padded := groupDigits(strings.Repeat("0", width)+prefix, s.grouping, groupWidth)
	trim := len(padded) - len(prefix) - width
	padded = padded[trim:]
	if strings.HasPrefix(padded, string(s.grouping)) {
		padded = "0" + padded
	}
	return padded + suffix
}
func (s formatSpec) number(num, sign string) string {
	prefix := ""
	if s.alternate {
		switch s.typ {
		case 'b':
			prefix = "0b"
		case 'o':
			prefix = "0o"
		case 'x':
			prefix = "0x"
		case 'X':
			prefix = "0X"
		}
	}
	if s.zero {
		if pad := s.width - len(sign) - len(prefix) - len(num); pad > 0 {
			return sign + prefix + s.zeroPadding(num, pad)
		}
		return sign + prefix + num
	}
	return s.padding(sign+prefix+num, '>')
}
func (s formatSpec) numberSign(negative bool) string {
	if negative {
		return "-"
	}
	if s.sign == '+' {
		return "+"
	}
	if s.sign == ' ' {
		return " "
	}
	return ""
}
func (s formatSpec) character(n *big.Int) (string, error) {
	if n.Sign() < 0 || !n.IsInt64() {
		return "", formatError("character format ('c') arg not in range(0x110000)")
	}
	i := n.Int64()
	if i > utf8.MaxRune || i >= 0xd800 && i <= 0xdfff {
		return "", formatError("character format ('c') arg not in range(0x110000)")
	}
	text := string(rune(i))
	if s.align != 0 {
		return s.padding(text, '>'), nil
	}
	if s.zero && s.width > 1 {
		return strings.Repeat("0", s.width-1) + text, nil
	}
	return s.padding(text, '>'), nil
}
func (s formatSpec) integer(n *big.Int) (string, error) {
	if s.typ == 'c' {
		return s.character(n)
	}
	if s.typ == 's' {
		return "", formatError("integer cannot be formatted in string format")
	}
	sign := s.numberSign(n.Sign() < 0)
	abs := new(big.Int).Abs(n)
	var num string
	switch s.typ {
	case 0, 'd':
		num = s.groupDecimal(abs.Text(10))
	case 'b', 'o', 'x', 'X':
		base := 2
		if s.typ == 'o' {
			base = 8
		} else if s.typ == 'x' || s.typ == 'X' {
			base = 16
		}
		var err error
		num, err = s.groupBinary(abs.Text(base))
		if err != nil {
			return "", err
		}
		if s.typ == 'X' {
			num = strings.ToUpper(num)
		}
	case 'e', 'E', 'f', 'F', 'g', 'G':
		if s.typ == 'f' || s.typ == 'F' {
			p := s.precision
			if p < 0 {
				p = 6
			}
			num = abs.Text(10)
			if p > 0 {
				num += "." + strings.Repeat("0", p)
			} else if s.alternate {
				num += "."
			}
			num = s.groupDecimal(num)
		} else if (s.typ == 'g' || s.typ == 'G') && len(abs.Text(10)) <= s.generalPrecision() {
			// Rust formats integral values directly in the fixed branch of g/G;
			// integer Display ignores floating-point decimal precision.
			num = s.groupDecimal(abs.Text(10))
		} else {
			num = s.integerScientific(abs)
		}
	default:
		return "", formatError("invalid numeric conversion type")
	}
	return s.number(num, sign), nil
}

// integerScientific avoids rounding through float64, which would lose digits
// for integers above 2^53. The integer is represented exactly by big.Float.
func (s formatSpec) integerScientific(n *big.Int) string {
	precision := s.precision
	if precision < 0 {
		precision = 6
	}
	general := s.typ == 'g' || s.typ == 'G'
	if general {
		precision = s.generalPrecision() - 1
	}
	nativePrecision := min(precision, 65535)
	f := new(big.Float).SetPrec(uint(max(n.BitLen()+2, 64))).SetInt(n)
	scientific := f.Text('e', nativePrecision)
	parts := strings.SplitN(scientific, "e", 2)
	mantissa := parts[0] + strings.Repeat("0", precision-nativePrecision)
	if general && !s.alternate && strings.Contains(mantissa, ".") {
		mantissa = strings.TrimRight(strings.TrimRight(mantissa, "0"), ".")
	}
	if !general && s.alternate && precision == 0 {
		mantissa += "."
	}
	marker := "e"
	if s.typ == 'E' || s.typ == 'G' {
		marker = "E"
	}
	return s.groupDecimal(mantissa) + marker + parts[1]
}

func pythonFloat(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	if x := math.Abs(f); x != 0 && (x < 1e-4 || x >= 1e16) {
		return strconv.FormatFloat(f, 'e', -1, 64)
	}
	text := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(text, ".") {
		text += ".0"
	}
	return text
}
func (s formatSpec) generalPrecision() int {
	if s.precision < 0 {
		return 6
	}
	return max(s.precision, 1)
}

func (s formatSpec) floatDigits(f float64) string {
	typ := s.typ
	p := s.precision
	if p < 0 {
		p = 6
	}
	if (typ == 'g' || typ == 'G' || typ == 0) && p == 0 {
		p = 1
	}
	verb := typ
	if verb == 0 {
		verb = 'g'
	}
	if math.IsNaN(f) {
		if verb == 'E' || verb == 'F' || verb == 'G' {
			return "NAN"
		}
		return "nan"
	}
	if math.IsInf(f, 0) {
		if verb == 'E' || verb == 'F' || verb == 'G' {
			return "INF"
		}
		return "inf"
	}
	if (verb == 'g' || verb == 'G') && f == 0 {
		return "0"
	}
	var num string
	if (verb == 'g' || verb == 'G') && s.alternate {
		// Use scientific exponent to choose fixed or exponent form, retaining
		// the trailing zeros required by the alternate form.
		probe := strconv.FormatFloat(f, 'e', p-1, 64)
		parts := strings.SplitN(probe, "e", 2)
		exp, _ := strconv.Atoi(parts[1])
		if exp >= -4 && exp < p {
			digits := max(0, p-1-exp)
			num = strconv.FormatFloat(f, 'f', digits, 64)
		} else {
			num = probe
			if verb == 'G' {
				num = strings.Replace(num, "e", "E", 1)
			}
		}
	} else {
		if verb == 'F' {
			verb = 'f'
		}
		num = strconv.FormatFloat(f, verb, p, 64)
	}
	if s.alternate && p == 0 && (verb == 'f' || verb == 'F' || verb == 'e' || verb == 'E') {
		if at := strings.IndexAny(num, "eE"); at >= 0 {
			num = num[:at] + "." + num[at:]
		} else {
			num += "."
		}
	}
	return s.groupDecimal(num)
}
func (s formatSpec) floating(f float64) (string, error) {
	if strings.ContainsRune("bdoxXcs", rune(s.typ)) && s.typ != 0 {
		return "", formatError("float cannot be formatted with this conversion type")
	}
	sign := s.numberSign(math.Signbit(f))
	if math.IsNaN(f) {
		sign = ""
	}
	if s.typ == 0 && s.precision < 0 {
		num := pythonFloat(math.Abs(f))
		if i := strings.IndexByte(num, 'e'); i >= 0 && s.alternate && !strings.Contains(num[:i], ".") {
			num = num[:i] + "." + num[i:]
		}
		if !strings.ContainsAny(num, "eE") {
			num = s.groupDecimal(num)
		}
		return s.number(num, sign), nil
	}
	num := s.floatDigits(math.Abs(f))
	if s.typ == 0 && f != 0 && !math.IsNaN(f) && !math.IsInf(f, 0) && !strings.ContainsAny(num, ".eE") {
		num += ".0"
	}
	return s.number(num, sign), nil
}
