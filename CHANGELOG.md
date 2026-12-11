# Changelog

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
