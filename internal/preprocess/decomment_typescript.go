package preprocess

func init() { Register("decomment-typescript", DecommentTypeScript) }

// typescriptCommentFrame is either code (quote == 0) or a quoted literal.
// An interpolation code frame has a positive brace depth; the outermost code
// frame has none. regexAllowed records the lexical goal at the next slash.
type typescriptCommentFrame struct {
	quote        byte
	braces       int
	regexAllowed bool
	afterDot     bool
}

// DecommentTypeScript blanks TypeScript comments and quoted, template and
// regular-expression literal contents, preserving byte offsets and line
// endings. Template interpolation remains code, including nested literals and
// comments. Block comments do not nest. A malformed quoted literal or regular
// expression ends at a bare CR or LF rather than hiding subsequent lines.
func DecommentTypeScript(src []byte) []byte {
	out := append([]byte(nil), src...)
	frames := []typescriptCommentFrame{{regexAllowed: true}}
	for i := 0; i < len(src); {
		frame := &frames[len(frames)-1]
		if frame.quote != 0 {
			switch {
			case src[i] == '\\':
				blankTypeScript(out, i, i+1)
				i++
				if i < len(src) {
					blankTypeScript(out, i, i+1)
					i++
				}
			case frame.quote == '`' && has(src, i, "${"):
				frames = append(frames, typescriptCommentFrame{braces: 1, regexAllowed: true})
				i += 2
			case src[i] == frame.quote:
				i++
				frames = frames[:len(frames)-1]
			case frame.quote != '`' && typescriptNewline(src[i]):
				frames = frames[:len(frames)-1]
				i++
			default:
				blankTypeScript(out, i, i+1)
				i++
			}
			continue
		}

		switch {
		case has(src, i, "//"):
			start := i
			for i < len(src) && !typescriptNewline(src[i]) {
				i++
			}
			blankTypeScript(out, start, i)
		case has(src, i, "/*"):
			start := i
			i += 2
			for i < len(src) && !has(src, i, "*/") {
				i++
			}
			i = min(i+2, len(src))
			blankTypeScript(out, start, i)
		case frame.braces > 0 && src[i] == '{':
			frame.braces++
			frame.regexAllowed = true
			frame.afterDot = false
			i++
		case frame.braces > 0 && src[i] == '}':
			frame.braces--
			frame.regexAllowed = false
			frame.afterDot = false
			i++
			if frame.braces == 0 {
				frames = frames[:len(frames)-1]
			}
		case src[i] == '\'' || src[i] == '"' || src[i] == '`':
			frame.regexAllowed = false
			frame.afterDot = false
			frames = append(frames, typescriptCommentFrame{quote: src[i]})
			i++
		case src[i] == '/' && frame.regexAllowed:
			i = blankTypeScriptRegex(out, src, i)
			frame.regexAllowed = false
			frame.afterDot = false
		default:
			i = advanceTypeScriptCode(src, i, frame)
		}
	}
	return out
}

// advanceTypeScriptCode consumes one token and records whether a slash after
// it can open a regular expression. This is the JavaScript lexical-goal
// distinction: a slash after a value divides; one where an operand is expected
// opens a regex.
func advanceTypeScriptCode(src []byte, i int, frame *typescriptCommentFrame) int {
	if typescriptSpace(src[i]) {
		return i + 1
	}
	if typescriptIdentStart(src[i]) {
		start := i
		i++
		for i < len(src) && typescriptIdentContinue(src[i]) {
			i++
		}
		word := string(src[start:i])
		frame.regexAllowed = !frame.afterDot && typescriptRegexKeyword(word)
		frame.afterDot = false
		return i
	}
	frame.afterDot = false
	if src[i] >= '0' && src[i] <= '9' {
		frame.regexAllowed = false
		return i + 1
	}
	switch src[i] {
	case ')', ']', '}':
		frame.regexAllowed = false
	case '.':
		frame.regexAllowed = false
		frame.afterDot = true
	case '+', '-':
		frame.regexAllowed = i+1 >= len(src) || src[i+1] != src[i]
		if !frame.regexAllowed {
			return i + 2
		}
	default:
		frame.regexAllowed = true
	}
	return i + 1
}

func typescriptRegexKeyword(word string) bool {
	switch word {
	case "await", "case", "delete", "do", "else", "in", "instanceof", "new", "of", "return", "throw", "typeof", "void", "yield":
		return true
	default:
		return false
	}
}

// blankTypeScriptRegex blanks a regex body and returns after its closing
// slash. Flags remain code. Escapes and character classes keep a slash from
// closing the literal early.
func blankTypeScriptRegex(out, src []byte, i int) int {
	start := i
	i++
	inClass := false
	for i < len(src) {
		if typescriptNewline(src[i]) {
			blankTypeScript(out, start+1, i)
			return i
		}
		if src[i] == '\\' {
			blankTypeScript(out, i, min(i+2, len(src)))
			i = min(i+2, len(src))
			continue
		}
		switch src[i] {
		case '[':
			inClass = true
		case ']':
			inClass = false
		case '/':
			if !inClass {
				blankTypeScript(out, start+1, i)
				return i + 1
			}
		}
		blankTypeScript(out, i, i+1)
		i++
	}
	blankTypeScript(out, start+1, len(src))
	return len(src)
}

func typescriptSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

func typescriptIdentStart(b byte) bool {
	return b == '_' || b == '$' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func typescriptIdentContinue(b byte) bool {
	return typescriptIdentStart(b) || b >= '0' && b <= '9'
}

func typescriptNewline(b byte) bool { return b == '\n' || b == '\r' }

func blankTypeScript(dst []byte, start, end int) {
	for i := start; i < end; i++ {
		if !typescriptNewline(dst[i]) {
			dst[i] = ' '
		}
	}
}
