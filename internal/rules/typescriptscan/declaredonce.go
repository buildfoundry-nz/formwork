package typescriptscan

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/buildfoundry-nz/formwork/internal/preprocess"
	"github.com/buildfoundry-nz/formwork/internal/rules"
	"github.com/buildfoundry-nz/formwork/internal/scan"
	"gopkg.in/yaml.v3"
)

// typescript/declared-once holds each listed top-level declaration to one
// declaration of its identity across the scope. Variable identity includes
// const, let or var; simple names in a multi-declarator statement each count.
type declaredOnceParams struct {
	Declarations []declaredEntry `yaml:"declarations"`
}

type declaredEntry struct {
	Path string `yaml:"path"`
	Decl string `yaml:"decl"`
}

const typescriptName = `[A-Za-z_$][A-Za-z0-9_$]*`

var typescriptDeclIdentity = regexp.MustCompile(`^(?:function|class|interface|type|enum|namespace|module|const|let|var) ` + typescriptName + `$`)

type declSite struct {
	path string
	line int
}

type declaredOnce struct {
	owners  map[string]string
	entries []declaredEntry

	mu      sync.Mutex
	scanned map[string]bool
	decls   map[string][]declSite
}

func newDeclaredOnce(node *yaml.Node) (rules.Checker, error) {
	var p declaredOnceParams
	if err := rules.DecodeParams(node, &p); err != nil {
		return nil, err
	}
	if len(p.Declarations) == 0 {
		return nil, fmt.Errorf("typescript/declared-once: params.declarations is required")
	}
	c := &declaredOnce{owners: map[string]string{}, scanned: map[string]bool{}, decls: map[string][]declSite{}}
	for i, d := range p.Declarations {
		if strings.TrimSpace(d.Path) == "" || d.Path != strings.TrimSpace(d.Path) {
			return nil, fmt.Errorf("typescript/declared-once: params.declarations[%d].path must be a repository path", i)
		}
		if !typescriptDeclIdentity.MatchString(d.Decl) {
			return nil, fmt.Errorf("typescript/declared-once: params.declarations[%d].decl %q is not a TypeScript top-level declaration identity", i, d.Decl)
		}
		if owner, ok := c.owners[d.Decl]; ok {
			return nil, fmt.Errorf("typescript/declared-once: params.declarations lists %s twice (%s and %s); an identity has one owner", d.Decl, owner, d.Path)
		}
		c.owners[d.Decl] = d.Path
		c.entries = append(c.entries, d)
	}
	return c, nil
}

func (c *declaredOnce) CheckFile(f *scan.File) ([]rules.Match, error) {
	if !isTypeScript(f) {
		return nil, nil
	}
	content, err := f.Content()
	if err != nil {
		return nil, err
	}
	masked := preprocess.DecommentTypeScript(content)
	var got []struct {
		id   string
		site declSite
	}
	for _, d := range scanTypeScriptDeclarations(masked) {
		if _, listed := c.owners[d.id]; !listed {
			continue
		}
		line := 1 + bytes.Count(masked[:d.pos], []byte{'\n'})
		got = append(got, struct {
			id   string
			site declSite
		}{d.id, declSite{f.Path(), line}})
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.scanned[f.Path()] = true
	for _, g := range got {
		c.decls[g.id] = append(c.decls[g.id], g.site)
	}
	return nil, nil
}

func (c *declaredOnce) Finalize() []rules.Match {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []rules.Match
	for _, e := range c.entries {
		owned := -1
		for i, s := range c.decls[e.Decl] {
			if s.path == e.Path {
				owned = i
				break
			}
		}
		if owned < 0 {
			if !c.scanned[e.Path] {
				continue
			}
			out = append(out, rules.Match{Path: e.Path, Line: 1,
				Message: fmt.Sprintf("%s is listed as declared once in %s, but that file declares no top-level %s; list the file that declares it", e.Decl, e.Path, e.Decl)})
			for _, s := range c.decls[e.Decl] {
				out = append(out, rules.Match{Path: s.path, Line: s.line,
					Message: fmt.Sprintf("%s is listed as declared once in %s, not here", e.Decl, e.Path)})
			}
			continue
		}
		owner := c.decls[e.Decl][owned]
		for i, s := range c.decls[e.Decl] {
			if i == owned {
				continue
			}
			out = append(out, rules.Match{Path: s.path, Line: s.line,
				Message: fmt.Sprintf("%s is declared once, at %s:%d; this second declaration duplicates it. Use or extend that declaration instead", e.Decl, owner.path, owner.line)})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Line < out[j].Line
	})
	return out
}

func (c *declaredOnce) WholeTreeInvariant() bool { return true }

func (c *declaredOnce) ScopeBound() bool { return true }

func init() {
	rules.Register("typescript/declared-once", newDeclaredOnce)
}

type typescriptToken struct {
	text string
	pos  int
	line int
}

type typescriptDeclaration struct {
	id  string
	pos int
}

func scanTypeScriptDeclarations(src []byte) []typescriptDeclaration {
	tokens := lexTypeScriptTokens(src)
	var out []typescriptDeclaration
	depth := 0
	statementStart := true
	for i := 0; i < len(tokens); {
		tok := tokens[i]
		if depth > 0 {
			switch tok.text {
			case "{", "(", "[":
				depth++
			case "}", ")", "]":
				depth--
			}
			i++
			continue
		}
		switch tok.text {
		case "{", "(", "[":
			depth++
			i++
			continue
		case ";":
			statementStart = true
			i++
			continue
		}
		if !statementStart {
			i++
			continue
		}
		switch tok.text {
		case "export", "declare", "default", "abstract", "async":
			i++
		case "function", "class", "interface", "enum", "namespace", "module":
			name := i + 1
			if tok.text == "function" && name < len(tokens) && tokens[name].text == "*" {
				name++
			}
			if name >= len(tokens) || !isTypeScriptIdentifier(tokens[name].text) {
				statementStart = false
				i++
				continue
			}
			out = append(out, typescriptDeclaration{id: tok.text + " " + tokens[name].text, pos: tok.pos})
			i = skipTypeScriptBodyDeclaration(tokens, name+1)
			statementStart = true
		case "type":
			name := i + 1
			if name >= len(tokens) || !isTypeScriptIdentifier(tokens[name].text) {
				statementStart = false
				i++
				continue
			}
			out = append(out, typescriptDeclaration{id: "type " + tokens[name].text, pos: tok.pos})
			i = skipTypeScriptStatement(tokens, name+1)
			statementStart = true
		case "const", "let", "var":
			if tok.text == "const" && i+2 < len(tokens) && tokens[i+1].text == "enum" && isTypeScriptIdentifier(tokens[i+2].text) {
				out = append(out, typescriptDeclaration{id: "enum " + tokens[i+2].text, pos: tok.pos})
				i = skipTypeScriptBodyDeclaration(tokens, i+3)
				statementStart = true
				continue
			}
			declarations, next := scanTypeScriptVariables(tokens, i)
			out = append(out, declarations...)
			i = next
			statementStart = true
		default:
			statementStart = false
			i++
		}
	}
	return out
}

// skipTypeScriptBodyDeclaration resumes after a declaration's semicolon or
// body. Parentheses and brackets keep return types and heritage expressions
// from opening the body early.
func skipTypeScriptBodyDeclaration(tokens []typescriptToken, i int) int {
	paren, bracket := 0, 0
	for i < len(tokens) {
		if paren == 0 && bracket == 0 && typeScriptASIBoundary(tokens, i) {
			return i
		}
		switch tokens[i].text {
		case "(":
			paren++
		case ")":
			if paren > 0 {
				paren--
			}
		case "[":
			bracket++
		case "]":
			if bracket > 0 {
				bracket--
			}
		case ";":
			if paren == 0 && bracket == 0 {
				return i + 1
			}
		case "{":
			if paren == 0 && bracket == 0 {
				return skipTypeScriptBraceBody(tokens, i)
			}
		}
		i++
	}
	return i
}

// skipTypeScriptStatement resumes at the next statement after a type alias.
// Braces belong to the alias, so an object type does not end it early.
func skipTypeScriptStatement(tokens []typescriptToken, i int) int {
	_, next := scanTypeScriptVariables(tokens, i-1)
	return next
}

// scanTypeScriptVariables reads simple variable names and resumes after their
// statement. It is also used for type aliases, whose name was already read.
func scanTypeScriptVariables(tokens []typescriptToken, i int) ([]typescriptDeclaration, int) {
	kind := tokens[i].text
	start := i + 1
	if kind != "const" && kind != "let" && kind != "var" {
		kind = ""
	}
	var out []typescriptDeclaration
	paren, bracket, brace := 0, 0, 0
	expectName := kind != ""
	for j := start; j < len(tokens); j++ {
		tok := tokens[j]
		if paren == 0 && bracket == 0 && brace == 0 && typeScriptASIBoundary(tokens, j) {
			return out, j
		}
		if paren == 0 && bracket == 0 && brace == 0 {
			switch tok.text {
			case ";":
				return out, j + 1
			case ",":
				expectName = kind != ""
				continue
			}
			if expectName {
				if isTypeScriptIdentifier(tok.text) && typeScriptVariableNameEnd(tokens, j) {
					out = append(out, typescriptDeclaration{id: kind + " " + tok.text, pos: tokens[i].pos})
				}
				expectName = false
			}
		}
		switch tok.text {
		case "(":
			paren++
		case ")":
			if paren > 0 {
				paren--
			}
		case "[":
			bracket++
		case "]":
			if bracket > 0 {
				bracket--
			}
		case "{":
			brace++
		case "}":
			if brace > 0 {
				brace--
			}
		}
	}
	return out, len(tokens)
}

func typeScriptVariableNameEnd(tokens []typescriptToken, i int) bool {
	if i+1 >= len(tokens) {
		return true
	}
	next := tokens[i+1]
	switch next.text {
	case "=", ":", ",", ";":
		return true
	}
	return next.line > tokens[i].line && typeScriptDeclarationStart(next.text)
}

func typeScriptASIBoundary(tokens []typescriptToken, i int) bool {
	if i == 0 || tokens[i].line == tokens[i-1].line || !typeScriptDeclarationStart(tokens[i].text) {
		return false
	}
	prev := tokens[i-1].text
	return isTypeScriptWord(prev) || prev == ")" || prev == "]" || prev == "}" ||
		prev == "'" || prev == "\"" || prev == "`" || prev == "++" || prev == "--" || prev == "/"
}

func typeScriptDeclarationStart(token string) bool {
	switch token {
	case "export", "declare", "default", "abstract", "async", "function", "class", "interface", "type", "enum", "namespace", "module", "const", "let", "var":
		return true
	default:
		return false
	}
}

func skipTypeScriptBraceBody(tokens []typescriptToken, i int) int {
	depth := 0
	for i < len(tokens) {
		switch tokens[i].text {
		case "{":
			depth++
		case "}":
			depth--
			if depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return i
}

func lexTypeScriptTokens(src []byte) []typescriptToken {
	var out []typescriptToken
	line := 1
	for i := 0; i < len(src); {
		if typescriptSpace(src[i]) {
			if src[i] == '\n' {
				line++
			}
			i++
			continue
		}
		start := i
		if typescriptIdentStart(src[i]) {
			i++
			for i < len(src) && typescriptIdentContinue(src[i]) {
				i++
			}
		} else if src[i] >= '0' && src[i] <= '9' {
			i++
			for i < len(src) && (typescriptIdentContinue(src[i]) || src[i] == '.') {
				i++
			}
		} else {
			i++
			if i < len(src) && ((src[start] == '=' && src[i] == '>') || (src[start] == '+' || src[start] == '-') && src[i] == src[start]) {
				i++
			}
		}
		out = append(out, typescriptToken{text: string(src[start:i]), pos: start, line: line})
	}
	return out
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

func isTypeScriptWord(s string) bool {
	return s != "" && (typescriptIdentStart(s[0]) || s[0] >= '0' && s[0] <= '9')
}

func isTypeScriptIdentifier(s string) bool {
	if !isTypeScriptWord(s) || !typescriptIdentStart(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !typescriptIdentContinue(s[i]) {
			return false
		}
	}
	return true
}
