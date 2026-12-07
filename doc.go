// Package phplang reads the translation data of a PHP application and formats
// it the way PHP does:
//
//   - gettext .po and .mo catalogs, parsed like Symfony's translation loaders
//   - PHP language files, both "return [...]" and "$lang['key'] = 'value';"
//   - Laravel :placeholder replacement
//   - PHP's vsprintf
//
// PHP code is never executed: only string literals are read from language files.
package phplang
