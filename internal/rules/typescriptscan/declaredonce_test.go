package typescriptscan_test

import (
	"strings"
	"testing"

	"github.com/buildfoundry-nz/formwork/internal/rules"
	_ "github.com/buildfoundry-nz/formwork/internal/rules/typescriptscan"
	"github.com/buildfoundry-nz/formwork/internal/scan"
	"gopkg.in/yaml.v3"
)

const typescriptDeclaredOnce = "typescript/declared-once"

func typescriptOnce(t *testing.T, decls ...string) rules.Checker {
	t.Helper()
	var b strings.Builder
	b.WriteString("declarations:\n")
	for i := 0; i+1 < len(decls); i += 2 {
		b.WriteString("  - path: " + decls[i] + "\n    decl: " + decls[i+1] + "\n")
	}
	return mustTypeScriptChecker(t, typescriptDeclaredOnce, b.String())
}

func typescriptRunAll(t *testing.T, c rules.Checker, files map[string]string) []rules.Match {
	t.Helper()
	var out []rules.Match
	for path, src := range files {
		ms, err := c.CheckFile(scan.NewMemFile(path, []byte(src)))
		if err != nil {
			t.Fatalf("CheckFile(%s): %v", path, err)
		}
		out = append(out, ms...)
	}
	return append(out, c.(rules.Finalizer).Finalize()...)
}

func mustTypeScriptChecker(t *testing.T, typeName, params string) rules.Checker {
	t.Helper()
	factory, ok := rules.Lookup(typeName)
	if !ok {
		t.Fatalf("type %q not registered", typeName)
	}
	c, err := factory(typescriptParamsNode(t, params))
	if err != nil {
		t.Fatalf("factory(%s): %v", typeName, err)
	}
	return c
}

func typescriptParamsNode(t *testing.T, src string) *yaml.Node {
	t.Helper()
	if src == "" {
		return nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(src), &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Content[0]
}

func TestTypeScriptDeclaredOnceAloneIsClean(t *testing.T) {
	got := typescriptRunAll(t, typescriptOnce(t, "src/index.ts", "function render"), map[string]string{
		"src/index.ts": "export function render(value: number): number { return value }\n",
	})
	if len(got) != 0 {
		t.Fatalf("one listed declaration in its owner file is clean: %+v", got)
	}
}

func TestTypeScriptSecondDeclarationFails(t *testing.T) {
	got := typescriptRunAll(t, typescriptOnce(t, "src/index.ts", "function render"), map[string]string{
		"src/index.ts": "export function render(value: number): number { return value }\n",
		"src/copy.ts":  "function render() {}\n",
	})
	if len(got) != 1 || got[0].Path != "src/copy.ts" || got[0].Line != 1 {
		t.Fatalf("the second declaration is the finding: %+v", got)
	}
	if !strings.Contains(got[0].Message, "function render is declared once, at src/index.ts:1") {
		t.Fatalf("the finding names the owner: %q", got[0].Message)
	}
}

func TestTypeScriptSecondDeclarationInOwnerFileFails(t *testing.T) {
	got := typescriptRunAll(t, typescriptOnce(t, "src/index.ts", "class Palette"), map[string]string{
		"src/index.ts": "class Palette {}\nclass Palette {}\n",
	})
	if len(got) != 1 || got[0].Line != 2 {
		t.Fatalf("a second declaration beside its owner is still a duplicate: %+v", got)
	}
}

func TestTypeScriptEveryTopLevelKind(t *testing.T) {
	owner := `export function render<T>(value: T): T { return value }
export class Palette<T> { constructor(readonly value: T) {} }
export interface Tone { readonly name: string }
export type Alias<T> = T | string
export enum Mode { Light, Dark }
export namespace Convert { export const value = 1 }
export const LIMIT: number = 10
export let current: string = "light"
export var legacy: boolean = false
`
	dup := `function render() {}
class Palette {}
interface Tone {}
type Alias = string
enum Mode { Light }
namespace Convert {}
const LIMIT = 20
let current = "dark"
var legacy = true
`
	c := typescriptOnce(t,
		"src/index.ts", "function render",
		"src/index.ts", "class Palette",
		"src/index.ts", "interface Tone",
		"src/index.ts", "type Alias",
		"src/index.ts", "enum Mode",
		"src/index.ts", "namespace Convert",
		"src/index.ts", "const LIMIT",
		"src/index.ts", "let current",
		"src/index.ts", "var legacy",
	)
	got := typescriptRunAll(t, c, map[string]string{"src/index.ts": owner, "src/copy.ts": dup})
	if len(got) != 9 {
		t.Fatalf("every top-level kind is held to one declaration: %+v", got)
	}
	for _, m := range got {
		if m.Path != "src/copy.ts" || !strings.Contains(m.Message, "this second declaration duplicates it") {
			t.Fatalf("every kind must be found in its owner and duplicated in the copy: %+v", got)
		}
	}
}

func TestTypeScriptModifiersGeneratorAndConstEnum(t *testing.T) {
	owner := `export default async function render(): Promise<void> {}
export function *generate(): Generator<number> { yield 1 }
export abstract class Palette {}
export const enum Mode { Light }
declare module Legacy {}
`
	c := typescriptOnce(t,
		"src/index.ts", "function render",
		"src/index.ts", "function generate",
		"src/index.ts", "class Palette",
		"src/index.ts", "enum Mode",
		"src/index.ts", "module Legacy",
	)
	got := typescriptRunAll(t, c, map[string]string{
		"src/index.ts": owner,
		"src/copy.ts":  "function render() {}\nfunction *generate() {}\nclass Palette {}\nconst enum Mode { Dark }\nmodule Legacy {}\n",
	})
	if len(got) != 5 {
		t.Fatalf("declaration modifiers retain their identities: %+v", got)
	}
	for _, m := range got {
		if m.Path != "src/copy.ts" || !strings.Contains(m.Message, "this second declaration duplicates it") {
			t.Fatalf("every modified declaration must be found in its owner and duplicated in the copy: %+v", got)
		}
	}
}

func TestTypeScriptMembersExpressionsAndTypeMembersAreNotTopLevelDeclarations(t *testing.T) {
	owner := "export function render() {}\nexport class Palette {}\nexport const LIMIT = 1\n"
	other := `class Other {
  render() {}
  static LIMIT = 2
}
function outer() { function nested() {} }
const make = function render() {}
const Copy = class Palette {}
type Shape = { render(): void; LIMIT: number }
interface OtherShape { render(): void; LIMIT: number }
const arrow = () => { const LIMIT = 3 }
`
	c := typescriptOnce(t,
		"src/index.ts", "function render",
		"src/index.ts", "class Palette",
		"src/index.ts", "const LIMIT",
	)
	got := typescriptRunAll(t, c, map[string]string{"src/index.ts": owner, "src/other.ts": other})
	for _, m := range got {
		if m.Path == "src/other.ts" {
			t.Fatalf("a nested declaration or expression was counted: %+v", got)
		}
	}
}

func TestTypeScriptCommentsStringsTemplatesAndRegexesDeclareNothing(t *testing.T) {
	owner := "export function render() {}\nexport class Palette {}\n"
	other := `// function render() {}
/* class Palette {} */
const text = "function render() {} class Palette {}"
const template = ` + "`function render() {} ${value}`" + `
const pattern = /class Palette {}/
`
	got := typescriptRunAll(t, typescriptOnce(t, "src/index.ts", "function render", "src/index.ts", "class Palette"), map[string]string{
		"src/index.ts": owner,
		"src/other.ts": other,
	})
	if len(got) != 0 {
		t.Fatalf("text inside comments or literals declares nothing: %+v", got)
	}
}

func TestTypeScriptSemicolonlessAndMultipleVariableDeclarations(t *testing.T) {
	owner := "const FIRST = 1\nconst SECOND = 2, THIRD: Map<string, number> = new Map()\ntype Alias = { value: string }\nfunction render() {}\n"
	dup := "const FIRST = 3\nconst SECOND = 4\nconst THIRD = new Map()\ntype Alias = string\nfunction render() {}\n"
	c := typescriptOnce(t,
		"src/index.ts", "const FIRST",
		"src/index.ts", "const SECOND",
		"src/index.ts", "const THIRD",
		"src/index.ts", "type Alias",
		"src/index.ts", "function render",
	)
	got := typescriptRunAll(t, c, map[string]string{"src/index.ts": owner, "src/copy.ts": dup})
	if len(got) != 5 {
		t.Fatalf("ASI and every simple variable declarator retain their identities: %+v", got)
	}
}

func TestTypeScriptUnlistedDuplicatesAndDifferentKindsAreNotJudged(t *testing.T) {
	got := typescriptRunAll(t, typescriptOnce(t, "src/index.ts", "function render"), map[string]string{
		"src/index.ts": "function render() {}\n",
		"src/a.ts":     "function helper() {}\nclass render {}\n",
		"src/b.ts":     "function helper() {}\n",
	})
	if len(got) != 0 {
		t.Fatalf("only the listed kind and name are held to one declaration: %+v", got)
	}
}

func TestTypeScriptListedDeclarationMissingFromItsFileFails(t *testing.T) {
	got := typescriptRunAll(t, typescriptOnce(t, "src/index.ts", "function paint"), map[string]string{
		"src/index.ts": "function render() {}\n",
	})
	if len(got) != 1 || got[0].Path != "src/index.ts" || !strings.Contains(got[0].Message, "declares no top-level function paint") {
		t.Fatalf("a listed declaration its file does not declare is stale: %+v", got)
	}
}

func TestTypeScriptListedDeclarationMovedElsewhereFails(t *testing.T) {
	got := typescriptRunAll(t, typescriptOnce(t, "src/index.ts", "function render"), map[string]string{
		"src/index.ts": "",
		"src/moved.ts": "function render() {}\n",
	})
	if len(got) != 2 {
		t.Fatalf("a declaration that left its listed file is stale there and misplaced here: %+v", got)
	}
}

func TestTypeScriptListedFileOutsideTheTreeIsNotJudged(t *testing.T) {
	got := typescriptRunAll(t, typescriptOnce(t, "src/index.ts", "function render", "src/absent.ts", "function paint"), map[string]string{
		"src/index.ts": "function render() {}\n",
	})
	if len(got) != 0 {
		t.Fatalf("a listed file the tree does not hold says nothing about staleness: %+v", got)
	}
	got = typescriptRunAll(t, typescriptOnce(t, "src/absent.ts", "function render"), map[string]string{
		"src/copy.ts": "function render() {}\n",
	})
	if len(got) != 0 {
		t.Fatalf("with its owner file absent there is no owner to duplicate: %+v", got)
	}
}

func TestTypeScriptDeclaredOnceSupportsTypeScriptExtensions(t *testing.T) {
	for _, path := range []string{"src/index.ts", "src/index.tsx", "src/index.mts", "src/index.cts"} {
		t.Run(path, func(t *testing.T) {
			got := typescriptRunAll(t, typescriptOnce(t, path, "function render"), map[string]string{
				path:          "function render() {}\n",
				"src/copy.ts": "function render() {}\n",
			})
			if len(got) != 1 || got[0].Path != "src/copy.ts" {
				t.Fatalf("TypeScript extension is scanned: %+v", got)
			}
		})
	}
}

func TestTypeScriptDeclaredOnceSkipsNonTypeScriptFiles(t *testing.T) {
	got := typescriptRunAll(t, typescriptOnce(t, "src/index.ts", "function render"), map[string]string{
		"src/index.ts": "function render() {}\n",
		"src/copy.js":  "function render() {}\n",
	})
	if len(got) != 0 {
		t.Fatalf("a non-TypeScript file is outside this analyzer: %+v", got)
	}
}

func TestTypeScriptDeclaredOnceConfig(t *testing.T) {
	factory, ok := rules.Lookup(typescriptDeclaredOnce)
	if !ok {
		t.Fatalf("type %q not registered", typescriptDeclaredOnce)
	}
	for _, p := range []string{
		"",
		"declarations: []",
		"declarations:\n  - path: ' '\n    decl: function render",
		"declarations:\n  - path: src/index.ts\n    decl: fn render",
		"declarations:\n  - path: src/index.ts\n    decl: render",
		"declarations:\n  - path: src/index.ts\n    decl: class",
		"declarations:\n  - path: src/index.ts\n    decl: const enum Mode",
		"declarations:\n  - path: src/index.ts\n    decl: function render\n  - path: src/copy.ts\n    decl: function render",
		"declarations:\n  - path: src/index.ts\n    decl: function render\nbogus: true",
	} {
		if _, err := factory(typescriptParamsNode(t, p)); err == nil {
			t.Errorf("params %q must be a config error", p)
		}
	}
}

func TestTypeScriptDeclaredOnceAcceptsEveryIdentityShape(t *testing.T) {
	for _, decl := range []string{
		"function render", "class Palette", "interface Tone", "type Alias",
		"enum Mode", "namespace Convert", "module Legacy", "const LIMIT", "let current", "var legacy",
	} {
		mustTypeScriptChecker(t, typescriptDeclaredOnce, "declarations:\n  - path: src/index.ts\n    decl: "+decl)
	}
}

func TestTypeScriptDeclaredOnceIsAScopeBoundInvariant(t *testing.T) {
	c := typescriptOnce(t, "src/index.ts", "function render")
	if w, ok := c.(rules.WholeTreeInvariant); !ok || !w.WholeTreeInvariant() {
		t.Fatal("it counts across files, so it judges the whole tree")
	}
	if !rules.IsScopeBound(c) {
		t.Fatal("it reads only the files its scope admits")
	}
}
