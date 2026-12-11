// Package gettext reads, writes and uses GNU gettext translation files, with
// the behaviour of GNU gettext 1.0.
//
//   - ParsePO and ParseMO read PO, POT and MO files into a File.
//   - File.WritePO and File.WriteMO write them as msgcat and msgfmt do.
//   - File.Catalog translates like gettext, ngettext, pgettext and npgettext.
//   - Bundle loads <locale>/LC_MESSAGES/<domain>.mo and falls back through the
//     preferred languages.
//
// The subpackage php reads translations the way a PHP application does.
package gettext
