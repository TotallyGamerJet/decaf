// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"errors"
	"unicode/utf16"
	"unicode/utf8"
)

// Class files store strings in modified UTF-8 (JVMS §4.4.7). It differs from
// UTF-8 in two ways: the character U+0000 is written as the two bytes C0 80,
// and characters outside the Basic Multilingual Plane are written as a pair
// of three-byte surrogates instead of one four-byte sequence.
//
// This package keeps such strings as ordinary Go strings. A surrogate pair is
// turned into the character it stands for, and a lone surrogate, which a Java
// string may hold but UTF-8 cannot, is kept as its three-byte encoding (often
// called WTF-8). Decoding and then encoding a string gives back the same bytes.

var errMUTF8 = errors.New("invalid modified UTF-8")

// decodeMUTF8 decodes modified UTF-8 into a Go string.
func decodeMUTF8(b []byte) (string, error) {
	// Most strings in a class file are ASCII and come out the same.
	ascii := true
	for _, c := range b {
		if c == 0 || c >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return string(b), nil
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); {
		c, n, err := mutf8Char(b[i:])
		if err != nil {
			return "", err
		}
		i += n
		if utf16.IsSurrogate(rune(c)) && c < 0xdc00 && i < len(b) {
			// A high surrogate followed by a low one is a single character.
			if c2, n2, err := mutf8Char(b[i:]); err == nil && c2 >= 0xdc00 && c2 <= 0xdfff {
				out = utf8.AppendRune(out, utf16.DecodeRune(rune(c), rune(c2)))
				i += n2
				continue
			}
		}
		out = appendWTF8(out, c)
	}
	return string(out), nil
}

// mutf8Char decodes one UTF-16 code unit from the start of b.
func mutf8Char(b []byte) (uint16, int, error) {
	c := b[0]
	switch {
	case c != 0 && c < 0x80:
		return uint16(c), 1, nil
	case c&0xe0 == 0xc0:
		if len(b) < 2 || b[1]&0xc0 != 0x80 {
			return 0, 0, errMUTF8
		}
		return uint16(c&0x1f)<<6 | uint16(b[1]&0x3f), 2, nil
	case c&0xf0 == 0xe0:
		if len(b) < 3 || b[1]&0xc0 != 0x80 || b[2]&0xc0 != 0x80 {
			return 0, 0, errMUTF8
		}
		return uint16(c&0x0f)<<12 | uint16(b[1]&0x3f)<<6 | uint16(b[2]&0x3f), 3, nil
	}
	// The byte 0 and the bytes F0 to FF never appear (JVMS §4.4.7), nor
	// does a continuation byte on its own.
	return 0, 0, errMUTF8
}

// appendWTF8 appends the UTF-16 code unit c, which may be a lone surrogate.
func appendWTF8(b []byte, c uint16) []byte {
	switch {
	case c < 0x80:
		return append(b, byte(c))
	case c < 0x800:
		return append(b, 0xc0|byte(c>>6), 0x80|byte(c&0x3f))
	}
	return append(b, 0xe0|byte(c>>12), 0x80|byte(c>>6&0x3f), 0x80|byte(c&0x3f))
}

// encodeMUTF8 encodes a string as decodeMUTF8 would have decoded it.
func encodeMUTF8(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, c := range stringToUTF16(s) {
		if c == 0 {
			out = append(out, 0xc0, 0x80)
			continue
		}
		out = appendWTF8(out, c)
	}
	return out
}

// stringToUTF16 converts a Go string holding WTF-8 into UTF-16 code units,
// which is how a Java string holds it. Bytes that are not WTF-8 become
// U+FFFD, as they do when Go ranges over a string.
func stringToUTF16(s string) []uint16 {
	out := make([]uint16, 0, len(s))
	for i := 0; i < len(s); {
		c := s[i]
		if c < 0x80 {
			out = append(out, uint16(c))
			i++
			continue
		}
		// utf8.DecodeRuneInString rejects surrogates, so look for them first.
		if c == 0xed && i+2 < len(s) && s[i+1]&0xe0 == 0xa0 && s[i+2]&0xc0 == 0x80 {
			out = append(out, uint16(c&0x0f)<<12|uint16(s[i+1]&0x3f)<<6|uint16(s[i+2]&0x3f))
			i += 3
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		i += n
		if r >= 0x10000 {
			r1, r2 := utf16.EncodeRune(r)
			out = append(out, uint16(r1), uint16(r2))
		} else {
			out = append(out, uint16(r))
		}
	}
	return out
}

// utf16ToString converts UTF-16 code units, which may hold lone surrogates,
// into a Go string, keeping lone surrogates as WTF-8.
func utf16ToString(u []uint16) string {
	out := make([]byte, 0, len(u))
	for i := 0; i < len(u); i++ {
		c := u[i]
		if c < 0x80 {
			out = append(out, byte(c))
			continue
		}
		if c >= 0xd800 && c < 0xdc00 && i+1 < len(u) && u[i+1] >= 0xdc00 && u[i+1] <= 0xdfff {
			out = utf8.AppendRune(out, utf16.DecodeRune(rune(c), rune(u[i+1])))
			i++
			continue
		}
		out = appendWTF8(out, c)
	}
	return string(out)
}
