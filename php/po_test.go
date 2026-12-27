package php

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestStripCSlashesMatchesPHP(t *testing.T) {
	if got := StripCSlashes([]byte(`a\nb\"c\\d\x41\101\q`)); !bytes.Equal(got, []byte("a\nb\"c\\dAAq")) {
		t.Fatalf("StripCSlashes = %q, want %q", got, "a\nb\"c\\dAAq")
	}
	if got := StripCSlashes([]byte(`end\`)); !bytes.Equal(got, []byte(`end\`)) {
		t.Fatalf("StripCSlashes trailing backslash = %q", got)
	}
	if got := StripCSlashes([]byte(`\xZ`)); !bytes.Equal(got, []byte("xZ")) {
		t.Fatalf("StripCSlashes invalid hex = %q, want %q", got, "xZ")
	}
	if got := StripCSlashes([]byte(`\r\t\a\v\b\f`)); !bytes.Equal(got, []byte{'\r', '\t', 0x07, 0x0B, 0x08, 0x0C}) {
		t.Fatalf("StripCSlashes control escapes = %v", got)
	}
}

func TestParsePOFuzzyEmptyMultilineAndHeaders(t *testing.T) {
	po := []byte("msgid \"\"\nmsgstr \"\"\n\"Content-Type: text/plain; charset=UTF-8\\n\"\n\n" +
		"#, fuzzy\nmsgid \"Old\"\nmsgstr \"Alt\"\n\n" +
		"msgid \"Empty\"\nmsgstr \"\"\n\n" +
		"msgid \"Two\"\n\"lines\"\nmsgstr \"Zwei\"\n\" Zeilen\"\n")
	cat := ParsePO(po)

	if _, ok := cat.Get("Old"); ok {
		t.Fatal("fuzzy entry should be skipped")
	}
	if v, ok := cat.Get("Empty"); !ok || v != "" {
		t.Fatalf("Empty entry = (%q, %v), want (\"\", true)", v, ok)
	}
	if v, ok := cat.Get("Twolines"); !ok || v != "Zwei Zeilen" {
		t.Fatalf("Twolines = (%q, %v), want (\"Zwei Zeilen\", true)", v, ok)
	}
	if h, ok := cat.Header("Content-Type"); !ok || h != "text/plain; charset=UTF-8" {
		t.Fatalf("Content-Type header = (%q, %v)", h, ok)
	}
}

func TestParsePOPluralsAndMissingForms(t *testing.T) {
	po := []byte("msgid \"\"\nmsgstr \"\"\n\"Plural-Forms: nplurals=2; plural=(n > 1);\\n\"\n\n" +
		"msgid \"%d apple\"\nmsgid_plural \"%d apples\"\nmsgstr[0] \"%d Apfel\"\nmsgstr[1] \"%d Aepfel\"\n")
	cat := ParsePO(po)

	if v, ok := cat.Get("%d apple|%d apples"); !ok || v != "%d Apfel|%d Aepfel" {
		t.Fatalf("plural map entry = (%q, %v)", v, ok)
	}
	for _, tc := range []struct {
		n    uint64
		want string
	}{
		{0, "%d Apfel"},
		{1, "%d Apfel"},
		{2, "%d Aepfel"},
	} {
		if got, ok := cat.Plural("%d apple", tc.n); !ok || got != tc.want {
			t.Fatalf("Plural(%d) = (%q, %v), want (%q, true)", tc.n, got, ok, tc.want)
		}
	}

	missing := ParsePO([]byte("msgid \"a\"\nmsgid_plural \"b\"\nmsgstr[2] \"x\"\n"))
	if v, ok := missing.Get("a|b"); !ok || v != "-|-|x" {
		t.Fatalf("missing plural forms = (%q, %v), want (\"-|-|x\", true)", v, ok)
	}
}

func TestParsePOStopsOnTrailingZeroAndDropsContext(t *testing.T) {
	po := []byte("msgctxt \"ctx\"\nmsgid \"Hi\"\nmsgstr \"Hallo\"\n0")
	cat := ParsePO(po)
	if v, ok := cat.Get("Hi"); !ok || v != "Hallo" {
		t.Fatalf("Hi = (%q, %v), want (\"Hallo\", true)", v, ok)
	}
}

func buildMO(t *testing.T, big bool, entries [][2]string) []byte {
	t.Helper()
	var order binary.ByteOrder = binary.LittleEndian
	if big {
		order = binary.BigEndian
	}
	put := func(buf *bytes.Buffer, v uint32) {
		var b [4]byte
		order.PutUint32(b[:], v)
		buf.Write(b[:])
	}

	count := uint32(len(entries))
	idsTable := uint32(28)
	trTable := idsTable + count*8
	stringsAt := trTable + count*8

	var out bytes.Buffer
	put(&out, 0x950412de)
	put(&out, 0)
	put(&out, count)
	put(&out, idsTable)
	put(&out, trTable)
	put(&out, 0)
	put(&out, 0)

	var blob bytes.Buffer
	type row struct{ length, offset uint32 }
	idRows := make([]row, 0, len(entries))
	trRows := make([]row, 0, len(entries))

	for _, e := range entries {
		idRows = append(idRows, row{uint32(len(e[0])), stringsAt + uint32(blob.Len())})
		blob.WriteString(e[0])
		blob.WriteByte(0)
		trRows = append(trRows, row{uint32(len(e[1])), stringsAt + uint32(blob.Len())})
		blob.WriteString(e[1])
		blob.WriteByte(0)
	}
	for _, r := range idRows {
		put(&out, r.length)
		put(&out, r.offset)
	}
	for _, r := range trRows {
		put(&out, r.length)
		put(&out, r.offset)
	}
	out.Write(blob.Bytes())
	return out.Bytes()
}

func TestParseMOBothByteOrdersAndDropsEmptyValues(t *testing.T) {
	for _, big := range []bool{false, true} {
		mo := buildMO(t, big, [][2]string{
			{"", "Plural-Forms: nplurals=2; plural=(n != 1);\n"},
			{"Hello", "Hallo"},
			{"Empty", ""},
			{"Zero", "0"},
			{"One\x00Many", "Eins\x00Viele"},
		})
		cat, ok := ParseMO(mo)
		if !ok {
			t.Fatalf("ParseMO(big=%v) failed", big)
		}
		if v, ok := cat.Get("Hello"); !ok || v != "Hallo" {
			t.Fatalf("Hello (big=%v) = (%q, %v)", big, v, ok)
		}
		if _, ok := cat.Get("Empty"); ok {
			t.Fatalf("Empty should be dropped (big=%v)", big)
		}
		if _, ok := cat.Get("Zero"); ok {
			t.Fatalf("Zero should be dropped (big=%v)", big)
		}
		if v, ok := cat.Get("One"); !ok || v != "Eins" {
			t.Fatalf("One (big=%v) = (%q, %v)", big, v, ok)
		}
		if v, ok := cat.Get("Many"); !ok || v != "Eins|Viele" {
			t.Fatalf("Many (big=%v) = (%q, %v)", big, v, ok)
		}
		if v, ok := cat.Plural("One", 2); !ok || v != "Viele" {
			t.Fatalf("Plural One (big=%v) = (%q, %v)", big, v, ok)
		}
	}

	if _, ok := ParseMO([]byte("short")); ok {
		t.Fatal("expected short MO to fail")
	}
	if _, ok := ParseMO(make([]byte, 32)); ok {
		t.Fatal("expected bad magic MO to fail")
	}
}

// A small file must not claim a lot of memory by pointing many entries at the
// same long text.
func TestParseMOHostile(t *testing.T) {
	const entries, length = 2000, 20000
	var data []byte
	word := func(values ...uint32) {
		for _, v := range values {
			data = binary.LittleEndian.AppendUint32(data, v)
		}
	}
	const text = 28 + 16*entries
	word(0x950412de, 0, entries, 28, 28+8*entries, 0, 0)
	for i := range uint32(entries) {
		word(i+1, text)
	}
	for range entries {
		word(length, text)
	}
	data = append(data, bytes.Repeat([]byte("x"), length)...)
	if _, ok := ParseMO(data); ok {
		t.Error("the file was accepted")
	}
}

// Unlike GNU gettext, a result past the declared forms selects the last one.
func TestPluralPastDeclaredForms(t *testing.T) {
	c := ParsePO([]byte("msgid \"\"\nmsgstr \"Plural-Forms: nplurals=2; plural=n;\\n\"\n\n" +
		"msgid \"a\"\nmsgid_plural \"as\"\nmsgstr[0] \"zero\"\nmsgstr[1] \"one\"\nmsgstr[2] \"two\"\n"))
	if got, ok := c.Plural("a", 7); !ok || got != "one" {
		t.Errorf("got %q, %v", got, ok)
	}
}
