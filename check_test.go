package gettext

import (
	"strings"
	"testing"
)

// The problems are those "msgfmt -c" reports.
func TestCheck(t *testing.T) {
	const plural = "msgid \"a\"\nmsgid_plural \"as\"\nmsgstr[0] \"b\"\nmsgstr[1] \"c\"\n"
	header := func(forms string) string {
		return "msgid \"\"\nmsgstr \"Content-Type: text/plain; charset=UTF-8\\nPlural-Forms: " + forms + "\\n\"\n\n"
	}
	for name, test := range map[string]struct{ po, want string }{
		"fine":                {header("nplurals=2; plural=n!=1;") + plural, ""},
		"no header":           {plural, "need a Plural-Forms header"},
		"unusable rule":       {header("nplurals=2; plural=m;") + plural, "invalid Plural-Forms"},
		"result out of range": {header("nplurals=2; plural=n;"), "but nplurals = 2"},
		"division by zero":    {header("nplurals=2; plural=n/0;"), "divides by zero"},
		"too few forms":       {header("nplurals=3; plural=n!=1;") + plural, "2 plural forms"},
		"too many forms":      {header("nplurals=1; plural=0;") + plural, "2 plural forms"},
		"leading newline":     {"msgid \"\\na\"\nmsgstr \"b\"\n", "begin with"},
		"trailing newline":    {"msgid \"a\"\nmsgstr \"b\\n\"\n", "end with"},
		"fuzzy is not tested": {"#, fuzzy\nmsgid \"a\"\nmsgstr \"b\\n\"\n", ""},
	} {
		var messages []string
		for _, err := range parsePO(t, test.po).Check() {
			messages = append(messages, err.Error())
		}
		got := strings.Join(messages, "; ")
		if test.want == "" && got != "" || !strings.Contains(got, test.want) {
			t.Errorf("%s: got %q, want %q", name, got, test.want)
		}
	}
}

func TestSetHeader(t *testing.T) {
	file := &File{}
	file.SetHeader("Language", "pl")
	file.SetHeader("MIME-Version", "1.0")
	file.SetHeader("language", "de")
	const want = "msgid \"\"\nmsgstr \"\"\n\"language: de\\n\"\n\"MIME-Version: 1.0\\n\"\n"
	sameText(t, writePO(t, file), []byte(want))
}
