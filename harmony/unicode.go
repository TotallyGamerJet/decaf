// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package harmony

import (
	"unicode/utf16"

	"github.com/TotallyGamerJet/decaf"
)

// A charRecord holds the properties of a code point, from ICU4J's data
// (tables.go): props packs the bits below, numeric is its numeric value
// as Character.getNumericValue gives it, and lower, upper and title are
// its simple case mappings as deltas from the code point.
type charRecord struct {
	props                   uint32
	numeric, low, up, title int32
}

// The bits of charRecord.props. The low 5 bits are the general category
// as Character.getType gives it, the next 5 the directionality plus one,
// and bits 20 to 25 the digit value (radix 36) plus one. Bits 26
// and 27 are the Lowercase and Uppercase properties, which only
// Character.isLowerCase and isUpperCase read.
const (
	propType          = 0x1f
	propDirShift      = 5
	propMirrored      = 1 << 10
	propWhitespace    = 1 << 11
	propIgnorable     = 1 << 12
	propIDStart       = 1 << 13
	propIDPart        = 1 << 14
	propCased         = 1 << 15
	propCaseIgnorable = 1 << 16
	propSoftDotted    = 1 << 17
	propCCC0          = 1 << 18 // combining class 0
	propCCC230        = 1 << 19 // combining class 230 (above)
	propDigitShift    = 20
)

// unassigned is the record of code points outside Unicode's range.
var unassigned = charRecord{numeric: -1}

// charProps returns the record of a code point.
func charProps(cp int32) *charRecord {
	if cp < 0 || cp > 0x10ffff {
		return &unassigned
	}
	// The last run starting at or before cp.
	lo, hi := 0, len(charStarts)
	for hi-lo > 1 {
		m := int(uint(lo+hi) >> 1)
		if charStarts[m] <= cp {
			lo = m
		} else {
			hi = m
		}
	}
	return &charRecords[charRecs[lo]]
}

// registerUnicode provides the natives of java.lang.Character and of
// String's case mapping.
func (l *library) registerUnicode(reg func(class, name, desc string, fn decaf.NativeFunc)) {
	const char = "java/lang/Character"
	// The Java side reads the property bits: see Character.props.
	reg(char, "props", "(I)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		return decaf.Int(int32(charProps(a[0].Int()).props)), nil
	})
	reg(char, "numeric", "(I)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		return decaf.Int(charProps(a[0].Int()).numeric), nil
	})
	mapping := func(f func(*charRecord) int32) decaf.NativeFunc {
		return func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
			cp := a[0].Int()
			return decaf.Int(cp + f(charProps(cp))), nil
		}
	}
	reg(char, "lower", "(I)I", mapping(func(r *charRecord) int32 { return r.low }))
	reg(char, "upper", "(I)I", mapping(func(r *charRecord) int32 { return r.up }))
	reg(char, "title", "(I)I", mapping(func(r *charRecord) int32 { return r.title }))

	// String.caseMap(char[] value, int offset, int count, String language,
	// boolean upper) returns the mapped chars, or null if none change.
	reg("java/lang/String", "caseMap", "([CIILjava/lang/String;Z)[C", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		arr := a[0].Ref()
		if arr == nil {
			return decaf.Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		chars := arr.Chars()
		off, n := int(a[1].Int()), int(a[2].Int())
		if off < 0 || n < 0 || off > len(chars) || n > len(chars)-off {
			return decaf.Value{}, t.Throw("java/lang/StringIndexOutOfBoundsException", "")
		}
		out := caseMap(chars[off:off+n], t.VM().GoString(a[3].Ref()), a[4].Bool())
		if out == nil {
			return decaf.Value{}, nil
		}
		c, err := t.LoadClass("[C")
		if err != nil {
			return decaf.Value{}, err
		}
		res, err := t.NewArray(c.Elem(), len(out))
		if err != nil {
			return decaf.Value{}, err
		}
		copy(res.Chars(), out)
		return decaf.Ref(res), nil
	})
}

// caseMap maps the UTF-16 string s to upper or lower case for language
// lang, with the full mappings of Unicode's SpecialCasing (the language-
// specific ones for Turkish, Azeri and Lithuanian, and final sigma), as
// ICU4J's UCharacter.toUpperCase and toLowerCase do. It returns nil if
// nothing changes.
func caseMap(s []uint16, lang string, upper bool) []uint16 {
	special := lang == "tr" || lang == "az" || lang == "lt"
	ascii := true
	for _, c := range s {
		if c >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii && !special {
		var out []uint16
		for i, c := range s {
			d := c
			if upper && 'a' <= c && c <= 'z' {
				d = c - 'a' + 'A'
			} else if !upper && 'A' <= c && c <= 'Z' {
				d = c - 'A' + 'a'
			}
			if d != c && out == nil {
				out = make([]uint16, len(s))
				copy(out, s[:i])
			}
			if out != nil {
				out[i] = d
			}
		}
		return out
	}
	cps := utf16.Decode(s)
	out := make([]uint16, 0, len(s))
	for i, c := range cps {
		out = appendMapped(out, cps, i, c, lang, upper)
	}
	if len(out) == len(s) {
		same := true
		for i := range out {
			if out[i] != s[i] {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}
	return out
}

// appendMapped appends the case mapping of c, which is cps[i], to out.
func appendMapped(out []uint16, cps []rune, i int, c rune, lang string, upper bool) []uint16 {
	turkic := lang == "tr" || lang == "az"
	if upper {
		switch {
		case turkic && c == 'i':
			return append(out, 0x130)
		case lang == "lt" && c == 0x307 && afterSoftDotted(cps, i):
			return out
		}
		if m, ok := fullUpper[c]; ok {
			return appendRunes(out, m)
		}
		return utf16.AppendRune(out, c+charProps(c).up)
	}
	switch {
	case turkic && c == 0x130:
		return append(out, 'i')
	case turkic && c == 0x307 && afterI(cps, i):
		return out
	case turkic && c == 'I' && !beforeDot(cps, i):
		return append(out, 0x131)
	case c == 0x3a3 && finalSigma(cps, i):
		return append(out, 0x3c2)
	case lang == "lt":
		switch c {
		case 'I', 'J', 0x12e:
			if moreAbove(cps, i) {
				return append(out, uint16(c+charProps(c).low), 0x307)
			}
		case 0xcc:
			return append(out, 'i', 0x307, 0x300)
		case 0xcd:
			return append(out, 'i', 0x307, 0x301)
		case 0x128:
			return append(out, 'i', 0x307, 0x303)
		}
	}
	if m, ok := fullLower[c]; ok {
		return appendRunes(out, m)
	}
	return utf16.AppendRune(out, c+charProps(c).low)
}

func appendRunes(out []uint16, rs []rune) []uint16 {
	for _, r := range rs {
		out = utf16.AppendRune(out, r)
	}
	return out
}

// finalSigma reports whether cps[i] is preceded by a cased letter and not
// followed by one, skipping case-ignorable characters (Final_Sigma).
func finalSigma(cps []rune, i int) bool {
	cased := func(j int) (bool, bool) { // cased, decided
		p := charProps(cps[j]).props
		if p&propCaseIgnorable != 0 {
			return false, false
		}
		return p&propCased != 0, true
	}
	before := false
	for j := i - 1; j >= 0; j-- {
		if c, ok := cased(j); ok {
			before = c
			break
		}
	}
	if !before {
		return false
	}
	for j := i + 1; j < len(cps); j++ {
		if c, ok := cased(j); ok {
			return !c
		}
	}
	return true
}

// afterSoftDotted reports whether a soft-dotted character precedes cps[i]
// with no character of combining class 0 or 230 in between.
func afterSoftDotted(cps []rune, i int) bool {
	for j := i - 1; j >= 0; j-- {
		p := charProps(cps[j]).props
		if p&propSoftDotted != 0 {
			return true
		}
		if p&(propCCC0|propCCC230) != 0 {
			return false
		}
	}
	return false
}

// moreAbove reports whether a character of combining class 230 follows
// cps[i] with no character of class 0 in between.
func moreAbove(cps []rune, i int) bool {
	for j := i + 1; j < len(cps); j++ {
		p := charProps(cps[j]).props
		if p&propCCC230 != 0 {
			return true
		}
		if p&propCCC0 != 0 {
			return false
		}
	}
	return false
}

// beforeDot reports whether U+0307 follows cps[i] with no character of
// combining class 0 or 230 in between.
func beforeDot(cps []rune, i int) bool {
	for j := i + 1; j < len(cps); j++ {
		if cps[j] == 0x307 {
			return true
		}
		if charProps(cps[j]).props&(propCCC0|propCCC230) != 0 {
			return false
		}
	}
	return false
}

// afterI reports whether an I precedes cps[i] with no character of
// combining class 0 or 230 in between.
func afterI(cps []rune, i int) bool {
	for j := i - 1; j >= 0; j-- {
		if cps[j] == 'I' {
			return true
		}
		if charProps(cps[j]).props&(propCCC0|propCCC230) != 0 {
			return false
		}
	}
	return false
}
