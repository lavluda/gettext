package linebreak

import (
	"bufio"
	"compress/gzip"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestConformance runs the test cases that Unicode publishes for UAX #14.
func TestConformance(t *testing.T) {
	file, err := os.Open("testdata/LineBreakTest.txt.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	zip, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	cases, failed := 0, 0
	for scanner := bufio.NewScanner(zip); scanner.Scan(); {
		var text strings.Builder
		var want []int
		for _, field := range strings.Fields(scanner.Text()) {
			switch field {
			case "÷":
				if text.Len() > 0 {
					want = append(want, text.Len())
				}
			case "×":
			default:
				r, err := strconv.ParseUint(field, 16, 32)
				if err != nil {
					t.Fatal(err)
				}
				text.WriteRune(rune(r))
			}
		}
		// The last mark is the end of the text.
		want = want[:len(want)-1]
		cases++
		if got := opportunities(text.String(), false); !slices.Equal(got, want) {
			if failed++; failed <= 20 {
				t.Errorf("%s: got %v, want %v", scanner.Text(), got, want)
			}
		}
	}
	if cases < 10000 {
		t.Fatalf("only %d cases", cases)
	}
	if failed > 0 {
		t.Errorf("%d of %d cases failed", failed, cases)
	}
}

func TestWidth(t *testing.T) {
	for text, want := range map[string]int{
		"": 0, "abc": 3, "漢字": 4, "e\u0301": 1, "a\u200db": 2, "\x01\x7f": 0, "“”": 2, "\u00ad": 0, "ﬀ": 1, "Ａ": 2,
	} {
		if got := Width(text); got != want {
			t.Errorf("Width(%q) = %d, want %d", text, got, want)
		}
	}
}

// TestGNU checks where GNU libunistring differs from the standard.
// A long run of spaces takes linear time.
func TestLongRunOfSpaces(t *testing.T) {
	s := "a" + strings.Repeat(" ", 1_000_000) + "b"
	if got := Opportunities(s); len(got) != 1 || got[0] != len(s)-1 {
		t.Errorf("got %v", got)
	}
}

func TestGNU(t *testing.T) {
	for text, want := range map[string][]int{
		"    aka":        nil,
		"a ·b":           nil,
		"%s·%s":          {4},
		"a –\u00a0b":     {2},
		"a\u3000\u00a0b": nil,
		"a\u00ad\u00a0b": {3},
		"x.<y":           {2},
		"history -anrw":  {8},
		"[-1..1] x":      {8},
		"“%s” (a)":       {9},
	} {
		if got := Opportunities(text); !slices.Equal(got, want) {
			t.Errorf("Opportunities(%q) = %v, want %v", text, got, want)
		}
	}
}
