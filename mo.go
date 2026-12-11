package gettext

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

const moMagic = 0x950412de

var errMO = errors.New("gettext: broken MO file")

// ParseMO reads a compiled catalog: both byte orders and the revisions 0.0,
// 0.1 and 1.x. Strings that depend on the C platform are returned in their
// portable form, such as "%<PRIu64>", like msgunfmt does.
func ParseMO(data []byte) (*File, error) {
	if len(data) < 28 {
		return nil, errMO
	}
	var order binary.ByteOrder = binary.LittleEndian
	switch {
	case order.Uint32(data) == moMagic:
	case binary.BigEndian.Uint32(data) == moMagic:
		order = binary.BigEndian
	default:
		return nil, errors.New("gettext: not an MO file")
	}
	r := &moReader{data: string(data), raw: data, order: order, budget: 4*len(data) + 1<<16}

	revision := r.word(4)
	if major := revision >> 16; major > 1 {
		return nil, fmt.Errorf("gettext: unsupported MO revision %d", major)
	}
	count, originals, translations := r.word(8), r.word(12), r.word(16)
	if r.err != nil || count > uint32(len(data)/16) {
		return nil, errMO
	}
	type message struct{ id, str string }
	messages := make([]message, 0, count)
	for i := range count {
		messages = append(messages, message{
			r.str(uint64(originals) + 8*uint64(i)),
			r.str(uint64(translations) + 8*uint64(i)),
		})
	}
	if revision&0xffff >= 1 {
		segments, segmentTable := r.word(28), r.word(32)
		n, originals, translations := r.word(36), r.word(40), r.word(44)
		if r.err != nil || n > uint32(len(data)/8) || segments > uint32(len(data)/8) {
			return nil, errMO
		}
		names := make([]string, 0, segments)
		for i := range segments {
			names = append(names, strings.TrimRight(r.str(uint64(segmentTable)+8*uint64(i)), "\x00"))
		}
		for i := range n {
			messages = append(messages, message{
				r.systemString(r.word(uint64(originals)+4*uint64(i)), names),
				r.systemString(r.word(uint64(translations)+4*uint64(i)), names),
			})
		}
	}
	if r.err != nil {
		return nil, r.err
	}

	charset := ""
	for _, m := range messages {
		if m.id == "" {
			charset = headerCharset(m.str)
			break
		}
	}
	enc, err := charsetEncoding(charset)
	if err != nil {
		return nil, err
	}

	file := &File{Entries: make([]*Entry, 0, len(messages))}
	for _, m := range messages {
		if enc != nil {
			decoder := enc.NewDecoder()
			if m.id, err = decoder.String(m.id); err == nil {
				m.str, err = decoder.String(m.str)
			}
			if err != nil {
				return nil, fmt.Errorf("gettext: converting from %s: %w", charset, err)
			}
		}
		e := &Entry{}
		id, plural, isPlural := strings.Cut(m.id, "\x00")
		if context, rest, ok := strings.Cut(id, "\x04"); ok {
			e.HasContext, e.Context, id = true, context, rest
		}
		e.ID, e.IDPlural, e.emptyPlural = id, plural, isPlural && plural == ""
		if isPlural {
			e.Str = strings.Split(m.str, "\x00")
		} else {
			str, _, _ := strings.Cut(m.str, "\x00")
			e.Str = []string{str}
		}
		if e.IsHeader() {
			e.Str[0] = textHeader(e.Str[0])
		}
		file.Entries = append(file.Entries, e)
	}
	return file, nil
}

type moReader struct {
	data   string
	raw    []byte
	order  binary.ByteOrder
	budget int // limits the memory a hostile file can claim
	err    error
}

func (r *moReader) word(at uint64) uint32 {
	if at+4 > uint64(len(r.raw)) {
		r.err = errMO
		return 0
	}
	return r.order.Uint32(r.raw[at:])
}

// spend takes n from the budget and reports whether there was enough.
func (r *moReader) spend(n int) bool {
	if n > r.budget {
		r.err = errMO
		return false
	}
	r.budget -= n
	return true
}

func (r *moReader) bytes(offset, length uint64) string {
	if offset+length > uint64(len(r.data)) || length > uint64(len(r.data)) || !r.spend(int(length)) {
		r.err = errMO
		return ""
	}
	return r.data[offset : offset+length]
}

// str reads the string of a (length, offset) descriptor.
func (r *moReader) str(at uint64) string {
	length, offset := r.word(at), r.word(at+4)
	return r.bytes(uint64(offset), uint64(length))
}

// systemString joins the static parts of a platform dependent string with the
// names of its segments.
func (r *moReader) systemString(at uint32, names []string) string {
	var out strings.Builder
	offset := uint64(r.word(uint64(at)))
	for pair := uint64(at) + 4; r.err == nil; pair += 8 {
		r.spend(8)
		size, ref := r.word(pair), r.word(pair+4)
		out.WriteString(r.bytes(offset, uint64(size)))
		offset += uint64(size)
		if ref == 0xffffffff {
			break
		}
		if int64(ref) >= int64(len(names)) {
			r.err = errMO
			break
		}
		name := names[ref]
		if !r.spend(len(name)) {
			break
		}
		if name == "I" {
			out.WriteString(name)
		} else {
			out.WriteString("<" + name + ">")
		}
	}
	return strings.TrimSuffix(out.String(), "\x00")
}

// WriteMO compiles the file as msgfmt does, in little endian order with a hash
// table. Fuzzy, untranslated and obsolete entries are left out. It fails where
// msgfmt fails on newlines, and for C platform macros such as "%<PRIu64>",
// which only msgfmt can compile.
func (f *File) WriteMO(w io.Writer) error {
	type message struct{ key, id, str string }
	var messages []message
	domain, hasDomain := "", false
	for _, e := range f.Entries {
		if e.Obsolete || len(e.Str) == 0 || e.Str[0] == "" || e.IsFuzzy() && !e.IsHeader() {
			continue
		}
		if hasDomain && e.Domain != domain {
			return errors.New("gettext: the file has several domains; compile one at a time")
		}
		domain, hasDomain = e.Domain, true

		if strings.ContainsRune(e.Context+e.ID+e.IDPlural+strings.Join(e.Str, ""), 0) {
			return &ParseError{e.Line, "a message cannot contain a zero byte"}
		}

		m := message{key: e.key(), id: e.key(), str: strings.Join(e.Str, "\x00")}
		if e.IsPlural() {
			m.id += "\x00" + e.IDPlural
		}
		if e.IsHeader() {
			m.str = compiledHeader(e.Str[0])
		} else {
			if err := checkNewlines(e); err != nil {
				return err
			}
			if strings.Contains(m.id, "%<PRI") {
				return &ParseError{e.Line, "C platform macros need msgfmt"}
			}
		}
		messages = append(messages, m)
	}
	slices.SortFunc(messages, func(a, b message) int { return strings.Compare(a.key, b.key) })
	for i := 1; i < len(messages); i++ {
		if messages[i].key == messages[i-1].key {
			return fmt.Errorf("gettext: duplicate message %q", messages[i].key)
		}
	}

	n := len(messages)
	hashSize := max(nextPrime(n*4/3), 3)
	originals := 28
	translations := originals + 8*n
	hashTable := translations + 8*n
	offset := hashTable + 4*hashSize

	le := binary.LittleEndian
	out := make([]byte, 0, offset)
	for _, v := range []uint32{moMagic, 0, uint32(n), uint32(originals), uint32(translations), uint32(hashSize), uint32(hashTable)} {
		out = le.AppendUint32(out, v)
	}
	var data []byte
	for _, part := range []func(message) string{
		func(m message) string { return m.id },
		func(m message) string { return m.str },
	} {
		for _, m := range messages {
			s := part(m)
			out = le.AppendUint32(out, uint32(len(s)))
			out = le.AppendUint32(out, uint32(offset+len(data)))
			data = append(append(data, s...), 0)
		}
	}

	table := make([]uint32, hashSize)
	for i, m := range messages {
		hash := hashString(m.key)
		slot := hash % uint32(hashSize)
		step := 1 + hash%uint32(hashSize-2)
		for table[slot] != 0 {
			if slot >= uint32(hashSize)-step {
				slot -= uint32(hashSize) - step
			} else {
				slot += step
			}
		}
		table[slot] = uint32(i + 1)
	}
	for _, v := range table {
		out = le.AppendUint32(out, v)
	}
	_, err := w.Write(append(out, data...))
	return err
}

// compiledHeader is the header as msgfmt stores it.
func compiledHeader(header string) string {
	lines := strings.SplitAfter(utf8Header(header), "\n")
	lines = slices.DeleteFunc(lines, func(line string) bool { return strings.HasPrefix(line, "POT-Creation-Date:") })
	return strings.Join(lines, "")
}

// hashString is the hash function of the MO hash table (P. J. Weinberger).
func hashString(s string) uint32 {
	var h uint32
	for i := 0; i < len(s); i++ {
		h = h<<4 + uint32(s[i])
		if g := h & 0xf0000000; g != 0 {
			h ^= g >> 24
			h ^= g
		}
	}
	return h
}

func nextPrime(n int) int {
	for n |= 1; ; n += 2 {
		prime := true
		for d := 3; d*d <= n; d += 2 {
			if n%d == 0 {
				prime = false
				break
			}
		}
		if prime {
			return n
		}
	}
}
