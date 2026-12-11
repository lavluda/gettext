// Package linebreak finds the places where a line may break and measures the
// width of text, as the GNU gettext tools do: the Unicode Line Breaking
// Algorithm (UAX #14, version 17.0), with the habits of GNU libunistring.
package linebreak

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// properties is a line breaking class in the low bits and flags above them.
type properties uint16

const (
	classMask          properties = 0x3F
	eastAsian          properties = 1 << 6
	initialQuote       properties = 1 << 7
	finalQuote         properties = 1 << 8
	reservedPictograph properties = 1 << 9
	zeroWidth          properties = 1 << 10
	wide               properties = 1 << 11
)

func lookup(r rune) properties {
	low, high := 0, len(table)
	for high-low > 1 {
		if mid := (low + high) / 2; table[mid].lo <= r {
			low = mid
		} else {
			high = mid
		}
	}
	return table[low].value
}

// Width is the number of columns of s in a terminal.
func Width(s string) int {
	width := 0
	for _, r := range s {
		switch p := lookup(r); {
		case p&zeroWidth != 0:
		case p&wide != 0:
			width += 2
		default:
			width++
		}
	}
	return width
}

// unit is a character together with the combining marks that follow it.
type unit struct {
	offset int
	char   rune
	class  properties
	flags  properties
	joiner bool // the last character is a zero width joiner
}

// Opportunities returns the byte offsets inside s before which a line may
// break, in ascending order. The start and the end of s are not included.
func Opportunities(s string) []int {
	offsets := opportunities(s, true)
	// GNU does not leave a line of nothing but spaces.
	for len(offsets) > 0 && strings.TrimLeft(s[:offsets[0]], " ") == "" {
		offsets = offsets[1:]
	}
	return offsets
}

// opportunities applies the standard, or with gnu the standard as changed by
// GNU libunistring.
func opportunities(s string, gnu bool) []int {
	units := split(s, gnu)
	var offsets []int
	regional := 0 // regional indicators that end at the previous unit
	base := 0     // the last unit before i that is not a space, or the first one
	for i := 1; i < len(units); i++ {
		if units[i-1].class != clsSP {
			base = i - 1
		}
		if units[i-1].class == clsRI {
			regional++
		} else {
			regional = 0
		}
		if mayBreak(units, i, base, regional, gnu) {
			offsets = append(offsets, units[i].offset)
		}
	}
	return offsets
}

// split applies the rules LB9 and LB10 to the characters of s.
func split(s string, gnu bool) []unit {
	units := make([]unit, 0, len(s))
	for offset := 0; offset < len(s); {
		r, size := utf8.DecodeRuneInString(s[offset:])
		p := lookup(r)
		class := p & classMask
		if gnu {
			switch r {
			case 0x00B7: // middle dot
				class = clsIS
			case 0x2012, 0x2013: // figure dash, en dash
				class = clsBA
			}
		}
		if class == clsCM || class == clsZWJ {
			if n := len(units); n > 0 && !is(units[n-1].class, clsBK, clsCR, clsLF, clsNL, clsSP, clsZW) {
				units[n-1].joiner = class == clsZWJ
				offset += size
				continue
			}
			units = append(units, unit{offset: offset, char: r, class: clsAL, joiner: class == clsZWJ})
		} else {
			units = append(units, unit{offset: offset, char: r, class: class, flags: p &^ classMask})
		}
		offset += size
	}
	return units
}

func is(class properties, classes ...properties) bool {
	return slices.Contains(classes, class)
}

// mayBreak applies the rules, in order, to the position before units[i].
func mayBreak(units []unit, i, base, regional int, gnu bool) bool {
	prev, cur := units[i-1], units[i]
	a, b := prev.class, cur.class

	// class returns the class of a unit; ok is false outside the text.
	class := func(j int) (properties, bool) {
		if j < 0 || j >= len(units) {
			return 0, false
		}
		return units[j].class, true
	}
	has := func(j int, classes ...properties) bool {
		c, ok := class(j)
		return ok && is(c, classes...)
	}
	east := func(j int) bool { return j >= 0 && j < len(units) && units[j].flags&eastAsian != 0 }
	before := units[base].class

	switch {
	case a == clsBK: // LB4
		return true
	case a == clsCR && b == clsLF: // LB5
		return false
	case is(a, clsCR, clsLF, clsNL):
		return true
	case is(b, clsBK, clsCR, clsLF, clsNL, clsSP, clsZW): // LB6, LB7
		return false
	case before == clsZW: // LB8
		return true
	case prev.joiner: // LB8a
		return false
	case a == clsWJ || b == clsWJ || a == clsGL: // LB11, LB12
		return false
	case b == clsGL && !is(a, clsSP, clsBA, clsHY, clsHH), // LB12a
		b == clsGL && gnu && a == clsBA && prev.char != 0x00AD:
		return false
	case is(b, clsCL, clsCP, clsEX, clsSY): // LB13
		return false
	case before == clsOP: // LB14
		return false
	case units[base].flags&initialQuote != 0 && (base == 0 ||
		has(base-1, clsBK, clsCR, clsLF, clsNL, clsOP, clsQU, clsGL, clsSP, clsZW)): // LB15a
		return false
	case cur.flags&finalQuote != 0 && (i+1 == len(units) ||
		has(i+1, clsSP, clsGL, clsWJ, clsCL, clsQU, clsCP, clsEX, clsIS, clsSY, clsBK, clsCR, clsLF, clsNL, clsZW)): // LB15b
		return false
	case a == clsSP && b == clsIS && has(i+1, clsNU): // LB15c
		return true
	case b == clsIS: // LB15d
		return false
	case is(before, clsCL, clsCP) && b == clsNS: // LB16
		return false
	case before == clsB2 && b == clsB2: // LB17
		return false
	case a == clsSP: // LB18
		return true
	case b == clsQU && cur.flags&initialQuote == 0: // LB19
		return false
	case a == clsQU && prev.flags&finalQuote == 0:
		return false
	case b == clsQU && (!east(i-1) || !east(i+1)): // LB19a
		return false
	case a == clsQU && (!east(i) || !east(i-2)):
		return false
	case a == clsCB || b == clsCB: // LB20
		return true
	case (is(a, clsHY, clsHH) || gnu && prev.char == 0x00AD) && is(b, clsAL, clsHL) && (i == 1 ||
		has(i-2, clsBK, clsCR, clsLF, clsNL, clsSP, clsZW, clsCB, clsGL)): // LB20a
		return false
	case is(b, clsBA, clsHH, clsHY, clsNS) || a == clsBB: // LB21
		return false
	case (is(a, clsHY, clsHH) || gnu && prev.char == 0x00AD) && b != clsHL && has(i-2, clsHL): // LB21a
		return false
	case a == clsSY && b == clsHL: // LB21b
		return false
	case b == clsIN: // LB22
		return false
	case is(a, clsAL, clsHL) && b == clsNU, a == clsNU && is(b, clsAL, clsHL): // LB23
		return false
	case a == clsPR && is(b, clsID, clsEB, clsEM), is(a, clsID, clsEB, clsEM) && b == clsPO: // LB23a
		return false
	case is(a, clsPR, clsPO) && is(b, clsAL, clsHL), is(a, clsAL, clsHL) && is(b, clsPR, clsPO): // LB24
		return false
	case is(b, clsPO, clsPR) && endsNumber(units, i, true): // LB25
		return false
	case is(a, clsPO, clsPR) && b == clsOP && (has(i+1, clsNU) || has(i+1, clsIS) && has(i+2, clsNU)):
		return false
	case b == clsNU && (is(a, clsPO, clsPR, clsHY, clsIS) || endsNumber(units, i, false)):
		return false
	case a == clsJL && is(b, clsJL, clsJV, clsH2, clsH3), // LB26
		is(a, clsJV, clsH2) && is(b, clsJV, clsJT),
		is(a, clsJT, clsH3) && b == clsJT:
		return false
	case is(a, clsJL, clsJV, clsJT, clsH2, clsH3) && b == clsPO, // LB27
		a == clsPR && is(b, clsJL, clsJV, clsJT, clsH2, clsH3):
		return false
	case is(a, clsAL, clsHL) && is(b, clsAL, clsHL): // LB28
		return false
	case gnu && a == clsIS && cur.char == '<':
		return true
	case brahmic(units, i): // LB28a
		return false
	case a == clsIS && is(b, clsAL, clsHL): // LB29
		return false
	case is(a, clsAL, clsHL, clsNU) && b == clsOP && !east(i), // LB30
		a == clsCP && !east(i-1) && is(b, clsAL, clsHL, clsNU):
		return false
	case a == clsRI && b == clsRI && regional%2 == 1: // LB30a
		return false
	case b == clsEM && (a == clsEB || prev.flags&reservedPictograph != 0): // LB30b
		return false
	}
	return true // LB31
}

// endsNumber reports whether a number, NU (SY|IS)*, ends before units[i]; with
// closing it may be followed by one closing punctuation.
func endsNumber(units []unit, i int, closing bool) bool {
	j := i - 1
	if closing && is(units[j].class, clsCL, clsCP) {
		j--
	}
	for j >= 0 && is(units[j].class, clsSY, clsIS) {
		j--
	}
	return j >= 0 && units[j].class == clsNU
}

// brahmic reports whether units[i] belongs to the orthographic syllable before it.
func brahmic(units []unit, i int) bool {
	const dottedCircle = '◌'
	letter := func(j int) bool {
		return j >= 0 && j < len(units) && (is(units[j].class, clsAK, clsAS) || units[j].char == dottedCircle)
	}
	a, b := units[i-1].class, units[i].class
	switch {
	case a == clsAP && letter(i):
		return true
	case letter(i-1) && (b == clsVF || b == clsVI):
		return true
	case a == clsVI && letter(i-2) && (b == clsAK || units[i].char == dottedCircle):
		return true
	}
	return letter(i-1) && letter(i) && i+1 < len(units) && units[i+1].class == clsVF
}
