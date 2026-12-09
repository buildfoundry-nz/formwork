package rustscan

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

// rust/declared-once holds each listed top-level declaration to one declaration
// of its identity across the scope. An impl identity is its nominal self type,
// preceded by its trait when the impl is a trait implementation. Generic
// arguments and where clauses do not change that identity.
type declaredOnceParams struct {
	Declarations []declaredEntry `yaml:"declarations"`
}

type declaredEntry struct {
	Path string `yaml:"path"`
	Decl string `yaml:"decl"`
}

const (
	rustName = `(?:r#)?[A-Za-z_][A-Za-z0-9_]*`
	rustPath = rustName + `(?:::` + rustName + `)*`
)

var (
	rustDeclIdentity = regexp.MustCompile(`^(?:fn|struct|enum|trait|type|const|static) ` + rustName + `$`)
	rustImplIdentity = regexp.MustCompile(`^impl ` + rustPath + `(?: for ` + rustPath + `)?$`)
)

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
		return nil, fmt.Errorf("rust/declared-once: params.declarations is required")
	}
	c := &declaredOnce{owners: map[string]string{}, scanned: map[string]bool{}, decls: map[string][]declSite{}}
	for i, d := range p.Declarations {
		if strings.TrimSpace(d.Path) == "" || d.Path != strings.TrimSpace(d.Path) {
			return nil, fmt.Errorf("rust/declared-once: params.declarations[%d].path must be a repository path", i)
		}
		if !rustDeclIdentity.MatchString(d.Decl) && !rustImplIdentity.MatchString(d.Decl) {
			return nil, fmt.Errorf("rust/declared-once: params.declarations[%d].decl %q is not a Rust top-level declaration identity", i, d.Decl)
		}
		if owner, ok := c.owners[d.Decl]; ok {
			return nil, fmt.Errorf("rust/declared-once: params.declarations lists %s twice (%s and %s); an identity has one owner", d.Decl, owner, d.Path)
		}
		c.owners[d.Decl] = d.Path
		c.entries = append(c.entries, d)
	}
	return c, nil
}

func (c *declaredOnce) CheckFile(f *scan.File) ([]rules.Match, error) {
	if !isRust(f) {
		return nil, nil
	}
	content, err := f.Content()
	if err != nil {
		return nil, err
	}
	masked := preprocess.DecommentRust(content)
	var got []struct {
		id   string
		site declSite
	}
	for _, d := range scanRustDeclarations(masked) {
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
	rules.Register("rust/declared-once", newDeclaredOnce)
}

type rustToken struct {
	text string
	pos  int
}

type rustDeclaration struct {
	id  string
	pos int
}

func scanRustDeclarations(src []byte) []rustDeclaration {
	tokens := lexRustTokens(src)
	var out []rustDeclaration
	depth := 0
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
		case "fn", "struct", "enum", "trait", "type", "const", "static":
			name := i + 1
			if tok.text == "static" && name < len(tokens) && tokens[name].text == "mut" {
				name++
			}
			if name >= len(tokens) || !isRustIdentifier(tokens[name].text) {
				i++
				continue
			}
			out = append(out, rustDeclaration{id: tok.text + " " + tokens[name].text, pos: tok.pos})
			i = skipRustDeclaration(tokens, name+1, tok.text)
		case "impl":
			id, ok := rustImplDeclIdentity(tokens, i+1)
			if !ok {
				i++
				continue
			}
			out = append(out, rustDeclaration{id: id, pos: tok.pos})
			i = skipRustDeclaration(tokens, i+1, tok.text)
		default:
			i++
		}
	}
	return out
}

func lexRustTokens(src []byte) []rustToken {
	var out []rustToken
	for i := 0; i < len(src); {
		if isRustSpace(src[i]) {
			i++
			continue
		}
		start := i
		if isRustIdentStart(src[i]) {
			i++
			for i < len(src) && isRustIdentContinue(src[i]) {
				i++
			}
			if src[start] == 'r' && i-start == 1 && i+1 < len(src) && src[i] == '#' && isRustIdentStart(src[i+1]) {
				i += 2
				for i < len(src) && isRustIdentContinue(src[i]) {
					i++
				}
			}
			out = append(out, rustToken{text: string(src[start:i]), pos: start})
			continue
		}
		if i+1 < len(src) && src[i] == ':' && src[i+1] == ':' {
			i += 2
		} else {
			i++
		}
		out = append(out, rustToken{text: string(src[start:i]), pos: start})
	}
	return out
}

func isRustSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

func isRustIdentStart(b byte) bool {
	return b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func isRustIdentContinue(b byte) bool {
	return isRustIdentStart(b) || b >= '0' && b <= '9'
}

func isRustIdentifier(s string) bool {
	if strings.HasPrefix(s, "r#") {
		s = strings.TrimPrefix(s, "r#")
	}
	if s == "" || !isRustIdentStart(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isRustIdentContinue(s[i]) {
			return false
		}
	}
	return true
}

// skipRustDeclaration resumes after a declaration's semicolon or body. Header
// parentheses and brackets are tracked so their contents cannot open a body.
func skipRustDeclaration(tokens []rustToken, i int, kind string) int {
	paren, bracket := 0, 0
	for i < len(tokens) {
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
				if kind == "const" || kind == "static" || kind == "type" {
					i = skipRustBraceBody(tokens, i)
					continue
				}
				return skipRustBraceBody(tokens, i)
			}
		}
		i++
	}
	return i
}

func skipRustBraceBody(tokens []rustToken, i int) int {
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

func rustImplDeclIdentity(tokens []rustToken, i int) (string, bool) {
	if i < len(tokens) && tokens[i].text == "<" {
		i = skipRustAngles(tokens, i)
	}
	if i < len(tokens) && tokens[i].text == "!" {
		i++
	}
	first, next, ok := rustNominalPath(tokens, i)
	if !ok {
		return "", false
	}
	i = next
	if i < len(tokens) && tokens[i].text == "for" {
		self, _, ok := rustNominalPath(tokens, i+1)
		if !ok {
			return "", false
		}
		return "impl " + first + " for " + self, true
	}
	return "impl " + first, true
}

func rustNominalPath(tokens []rustToken, i int) (string, int, bool) {
	var b strings.Builder
	if i < len(tokens) && tokens[i].text == "::" {
		b.WriteString("::")
		i++
	}
	if i >= len(tokens) || !isRustIdentifier(tokens[i].text) {
		return "", i, false
	}
	for {
		b.WriteString(tokens[i].text)
		i++
		if i < len(tokens) && tokens[i].text == "<" {
			i = skipRustAngles(tokens, i)
		}
		if i+1 >= len(tokens) || tokens[i].text != "::" || !isRustIdentifier(tokens[i+1].text) {
			break
		}
		b.WriteString("::")
		i++
	}
	return b.String(), i, true
}

func skipRustAngles(tokens []rustToken, i int) int {
	depth := 0
	for i < len(tokens) {
		switch tokens[i].text {
		case "<":
			depth++
		case ">":
			depth--
			if depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return i
}
