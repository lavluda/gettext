package gettext

import (
	"bufio"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/lavluda/gettext/internal/linebreak"
)

// pageWidth is the line width of the GNU tools.
const pageWidth = 79

// WritePO writes the file in the layout of the GNU gettext tools (msgcat):
// the same line wrapping, comment order and escapes, in UTF-8. Obsolete
// entries go to the end.
func (f *File) WritePO(w io.Writer) error {
	out := bufio.NewWriter(w)
	domain := ""
	first := true
	for _, obsolete := range []bool{false, true} {
		for _, e := range f.Entries {
			if e.Obsolete != obsolete {
				continue
			}
			if !first {
				out.WriteByte('\n')
			}
			first = false
			if e.Domain != domain {
				domain = e.Domain
				writeString(out, "", "domain", domain, false)
				out.WriteByte('\n')
			}
			writeEntry(out, e)
		}
	}
	return out.Flush()
}

func writeEntry(out *bufio.Writer, e *Entry) {
	writeComments(out, "#", e.TranslatorComments)
	writeComments(out, "#.", e.ExtractedComments)
	writeReferences(out, e.References)
	if len(e.Flags) > 0 {
		flags := slices.Clone(e.Flags)
		slices.SortStableFunc(flags, func(a, b string) int { return flagRank(a) - flagRank(b) })
		out.WriteString("#, " + strings.Join(flags, ", ") + "\n")
	}

	wrap := !e.HasFlag("no-wrap")
	prefix, previous := "", "#| "
	if e.Obsolete {
		prefix, previous = "#~ ", "#~| "
	}
	if e.PreviousContext != nil {
		writeString(out, previous, "msgctxt", *e.PreviousContext, wrap)
	}
	if e.PreviousID != nil {
		writeString(out, previous, "msgid", *e.PreviousID, wrap)
	}
	if e.PreviousIDPlural != nil {
		writeString(out, previous, "msgid_plural", *e.PreviousIDPlural, wrap)
	}
	if e.HasContext {
		writeString(out, prefix, "msgctxt", e.Context, wrap)
	}
	writeString(out, prefix, "msgid", e.ID, wrap)
	if e.IsPlural() {
		writeString(out, prefix, "msgid_plural", e.IDPlural, wrap)
		forms := e.Str
		if len(forms) == 0 {
			forms = []string{"", ""}
		}
		for i, form := range forms {
			writeString(out, prefix, "msgstr["+strconv.Itoa(i)+"]", form, wrap)
		}
		return
	}
	translation := ""
	if len(e.Str) > 0 {
		translation = e.Str[0]
	}
	if e.IsHeader() {
		translation = textHeader(translation)
	}
	writeString(out, prefix, "msgstr", translation, wrap)
}

func flagRank(flag string) int {
	switch {
	case flag == "fuzzy":
		return 0
	case strings.HasSuffix(flag, "-format"):
		return 1
	case strings.HasPrefix(flag, "range:"):
		return 2
	case flag == "wrap" || flag == "no-wrap":
		return 3
	}
	return 4
}

func writeComments(out *bufio.Writer, marker string, comments []string) {
	for _, comment := range comments {
		for _, line := range strings.Split(comment, "\n") {
			out.WriteString(marker)
			if line != "" {
				out.WriteByte(' ')
				out.WriteString(line)
			}
			out.WriteByte('\n')
		}
	}
}

func writeReferences(out *bufio.Writer, references []string) {
	column := 0
	for _, reference := range references {
		width := linebreak.Width(reference) + 1
		if column > 0 && column+width > pageWidth {
			out.WriteByte('\n')
			column = 0
		}
		if column == 0 {
			out.WriteString("#:")
			column = 2
		}
		out.WriteString(" " + reference)
		column += width
	}
	if column > 0 {
		out.WriteByte('\n')
	}
}

// writeString writes a keyword and its string, split after every newline and
// wrapped at the page width.
func writeString(out *bufio.Writer, prefix, keyword, value string, wrap bool) {
	var portions []string
	for _, portion := range strings.SplitAfter(value, "\n") {
		if portion != "" {
			portions = append(portions, escape(portion))
		}
	}
	if len(portions) == 0 {
		portions = []string{""}
	}
	head := prefix + keyword + " "
	// A string stays on the line of its keyword if it fits there, or if there
	// is no place to break it.
	if len(portions) == 1 && (!wrap || len(head)+linebreak.Width(portions[0])+2 <= pageWidth ||
		len(breaks(portions[0])) == 0) {
		out.WriteString(head + `"` + portions[0] + "\"\n")
		return
	}
	out.WriteString(head + "\"\"\n")
	width := pageWidth - len(prefix) - 2
	for _, portion := range portions {
		lines := []string{portion}
		if wrap {
			lines = wrapLine(portion, width)
		}
		for _, line := range lines {
			out.WriteString(prefix + `"` + line + "\"\n")
		}
	}
}

func escape(s string) string {
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '\n':
			out.WriteString(`\n`)
		case '\t':
			out.WriteString(`\t`)
		case '\b':
			out.WriteString(`\b`)
		case '\r':
			out.WriteString(`\r`)
		case '\f':
			out.WriteString(`\f`)
		case '\v':
			out.WriteString(`\v`)
		case '\a':
			out.WriteString(`\a`)
		case '"':
			out.WriteString(`\"`)
		case '\\':
			out.WriteString(`\\`)
		default:
			out.WriteByte(c)
		}
	}
	return out.String()
}

// breaks returns the offsets at which an escaped string may be wrapped: the
// line break opportunities of Unicode (UAX #14), but never inside an escape
// sequence and never before a final "\n".
func breaks(escaped string) []int {
	// inside[i] is true when a break at offset i would split an escape.
	inside := make([]bool, len(escaped)+1)
	for i := 0; i < len(escaped); i++ {
		if escaped[i] == '\\' && i+1 < len(escaped) {
			inside[i+1] = true
			i++
		}
	}
	return slices.DeleteFunc(linebreak.Opportunities(escaped), func(i int) bool {
		return inside[i] || escaped[i:] == `\n`
	})
}

func wrapLine(escaped string, width int) []string {
	var lines []string
	// The line starts at start; used is its width up to the offset taken.
	start, taken, used := 0, 0, 0
	for _, end := range append(breaks(escaped), len(escaped)) {
		w := linebreak.Width(escaped[taken:end])
		if taken > start && used+w > width {
			lines = append(lines, escaped[start:taken])
			start, used = taken, 0
		}
		taken, used = end, used+w
	}
	return append(lines, escaped[start:])
}
