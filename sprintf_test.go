package gettext

import (
	"errors"
	"strings"
	"testing"
)

func mustVsprintf(t *testing.T, format string, args ...any) string {
	t.Helper()
	got, err := Vsprintf(format, args...)
	if err != nil {
		t.Fatalf("Vsprintf(%q, %v) unexpected error: %v", format, args, err)
	}
	return got
}

func TestVsprintfStringsAndIntegers(t *testing.T) {
	cases := []struct {
		format string
		args   []any
		want   string
	}{
		{"Hello %s, you have %d items", []any{"Ann", 3}, "Hello Ann, you have 3 items"},
		{"%2$s %1$s", []any{"a", "b"}, "b a"},
		{"100%% %s", []any{"done"}, "100% done"},
		{"%d", []any{"12abc"}, "12"},
		{"%d", []any{3.9}, "3"},
		{"extra", []any{"unused"}, "extra"},
	}
	for _, tc := range cases {
		if got := mustVsprintf(t, tc.format, tc.args...); got != tc.want {
			t.Errorf("Vsprintf(%q, %v) = %q, want %q", tc.format, tc.args, got, tc.want)
		}
	}
}

func TestVsprintfPaddingAndPrecision(t *testing.T) {
	cases := []struct {
		format string
		args   []any
		want   string
	}{
		{"[%5s]", []any{"ab"}, "[   ab]"},
		{"[%-5s]", []any{"ab"}, "[ab   ]"},
		{"[%05d]", []any{42}, "[00042]"},
		{"[%05d]", []any{-42}, "[-0042]"},
		{"[%-05d]", []any{42}, "[42   ]"},
		{"[%'*8s]", []any{"ab"}, "[******ab]"},
		{"[%.2s]", []any{"abcdef"}, "[ab]"},
		{"[%+d]", []any{5}, "[+5]"},
		{"%.2f", []any{1.23456}, "1.23"},
		{"%x %X %o %b %c", []any{255, 255, 8, 5, 65}, "ff FF 10 101 A"},
		{"%e", []any{12345.678}, "1.234568e+4"},
		{"%5.1e", []any{12345.678}, "1.2e+4"},
		{"%'*8.3f", []any{1.23456}, "***1.235"},
		{"%05.1f", []any{-2.345}, "-02.3"},
		{"%+05d|%-+5d|% 5d|%5c|", []any{42, 42, 42, 65}, "+0042|+42  |   42|A|"},
		{"%u", []any{-1}, "18446744073709551615"},
	}
	for _, tc := range cases {
		if got := mustVsprintf(t, tc.format, tc.args...); got != tc.want {
			t.Errorf("Vsprintf(%q, %v) = %q, want %q", tc.format, tc.args, got, tc.want)
		}
	}
}

func TestVsprintfFloatsLikePHP(t *testing.T) {
	cases := []struct {
		format string
		args   []any
		want   string
	}{
		{"%g", []any{0.00001234}, "1.234e-5"},
		{"%g", []any{123456789.0}, "1.23457e+8"},
		{"%G", []any{1.5}, "1.5"},
		{"%s", []any{1.0}, "1"},
		{"%s", []any{0.1 + 0.2}, "0.3"},
		{"%s", []any{1e25}, "1.0E+25"},
		{"%s %d", []any{true, "1e3"}, "1 1000"},
		{"%s", []any{nil}, ""},
		{"%s", []any{false}, ""},
	}
	for _, tc := range cases {
		if got := mustVsprintf(t, tc.format, tc.args...); got != tc.want {
			t.Errorf("Vsprintf(%q, %v) = %q, want %q", tc.format, tc.args, got, tc.want)
		}
	}
}

func TestVsprintfErrorsMatchPHP(t *testing.T) {
	_, err := Vsprintf("%s %s", "a")
	if !errors.Is(err, ErrMissingArguments) {
		t.Fatalf("expected ErrMissingArguments, got %v", err)
	}
	if !strings.Contains(err.Error(), "The arguments array must contain 2 items, 1 given") {
		t.Fatalf("unexpected error message: %v", err)
	}

	if _, err := Vsprintf("50%match", "x"); !errors.Is(err, ErrUnknownSpecifier) {
		t.Fatalf("expected ErrUnknownSpecifier, got %v", err)
	}
	if _, err := Vsprintf("end %"); !errors.Is(err, ErrTruncated) {
		t.Fatalf("expected ErrTruncated, got %v", err)
	}
	if _, err := Vsprintf("%0$s", "a"); !errors.Is(err, ErrZeroArgumentNumber) {
		t.Fatalf("expected ErrZeroArgumentNumber, got %v", err)
	}
}
