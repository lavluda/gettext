package gettext

import (
	"slices"
	"strings"
)

// File is the content of a PO, POT or MO file. All text is UTF-8, whatever
// the encoding of the file was.
type File struct {
	// Entries are in file order. The header, if there is one, is the entry
	// with an empty ID and no context.
	Entries []*Entry
}

// Entry is one message of a File.
type Entry struct {
	TranslatorComments []string // "# " lines
	ExtractedComments  []string // "#." lines
	References         []string // "#:" source locations, one per item
	Flags              []string // "#," and "#=" lines, such as "fuzzy" or "c-format"

	PreviousContext  *string // "#| msgctxt"
	PreviousID       *string // "#| msgid"
	PreviousIDPlural *string // "#| msgid_plural"

	// HasContext tells an empty msgctxt from a missing one.
	HasContext bool
	Context    string
	ID         string
	IDPlural   string // empty unless the entry has plural forms

	// Str holds the translation: one string, or one for each plural form.
	Str []string

	Obsolete bool   // "#~" entry
	Domain   string // set by a "domain" line, otherwise empty
	Line     int    // line of the msgid in a PO file, otherwise 0

	emptyPlural bool // read with plural forms and an empty msgid_plural
}

// IsPlural reports whether the entry has plural forms.
func (e *Entry) IsPlural() bool { return e.IDPlural != "" || len(e.Str) > 1 || e.emptyPlural }

// IsHeader reports whether the entry is the header of the file.
func (e *Entry) IsHeader() bool { return e.ID == "" && !e.HasContext && !e.Obsolete }

// IsFuzzy reports whether the translation is marked as needing review.
func (e *Entry) IsFuzzy() bool { return e.HasFlag("fuzzy") }

// HasFlag reports whether the entry has the flag.
func (e *Entry) HasFlag(flag string) bool { return slices.Contains(e.Flags, flag) }

// IsTranslated reports whether msgfmt would compile the translation: it is
// not empty, not fuzzy and not obsolete.
func (e *Entry) IsTranslated() bool {
	return !e.Obsolete && !e.IsFuzzy() && len(e.Str) > 0 && e.Str[0] != ""
}

// key is the lookup key of a message in an MO file.
func (e *Entry) key() string {
	if e.HasContext {
		return contextKey(e.Context, e.ID)
	}
	return e.ID
}

func contextKey(context, id string) string { return context + "\x04" + id }

// Entry returns the entry of a message, or nil. Obsolete entries are ignored.
func (f *File) Entry(id string) *Entry {
	for _, e := range f.Entries {
		if !e.Obsolete && !e.HasContext && e.ID == id {
			return e
		}
	}
	return nil
}

// ContextEntry returns the entry of a message with a context, or nil.
func (f *File) ContextEntry(context, id string) *Entry {
	for _, e := range f.Entries {
		if !e.Obsolete && e.HasContext && e.Context == context && e.ID == id {
			return e
		}
	}
	return nil
}

func (f *File) headerText() string {
	if e := f.Entry(""); e != nil && len(e.Str) > 0 {
		return e.Str[0]
	}
	return ""
}

// Header returns a field of the header, such as "Language" or "Plural-Forms",
// or "" when it is missing. Field names are not case sensitive.
func (f *File) Header(name string) string {
	return headerField(f.headerText(), name)
}

// SetHeader sets a field of the header, adding the header entry if needed.
func (f *File) SetHeader(name, value string) {
	header := f.Entry("")
	if header == nil {
		header = &Entry{Str: []string{""}}
		f.Entries = slices.Insert(f.Entries, 0, header)
	}
	if len(header.Str) == 0 {
		header.Str = []string{""}
	}
	line := name + ": " + value + "\n"
	lines := strings.SplitAfter(header.Str[0], "\n")
	for i, old := range lines {
		if field, _, ok := strings.Cut(old, ":"); ok && strings.EqualFold(field, name) {
			lines[i] = line
			header.Str[0] = strings.Join(lines, "")
			return
		}
	}
	if text := header.Str[0]; text != "" && !strings.HasSuffix(text, "\n") {
		header.Str[0] += "\n"
	}
	header.Str[0] += line
}

func headerField(header, name string) string {
	for _, line := range strings.Split(header, "\n") {
		if field, value, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(field), name) {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
