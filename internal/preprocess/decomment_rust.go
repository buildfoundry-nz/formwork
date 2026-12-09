package preprocess

import "unicode/utf8"

func init() { Register("decomment-rust", DecommentRust) }

// DecommentRust blanks Rust comments and string and character literal contents,
// preserving byte offsets and line endings. Block comments nest. Raw strings
// may carry any number of # delimiters and a byte or C string prefix.
func DecommentRust(src []byte) []byte {
	out := append([]byte(nil), src...)
	for i := 0; i < len(src); {
		switch {
		case has(src, i, "//"):
			start := i
			for i < len(src) && src[i] != '\n' && src[i] != '\r' {
				i++
			}
			blankRust(out, start, i)
		case has(src, i, "/*"):
			start, depth := i, 1
			i += 2
			for i < len(src) && depth > 0 {
				switch {
				case has(src, i, "/*"):
					depth++
					i += 2
				case has(src, i, "*/"):
					depth--
					i += 2
				default:
					i++
				}
			}
			blankRust(out, start, i)
		case src[i] == '"':
			i = blankRustQuoted(out, src, i)
		case src[i] == '\'':
			if end, ok := rustCharEnd(src, i); ok {
				blankRust(out, i+1, end-1)
				i = end
			} else {
				i++
			}
		default:
			if content, close, end, ok := rustRawString(src, i); ok {
				blankRust(out, content, close)
				i = end
			} else {
				i++
			}
		}
	}
	return out
}

// rustRawString finds a raw string at i. It returns the content and closing
// quote positions, the byte after the closing delimiter, and whether a raw
// string starts there. For an unterminated string, close and end are len(src).
func rustRawString(src []byte, i int) (content, close, end int, ok bool) {
	j := i
	if src[j] == 'r' {
		j++
	} else {
		return 0, 0, 0, false
	}
	hashes := 0
	for j < len(src) && src[j] == '#' {
		hashes++
		j++
	}
	if j >= len(src) || src[j] != '"' {
		return 0, 0, 0, false
	}
	content = j + 1
	for j = content; j < len(src); j++ {
		if src[j] != '"' || j+1+hashes > len(src) {
			continue
		}
		matched := true
		for k := 0; k < hashes; k++ {
			if src[j+1+k] != '#' {
				matched = false
				break
			}
		}
		if matched {
			return content, j, j + 1 + hashes, true
		}
	}
	return content, len(src), len(src), true
}

// blankRustQuoted blanks the inside of an ordinary quoted string. The opening
// quote is at i; the returned position follows the closing quote, if present.
func blankRustQuoted(out, src []byte, i int) int {
	start := i
	i++
	for i < len(src) {
		if src[i] == '\\' {
			i = min(i+2, len(src))
			continue
		}
		if src[i] == '"' {
			blankRust(out, start+1, i)
			return i + 1
		}
		i++
	}
	blankRust(out, start+1, len(src))
	return len(src)
}

// rustCharEnd recognizes a character literal rather than a lifetime or loop
// label. Its return position follows the closing quote.
func rustCharEnd(src []byte, i int) (int, bool) {
	if i+1 >= len(src) {
		return 0, false
	}
	if src[i+1] == '\\' {
		for j := i + 3; j < len(src) && src[j] != '\n' && src[j] != '\r'; j++ {
			if src[j] == '\'' {
				return j + 1, true
			}
		}
		return 0, false
	}
	r, width := utf8.DecodeRune(src[i+1:])
	if r == '\n' || r == '\r' || r == '\'' || r == '\\' {
		return 0, false
	}
	end := i + 1 + width
	if end < len(src) && src[end] == '\'' {
		return end + 1, true
	}
	return 0, false
}

func blankRust(dst []byte, start, end int) {
	for i := start; i < end; i++ {
		if dst[i] != '\n' && dst[i] != '\r' {
			dst[i] = ' '
		}
	}
}
