# gettext

Read gettext `.po` and `.mo` files from Go the way a PHP application reads them,
plus PHP language files and PHP-style formatting. Useful when a Go service
shares translations with a PHP one.

```go
catalog := gettext.ParsePO(content) // or gettext.ParseMO(content)
text, ok := catalog.Get("Hello")
many, ok := catalog.Plural("%d file", 3)

line, err := gettext.Vsprintf("%2$s has %1$d files", 3, "Ana")

files := gettext.NewLangFiles("resources/lang")
greeting := files.Trans("de", "messages.welcome", map[string]string{"name": "Ana"})
```

## What it follows

- `.po` and `.mo` files are parsed like the Symfony translation loaders, with
  their quirks: fuzzy entries are skipped, missing plural forms become `-`, and
  plural entries are also listed as `"singular|plural"`.
- `Trans` reads `<root>/<locale>/<file>.php`, falls back to `en`, and replaces
  `:name`, `:Name` and `:NAME` as Laravel does.
- `Vsprintf` covers PHP's specifiers, argument numbers, flags, width and
  precision, and returns an error where PHP throws.

## Limits

- Language files are not executed. Only literal strings in arrays and `$lang`
  assignments are read; other values are skipped.
- Plural expressions are compiled by
  [gotext](https://github.com/leonelquinteros/gotext). They may use `n`,
  integers, `%`, comparisons, `&&`, `||`, `?:` and parentheses. With any other
  header the catalog uses the English rule.

Requires Go 1.27 or later.
