package phplang

import (
	"math"
	"strconv"
	"strings"

	"github.com/leonelquinteros/gotext/plurals"
)

// PluralRule represents a parsed gettext Plural-Forms header,
// such as "nplurals=2; plural=(n != 1);".
type PluralRule struct {
	forms      int
	expression plurals.Expression
}

// ParsePluralRule parses the value of a Plural-Forms header. It returns
// (nil, false) for an invalid header, or for an expression that uses more than
// n, integers, %, comparisons, &&, ||, ?: and parentheses.
func ParsePluralRule(header string) (*PluralRule, bool) {
	forms, expression := -1, ""
	for _, part := range strings.Split(header, ";") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			return nil, false
		}
		switch strings.TrimSpace(key) {
		case "nplurals":
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || n < 0 {
				return nil, false
			}
			forms = n
		case "plural":
			expression = strings.TrimSpace(value)
		}
	}
	if forms < 0 || expression == "" {
		return nil, false
	}

	compiled, err := plurals.Compile(expression)
	if err != nil {
		return nil, false
	}
	return &PluralRule{forms: max(forms, 1), expression: compiled}, true
}

// Select returns the plural form index for count, clamped to [0, Forms()-1].
// A count above the 32-bit range is treated as the largest 32-bit number.
func (r *PluralRule) Select(count uint64) int {
	index := r.expression.Eval(uint32(min(count, math.MaxUint32)))
	return min(max(index, 0), r.forms-1)
}

// Forms returns nplurals (always >= 1).
func (r *PluralRule) Forms() int {
	return r.forms
}
