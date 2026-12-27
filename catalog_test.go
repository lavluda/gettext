package gettext

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

const polish = `msgid ""
msgstr ""
"Content-Type: text/plain; charset=UTF-8\n"
"Language: pl\n"
"Plural-Forms: nplurals=3; plural=(n==1 ? 0 : n%10>=2 && n%10<=4 && (n%100<10 || n%100>=20) ? 1 : 2);\n"

msgid "Open"
msgstr "Otwórz"

msgctxt "state"
msgid "Open"
msgstr "Otwarte"

msgid "%d file"
msgid_plural "%d files"
msgstr[0] "%d plik"
msgstr[1] "%d pliki"
msgstr[2] "%d plików"

msgctxt "trash"
msgid "%d file"
msgid_plural "%d files"
msgstr[0] "%d plik w koszu"
msgstr[1] "%d pliki w koszu"
msgstr[2] "%d plików w koszu"

msgid "%d gap"
msgid_plural "%d gaps"
msgstr[0] "%d luka"
msgstr[1] ""
msgstr[2] "%d luk"

msgid "%d short"
msgid_plural "%d shorts"
msgstr[0] "tylko jedna"

#, fuzzy
msgid "Save"
msgstr "Zapisz?"

msgid "Close"
msgstr ""
`

func TestCatalog(t *testing.T) {
	c := parsePO(t, polish).Catalog()
	for _, test := range []struct{ got, want string }{
		{c.Gettext("Open"), "Otwórz"},
		{c.PGettext("state", "Open"), "Otwarte"},
		{c.PGettext("other", "Open"), "Open"},
		{c.Gettext("%d file"), "%d plik"},
		{c.NGettext("%d file", "%d files", 1), "%d plik"},
		{c.NGettext("%d file", "%d files", 3), "%d pliki"},
		{c.NGettext("%d file", "%d files", 12), "%d plików"},
		{c.NGettext("%d file", "%d files", 22), "%d pliki"},
		{c.NPGettext("trash", "%d file", "%d files", 5), "%d plików w koszu"},
		// An empty form is used as it is; a missing one falls back to form 0.
		{c.NGettext("%d gap", "%d gaps", 2), ""},
		{c.NGettext("%d short", "%d shorts", 5), "tylko jedna"},
		// Fuzzy and empty translations are not used.
		{c.Gettext("Save"), "Save"},
		{c.Gettext("Close"), "Close"},
		{c.NGettext("one", "many", 1), "one"},
		{c.NGettext("one", "many", 0), "many"},
		{c.NPGettext("x", "one", "many", 2), "many"},
	} {
		if test.got != test.want {
			t.Errorf("got %q, want %q", test.got, test.want)
		}
	}
	if c.Len() != 6 || c.Header("language") != "pl" {
		t.Errorf("Len = %d, Language = %q", c.Len(), c.Header("language"))
	}
	if s, ok := c.Lookup("Save"); ok || s != "" {
		t.Errorf("Lookup of a fuzzy message = %q, %v", s, ok)
	}
	if s, ok := c.LookupContext("state", "Open"); !ok || s != "Otwarte" {
		t.Errorf("LookupContext = %q, %v", s, ok)
	}
	if s, ok := c.LookupContextPlural("trash", "%d file", 1); !ok || s != "%d plik w koszu" {
		t.Errorf("LookupContextPlural = %q, %v", s, ok)
	}

	var none *Catalog
	if none.Gettext("a") != "a" || none.NGettext("a", "b", 2) != "b" || none.Len() != 0 || none.Header("x") != "" {
		t.Error("a nil Catalog must translate nothing")
	}
}

func TestBundle(t *testing.T) {
	po := func(pairs ...string) *fstest.MapFile {
		var text strings.Builder
		for i := 0; i < len(pairs); i += 2 {
			text.WriteString("msgid \"" + pairs[i] + "\"\nmsgstr \"" + pairs[i+1] + "\"\n\n")
		}
		return &fstest.MapFile{Data: []byte(text.String())}
	}
	b := NewBundle(fstest.MapFS{
		"de/LC_MESSAGES/app.po":    po("yes", "ja", "bye", "tschüss"),
		"de_AT/LC_MESSAGES/app.po": po("bye", "baba"),
		"sv/LC_MESSAGES/app.po":    po("yes", "ja!", "no", "nej"),
		"fr/LC_MESSAGES/app.mo":    {Data: readFile(t, "latin1.mo")},
		"fr/LC_MESSAGES/app.po":    po("yes", "the .mo file wins"),
		"xx/LC_MESSAGES/app.po":    {Data: []byte("msgid \"broken\"\n")},
	})

	tr, err := b.Translator("app", "de_AT.UTF-8", "sv", "C", "fr")
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"bye": "baba", "yes": "ja", "no": "nej", "maybe": "maybe"} {
		if got := tr.Gettext(id); got != want {
			t.Errorf("Gettext(%q) = %q, want %q", id, got, want)
		}
	}
	if got := tr.NGettext("a", "b", 2); got != "b" {
		t.Errorf("NGettext = %q", got)
	}
	if got := tr.PGettext("c", "yes"); got != "yes" {
		t.Errorf("PGettext = %q", got)
	}
	if got := tr.NPGettext("c", "a", "b", 1); got != "a" {
		t.Errorf("NPGettext = %q", got)
	}

	if c, err := b.Load("fr", "app"); err != nil || c.Gettext("yes") == "the .mo file wins" || c.Len() == 0 {
		t.Errorf("Load(fr) did not use the .mo file: %v", err)
	}
	for _, locale := range []string{"it", "", "..", "../de"} {
		if c, err := b.Load(locale, "app"); c != nil || err != nil {
			t.Errorf("Load(%q) = %v, %v", locale, c, err)
		}
	}
	tr, err = b.Translator("app", "xx", "de")
	if err == nil || tr.Gettext("yes") != "ja" {
		t.Errorf("a broken catalog: err = %v, yes = %q", err, tr.Gettext("yes"))
	}
}

// The race detector checks this.
func TestBundleConcurrentUse(t *testing.T) {
	b := NewBundle(fstest.MapFS{"pl/LC_MESSAGES/app.po": {Data: []byte(polish)}})
	var group sync.WaitGroup
	for range 8 {
		group.Add(1)
		go func() {
			defer group.Done()
			tr, err := b.Translator("app", "pl_PL", "de")
			if got := tr.NGettext("%d file", "%d files", 3); err != nil || got != "%d pliki" {
				t.Errorf("got %q, %v", got, err)
			}
		}()
	}
	group.Wait()
}

// The order is that of the GNU runtime library.
func TestLocaleVariants(t *testing.T) {
	for locale, want := range map[string]string{
		"de":          "de",
		"de_AT":       "de_AT de",
		"de_AT.UTF-8": "de_AT.UTF-8 de_AT.utf8 de_AT de.UTF-8 de.utf8 de",
		"sr@latin":    "sr@latin sr",
		"de_DE@euro":  "de_DE@euro de@euro de_DE de",
		"ru_RU.88595": "ru_RU.88595 ru_RU.iso88595 ru_RU ru.88595 ru.iso88595 ru",
	} {
		if got := strings.Join(localeVariants(locale), " "); got != want {
			t.Errorf("%s: got %q, want %q", locale, got, want)
		}
	}
}

func TestLanguagesFromEnv(t *testing.T) {
	for _, test := range []struct {
		env  string
		want []string
	}{
		{"", nil},
		{"LANG=de_DE.UTF-8", []string{"de_DE.UTF-8"}},
		{"LANG=de_DE LC_MESSAGES=fr_FR", []string{"fr_FR"}},
		{"LANG=de_DE LC_MESSAGES=fr_FR LC_ALL=sv_SE", []string{"sv_SE"}},
		{"LANG=de_DE LANGUAGE=pl::en", []string{"pl", "en"}},
		{"LANG=C LANGUAGE=pl", nil},
		{"LC_ALL=POSIX LANGUAGE=pl", nil},
		{"LANG=C.UTF-8 LANGUAGE=pl", nil},
		{"LANGUAGE=pl", nil},
	} {
		env := map[string]string{}
		for _, pair := range strings.Fields(test.env) {
			name, value, _ := strings.Cut(pair, "=")
			env[name] = value
		}
		got := LanguagesFromEnv(func(name string) string { return env[name] })
		if !slices.Equal(got, test.want) {
			t.Errorf("%q: got %q, want %q", test.env, got, test.want)
		}
	}
}
