package gettext_test

import (
	"fmt"
	"os"
	"testing/fstest"

	"github.com/lavluda/gettext"
)

const german = `msgid ""
msgstr ""
"Content-Type: text/plain; charset=UTF-8\n"
"Plural-Forms: nplurals=2; plural=(n != 1);\n"

msgid "Hello"
msgstr "Hallo"

msgctxt "menu"
msgid "Open"
msgstr "Öffnen"

msgid "%d file"
msgid_plural "%d files"
msgstr[0] "%d Datei"
msgstr[1] "%d Dateien"
`

func Example() {
	file, err := gettext.ParsePO([]byte(german))
	if err != nil {
		panic(err)
	}
	t := file.Catalog()

	fmt.Println(t.Gettext("Hello"))
	fmt.Println(t.PGettext("menu", "Open"))
	fmt.Printf(t.NGettext("%d file", "%d files", 3)+"\n", 3)
	fmt.Println(t.Gettext("Goodbye")) // not translated
	// Output:
	// Hallo
	// Öffnen
	// 3 Dateien
	// Goodbye
}

func ExampleBundle() {
	// In a program this is os.DirFS("locale") or an embed.FS.
	locale := fstest.MapFS{"de/LC_MESSAGES/app.po": {Data: []byte(german)}}

	bundle := gettext.NewBundle(locale)
	t, err := bundle.Translator("app", "de_AT.UTF-8", "en")
	if err != nil {
		panic(err)
	}
	fmt.Println(t.Gettext("Hello"))
	// Output: Hallo
}

func ExampleFile_WritePO() {
	file := &gettext.File{}
	file.SetHeader("Content-Type", "text/plain; charset=UTF-8")
	file.Entries = append(file.Entries, &gettext.Entry{
		References: []string{"main.go:12"},
		ID:         "Hello",
		Str:        []string{"Cześć"},
	})
	if err := file.WritePO(os.Stdout); err != nil {
		panic(err)
	}
	// Output:
	// msgid ""
	// msgstr "Content-Type: text/plain; charset=UTF-8\n"
	//
	// #: main.go:12
	// msgid "Hello"
	// msgstr "Cześć"
}
