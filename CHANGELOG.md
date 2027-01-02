# Changelog

## Unreleased

- Requires Go 1.25 or later, because `golang.org/x/text` v0.41.0 does. The update
  clears two security warnings. They are in parts of that module that this library
  does not use.

## 0.4.0

- `ParsePO` reads octal and hexadecimal escapes in the charset of the file, and
  rejects strings with invalid UTF-8 or a context separator, as msgcat does.
- `ParsePO` keeps a repeated `#:` reference once, and no longer takes quadratic
  time for many flags.
- `php.ParseMO` refuses files that claim far more text than they contain.
- `php.Vsprintf` follows PHP for large integers in strings, infinities, `%5%`,
  `%.f`, `+` with unsigned numbers and rounding in `%g`. A width or precision
  above 1048576 gives `ErrNumberTooLarge`, and an output above 16 MiB gives
  `ErrOutputTooLarge`, instead of exhausting the memory.
- `php.MakeReplacements` gives an exact name precedence over its `:Name` and
  `:NAME` forms, as Laravel does.
- `php.ParseLangFile` reads `\x41`, `\101`, `\u{e9}`, `\e`, `\v` and `\f` in
  double quoted strings.

## 0.3.0

The main package now has the behaviour of GNU gettext 1.0.

### Breaking

- The PHP behaviour of earlier versions moved to
  `github.com/lavluda/gettext/php`. Replace the import and the `gettext.`
  prefix with `php.`. Only `PluralRule` stays in the main package. The PHP
  functions behave as before, except that plural expressions with arithmetic
  or `!` are now understood.
- `PluralRule.Select` gives form 0 for a result outside the declared forms, as
  GNU gettext does.

### Added

- Reading and writing of PO, POT and MO files, matching msgcat, msgfmt and
  msgunfmt.
- Lookup with contexts and plural forms, and `Bundle` with language fallback.
- `File.Check` for newline and plural form problems.

## 0.2.0

- The module was renamed from `phplang` to `gettext`.

## 0.1.0

- First release.
