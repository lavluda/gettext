package gettext

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func parseMO(t testing.TB, name string) *File {
	t.Helper()
	file, err := ParseMO(readFile(t, name))
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func TestParseBigEndianMO(t *testing.T) {
	sameText(t, writePO(t, parseMO(t, "layout.big.mo")), readFile(t, "layout.msgunfmt.po"))
}

// sysdep.mo has strings that depend on the C platform (revision 0.1).
func TestParseSystemDependentMO(t *testing.T) {
	file := parseMO(t, "sysdep.mo")
	for _, id := range []string{"size %<PRIu64> bytes", "%<PRId32> item", "size %lu bytes", "plain"} {
		if file.Entry(id) == nil {
			t.Errorf("no entry %q", id)
		}
	}
	// msgunfmt also marks the platform dependent messages as c-format, which
	// an MO file does not record.
	want := bytes.ReplaceAll(readFile(t, "sysdep.msgunfmt.po"), []byte("#, c-format\n"), nil)
	sameText(t, writePO(t, file), want)
}

func TestParseBrokenMO(t *testing.T) {
	for _, name := range []string{"layout.mo", "layout.big.mo", "sysdep.mo"} {
		data := readFile(t, name)
		// A cut file must give an error or a smaller catalog, never a panic.
		for length := range len(data) {
			ParseMO(data[:length])
		}
		// So must a file with any word overwritten.
		for at := 0; at+4 <= len(data); at += 4 {
			for _, value := range []uint32{0, 1, 0x7fffffff, 0xffffffff, uint32(len(data)), uint32(len(data) - 1)} {
				broken := bytes.Clone(data)
				binary.LittleEndian.PutUint32(broken[at:], value)
				ParseMO(broken)
			}
		}
		if _, err := ParseMO(data[:len(data)/2]); err == nil {
			t.Errorf("%s cut in half: no error", name)
		}
	}
	for _, data := range []string{"", "not a catalog, but long enough to be one"} {
		if _, err := ParseMO([]byte(data)); err == nil {
			t.Errorf("%q: no error", data)
		}
	}
}

// A small file must not be able to claim a lot of memory or time by pointing
// many strings at the same long name.
func TestParseHostileMO(t *testing.T) {
	const messages, pairs, name = 2000, 2000, 20000
	le := binary.LittleEndian
	var data []byte
	word := func(values ...uint32) {
		for _, v := range values {
			data = le.AppendUint32(data, v)
		}
	}
	const header = 48
	segments := header
	originals := segments + 8
	str := originals + 4*messages
	nameAt := str + 4 + 8*pairs
	word(moMagic, 1, 0, header, header, 0, 0, 1, uint32(segments), messages, uint32(originals), uint32(originals))
	word(name, uint32(nameAt))
	for range messages {
		word(uint32(str))
	}
	word(0)
	for i := range pairs {
		if i == pairs-1 {
			word(0, 0xffffffff)
		} else {
			word(0, 0)
		}
	}
	data = append(data, make([]byte, name)...)
	for i := range name {
		data[nameAt+i] = 'x'
	}
	if _, err := ParseMO(data); err == nil {
		t.Error("no error")
	}
}

func TestWriteMOFailures(t *testing.T) {
	for name, entries := range map[string][]*Entry{
		"newline mismatch": {{ID: "a\n", Str: []string{"b"}}},
		"zero byte":        {{ID: "a", Str: []string{"b\x00c"}}},
		"duplicate":        {{ID: "a", Str: []string{"b"}}, {ID: "a", Str: []string{"c"}}},
		"two domains":      {{ID: "a", Str: []string{"b"}}, {ID: "c", Str: []string{"d"}, Domain: "x"}},
		"platform macro":   {{ID: "%<PRIu64>", Str: []string{"%<PRIu64>"}}},
	} {
		if err := (&File{Entries: entries}).WriteMO(&bytes.Buffer{}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
