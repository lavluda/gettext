package gettext

import (
	"slices"
	"strings"
	"testing"
)

func selectForms(t *testing.T, header string, counts []uint64) []int {
	t.Helper()
	rule, ok := ParsePluralRule(header)
	if !ok {
		t.Fatalf("ParsePluralRule(%q) failed", header)
	}
	out := make([]int, len(counts))
	for i, n := range counts {
		out[i] = rule.Select(n)
	}
	return out
}

func TestPluralRuleGermanic(t *testing.T) {
	got := selectForms(t, "nplurals=2; plural=(n != 1);", []uint64{0, 1, 2})
	want := []int{1, 0, 1}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestPluralRuleFrench(t *testing.T) {
	got := selectForms(t, "nplurals=2; plural=(n > 1);", []uint64{0, 1, 2})
	want := []int{0, 0, 1}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestPluralRuleRussian(t *testing.T) {
	header := "nplurals=3; plural=(n%10==1 && n%100!=11 ? 0 : n%10>=2 && n%10<=4 && (n%100<10 || n%100>=20) ? 1 : 2);"
	got := selectForms(t, header, []uint64{1, 2, 5, 11, 21, 22, 25, 111})
	want := []int{0, 1, 2, 2, 0, 1, 2, 2}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestPluralRulePolishAndArabic(t *testing.T) {
	polish := "nplurals=3; plural=(n==1 ? 0 : n%10>=2 && n%10<=4 && (n%100<10 || n%100>=20) ? 1 : 2);"
	arabic := "nplurals=6; plural=n==0 ? 0 : n==1 ? 1 : n==2 ? 2 : n%100>=3 && n%100<=10 ? 3 : n%100>=11 ? 4 : 5;"

	if got, want := selectForms(t, polish, []uint64{1, 3, 12, 22}), []int{0, 1, 2, 1}; !slices.Equal(got, want) {
		t.Fatalf("polish got %v, want %v", got, want)
	}
	if got, want := selectForms(t, arabic, []uint64{0, 1, 2, 5, 15, 100}), []int{0, 1, 2, 3, 4, 5}; !slices.Equal(got, want) {
		t.Fatalf("arabic got %v, want %v", got, want)
	}
}

func TestPluralRuleLimitsAndInvalid(t *testing.T) {
	if got, want := selectForms(t, "nplurals=1; plural=0;", []uint64{0, 1, 7}), []int{0, 0, 0}; !slices.Equal(got, want) {
		t.Fatalf("one form got %v, want %v", got, want)
	}
	// An index outside the declared forms selects form 0, as in libintl.
	if got, want := selectForms(t, "nplurals=2; plural=n;", []uint64{0, 1, 5, 1 << 40}), []int{0, 1, 0, 0}; !slices.Equal(got, want) {
		t.Fatalf("out of range got %v, want %v", got, want)
	}
	// So does a division by zero.
	if got, want := selectForms(t, "nplurals=2; plural=1/(n-1);", []uint64{1, 2}), []int{0, 1}; !slices.Equal(got, want) {
		t.Fatalf("division by zero got %v, want %v", got, want)
	}
	if _, ok := ParsePluralRule("nplurals=2; plural=n n;"); ok {
		t.Fatal("expected syntax error to fail")
	}
	if _, ok := ParsePluralRule("garbage"); ok {
		t.Fatal("expected garbage header to fail")
	}
}

func TestPluralRuleOperators(t *testing.T) {
	for expression, want := range map[string][]int{
		"n+1":         {1, 2, 3},
		"n*2":         {0, 2, 4},
		"(n+4)/2":     {2, 2, 3},
		"!n":          {1, 0, 0},
		"!!n":         {0, 1, 1},
		"n>=1 && n<2": {0, 1, 0},
		"n<=0 || n>1": {1, 0, 1},
		"n==1?5:n+1":  {1, 5, 3},
		"n-1 < 5":     {0, 1, 1}, // unsigned: 0-1 is very large
	} {
		got := selectForms(t, "nplurals=9; plural="+expression+";", []uint64{0, 1, 2})
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", expression, got, want)
		}
	}
	if _, ok := ParsePluralRule("nplurals=2; plural=" + strings.Repeat("(", 5000) + "n;"); ok {
		t.Error("an endless expression was accepted")
	}
}
