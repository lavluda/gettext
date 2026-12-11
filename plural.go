package gettext

import (
	"errors"
	"strconv"
	"strings"
)

// PluralRule is the compiled Plural-Forms header of a catalog, such as
// "nplurals=2; plural=(n != 1);".
type PluralRule struct {
	forms int
	root  *pluralNode
}

// germanic is the rule GNU gettext uses when a catalog has no usable one.
var germanic = &PluralRule{forms: 2, root: &pluralNode{op: "!=", args: []*pluralNode{{op: "n"}, {op: "num", value: 1}}}}

// ParsePluralRule parses the value of a Plural-Forms header. The expression is
// C syntax with the variable n, as GNU gettext accepts it: ?:, ||, &&, ==, !=,
// <, <=, >, >=, +, -, *, /, %, ! and parentheses. It reports false when the
// header cannot be used; GNU gettext then applies "n != 1".
func ParsePluralRule(header string) (*PluralRule, bool) {
	count, ok := headerPart(header, "nplurals=")
	if !ok {
		return nil, false
	}
	count = strings.TrimLeft(count, " \t\r\n\f\v")
	digits := 0
	for digits < len(count) && count[digits] >= '0' && count[digits] <= '9' {
		digits++
	}
	forms, err := strconv.Atoi(count[:digits])
	if err != nil {
		return nil, false
	}

	expression, ok := headerPart(header, "plural=")
	if !ok {
		return nil, false
	}
	if end := strings.IndexAny(expression, ";\n"); end >= 0 {
		expression = expression[:end]
	}
	root, err := parsePlural(expression)
	if err != nil {
		return nil, false
	}
	return &PluralRule{forms: forms, root: root}, true
}

func headerPart(header, name string) (string, bool) {
	_, after, ok := strings.Cut(header, name)
	return after, ok
}

// Forms returns nplurals, the number of plural forms.
func (r *PluralRule) Forms() int { return r.forms }

// Eval returns the value of the expression for the number n, which may lie
// outside the declared forms. It reports false for a division by zero.
func (r *PluralRule) Eval(n uint64) (uint64, bool) { return r.root.eval(n) }

// Select returns the index of the plural form for the number n. As in GNU
// gettext, a result outside the declared forms selects form 0.
func (r *PluralRule) Select(n uint64) int {
	index, ok := r.Eval(n)
	if !ok || index >= uint64(max(r.forms, 0)) {
		return 0
	}
	return int(index)
}

type pluralNode struct {
	op    string
	value uint64
	args  []*pluralNode
}

// eval reports false for a division by zero.
func (p *pluralNode) eval(n uint64) (uint64, bool) {
	switch p.op {
	case "n":
		return n, true
	case "num":
		return p.value, true
	}
	left, ok := p.args[0].eval(n)
	if !ok {
		return 0, false
	}
	switch p.op {
	case "!":
		return truth(left == 0), true
	case "?":
		if left != 0 {
			return p.args[1].eval(n)
		}
		return p.args[2].eval(n)
	case "||":
		if left != 0 {
			return 1, true
		}
		right, ok := p.args[1].eval(n)
		return truth(right != 0), ok
	case "&&":
		if left == 0 {
			return 0, true
		}
		right, ok := p.args[1].eval(n)
		return truth(right != 0), ok
	}
	right, ok := p.args[1].eval(n)
	if !ok {
		return 0, false
	}
	switch p.op {
	case "==":
		return truth(left == right), true
	case "!=":
		return truth(left != right), true
	case "<":
		return truth(left < right), true
	case "<=":
		return truth(left <= right), true
	case ">":
		return truth(left > right), true
	case ">=":
		return truth(left >= right), true
	case "+":
		return left + right, true
	case "-":
		return left - right, true
	case "*":
		return left * right, true
	}
	if right == 0 {
		return 0, false
	}
	if p.op == "/" {
		return left / right, true
	}
	return left % right, true
}

func truth(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

// Real rules are a few hundred bytes. The limit bounds the recursion on a
// hostile catalog.
const maxPluralLength = 1000

var errPlural = errors.New("gettext: invalid plural expression")

// pluralLevels are the binary operators from the loosest to the tightest.
var pluralLevels = [][]string{
	{"||"},
	{"&&"},
	{"==", "!="},
	{"<=", ">=", "<", ">"},
	{"+", "-"},
	{"*", "/", "%"},
}

type pluralParser struct {
	rest string
}

func parsePlural(expression string) (*pluralNode, error) {
	if len(expression) > maxPluralLength {
		return nil, errPlural
	}
	p := &pluralParser{rest: expression}
	node, err := p.conditional()
	if err != nil {
		return nil, err
	}
	if p.skip(); p.rest != "" {
		return nil, errPlural
	}
	return node, nil
}

func (p *pluralParser) skip() {
	p.rest = strings.TrimLeft(p.rest, " \t\r")
}

func (p *pluralParser) take(token string) bool {
	p.skip()
	if strings.HasPrefix(p.rest, token) {
		p.rest = p.rest[len(token):]
		return true
	}
	return false
}

func (p *pluralParser) conditional() (*pluralNode, error) {
	condition, err := p.binary(0)
	if err != nil || !p.take("?") {
		return condition, err
	}
	yes, err := p.conditional()
	if err != nil {
		return nil, err
	}
	if !p.take(":") {
		return nil, errPlural
	}
	no, err := p.conditional()
	if err != nil {
		return nil, err
	}
	return &pluralNode{op: "?", args: []*pluralNode{condition, yes, no}}, nil
}

func (p *pluralParser) binary(level int) (*pluralNode, error) {
	if level == len(pluralLevels) {
		return p.unary()
	}
	left, err := p.binary(level + 1)
	if err != nil {
		return nil, err
	}
	for {
		operator := ""
		for _, candidate := range pluralLevels[level] {
			if p.take(candidate) {
				operator = candidate
				break
			}
		}
		if operator == "" {
			return left, nil
		}
		right, err := p.binary(level + 1)
		if err != nil {
			return nil, err
		}
		left = &pluralNode{op: operator, args: []*pluralNode{left, right}}
	}
}

func (p *pluralParser) unary() (*pluralNode, error) {
	switch {
	case p.take("!"):
		operand, err := p.unary()
		if err != nil {
			return nil, err
		}
		return &pluralNode{op: "!", args: []*pluralNode{operand}}, nil
	case p.take("("):
		inner, err := p.conditional()
		if err != nil || !p.take(")") {
			return nil, errPlural
		}
		return inner, nil
	case p.take("n"):
		return &pluralNode{op: "n"}, nil
	}
	digits := 0
	for digits < len(p.rest) && p.rest[digits] >= '0' && p.rest[digits] <= '9' {
		digits++
	}
	value, err := strconv.ParseUint(p.rest[:digits], 10, 64)
	if err != nil {
		return nil, errPlural
	}
	p.rest = p.rest[digits:]
	return &pluralNode{op: "num", value: value}, nil
}
