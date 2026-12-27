package php

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const langFallbackLocale = "en"

type cachedLangFile struct {
	modTime time.Time
	size    int64
	lines   map[string]string
}

// LangFiles loads plain Laravel PHP language files (<root>/<locale>/<file>.php)
// for trans('file.key', replace).
type LangFiles struct {
	root  string
	mu    sync.RWMutex
	files map[string]cachedLangFile
}

// NewLangFiles creates a LangFiles loader rooted at root.
func NewLangFiles(root string) *LangFiles {
	return &LangFiles{
		root:  root,
		files: make(map[string]cachedLangFile),
	}
}

// Root returns the root directory of the language files.
func (lf *LangFiles) Root() string {
	return lf.root
}

// Trans implements Laravel trans($key, $replace).
// The key is "file.dotted.key". A missing key returns key.
// Looks up locale, then "en".
func (lf *LangFiles) Trans(locale, key string, replace map[string]string) string {
	file, item, ok := strings.Cut(key, ".")
	if !ok {
		return key
	}

	for _, candidate := range []string{locale, langFallbackLocale} {
		if lines, ok := lf.Load(candidate, file); ok {
			if line, found := lines[item]; found {
				return MakeReplacements(line, replace)
			}
		}
	}
	return key
}

// Load returns all flat dotted.key => text pairs for <root>/<locale>/<file>.php.
func (lf *LangFiles) Load(locale, file string) (map[string]string, bool) {
	if !safeLangName(locale) || !safeLangName(file) {
		return nil, false
	}

	path := filepath.Join(lf.root, locale, file+".php")
	info, err := os.Stat(path)
	if err != nil {
		return nil, false
	}
	modTime := info.ModTime()
	size := info.Size()

	lf.mu.RLock()
	if cached, ok := lf.files[path]; ok && cached.modTime.Equal(modTime) && cached.size == size {
		lf.mu.RUnlock()
		return cached.lines, true
	}
	lf.mu.RUnlock()

	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	lines := ParseLangFile(string(raw))

	lf.mu.Lock()
	lf.files[path] = cachedLangFile{modTime: modTime, size: size, lines: lines}
	lf.mu.Unlock()

	return lines, true
}

func safeLangName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if !isAlphaNum && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

// MakeReplacements implements Laravel's makeReplacements: :name, :Name, and :NAME;
// the longest placeholder wins.
func MakeReplacements(line string, replace map[string]string) string {
	if len(replace) == 0 {
		return line
	}

	// As in Laravel, a later form replaces an equal earlier one: ":N" of the
	// name "n" is the upper case value, and an exact name always wins.
	forms := make(map[string]string, len(replace)*3)
	names := slices.Sorted(maps.Keys(replace))
	for _, rawName := range names {
		name, value := strings.TrimPrefix(rawName, ":"), replace[rawName]
		forms[":"+ucfirst(name)] = ucfirst(value)
		forms[":"+strings.ToUpper(name)] = strings.ToUpper(value)
	}
	for _, rawName := range names {
		forms[":"+strings.TrimPrefix(rawName, ":")] = replace[rawName]
	}
	// Longest placeholder wins.
	placeholders := slices.SortedFunc(maps.Keys(forms), func(a, b string) int { return len(b) - len(a) })

	var out strings.Builder
	out.Grow(len(line))
	rest := line

scan:
	for len(rest) > 0 {
		for _, placeholder := range placeholders {
			if strings.HasPrefix(rest, placeholder) {
				out.WriteString(forms[placeholder])
				rest = rest[len(placeholder):]
				continue scan
			}
		}
		r, size := utf8.DecodeRuneInString(rest)
		out.WriteRune(r)
		rest = rest[size:]
	}

	return out.String()
}

func ucfirst(text string) string {
	if text == "" {
		return ""
	}
	r, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(r)) + text[size:]
}

type phpTokKind int

const (
	phpTokStr phpTokKind = iota
	phpTokIdent
	phpTokArrow
	phpTokOpen
	phpTokClose
	phpTokComma
	phpTokSemi
	phpTokAssign
	phpTokOther
)

type phpToken struct {
	kind phpTokKind
	val  string
}

func tokenizePHP(source string) []phpToken {
	runes := []rune(source)
	var tokens []phpToken
	i := 0
	for i < len(runes) {
		c := runes[i]
		var next rune
		if i+1 < len(runes) {
			next = runes[i+1]
		}
		switch {
		case unicode.IsSpace(c):
			i++
		case c == '#' || (c == '/' && next == '/'):
			for i < len(runes) && runes[i] != '\n' {
				i++
			}
		case c == '/' && next == '*':
			i += 2
			for i+1 < len(runes) && !(runes[i] == '*' && runes[i+1] == '/') {
				i++
			}
			i += 2
		case c == '\'' || c == '"':
			text, end := readPHPString(runes, i)
			tokens = append(tokens, phpToken{kind: phpTokStr, val: text})
			i = end
		case c == '=' && next == '>':
			tokens = append(tokens, phpToken{kind: phpTokArrow})
			i += 2
		case c == '=':
			tokens = append(tokens, phpToken{kind: phpTokAssign})
			i++
		case c == '[':
			tokens = append(tokens, phpToken{kind: phpTokOpen})
			i++
		case c == ']':
			tokens = append(tokens, phpToken{kind: phpTokClose})
			i++
		case c == ',':
			tokens = append(tokens, phpToken{kind: phpTokComma})
			i++
		case c == ';':
			tokens = append(tokens, phpToken{kind: phpTokSemi})
			i++
		case unicode.IsLetter(c) || c == '$' || c == '_':
			start := i
			for i < len(runes) && (unicode.IsLetter(runes[i]) || unicode.IsDigit(runes[i]) || runes[i] == '_' || runes[i] == '$') {
				i++
			}
			tokens = append(tokens, phpToken{kind: phpTokIdent, val: string(runes[start:i])})
		default:
			tokens = append(tokens, phpToken{kind: phpTokOther})
			i++
		}
	}
	return tokens
}

func readPHPString(runes []rune, start int) (string, int) {
	quote := runes[start]
	var sb strings.Builder
	i := start + 1
	for i < len(runes) && runes[i] != quote {
		if runes[i] == '\\' && i+1 < len(runes) {
			escaped := runes[i+1]
			switch {
			case escaped == '\\':
				sb.WriteByte('\\')
			case quote == '\'' && escaped == '\'':
				sb.WriteByte('\'')
			case quote == '"' && escaped == '"':
				sb.WriteByte('"')
			case quote == '"' && escaped == 'n':
				sb.WriteByte('\n')
			case quote == '"' && escaped == 't':
				sb.WriteByte('\t')
			case quote == '"' && escaped == 'r':
				sb.WriteByte('\r')
			case quote == '"' && escaped == '$':
				sb.WriteByte('$')
			case quote == '"' && escaped == 'e':
				sb.WriteByte(0x1B)
			case quote == '"' && escaped == 'v':
				sb.WriteByte('\v')
			case quote == '"' && escaped == 'f':
				sb.WriteByte('\f')
			default:
				if quote == '"' {
					if text, size := numericEscape(runes[i+1:]); size > 0 {
						sb.WriteString(text)
						i += 1 + size
						continue
					}
				}
				sb.WriteByte('\\')
				sb.WriteRune(escaped)
			}
			i += 2
		} else {
			sb.WriteRune(runes[i])
			i++
		}
	}
	return sb.String(), i + 1
}

// numericEscape reads the \101, \x41 or \u{e9} escape of a double quoted
// string, after its backslash. The size is 0 when there is none.
func numericEscape(runes []rune) (string, int) {
	digits := func(from, limit, base int) (int64, int) {
		end := from
		for end < len(runes) && end-from < limit && runes[end] < utf8.RuneSelf {
			if _, err := strconv.ParseUint(string(runes[end]), base, 8); err != nil {
				break
			}
			end++
		}
		n, err := strconv.ParseInt(string(runes[from:end]), base, 32)
		if err != nil {
			return 0, from
		}
		return n, end
	}
	switch {
	case runes[0] == 'x':
		if n, end := digits(1, 2, 16); end > 1 {
			return string([]byte{byte(n)}), end
		}
	case runes[0] == 'u' && len(runes) > 1 && runes[1] == '{':
		n, end := digits(2, 8, 16)
		if end > 2 && end < len(runes) && runes[end] == '}' && n <= unicode.MaxRune {
			return string(rune(n)), end + 1
		}
	default:
		if n, end := digits(0, 3, 8); end > 0 {
			return string([]byte{byte(n)}), end
		}
	}
	return "", 0
}

// ParseLangFile parses both CodeIgniter ($lang['k'] = 'v';) and Laravel (return ['k' => 'v'];)
// PHP language files into flat dotted.key => text pairs.
func ParseLangFile(source string) map[string]string {
	tokens := tokenizePHP(source)
	lines := make(map[string]string)
	i := 0
	for i < len(tokens) {
		tok := tokens[i]
		switch {
		case tok.kind == phpTokIdent && tok.val == "return" && i+1 < len(tokens) && tokens[i+1].kind == phpTokOpen:
			i = parsePHPArray(tokens, i+2, "", lines)
		case tok.kind == phpTokIdent && tok.val == "$lang":
			if i+6 < len(tokens) &&
				tokens[i+1].kind == phpTokOpen &&
				tokens[i+2].kind == phpTokStr &&
				tokens[i+3].kind == phpTokClose &&
				tokens[i+4].kind == phpTokAssign &&
				tokens[i+5].kind == phpTokStr &&
				tokens[i+6].kind == phpTokSemi {
				lines[tokens[i+2].val] = tokens[i+5].val
				i += 6
			}
			i++
		default:
			i++
		}
	}
	return lines
}

func parsePHPArray(tokens []phpToken, i int, prefix string, lines map[string]string) int {
	for i < len(tokens) {
		tok := tokens[i]
		switch {
		case tok.kind == phpTokClose:
			return i + 1
		case tok.kind == phpTokComma:
			i++
		case tok.kind == phpTokStr && i+1 < len(tokens) && tokens[i+1].kind == phpTokArrow:
			path := prefix + tok.val
			if i+2 < len(tokens) {
				next := tokens[i+2]
				switch {
				case next.kind == phpTokOpen:
					i = parsePHPArray(tokens, i+3, path+".", lines)
				case next.kind == phpTokStr && i+3 < len(tokens) && (tokens[i+3].kind == phpTokComma || tokens[i+3].kind == phpTokClose):
					lines[path] = next.val
					i += 3
				default:
					i = skipPHPValue(tokens, i+2)
				}
			} else {
				i += 2
			}
		default:
			i = skipPHPValue(tokens, i)
		}
	}
	return i
}

func skipPHPValue(tokens []phpToken, i int) int {
	depth := 0
	for i < len(tokens) {
		switch tokens[i].kind {
		case phpTokOpen:
			depth++
		case phpTokClose:
			if depth == 0 {
				return i
			}
			depth--
		case phpTokComma:
			if depth == 0 {
				return i
			}
		}
		i++
	}
	return i
}
