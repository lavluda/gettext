package php

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// A short format must not exhaust the memory, so widths and the output are
// limited, where PHP relies on its memory limit.
const (
	maxWidth  = 1 << 20 // also for the precision
	maxOutput = 1 << 24 // in bytes
)

// Errors of Vsprintf. All but ErrOutputTooLarge are ways PHP's vsprintf refuses
// its input, though PHP allows larger numbers than ErrNumberTooLarge does.
var (
	ErrMissingArguments   = errors.New("missing format arguments")
	ErrUnknownSpecifier   = errors.New("unknown format specifier")
	ErrTruncated          = errors.New("missing format specifier at end of string")
	ErrZeroArgumentNumber = errors.New("argument number specifier must be greater than zero")
	ErrNumberTooLarge     = errors.New("width and precision must be between 0 and 1048576")
	ErrOutputTooLarge     = errors.New("output is larger than 16 MiB")
)

// Vsprintf implements PHP vsprintf.
//
// Supported: %%, %b %c %d %e %E %f %F %o %s %u %x %X %g %G %h %H,
// argument numbers (%1$s), flags -, +, space, 0, 'c, width, precision, and 'l'.
func Vsprintf(format string, args ...any) (string, error) {
	runes := []rune(format)
	var out strings.Builder
	out.Grow(len(format) + 16)

	nextArg := 0
	missing := 0
	i := 0

	for i < len(runes) {
		if runes[i] != '%' {
			out.WriteRune(runes[i])
			i++
			continue
		}
		i++

		if i >= len(runes) {
			return "", ErrTruncated
		}
		if runes[i] == '%' {
			out.WriteByte('%')
			i++
			continue
		}

		spec := formatSpec{pad: ' '}

		// Argument number: digits followed by '$'.
		digitsEnd := i
		for digitsEnd < len(runes) && isASCIIDigit(runes[digitsEnd]) {
			digitsEnd++
		}
		argNumber := -1
		if digitsEnd > i && digitsEnd < len(runes) && runes[digitsEnd] == '$' {
			num, err := strconv.Atoi(string(runes[i:digitsEnd]))
			if err != nil || num == 0 {
				return "", ErrZeroArgumentNumber
			}
			argNumber = num - 1
			i = digitsEnd + 1
		}

		// Flags.
	flagLoop:
		for i < len(runes) {
			switch runes[i] {
			case ' ', '0':
				spec.pad = runes[i]
			case '-':
				spec.left = true
			case '+':
				spec.sign = true
			case '\'':
				i++
				if i >= len(runes) {
					return "", ErrTruncated
				}
				spec.pad = runes[i]
			default:
				break flagLoop
			}
			i++
		}

		// Width.
		widthStart := i
		for i < len(runes) && isASCIIDigit(runes[i]) {
			i++
		}
		if i > widthStart {
			width, err := strconv.ParseInt(string(runes[widthStart:i]), 10, 32)
			if err != nil || width > maxWidth {
				return "", ErrNumberTooLarge
			}
			spec.width = int(width)
		}

		// Precision.
		if i < len(runes) && runes[i] == '.' {
			i++
			precStart := i
			for i < len(runes) && isASCIIDigit(runes[i]) {
				i++
			}
			// Without digits, the default precision is used.
			if i > precStart {
				precision, err := strconv.ParseInt(string(runes[precStart:i]), 10, 32)
				if err != nil || precision > maxWidth {
					return "", ErrNumberTooLarge
				}
				spec.hasPrecision = true
				spec.precision = int(precision)
			}
		}

		// Optional length modifier 'l'.
		if i < len(runes) && runes[i] == 'l' {
			i++
		}

		if i >= len(runes) {
			return "", ErrTruncated
		}
		specifier := runes[i]
		i++

		idx := argNumber
		if idx < 0 {
			idx = nextArg
			nextArg++
		}
		if idx >= len(args) {
			if idx+1 > missing {
				missing = idx + 1
			}
			continue
		}

		if err := spec.render(specifier, args[idx], &out); err != nil {
			return "", err
		}
		if out.Len() > maxOutput {
			return "", ErrOutputTooLarge
		}
	}

	if missing > 0 {
		return "", fmt.Errorf("%w: The arguments array must contain %d items, %d given", ErrMissingArguments, missing, len(args))
	}
	return out.String(), nil
}

func isASCIIDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

type formatSpec struct {
	pad          rune
	left         bool
	sign         bool
	width        int
	hasPrecision bool
	precision    int
}

// floatPrecision is at most 53, as in PHP.
func (s formatSpec) floatPrecision() int {
	if s.hasPrecision {
		return min(s.precision, 53)
	}
	return 6
}

func (s formatSpec) render(specifier rune, arg any, out *strings.Builder) error {
	switch specifier {
	case '%': // "%5%" uses up an argument, "%%" does not
		out.WriteByte('%')
	case 's':
		text := argToString(arg)
		if s.hasPrecision && s.precision < len(text) {
			text = strings.ToValidUTF8(text[:s.precision], "\uFFFD")
		}
		s.push(out, text, false)
	case 'd':
		v := argToInt(arg)
		var digits string
		if v < 0 {
			digits = strconv.FormatUint(uint64(-v), 10)
		} else {
			digits = strconv.FormatUint(uint64(v), 10)
		}
		s.pushNumber(out, digits, v < 0)
	case 'u':
		s.sign = false
		s.pushNumber(out, strconv.FormatUint(uint64(argToInt(arg)), 10), false)
	case 'x':
		s.pushBits(out, strconv.FormatUint(uint64(argToInt(arg)), 16))
	case 'X':
		s.pushBits(out, strings.ToUpper(strconv.FormatUint(uint64(argToInt(arg)), 16)))
	case 'o':
		s.pushBits(out, strconv.FormatUint(uint64(argToInt(arg)), 8))
	case 'b':
		s.pushBits(out, strconv.FormatUint(uint64(argToInt(arg)), 2))
	case 'c':
		out.WriteRune(rune(byte(argToInt(arg) & 0xFF)))
	case 'f', 'F':
		v := argToFloat(arg)
		text := strconv.FormatFloat(math.Abs(v), 'f', s.floatPrecision(), 64)
		s.pushFloat(out, v, text, v < 0)
	case 'e', 'E':
		v := argToFloat(arg)
		text := exponentForm(math.Abs(v), s.floatPrecision(), specifier == 'E')
		s.pushFloat(out, v, text, v < 0)
	case 'g', 'G', 'h', 'H':
		v := argToFloat(arg)
		upper := specifier == 'G' || specifier == 'H'
		text := generalForm(math.Abs(v), s.floatPrecision(), upper)
		s.pushFloat(out, v, text, math.Signbit(v))
	default:
		return fmt.Errorf("%w: %%%c", ErrUnknownSpecifier, specifier)
	}
	return nil
}

func (s formatSpec) pushNumber(out *strings.Builder, digits string, negative bool) {
	// PHP never pads a left-aligned integer with zeros.
	if s.left && s.pad == '0' {
		s.pad = ' '
	}
	s.pushSigned(out, digits, negative)
}

func (s formatSpec) pushSigned(out *strings.Builder, digits string, negative bool) {
	switch {
	case negative:
		digits = "-" + digits
	case s.sign:
		digits = "+" + digits
	}
	s.push(out, digits, negative || s.sign)
}

// pushFloat writes the digits of v, or the name of a special value, which PHP
// does not pad.
func (s formatSpec) pushFloat(out *strings.Builder, v float64, digits string, negative bool) {
	switch {
	case math.IsNaN(v):
		out.WriteString("NaN")
	case math.IsInf(v, 1):
		out.WriteString("INF")
	case math.IsInf(v, -1):
		out.WriteString("-INF")
	default:
		s.pushSigned(out, digits, negative)
	}
}

// pushBits writes an unsigned number in base 2, 8 or 16. PHP writes no digits
// at all when a precision is given.
func (s formatSpec) pushBits(out *strings.Builder, digits string) {
	if s.hasPrecision {
		digits = ""
	}
	s.push(out, digits, false)
}

func (s formatSpec) push(out *strings.Builder, text string, hasSign bool) {
	padding := s.width - len(text)
	if padding < 0 {
		padding = 0
	}
	body := text

	if !s.left {
		if hasSign && s.pad == '0' && len(body) > 0 {
			out.WriteByte(body[0])
			body = body[1:]
		}
		writeRepeat(out, s.pad, padding)
	}
	out.WriteString(body)
	if s.left {
		writeRepeat(out, s.pad, padding)
	}
}

func writeRepeat(out *strings.Builder, r rune, n int) {
	for range n {
		out.WriteRune(r)
	}
}

func exponentForm(value float64, precision int, upper bool) string {
	formatted := strconv.FormatFloat(value, 'e', precision, 64)
	mantissa, expStr, ok := strings.Cut(formatted, "e")
	if !ok {
		return formatted
	}
	exp, _ := strconv.Atoi(expStr)
	marker := 'e'
	if upper {
		marker = 'E'
	}
	sign := '+'
	if exp < 0 {
		sign = '-'
		exp = -exp
	}
	return fmt.Sprintf("%s%c%c%d", mantissa, marker, sign, exp)
}

func generalForm(value float64, precision int, upper bool) string {
	if value == 0 {
		return "0"
	}
	if precision < 1 {
		precision = 1
	}
	// The exponent after rounding: 999999.5 is 1.0e+6 with six digits.
	_, exponentText, _ := strings.Cut(strconv.FormatFloat(value, 'e', precision-1, 64), "e")
	exponent, _ := strconv.Atoi(exponentText)
	if exponent < -4 || exponent >= precision {
		text := exponentForm(value, precision-1, upper)
		marker := "e"
		if upper {
			marker = "E"
		}
		mantissa, rest, _ := strings.Cut(text, marker)
		if strings.Contains(mantissa, ".") {
			mantissa = strings.TrimRight(mantissa, "0")
			mantissa = strings.TrimRight(mantissa, ".")
		}
		if !strings.Contains(mantissa, ".") {
			mantissa += ".0"
		}
		return mantissa + marker + rest
	}

	decimals := precision - 1 - exponent
	if decimals < 0 {
		decimals = 0
	}
	text := strconv.FormatFloat(value, 'f', decimals, 64)
	if strings.Contains(text, ".") {
		text = strings.TrimRight(text, "0")
		text = strings.TrimRight(text, ".")
	}
	return text
}

func argToString(arg any) string {
	switch v := arg.(type) {
	case nil:
		return ""
	case string:
		return v
	case []byte:
		return string(v)
	case bool:
		if v {
			return "1"
		}
		return ""
	case int:
		return strconv.Itoa(v)
	case int8:
		return strconv.FormatInt(int64(v), 10)
	case int16:
		return strconv.FormatInt(int64(v), 10)
	case int32:
		return strconv.FormatInt(int64(v), 10)
	case int64:
		return strconv.FormatInt(v, 10)
	case uint:
		return strconv.FormatUint(uint64(v), 10)
	case uint8:
		return strconv.FormatUint(uint64(v), 10)
	case uint16:
		return strconv.FormatUint(uint64(v), 10)
	case uint32:
		return strconv.FormatUint(uint64(v), 10)
	case uint64:
		return strconv.FormatUint(v, 10)
	case float32:
		return floatToString(float64(v))
	case float64:
		return floatToString(v)
	case fmt.Stringer:
		return v.String()
	default:
		return fmt.Sprint(v)
	}
}

func floatToString(value float64) string {
	if math.IsNaN(value) {
		return "NAN"
	}
	if math.IsInf(value, 0) {
		if value > 0 {
			return "INF"
		}
		return "-INF"
	}
	sign := ""
	if math.Signbit(value) {
		sign = "-"
	}
	return sign + generalForm(math.Abs(value), 14, true)
}

func argToInt(arg any) int64 {
	switch v := arg.(type) {
	case nil:
		return 0
	case int:
		return int64(v)
	case int8:
		return int64(v)
	case int16:
		return int64(v)
	case int32:
		return int64(v)
	case int64:
		return v
	case uint:
		return int64(v)
	case uint8:
		return int64(v)
	case uint16:
		return int64(v)
	case uint32:
		return int64(v)
	case uint64:
		return int64(v)
	case float32:
		return floatToInt(float64(v))
	case float64:
		return floatToInt(v)
	case bool:
		if v {
			return 1
		}
		return 0
	case string:
		return textToInt(v)
	case []byte:
		return textToInt(string(v))
	default:
		return textToInt(fmt.Sprint(v))
	}
}

// textToInt stops at the limits of an integer, where floatToInt wraps around.
func textToInt(text string) int64 {
	number, isInt := numericPrefix(text)
	if isInt {
		// Out of range, ParseInt returns the nearest limit.
		n, _ := strconv.ParseInt(number, 10, 64)
		return n
	}
	f, _ := strconv.ParseFloat(number, 64)
	switch {
	case math.IsInf(f, 0):
		return 0
	case f >= math.MaxInt64:
		return math.MaxInt64
	case f <= math.MinInt64:
		return math.MinInt64
	}
	return int64(f)
}

func floatToInt(value float64) int64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	if value >= math.MinInt64 && value < math.MaxInt64 {
		return int64(value)
	}
	wrapped := math.Mod(value, 1<<64)
	if wrapped < 0 {
		wrapped += 1 << 64
	}
	return int64(uint64(wrapped))
}

func argToFloat(arg any) float64 {
	switch v := arg.(type) {
	case nil:
		return 0
	case int:
		return float64(v)
	case int8:
		return float64(v)
	case int16:
		return float64(v)
	case int32:
		return float64(v)
	case int64:
		return float64(v)
	case uint:
		return float64(v)
	case uint8:
		return float64(v)
	case uint16:
		return float64(v)
	case uint32:
		return float64(v)
	case uint64:
		return float64(v)
	case float32:
		return float64(v)
	case float64:
		return v
	case bool:
		if v {
			return 1
		}
		return 0
	case string:
		return textToFloat(v)
	case []byte:
		return textToFloat(string(v))
	default:
		return textToFloat(fmt.Sprint(v))
	}
}

func textToFloat(text string) float64 {
	number, _ := numericPrefix(text)
	// Out of range, ParseFloat returns an infinity, as PHP does.
	f, _ := strconv.ParseFloat(number, 64)
	return f
}

// numericPrefix returns the number at the start of a string, as PHP reads
// "12abc", and whether it is an integer.
func numericPrefix(text string) (string, bool) {
	trimmed := strings.TrimLeft(text, " \t\n\r\x0B\x0C")
	end := 0
	isInt := true

	if end < len(trimmed) && (trimmed[end] == '+' || trimmed[end] == '-') {
		end++
	}
	digitsStart := end
	for end < len(trimmed) && trimmed[end] >= '0' && trimmed[end] <= '9' {
		end++
	}
	intDigits := end - digitsStart

	fracDigits := 0
	if end < len(trimmed) && trimmed[end] == '.' {
		probe := end + 1
		for probe < len(trimmed) && trimmed[probe] >= '0' && trimmed[probe] <= '9' {
			probe++
		}
		fracDigits = probe - end - 1
		if intDigits+fracDigits > 0 {
			end = probe
			isInt = false
		}
	}
	if intDigits+fracDigits == 0 {
		return "0", true
	}

	if end < len(trimmed) && (trimmed[end] == 'e' || trimmed[end] == 'E') {
		probe := end + 1
		if probe < len(trimmed) && (trimmed[probe] == '+' || trimmed[probe] == '-') {
			probe++
		}
		if probe < len(trimmed) && trimmed[probe] >= '0' && trimmed[probe] <= '9' {
			for probe < len(trimmed) && trimmed[probe] >= '0' && trimmed[probe] <= '9' {
				probe++
			}
			end = probe
			isInt = false
		}
	}

	return trimmed[:end], isInt
}
