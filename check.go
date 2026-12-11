package gettext

import (
	"fmt"
	"strings"
)

func checkNewlines(e *Entry) error {
	texts := e.Str
	if e.IsPlural() {
		texts = append([]string{e.IDPlural}, texts...)
	}
	for _, text := range texts {
		if strings.HasPrefix(text, "\n") != strings.HasPrefix(e.ID, "\n") {
			return &ParseError{e.Line, "'msgid' and 'msgstr' entries do not both begin with '\\n'"}
		}
		if strings.HasSuffix(text, "\n") != strings.HasSuffix(e.ID, "\n") {
			return &ParseError{e.Line, "'msgid' and 'msgstr' entries do not both end with '\\n'"}
		}
	}
	return nil
}

// Check reports problems of the translations that "msgfmt -c" also finds:
// mismatched newlines, and a Plural-Forms header that is missing, unusable or
// does not match the entries. It does not check format strings.
func (f *File) Check() []error {
	var problems []error
	fail := func(line int, format string, args ...any) {
		problems = append(problems, &ParseError{line, fmt.Sprintf(format, args...)})
	}

	header := f.Header("Plural-Forms")
	rule, ok := ParsePluralRule(header)
	switch {
	case header != "" && !ok:
		fail(0, "invalid Plural-Forms header")
	case ok:
		for n := range uint64(1001) {
			if index, valid := rule.Eval(n); !valid {
				fail(0, "plural expression divides by zero for n = %d", n)
				break
			} else if index >= uint64(max(rule.forms, 0)) {
				fail(0, "plural expression gives %d for n = %d, but nplurals = %d", index, n, rule.forms)
				break
			}
		}
	}

	for _, e := range f.Entries {
		if e.IsHeader() || !e.IsTranslated() {
			continue
		}
		if err := checkNewlines(e); err != nil {
			problems = append(problems, err)
		}
		switch {
		case !e.IsPlural():
		case header == "":
			fail(e.Line, "plural translations need a Plural-Forms header")
		case ok && len(e.Str) != rule.forms:
			fail(e.Line, "%d plural forms, but nplurals = %d", len(e.Str), rule.forms)
		}
	}
	return problems
}
