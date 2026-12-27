package gettext

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// The expectations are those of msgcat 1.0.
var accepted = map[string]string{
	"empty file":                 "",
	"comments only":              "#. e\n#: f:1\n#, fuzzy\n# t\n",
	"CRLF":                       "msgid \"a\"\r\nmsgstr \"b\"\r\n",
	"blank line in a string":     "msgid \"a\"\nmsgstr \"\"\n\n\"b\"\n",
	"trailing comment":           "msgid \"a\"\nmsgstr \"b\"\n\n# tail\n",
	"one line":                   "msgid \"a\" msgstr \"b\"\n",
	"comment after msgstr":       "msgid \"a\"\nmsgstr \"b\" # note\nmsgid \"c\"\nmsgstr \"d\"\n",
	"empty context":              "msgid \"a\"\nmsgstr \"b\"\n\nmsgctxt \"\"\nmsgid \"a\"\nmsgstr \"c\"\n",
	"empty msgid_plural":         "msgid \"a\"\nmsgid_plural \"\"\nmsgstr[0] \"b\"\n",
	"escaped UTF-8":              "msgid \"a\"\nmsgstr \"\\303\"\n\"\\xA9\"\n",
	"previous msgid":             "#| msgid \"\"\n#| \"xy\"\nmsgid \"a\"\nmsgstr \"b\"\n",
	"previous of all three":      "#| msgctxt \"c\"\n#| msgid \"x\"\n#| msgid_plural \"y\"\nmsgid \"a\"\nmsgstr \"b\"\n",
	"obsolete with comment":      "#~ # inner\n#~ msgid \"a\"\n#~ msgstr \"b\"\n",
	"obsolete with previous":     "#~| msgid \"x\"\n#~ msgid \"a\"\n#~ msgstr \"b\"\n",
	"obsolete with a blank line": "#~ msgid \"a\"\n\n#~ msgstr \"b\"\n",
	"obsolete domain":            "#~ domain \"d\"\nmsgid \"a\"\nmsgstr \"b\"\n",
	"comment before domain":      "# c\ndomain \"d\"\nmsgid \"a\"\nmsgstr \"b\"\n",
	"same msgid in two domains":  "msgid \"a\"\nmsgstr \"b\"\ndomain \"d\"\nmsgid \"a\"\nmsgstr \"c\"\n",
}

var rejected = map[string]string{
	"byte order mark":                 "\xef\xbb\xbfmsgid \"a\"\nmsgstr \"b\"\n",
	"msgid alone":                     "msgid \"a\"\n",
	"msgstr alone":                    "msgstr \"b\"\n",
	"duplicate":                       "msgid \"a\"\nmsgstr \"b\"\nmsgid \"a\"\nmsgstr \"c\"\n",
	"duplicate with plural":           "msgid \"a\"\nmsgstr \"b\"\nmsgid \"a\"\nmsgid_plural \"as\"\nmsgstr[0] \"c\"\n",
	"duplicate of an obsolete entry":  "#~ msgid \"a\"\n#~ msgstr \"b\"\nmsgid \"a\"\nmsgstr \"c\"\n",
	"two obsolete entries":            "#~ msgid \"a\"\n#~ msgstr \"b\"\n#~ msgid \"a\"\n#~ msgstr \"c\"\n",
	"unknown escape":                  "msgid \"a\"\nmsgstr \"\\q\"\n",
	"invalid UTF-8":                   "msgid \"a\"\nmsgstr \"\xe9 b\"\n",
	"invalid UTF-8 by an escape":      "msgid \"a\"\nmsgstr \"\\351 b\"\n",
	"context separator in msgid":      "msgid \"a\\004b\"\nmsgstr \"c\"\n",
	"context separator in msgstr":     "msgid \"a\"\nmsgstr \"b\\004c\"\n",
	"context separator in previous":   "#| msgid \"a\\004b\"\nmsgid \"a\"\nmsgstr \"b\"\n",
	"open string":                     "msgid \"a\"\nmsgstr \"b\n",
	"bare word":                       "msgid a\nmsgstr \"b\"\n",
	"plural index from 1":             "msgid \"a\"\nmsgid_plural \"as\"\nmsgstr[1] \"b\"\n",
	"index without msgid_plural":      "msgid \"a\"\nmsgstr[0] \"b\"\n",
	"msgstr with msgid_plural":        "msgid \"a\"\nmsgid_plural \"as\"\nmsgstr \"b\"\n",
	"two msgstr":                      "msgid \"a\"\nmsgstr \"b\"\nmsgstr \"c\"\n",
	"unknown keyword":                 "msgfoo \"a\"\n",
	"keyword without string":          "msgid\nmsgstr \"b\"\n",
	"msgid_plural without forms":      "msgid \"a\"\nmsgid_plural \"as\"\n",
	"domain without string":           "domain\n",
	"comment after msgctxt":           "msgctxt \"c\"\n# x\nmsgid \"a\"\nmsgstr \"b\"\n",
	"comment after msgid":             "msgid \"a\"\n#: f:1\nmsgstr \"b\"\n",
	"flag between plural forms":       "msgid \"a\"\nmsgid_plural \"as\"\nmsgstr[0] \"b\"\n#, fuzzy\nmsgstr[1] \"c\"\n",
	"comment inside a string":         "msgid \"a\"\nmsgstr \"\"\n# x\n\"b\"\n",
	"comment on the msgid line":       "msgid \"a\" # note\nmsgstr \"b\"\n",
	"previous between msgid and str":  "msgid \"a\"\n#| msgid \"x\"\nmsgstr \"b\"\n",
	"previous then comment":           "#| msgid \"x\"\n# c\nmsgid \"a\"\nmsgstr \"b\"\n",
	"previous then domain":            "#| msgid \"x\"\ndomain \"d\"\nmsgid \"a\"\nmsgstr \"b\"\n",
	"previous at the end":             "msgid \"a\"\nmsgstr \"b\"\n#| msgid \"x\"\n",
	"previous in the wrong order":     "#| msgid \"x\"\n#| msgctxt \"c\"\nmsgid \"a\"\nmsgstr \"b\"\n",
	"previous msgid twice":            "#| msgid \"x\"\n#| msgid \"y\"\nmsgid \"a\"\nmsgstr \"b\"\n",
	"previous context alone":          "#| msgctxt \"c\"\nmsgid \"a\"\nmsgstr \"b\"\n",
	"previous continued without mark": "#| msgid \"\"\n\"xy\"\nmsgid \"a\"\nmsgstr \"b\"\n",
	"obsolete previous, live entry":   "#~| msgid \"x\"\nmsgid \"a\"\nmsgstr \"b\"\n",
	"live previous, obsolete entry":   "#| msgid \"x\"\n#~ msgid \"a\"\n#~ msgstr \"b\"\n",
	"obsolete msgid, live msgstr":     "#~ msgid \"a\"\nmsgstr \"b\"\n",
	"live msgid, obsolete msgstr":     "msgid \"a\"\n#~ msgstr \"b\"\n",
	"live msgstr, obsolete piece":     "msgid \"a\"\nmsgstr \"b\"\n#~ \"c\"\n",
	"obsolete msgstr, live piece":     "#~ msgid \"a\"\n#~ msgstr \"b\"\n\"c\"\n",
}

func TestParsePOAccepts(t *testing.T) {
	for name, text := range accepted {
		if _, err := ParsePO([]byte(text)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestParsePORejects(t *testing.T) {
	for name, text := range rejected {
		var syntax *ParseError
		if _, err := ParsePO([]byte(text)); !errors.As(err, &syntax) {
			t.Errorf("%s: got %v, want a *ParseError", name, err)
		}
	}
}

// Only the header names the charset of a file.
func TestCharsetComesFromTheHeader(t *testing.T) {
	for _, text := range []string{
		"msgid \"a\"\nmsgstr \"charset=latin1 é\"\n",
		"msgid \"\"\nmsgstr \"Language: fr\\n\"\n\nmsgid \"a\"\nmsgstr \"\"\n\"charset=nonsense é\"\n",
	} {
		file := parsePO(t, text)
		if got := file.Entry("a").Str[0]; !strings.HasSuffix(got, " é") {
			t.Errorf("got %q", got)
		}
	}
}

// An escape names a byte in the charset of the file, not in UTF-8.
func TestEscapesUseTheCharset(t *testing.T) {
	for charset, test := range map[string]struct{ text, want string }{
		"ISO-8859-1": {`caf\351 \xe9`, "café é"},
		"EUC-JP":     {`\244\242\xa4\xa2n`, "ああn"},
		"UTF-8":      {`caf\303\251`, "café"},
	} {
		file := parsePO(t, "msgid \"\"\nmsgstr \"Content-Type: text/plain; charset="+charset+"\\n\"\n\n"+
			"msgid \"a\"\nmsgstr \""+test.text+"\"\n")
		if got := file.Entry("a").Str[0]; got != test.want {
			t.Errorf("%s: got %q, want %q", charset, got, test.want)
		}
	}
}

func TestRepeatedReferencesAndFlags(t *testing.T) {
	file := parsePO(t, "#: a.c:1 b.c a.c:1\n#: b.c\n#, fuzzy, c-format\n#, fuzzy\nmsgid \"a\"\nmsgstr \"b\"\n\n"+
		"#: a.c:1\n#, fuzzy\nmsgid \"c\"\nmsgstr \"d\"\n")
	const want = "#: a.c:1 b.c\n#, fuzzy, c-format\nmsgid \"a\"\nmsgstr \"b\"\n\n" +
		"#: a.c:1\n#, fuzzy\nmsgid \"c\"\nmsgstr \"d\"\n"
	sameText(t, writePO(t, file), []byte(want))
}

// Many different flags must not take quadratic time.
func TestManyFlags(t *testing.T) {
	var flags strings.Builder
	for i := range 150_000 {
		fmt.Fprintf(&flags, "%06d,", i)
	}
	start := time.Now()
	parsePO(t, "#, "+flags.String()+"\nmsgid \"a\"\nmsgstr \"b\"\n")
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %v", took)
	}
}

// A line of nothing but markers must not exhaust the stack.
func TestManyMarkers(t *testing.T) {
	for _, marker := range []string{"#~ ", "#| ", "#~| "} {
		parsePO(t, strings.Repeat(marker, 2_000_000)+"\n")
	}
}

func TestEmptyPluralID(t *testing.T) {
	const text = "msgid \"a\"\nmsgid_plural \"\"\nmsgstr[0] \"b\"\n"
	sameText(t, writePO(t, parsePO(t, text)), []byte(text))
}
