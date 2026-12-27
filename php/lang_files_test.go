package php

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseLangFileBothShapes(t *testing.T) {
	codeigniter := "<?php\n// note\n$lang['a'] = 'Kite';\n$lang['b'] = \"Owls can't\";\n$lang['c'] = 'It\\'s';\nreturn $lang;\n"
	lines := ParseLangFile(codeigniter)

	if lines["a"] != "Kite" || lines["b"] != "Owls can't" || lines["c"] != "It's" {
		t.Fatalf("unexpected codeigniter lines: %+v", lines)
	}

	arr := "<?php\nreturn [\n 'x' => 'One', /* c */\n 'group' => ['y' => 'Two', 'n' => 3, 'z' => 'Three'],\n 'w' => 'Four',\n];"
	lines = ParseLangFile(arr)
	if lines["x"] != "One" || lines["group.y"] != "Two" || lines["group.z"] != "Three" || lines["w"] != "Four" {
		t.Fatalf("unexpected array lines: %+v", lines)
	}
	if _, ok := lines["group.n"]; ok {
		t.Fatalf("non-string value group.n should be skipped")
	}
}

func TestParseLangFileDoubleQuotedEscapes(t *testing.T) {
	for text, want := range map[string]string{
		`x\u{e9}y\u{1F600}`: "xéy😀",
		`\x41\x4\xZ`:        "A\x04\\xZ",
		`\101\60\0`:         "A0\x00",
		`\e\v\f\q\u00e9`:    "\x1b\v\f\\q\\u00e9",
		`\xc3\xa9`:          "é",
	} {
		if got := ParseLangFile(`<?php return ["a" => "` + text + `"];`)["a"]; got != want {
			t.Errorf("%s: got %q, want %q", text, got, want)
		}
	}
	if got := ParseLangFile(`<?php return ['a' => '\x41'];`)["a"]; got != `\x41` {
		t.Errorf("single quotes: got %q", got)
	}
}

func TestMakeReplacementsFollowLaravel(t *testing.T) {
	for _, test := range []struct {
		line    string
		replace map[string]string
		want    string
	}{
		{":n :N", map[string]string{"n": "foo"}, "foo FOO"},
		{":Name :NAME", map[string]string{"Name": "ann"}, "ann ANN"},
		{":URL", map[string]string{"URL": "http://x"}, "http://x"},
		{":name :Name", map[string]string{"name": "ann", "Name": "bob"}, "ann bob"},
	} {
		if got := MakeReplacements(test.line, test.replace); got != test.want {
			t.Errorf("%s with %v: got %q, want %q", test.line, test.replace, got, test.want)
		}
	}
	if got := MakeReplacements("Hi :name, :Name, :NAME, :names", map[string]string{"name": "ann"}); got != "Hi ann, Ann, ANN, anns" {
		t.Fatalf("got %q", got)
	}
	if got := MakeReplacements("Row :n :names", map[string]string{"n": "2", "names": "beds"}); got != "Row 2 beds" {
		t.Fatalf("got %q", got)
	}
}

func TestLangFilesLocaleDirectoryBeforeEnglishFallback(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "en"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "zh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "en", "garden.php"), []byte("<?php return ['wait' => 'Seeds sprout in :count :unit.', 'only_en' => 'English'];"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "zh", "garden.php"), []byte("<?php return ['wait' => '种子 :count :unit 后发芽'];"), 0o644); err != nil {
		t.Fatal(err)
	}

	lf := NewLangFiles(root)
	rep := map[string]string{"count": "2", "unit": "days"}
	if got := lf.Trans("en", "garden.wait", rep); got != "Seeds sprout in 2 days." {
		t.Fatalf("en trans = %q", got)
	}
	if got := lf.Trans("zh", "garden.wait", map[string]string{"count": "2", "unit": "天"}); got != "种子 2 天 后发芽" {
		t.Fatalf("zh trans = %q", got)
	}
	if got := lf.Trans("zh", "garden.only_en", nil); got != "English" {
		t.Fatalf("zh fallback = %q", got)
	}
	if got := lf.Trans("zh_CN", "garden.wait", rep); got != "Seeds sprout in 2 days." {
		t.Fatalf("zh_CN fallback = %q", got)
	}
	if got := lf.Trans("../etc", "garden.wait", nil); got != "Seeds sprout in :count :unit." {
		t.Fatalf("traversal fallback = %q", got)
	}
	if got := lf.Trans("en", "no_dot", nil); got != "no_dot" {
		t.Fatalf("no_dot = %q", got)
	}
}
