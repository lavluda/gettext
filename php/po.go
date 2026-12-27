package php

import (
	"bytes"
	"encoding/binary"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/lavluda/gettext"
)

// Catalog is a parsed .po or .mo translation catalog.
type Catalog struct {
	// messages holds the same map Symfony builds. A plural entry has key "singular|plural"
	// and value "form0|form1|...".
	messages   map[string]string
	plurals    map[string][]string
	pluralRule *gettext.PluralRule
	headers    map[string]string
}

func newCatalog() *Catalog {
	return &Catalog{
		messages: make(map[string]string),
		plurals:  make(map[string][]string),
		headers:  make(map[string]string),
	}
}

// Get returns the translation of id. ("", true) means the entry exists but is not translated.
func (c *Catalog) Get(id string) (string, bool) {
	if c == nil {
		return "", false
	}
	v, ok := c.messages[id]
	return v, ok
}

// Len returns the number of entries in the catalog.
func (c *Catalog) Len() int {
	if c == nil {
		return 0
	}
	return len(c.messages)
}

// IsEmpty reports whether the catalog has no entries.
func (c *Catalog) IsEmpty() bool {
	return c.Len() == 0
}

// Header returns the value of a catalog header such as "Plural-Forms" or "Content-Type".
func (c *Catalog) Header(name string) (string, bool) {
	if c == nil {
		return "", false
	}
	v, ok := c.headers[name]
	return v, ok
}

// Messages returns a shallow copy of the message map.
func (c *Catalog) Messages() map[string]string {
	if c == nil {
		return nil
	}
	return maps.Clone(c.messages)
}

// Plural returns the translated form for count of a plural entry.
// Returns ("", false) when the catalog has no non-empty translation.
func (c *Catalog) Plural(singular string, count uint64) (string, bool) {
	if c == nil {
		return "", false
	}
	forms, ok := c.plurals[singular]
	if !ok || len(forms) == 0 {
		return "", false
	}
	var idx int
	if c.pluralRule != nil {
		// A result past the declared forms selects the last one. Counts stop
		// at the 32-bit range.
		if n, ok := c.pluralRule.Eval(min(count, math.MaxUint32)); ok {
			idx = int(min(n, uint64(max(c.pluralRule.Forms()-1, 0))))
		}
	} else if count != 1 {
		idx = 1
	}
	if idx >= len(forms) {
		idx = len(forms) - 1
	}
	form := forms[idx]
	if form == "" {
		return "", false
	}
	return form, true
}

func (c *Catalog) finishHeaders() {
	if forms, ok := c.headers["Plural-Forms"]; ok {
		if rule, ok := gettext.ParsePluralRule(forms); ok {
			c.pluralRule = rule
		}
	}
}

func (c *Catalog) readHeaders(header string) {
	for _, line := range strings.Split(header, "\n") {
		if name, value, ok := strings.Cut(line, ":"); ok {
			c.headers[strings.TrimSpace(name)] = strings.TrimSpace(value)
		}
	}
}

// StripCSlashes implements PHP stripcslashes on bytes.
func StripCSlashes(input []byte) []byte {
	out := make([]byte, 0, len(input))
	i := 0
	for i < len(input) {
		b := input[i]
		if b != '\\' || i+1 >= len(input) {
			out = append(out, b)
			i++
			continue
		}
		i++
		switch input[i] {
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 'a':
			out = append(out, 0x07)
		case 't':
			out = append(out, '\t')
		case 'v':
			out = append(out, 0x0B)
		case 'b':
			out = append(out, 0x08)
		case 'f':
			out = append(out, 0x0C)
		case '\\':
			out = append(out, '\\')
		case 'x':
			if i+1 < len(input) && isASCIIHexDigit(input[i+1]) {
				val := hexValue(input[i+1])
				i++
				if i+1 < len(input) && isASCIIHexDigit(input[i+1]) {
					val = val*16 + hexValue(input[i+1])
					i++
				}
				out = append(out, val)
			} else {
				out = append(out, input[i])
			}
		default:
			digits := 0
			var val uint32
			for digits < 3 && i < len(input) && input[i] >= '0' && input[i] <= '7' {
				val = val*8 + uint32(input[i]-'0')
				i++
				digits++
			}
			if digits > 0 {
				out = append(out, byte(val&0xFF))
				i--
			} else {
				out = append(out, input[i])
			}
		}
		i++
	}
	return out
}

func isASCIIHexDigit(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func hexValue(b byte) byte {
	switch {
	case b >= '0' && b <= '9':
		return b - '0'
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10
	default:
		return b - 'A' + 10
	}
}

func lossyUTF8(b []byte) string {
	return strings.ToValidUTF8(string(b), "\uFFFD")
}

// cut implements PHP substr($line, $start, -1).
func cut(line []byte, start int) []byte {
	end := len(line) - 1
	if end < 0 || start >= end {
		return nil
	}
	return line[start:end]
}

func phpTrim(line []byte) []byte {
	isSpace := func(b byte) bool {
		return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == 0 || b == 0x0B
	}
	start := 0
	for start < len(line) && isSpace(line[start]) {
		start++
	}
	end := len(line)
	for end > start && isSpace(line[end-1]) {
		end--
	}
	return line[start:end]
}

type translatedKind int

const (
	translatedUnset translatedKind = iota
	translatedSingle
	translatedForms
)

type poForm struct {
	index int64
	text  []byte
}

type poItem struct {
	hasSingular    bool
	singular       []byte
	hasPlural      bool
	plural         []byte
	lastIDIsPlural bool
	translatedKind translatedKind
	single         []byte
	forms          []poForm
	hasContext     bool
	context        []byte
}

func (it *poItem) hasIDs() bool {
	return it.hasSingular || it.hasPlural
}

// ParsePO parses a .po file like Symfony PoFileLoader::loadResource.
func ParsePO(content []byte) *Catalog {
	catalog := newCatalog()
	var item poItem
	fuzzy := false

	pos := 0
	for pos < len(content) {
		nl := bytes.IndexByte(content[pos:], '\n')
		var raw []byte
		if nl == -1 {
			raw = content[pos:]
			pos = len(content)
		} else {
			raw = content[pos : pos+nl+1]
			pos += nl + 1
		}

		// PHP while ($line = fgets(...)) stops on a final line that is exactly "0".
		if len(raw) == 1 && raw[0] == '0' {
			break
		}

		line := phpTrim(raw)
		switch {
		case len(line) == 0:
			savePOItem(catalog, &item, &fuzzy)
		case bytes.HasPrefix(line, []byte("#,")):
			if item.translatedKind != translatedUnset {
				savePOItem(catalog, &item, &fuzzy)
			}
			fuzzy = false
			for _, flag := range bytes.Split(line[2:], []byte(",")) {
				if bytes.Equal(phpTrim(flag), []byte("fuzzy")) {
					fuzzy = true
					break
				}
			}
		case bytes.HasPrefix(line, []byte("msgctxt \"")):
			if item.translatedKind != translatedUnset {
				savePOItem(catalog, &item, &fuzzy)
			}
			item.hasContext = true
			item.context = append([]byte(nil), cut(line, 9)...)
		case bytes.HasPrefix(line, []byte("msgid \"")):
			if item.hasIDs() {
				savePOItem(catalog, &item, &fuzzy)
			}
			item.hasSingular = true
			item.singular = append([]byte(nil), cut(line, 7)...)
			item.lastIDIsPlural = false
		case bytes.HasPrefix(line, []byte("msgstr \"")):
			item.translatedKind = translatedSingle
			item.single = append([]byte(nil), cut(line, 8)...)
			item.forms = nil
		case line[0] == '"':
			piece := cut(line, 1)
			switch item.translatedKind {
			case translatedSingle:
				item.single = append(item.single, piece...)
			case translatedForms:
				if len(item.forms) > 0 {
					last := &item.forms[len(item.forms)-1]
					last.text = append(last.text, piece...)
				}
			case translatedUnset:
				if item.hasIDs() {
					if item.lastIDIsPlural {
						item.hasPlural = true
						item.plural = append(item.plural, piece...)
					} else {
						item.hasSingular = true
						item.singular = append(item.singular, piece...)
					}
				} else {
					item.hasContext = true
					item.context = append(item.context, piece...)
				}
			}
		case bytes.HasPrefix(line, []byte("msgid_plural \"")):
			item.hasPlural = true
			item.plural = append([]byte(nil), cut(line, 14)...)
			item.lastIDIsPlural = true
		case bytes.HasPrefix(line, []byte("msgstr[")):
			size := bytes.IndexByte(line, ']')
			if size == -1 {
				size = len(line)
			}
			var index int64
			if len(line) > 7 && line[7] >= '0' && line[7] <= '9' {
				index = int64(line[7] - '0')
			}
			text := append([]byte(nil), cut(line, size+3)...)
			if item.translatedKind != translatedForms {
				item.translatedKind = translatedForms
				item.single = nil
				item.forms = nil
			}
			updated := false
			for i := range item.forms {
				if item.forms[i].index == index {
					item.forms[i].text = text
					updated = true
					break
				}
			}
			if !updated {
				item.forms = append(item.forms, poForm{index: index, text: text})
			}
		}
	}

	savePOItem(catalog, &item, &fuzzy)
	catalog.finishHeaders()
	return catalog
}

func savePOItem(catalog *Catalog, item *poItem, fuzzy *bool) {
	finished := *item
	*item = poItem{}
	if !*fuzzy {
		addPOMessage(catalog, finished)
	}
	*fuzzy = false
}

func addPOMessage(catalog *Catalog, item poItem) {
	singular := item.singular
	isHeader := len(singular) == 0

	// PHP !empty($singular): "" and "0" are both empty.
	if len(singular) == 0 || (len(singular) == 1 && singular[0] == '0') {
		if isHeader && item.translatedKind == translatedSingle {
			header := lossyUTF8(StripCSlashes(item.single))
			catalog.readHeaders(header)
		}
		return
	}

	unescapedSingular := StripCSlashes(singular)
	idBytes := append([]byte(nil), unescapedSingular...)
	if item.hasPlural {
		idBytes = append(idBytes, '|')
		idBytes = append(idBytes, StripCSlashes(item.plural)...)
	}

	formsMap := make(map[int64][]byte)
	var maxIdx int64
	switch item.translatedKind {
	case translatedUnset:
		// empty
	case translatedSingle:
		formsMap[0] = item.single
	case translatedForms:
		for _, f := range item.forms {
			formsMap[f.index] = f.text
			if f.index > maxIdx {
				maxIdx = f.index
			}
		}
	}
	if maxIdx < 0 {
		maxIdx = 0
	}

	// Symfony fills every missing index with "-", and an entry without msgstr becomes "-".
	for idx := int64(0); idx <= maxIdx; idx++ {
		if _, ok := formsMap[idx]; !ok {
			formsMap[idx] = []byte("-")
		}
	}

	keys := make([]int64, 0, len(formsMap))
	for k := range formsMap {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	ordered := make([][]byte, 0, len(keys))
	for _, k := range keys {
		ordered = append(ordered, formsMap[k])
	}

	joined := bytes.Join(ordered, []byte("|"))
	value := lossyUTF8(StripCSlashes(joined))
	id := lossyUTF8(idBytes)

	if item.hasPlural {
		pluralForms := make([]string, len(ordered))
		for i, form := range ordered {
			pluralForms[i] = lossyUTF8(StripCSlashes(form))
		}
		catalog.plurals[lossyUTF8(unescapedSingular)] = pluralForms
	}
	catalog.messages[id] = value
}

const (
	moLittleEndian uint32 = 0x950412de
	moBigEndian    uint32 = 0xde120495
)

// ParseMO parses a .mo file like Symfony's MoFileLoader. Returns (nil, false) for a broken file.
func ParseMO(data []byte) (*Catalog, bool) {
	if len(data) < 28 {
		return nil, false
	}

	magic := binary.LittleEndian.Uint32(data[0:4])
	var order binary.ByteOrder
	switch magic {
	case moLittleEndian:
		order = binary.LittleEndian
	case moBigEndian:
		order = binary.BigEndian
	default:
		return nil, false
	}

	readU32 := func(at int) (int, bool) {
		if at < 0 || at+4 > len(data) {
			return 0, false
		}
		return int(order.Uint32(data[at : at+4])), true
	}

	count, ok := readU32(8)
	if !ok {
		return nil, false
	}
	offsetIDs, ok := readU32(12)
	if !ok {
		return nil, false
	}
	offsetTranslated, ok := readU32(16)
	if !ok {
		return nil, false
	}

	catalog := newCatalog()
	// A hostile file can point many entries at the same long text.
	budget := 4*len(data) + 1<<16
	for i := 0; i < count; i++ {
		idLen, ok1 := readU32(offsetIDs + i*8)
		idOff, ok2 := readU32(offsetIDs + i*8 + 4)
		trLen, ok3 := readU32(offsetTranslated + i*8)
		trOff, ok4 := readU32(offsetTranslated + i*8 + 4)
		if !ok1 || !ok2 || !ok3 || !ok4 {
			return nil, false
		}
		if trLen < 1 {
			continue
		}
		if budget -= idLen + trLen; budget < 0 {
			return nil, false
		}
		if trOff < 0 || trOff+trLen > len(data) {
			return nil, false
		}
		translated := data[trOff : trOff+trLen]

		// Empty id holds the header; read it for Plural-Forms.
		if idLen < 1 {
			catalog.readHeaders(lossyUTF8(translated))
			continue
		}
		if idOff < 0 || idOff+idLen > len(data) {
			return nil, false
		}
		id := data[idOff : idOff+idLen]

		idParts := bytes.Split(id, []byte{0})
		singular := idParts[0]
		var hasPlural bool
		var plural []byte
		if len(idParts) > 1 {
			hasPlural = true
			plural = idParts[1]
		}

		forms := bytes.Split(translated, []byte{0})
		first := lossyUTF8(StripCSlashes(forms[0]))
		if len(forms) > 1 {
			catalog.messages[lossyUTF8(singular)] = first
			if hasPlural {
				joined := bytes.Join(forms, []byte("|"))
				catalog.messages[lossyUTF8(plural)] = lossyUTF8(StripCSlashes(joined))
				pluralForms := make([]string, len(forms))
				for idx, form := range forms {
					pluralForms[idx] = lossyUTF8(StripCSlashes(form))
				}
				catalog.plurals[lossyUTF8(singular)] = pluralForms
			}
		} else {
			catalog.messages[lossyUTF8(singular)] = first
		}
	}

	// PHP array_filter drops empty and "0" values.
	for k, v := range catalog.messages {
		if v == "" || v == "0" {
			delete(catalog.messages, k)
		}
	}
	catalog.finishHeaders()
	return catalog, true
}
