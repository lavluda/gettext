package gettext

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"
)

func FuzzParsePO(f *testing.F) {
	for _, name := range []string{"layout.po", "domains.po", "latin1.po", "eucjp.po", "sysdep.po"} {
		f.Add(readFile(f, name))
	}
	f.Add([]byte(polish))
	f.Fuzz(func(t *testing.T, data []byte) {
		file, err := ParsePO(data)
		if err != nil {
			return
		}
		file.Check()
		file.Catalog()
		var mo bytes.Buffer
		if file.WriteMO(&mo) == nil {
			if _, err := ParseMO(mo.Bytes()); err != nil && !strings.Contains(err.Error(), "charset") {
				t.Fatalf("cannot read the compiled catalog: %v", err)
			}
		}
		writePO(t, file)
	})
}

func FuzzParseMO(f *testing.F) {
	for _, name := range []string{"layout.mo", "layout.big.mo", "latin1.mo", "eucjp.mo", "sysdep.mo"} {
		f.Add(readFile(f, name))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		file, err := ParseMO(data)
		if err != nil {
			return
		}
		file.Catalog()
		writePO(t, file)
		file.WriteMO(&bytes.Buffer{})
	})
}

// What WritePO writes for any strings, ParsePO reads back.
func FuzzRoundTrip(f *testing.F) {
	f.Add("context", "id", "translation\n", "note")
	f.Add("", strings.Repeat("long words ", 20), "漢字\t\"quoted\" \\ "+strings.Repeat("x", 100), "")
	f.Fuzz(func(t *testing.T, context, id, str, comment string) {
		// A PO file is text: valid UTF-8 without zero bytes or the separator
		// of contexts, and a comment is one line.
		for _, s := range []string{context, id, str, comment} {
			if !validText(s) {
				return
			}
		}
		if strings.ContainsAny(comment, "\r\n") || strings.Contains(str, "charset=") {
			return
		}
		e := &Entry{HasContext: true, Context: context, ID: id, Str: []string{str}, TranslatorComments: []string{comment}}
		out := writePO(t, &File{Entries: []*Entry{e}})
		file, err := ParsePO(out)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		got := file.Entries[0]
		if got.Context != context || got.ID != id || got.Str[0] != str {
			t.Fatalf("read back %q %q %q\n%s", got.Context, got.ID, got.Str[0], out)
		}
	})
}

func FuzzPluralRule(f *testing.F) {
	f.Add("nplurals=2; plural=(n != 1);", uint64(1))
	f.Add("nplurals=3; plural=(n==1 ? 0 : n%10>=2 && n%10<=4 ? 1 : 2);", uint64(22))
	f.Fuzz(func(t *testing.T, header string, n uint64) {
		rule, ok := ParsePluralRule(header)
		if !ok {
			return
		}
		if i := rule.Select(n); i < 0 || i > 0 && i >= rule.Forms() {
			t.Fatalf("Select(%d) = %d with %d forms", n, i, rule.Forms())
		}
	})
}

func validText(s string) bool { return utf8.ValidString(s) && !strings.ContainsAny(s, "\x00\x04") }
