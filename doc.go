// Package gettext reads gettext files and the other translation data of a PHP
// application, and formats text the way PHP does:
//
//   - gettext .po and .mo catalogs, parsed like Symfony's translation loaders
//   - PHP language files, both "return [...]" and "$lang['key'] = 'value';"
//   - Laravel :placeholder replacement
//   - PHP's vsprintf
//
// PHP code is never executed: only string literals are read from language files.
package gettext
