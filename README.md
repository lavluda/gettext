# gettext

[![CI](https://github.com/lavluda/gettext/actions/workflows/test.yml/badge.svg?branch=main)](https://github.com/lavluda/gettext/actions/workflows/test.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/lavluda/gettext.svg)](https://pkg.go.dev/github.com/lavluda/gettext)
[![Version](https://img.shields.io/github/v/tag/lavluda/gettext?label=version&sort=semver)](https://github.com/lavluda/gettext/tags)
[![Go version](https://img.shields.io/github/go-mod/go-version/lavluda/gettext)](https://github.com/lavluda/gettext/blob/main/go.mod)
[![License](https://img.shields.io/github/license/lavluda/gettext)](https://github.com/lavluda/gettext/blob/main/LICENSE)
[![Open issues](https://img.shields.io/github/issues/lavluda/gettext)](https://github.com/lavluda/gettext/issues)

**GNU gettext for Go, without C.**

[Install](#install) · [Translate](#translate) · [Work with files](#work-with-files) · [Compatibility with GNU gettext 1.0](#compatibility-with-gnu-gettext-10) · [Limits](#limits) · [PHP applications](#php-applications) · [License](#license)

Read, write and use `.po`, `.pot` and `.mo` files with the behaviour of GNU gettext 1.0.

## Install

```sh
go get github.com/lavluda/gettext
```

Requires Go 1.24 or later.

## Translate

```go
//go:embed locale
var files embed.FS // locale/<language>/LC_MESSAGES/app.mo (or app.po)

locale, err := fs.Sub(files, "locale")
bundle := gettext.NewBundle(locale)

t, err := bundle.Translator("app", "de_AT", "en") // most wanted first
t.Gettext("Hello")
t.PGettext("menu", "Open")
fmt.Printf(t.NGettext("%d file", "%d files", n), n)
```

A command line program can take the languages from the environment:
`gettext.LanguagesFromEnv(os.Getenv)`.

## Work with files

```go
file, err := gettext.ParsePO(data) // or gettext.ParseMO(data)
for _, e := range file.Entries {
	fmt.Println(e.ID, e.Str, e.IsFuzzy())
}
problems := file.Check() // newlines and plural forms, as msgfmt -c does
err = file.WritePO(out)  // the layout of msgcat
err = file.WriteMO(out)  // the bytes of msgfmt
```

## Compatibility with GNU gettext 1.0

- **Reading PO**: contexts, plurals, all comment kinds, `#,` and `#=` flags,
  previous and obsolete entries, domains. Malformed files that msgcat rejects
  are rejected.
- **Writing PO**: the line wrapping (Unicode 17 line breaking, wide characters
  included), comment order and escapes of msgcat.
- **MO**: reads both byte orders and the revisions 0.0, 0.1 and 1.x, including
  platform dependent strings. Writes the same bytes as msgfmt, hash table
  included.
- **Lookup**: plural rules, contexts and the language fallback of the runtime
  library on Linux.
- **Charsets**: files in other encodings are converted to UTF-8.

## Limits

- No `xgettext` or `msgmerge`: it does not extract messages from source code or
  merge a template into a translation.
- `Check` does not verify format strings such as `c-format`.
- `WriteMO` does not compile C platform macros such as `%<PRIu64>`.
- The charsets EUC-TW, JOHAB, VISCII, GEORGIAN-PS, KOI8-T and BIG5-HKSCS are not
  supported.
- Written files are always UTF-8.
- Flags that msgcat does not know, obsolete entries without a translation and
  `fuzzy` on an untranslated entry are kept, where msgcat 1.0 drops them.
- A backslash at the end of a line does not continue a string on the next line.
- For a file without any translation, `WriteMO` writes an empty catalog, where
  msgfmt writes no file.
- `LanguagesFromEnv` follows Linux. GNU gettext on macOS also reads the system
  language settings.

## PHP applications

The package [`github.com/lavluda/gettext/php`](https://pkg.go.dev/github.com/lavluda/gettext/php)
reads translations the way a PHP application does, for a Go service that shares
them with a PHP one.

```go
catalog := php.ParsePO(content) // as Symfony's loader does, quirks included
text, ok := catalog.Get("Hello")

line, err := php.Vsprintf("%2$s has %1$d files", 3, "Ana")

files := php.NewLangFiles("resources/lang")
greeting := files.Trans("de", "messages.welcome", map[string]string{"name": "Ana"})
```

Language files are not executed: only literal strings are read.

## Development

`go test ./...` compares with files made by the GNU tools;
`testdata/generate.sh` makes them again.

## Contributing

Bug reports and pull requests are welcome. For a large change, please
[open an issue](https://github.com/lavluda/gettext/issues) first. Run `go test ./...` before you send a pull request.

## License

[MIT](https://github.com/lavluda/gettext/blob/main/LICENSE). The line breaking tables come from the
Unicode Character Database, under the
[Unicode license](internal/linebreak/UNICODE-LICENSE.txt).
