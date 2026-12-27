package gettext

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
)

// ParseError is a syntax error in a PO file.
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string { return fmt.Sprintf("gettext: line %d: %s", e.Line, e.Msg) }

// ParsePO parses a PO or POT file as the GNU gettext 1.0 tools read it. It
// returns a *ParseError for a file msgfmt would reject as malformed. The text
// is converted from the charset of the header to UTF-8.
func ParsePO(data []byte) (*File, error) {
	if bytes.HasPrefix(data, []byte("\xef\xbb\xbf")) {
		return nil, &ParseError{1, "the file starts with a byte order mark, which gettext does not accept"}
	}
	var enc encoding.Encoding
	if charset := fileCharset(data); charset != "" {
		var err error
		if enc, err = charsetEncoding(charset); err != nil {
			return nil, err
		}
		if enc != nil {
			if data, err = enc.NewDecoder().Bytes(data); err != nil {
				return nil, fmt.Errorf("gettext: converting from %s: %w", charset, err)
			}
		}
	}

	p := &poParser{file: &File{}, enc: enc, seen: map[string]int{}, listed: map[string]bool{}}
	text := string(data)
	for number := 1; text != ""; number++ {
		var line string
		line, text, _ = strings.Cut(text, "\n")
		p.line = number
		if err := p.readLine(strings.TrimRight(line, "\r")); err != nil {
			return nil, err
		}
	}
	if err := p.endPrevious(); err != nil {
		return nil, err
	}
	if p.previousStage != previousNone {
		return nil, p.fail("syntax error")
	}
	if err := p.finish(); err != nil {
		return nil, err
	}
	for _, e := range p.file.Entries {
		if e.IsHeader() && len(e.Str) > 0 {
			e.Str[0] = textHeader(e.Str[0])
		}
	}
	return p.file, nil
}

type poField int

const (
	fieldNone poField = iota
	fieldContext
	fieldID
	fieldIDPlural
	fieldStr
	fieldDomain
)

type poParser struct {
	file   *File
	enc    encoding.Encoding // the charset of the file, nil for UTF-8
	line   int
	domain string
	seen   map[string]int

	entry   *Entry          // the entry being read
	pending Entry           // comments that belong to the next entry
	listed  map[string]bool // its flags and references, to skip repeated ones

	field     poField
	parts     []string // the pieces of the string being read
	awaiting  bool     // a keyword still needs its string
	hasID     bool
	hasPlural bool
	hasStr    bool

	previous         **string // the "#|" string being read
	previousParts    []string
	previousStage    previousStage // how far the "#|" lines of the next entry got
	previousObsolete bool          // they are "#~|" lines
}

// previousStage follows the order of the "#|" lines.
type previousStage int

const (
	previousNone previousStage = iota
	previousContext
	previousID
	previousIDPlural
)

const poSpace = " \t\r\f\v"

func (p *poParser) fail(format string, args ...any) error {
	return &ParseError{p.line, fmt.Sprintf(format, args...)}
}

func (p *poParser) readLine(line string) error {
	line = strings.TrimLeft(line, poSpace)
	// Only "#|" lines continue a "#|" string.
	if line != "" && !strings.HasPrefix(line, "#|") && !strings.HasPrefix(line, "#~|") {
		if err := p.endPrevious(); err != nil {
			return err
		}
	}
	return p.tokens(line)
}

// comment reads a comment, which belongs to the next entry. It cannot stand
// inside an entry, nor between the "#|" lines and their entry.
func (p *poParser) comment(line string) error {
	if err := p.endPrevious(); err != nil {
		return err
	}
	if p.previousStage != previousNone {
		return p.fail("syntax error")
	}
	if err := p.finish(); err != nil {
		return err
	}
	switch {
	case strings.HasPrefix(line, "#."):
		p.pending.ExtractedComments = append(p.pending.ExtractedComments, strings.TrimPrefix(line[2:], " "))
	case strings.HasPrefix(line, "#:"):
		for _, reference := range splitReferences(line[2:]) {
			if key := "#:" + reference; !p.listed[key] {
				p.listed[key] = true
				p.pending.References = append(p.pending.References, reference)
			}
		}
	case strings.HasPrefix(line, "#,"), strings.HasPrefix(line, "#="):
		for _, flag := range splitFlags(line[2:]) {
			if key := "#," + flag; !p.listed[key] {
				p.listed[key] = true
				p.pending.Flags = append(p.pending.Flags, flag)
			}
		}
	default:
		p.pending.TranslatorComments = append(p.pending.TranslatorComments, strings.TrimPrefix(line[1:], " "))
	}
	return nil
}

func splitFlags(line string) []string {
	words := strings.FieldsFunc(line, func(r rune) bool { return r == ',' || strings.ContainsRune(poSpace, r) })
	flags := words[:0]
	for i := 0; i < len(words); i++ {
		if words[i] == "range:" && i+1 < len(words) {
			flags = append(flags, "range: "+words[i+1])
			i++
			continue
		}
		flags = append(flags, words[i])
	}
	return flags
}

// splitReferences splits a "#:" line. A file name with spaces is enclosed in
// the isolate characters U+2068 and U+2069.
func splitReferences(line string) []string {
	var references []string
	start, isolated := -1, false
	for i, r := range line {
		switch {
		case r == '⁨':
			isolated = true
		case r == '⁩':
			isolated = false
		case !isolated && strings.ContainsRune(poSpace, r):
			if start >= 0 {
				references = append(references, line[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		references = append(references, line[start:])
	}
	return references
}

// tokens reads the keywords and strings of a line. The markers "#~" and "#|"
// say what they belong to; any other "#" starts a comment.
func (p *poParser) tokens(line string) error {
	obsolete, previous := false, false
	for {
		line = strings.TrimLeft(line, poSpace)
		switch {
		case line == "":
			return nil
		case strings.HasPrefix(line, "#~|"):
			obsolete, previous, line = true, true, line[3:]
		case strings.HasPrefix(line, "#~"):
			obsolete, previous, line = true, false, line[2:]
		case strings.HasPrefix(line, "#|"):
			obsolete, previous, line = false, true, line[2:]
		case line[0] == '#':
			return p.comment(line)
		case line[0] == '"':
			value, rest, err := p.quoted(line)
			if err != nil {
				return err
			}
			line = rest
			if previous {
				if p.previous == nil {
					return p.fail("string without a keyword")
				}
				if obsolete != p.previousObsolete {
					return p.fail("inconsistent use of #~")
				}
				p.previousParts = append(p.previousParts, value)
				continue
			}
			if p.field == fieldNone {
				return p.fail("string without a keyword")
			}
			if p.entry != nil && obsolete != p.entry.Obsolete {
				return p.fail("inconsistent use of #~")
			}
			p.parts = append(p.parts, value)
			p.awaiting = false
		default:
			word := 0
			for word < len(line) && (line[word] == '_' || line[word] >= 'a' && line[word] <= 'z') {
				word++
			}
			keyword, rest := line[:word], strings.TrimLeft(line[word:], poSpace)
			index := -1
			if keyword == "msgstr" && strings.HasPrefix(rest, "[") {
				number, after, ok := strings.Cut(rest[1:], "]")
				n, err := strconv.Atoi(strings.Trim(number, poSpace))
				if !ok || err != nil || n < 0 {
					return p.fail("invalid plural form index")
				}
				index, rest = n, after
			}
			line = rest
			var err error
			if previous {
				err = p.previousKeyword(keyword, obsolete)
			} else {
				err = p.keyword(keyword, index, obsolete)
			}
			if err != nil {
				return err
			}
		}
	}
}

// previousKeyword reads a keyword of a "#|" line: an optional msgctxt, a
// msgid and an optional msgid_plural.
func (p *poParser) previousKeyword(keyword string, obsolete bool) error {
	if err := p.endPrevious(); err != nil {
		return err
	}
	// "#|" lines open the next entry, so the one before is complete.
	if err := p.finish(); err != nil {
		return err
	}
	if p.previousStage != previousNone && obsolete != p.previousObsolete {
		return p.fail("inconsistent use of #~")
	}
	p.previousObsolete = obsolete
	switch {
	case keyword == "msgctxt" && p.previousStage == previousNone:
		p.previous, p.previousStage = &p.pending.PreviousContext, previousContext
	case keyword == "msgid" && p.previousStage < previousID:
		p.previous, p.previousStage = &p.pending.PreviousID, previousID
	case keyword == "msgid_plural" && p.previousStage == previousID:
		p.previous, p.previousStage = &p.pending.PreviousIDPlural, previousIDPlural
	default:
		return p.fail("syntax error")
	}
	return nil
}

func (p *poParser) endPrevious() error {
	if p.previous == nil {
		return nil
	}
	if len(p.previousParts) == 0 {
		return p.fail("syntax error")
	}
	value := strings.Join(p.previousParts, "")
	if err := p.checkText(value); err != nil {
		return err
	}
	*p.previous = &value
	p.previous, p.previousParts = nil, nil
	return nil
}

// checkText refuses what the GNU tools refuse in a string.
func (p *poParser) checkText(value string) error {
	if !utf8.ValidString(value) {
		return p.fail("invalid multibyte sequence")
	}
	if strings.Contains(value, "\x04") {
		return p.fail("context separator <EOT> within string")
	}
	return nil
}

// store puts the string just read into the current entry.
func (p *poParser) store() error {
	value := strings.Join(p.parts, "")
	if err := p.checkText(value); err != nil {
		return err
	}
	switch p.field {
	case fieldContext:
		p.entry.Context = value
	case fieldID:
		p.entry.ID = value
	case fieldIDPlural:
		p.entry.IDPlural, p.entry.emptyPlural = value, value == ""
	case fieldStr:
		p.entry.Str = append(p.entry.Str, value)
	case fieldDomain:
		p.domain = value
	}
	p.field, p.parts = fieldNone, nil
	return nil
}

func (p *poParser) keyword(keyword string, index int, obsolete bool) error {
	if err := p.endPrevious(); err != nil {
		return err
	}
	if p.awaiting {
		return p.fail("missing string before %q", keyword)
	}
	if p.field != fieldNone {
		if err := p.store(); err != nil {
			return err
		}
	}
	switch keyword {
	case "domain":
		if p.previousStage != previousNone {
			return p.fail("syntax error")
		}
		if err := p.finish(); err != nil {
			return err
		}
		p.field = fieldDomain
	case "msgctxt":
		if err := p.finish(); err != nil {
			return err
		}
		if err := p.begin(obsolete); err != nil {
			return err
		}
		p.entry.HasContext = true
		p.field = fieldContext
	case "msgid":
		if p.entry == nil || p.hasID {
			if err := p.finish(); err != nil {
				return err
			}
			if err := p.begin(obsolete); err != nil {
				return err
			}
		} else if obsolete != p.entry.Obsolete {
			return p.fail("inconsistent use of #~")
		}
		p.entry.Line = p.line
		p.hasID = true
		p.field = fieldID
	case "msgid_plural":
		if !p.hasID || p.hasStr || p.hasPlural {
			return p.fail("unexpected 'msgid_plural'")
		}
		if obsolete != p.entry.Obsolete {
			return p.fail("inconsistent use of #~")
		}
		p.hasPlural = true
		p.field = fieldIDPlural
	case "msgstr":
		if !p.hasID {
			return p.fail("missing 'msgid' section")
		}
		switch {
		case obsolete != p.entry.Obsolete:
			return p.fail("inconsistent use of #~")
		case index >= 0 && !p.hasPlural:
			return p.fail("missing 'msgid_plural' section")
		case index < 0 && p.hasPlural:
			return p.fail("missing 'msgstr[]' section")
		case index < 0 && p.hasStr:
			return p.fail("duplicate 'msgstr' section")
		case index >= 0 && index != len(p.entry.Str):
			return p.fail("plural form has wrong index")
		}
		p.hasStr = true
		p.field = fieldStr
	default:
		return p.fail("syntax error")
	}
	p.awaiting = true
	return nil
}

// begin starts an entry, with the comments and "#|" lines read before it.
func (p *poParser) begin(obsolete bool) error {
	switch {
	case p.previousStage == previousContext:
		return p.fail("syntax error")
	case p.previousStage != previousNone && obsolete != p.previousObsolete:
		return p.fail("inconsistent use of #~")
	}
	p.entry = &Entry{Obsolete: obsolete, Domain: p.domain}
	p.takeComments()
	return nil
}

func (p *poParser) takeComments() {
	c, e := &p.pending, p.entry
	e.TranslatorComments = append(e.TranslatorComments, c.TranslatorComments...)
	e.ExtractedComments = append(e.ExtractedComments, c.ExtractedComments...)
	e.References = append(e.References, c.References...)
	e.Flags = append(e.Flags, c.Flags...)
	e.PreviousContext, e.PreviousID, e.PreviousIDPlural = c.PreviousContext, c.PreviousID, c.PreviousIDPlural
	p.pending, p.previousStage = Entry{}, previousNone
	p.listed = map[string]bool{}
}

// finish completes the current entry.
func (p *poParser) finish() error {
	if p.awaiting {
		return p.fail("unexpected end of entry")
	}
	if p.field != fieldNone {
		if err := p.store(); err != nil {
			return err
		}
	}
	e := p.entry
	if e == nil {
		return nil
	}
	switch {
	case !p.hasID:
		return p.fail("missing 'msgid' section")
	case !p.hasStr:
		return &ParseError{e.Line, "missing 'msgstr' section"}
	}
	p.entry, p.hasID, p.hasPlural, p.hasStr = nil, false, false, false
	// Obsolete entries count too, as in the GNU tools.
	key := e.Domain + "\x00" + strconv.FormatBool(e.HasContext) + e.key()
	if first, ok := p.seen[key]; ok {
		return &ParseError{e.Line, fmt.Sprintf("duplicate message definition, first at line %d", first)}
	}
	p.seen[key] = e.Line
	p.file.Entries = append(p.file.Entries, e)
	return nil
}

// quoted reads a string in C syntax and returns it with the rest of the line.
func (p *poParser) quoted(line string) (string, string, error) {
	var out strings.Builder
	// Octal and hexadecimal escapes are bytes in the charset of the file, which
	// the rest of the line no longer is.
	var escaped []byte
	for i := 1; i < len(line); i++ {
		c := line[i]
		if len(escaped) > 0 && (c != '\\' || i+1 < len(line) && !strings.ContainsRune("01234567x", rune(line[i+1]))) {
			if p.enc != nil {
				var err error
				if escaped, err = p.enc.NewDecoder().Bytes(escaped); err != nil {
					return "", "", p.fail("invalid multibyte sequence")
				}
			}
			out.Write(escaped)
			escaped = nil
		}
		if c == '"' {
			// As in the GNU tools, a zero byte ends the piece.
			value, _, _ := strings.Cut(out.String(), "\x00")
			return value, line[i+1:], nil
		}
		if c != '\\' {
			out.WriteByte(c)
			continue
		}
		if i++; i == len(line) {
			break
		}
		switch c = line[i]; c {
		case 'n':
			out.WriteByte('\n')
		case 't':
			out.WriteByte('\t')
		case 'b':
			out.WriteByte('\b')
		case 'r':
			out.WriteByte('\r')
		case 'f':
			out.WriteByte('\f')
		case 'v':
			out.WriteByte('\v')
		case 'a':
			out.WriteByte('\a')
		case '"', '\\':
			out.WriteByte(c)
		case '0', '1', '2', '3', '4', '5', '6', '7':
			value := 0
			for n := 0; n < 3 && i < len(line) && line[i] >= '0' && line[i] <= '7'; n++ {
				value = value*8 + int(line[i]-'0')
				i++
			}
			i--
			escaped = append(escaped, byte(value))
		case 'x':
			value, digits := 0, 0
			for i+1 < len(line) {
				d, err := strconv.ParseUint(line[i+1:i+2], 16, 8)
				if err != nil {
					break
				}
				value = (value*16 + int(d)) & 0xff
				digits++
				i++
			}
			if digits == 0 {
				return "", "", p.fail("invalid control sequence")
			}
			escaped = append(escaped, byte(value))
		default:
			return "", "", p.fail("invalid control sequence")
		}
	}
	return "", "", p.fail("end-of-line within string")
}
