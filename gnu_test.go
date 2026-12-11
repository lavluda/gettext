package gettext

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// The expected files under testdata are written by the GNU tools; see
// testdata/generate.sh.

func readFile(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writePO(t testing.TB, file *File) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := file.WritePO(&out); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func writeMO(t testing.TB, file *File) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := file.WriteMO(&out); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func parsePO(t testing.TB, data string) *File {
	t.Helper()
	file, err := ParsePO([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func sameText(t *testing.T, got, want []byte) {
	t.Helper()
	if bytes.Equal(got, want) {
		return
	}
	g, w := strings.Split(string(got), "\n"), strings.Split(string(want), "\n")
	for i := range max(len(g), len(w)) {
		if i >= len(g) || i >= len(w) || g[i] != w[i] {
			t.Fatalf("first difference at line %d\n got: %q\nwant: %q", i+1,
				strings.Join(g[i:min(i+3, len(g))], "\n"), strings.Join(w[i:min(i+3, len(w))], "\n"))
		}
	}
}

func TestWritePOLikeMsgcat(t *testing.T) {
	for _, name := range []string{"layout", "latin1", "eucjp", "domains"} {
		t.Run(name, func(t *testing.T) {
			file, err := ParsePO(readFile(t, name+".po"))
			if err != nil {
				t.Fatal(err)
			}
			want := readFile(t, name+".msgcat.po")
			sameText(t, writePO(t, file), want)

			// What was written reads back the same.
			again, err := ParsePO(want)
			if err != nil {
				t.Fatal(err)
			}
			sameText(t, writePO(t, again), want)
		})
	}
}

func TestMOLikeMsgfmt(t *testing.T) {
	for _, name := range []string{"layout", "latin1", "eucjp"} {
		t.Run(name, func(t *testing.T) {
			file, err := ParsePO(readFile(t, name+".po"))
			if err != nil {
				t.Fatal(err)
			}
			want := readFile(t, name+".mo")
			if got := writeMO(t, file); !bytes.Equal(got, want) {
				t.Fatalf("WriteMO differs from msgfmt: %d and %d bytes", len(got), len(want))
			}
			compiled, err := ParseMO(want)
			if err != nil {
				t.Fatal(err)
			}
			sameText(t, writePO(t, compiled), readFile(t, name+".msgunfmt.po"))
			if got := writeMO(t, compiled); !bytes.Equal(got, want) {
				t.Fatal("compiling a decompiled catalog changes it")
			}
		})
	}
}
