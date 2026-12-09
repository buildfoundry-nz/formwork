package rustscan_test

import (
	"strings"
	"testing"

	"github.com/buildfoundry-nz/formwork/internal/rules"
	_ "github.com/buildfoundry-nz/formwork/internal/rules/rustscan"
	"github.com/buildfoundry-nz/formwork/internal/scan"
	"gopkg.in/yaml.v3"
)

const rustDeclaredOnce = "rust/declared-once"

func rustOnce(t *testing.T, decls ...string) rules.Checker {
	t.Helper()
	var b strings.Builder
	b.WriteString("declarations:\n")
	for i := 0; i+1 < len(decls); i += 2 {
		b.WriteString("  - path: " + decls[i] + "\n    decl: " + decls[i+1] + "\n")
	}
	return mustRustChecker(t, rustDeclaredOnce, b.String())
}

func rustRunAll(t *testing.T, c rules.Checker, files map[string]string) []rules.Match {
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

func mustRustChecker(t *testing.T, typeName, params string) rules.Checker {
	t.Helper()
	factory, ok := rules.Lookup(typeName)
	if !ok {
		t.Fatalf("type %q not registered", typeName)
	}
	c, err := factory(rustParamsNode(t, params))
	if err != nil {
		t.Fatalf("factory(%s): %v", typeName, err)
	}
	return c
}

func rustParamsNode(t *testing.T, src string) *yaml.Node {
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

func TestRustDeclaredOnceAloneIsClean(t *testing.T) {
	got := rustRunAll(t, rustOnce(t, "src/lib.rs", "fn render"), map[string]string{
		"src/lib.rs": "pub fn render(value: usize) -> usize { value }\n",
	})
	if len(got) != 0 {
		t.Fatalf("one listed declaration in its owner file is clean: %+v", got)
	}
}

func TestRustSecondDeclarationFails(t *testing.T) {
	got := rustRunAll(t, rustOnce(t, "src/lib.rs", "fn render"), map[string]string{
		"src/lib.rs":  "pub fn render(value: usize) -> usize { value }\n",
		"src/copy.rs": "fn render() {}\n",
	})
	if len(got) != 1 || got[0].Path != "src/copy.rs" || got[0].Line != 1 {
		t.Fatalf("the second declaration is the finding: %+v", got)
	}
	if !strings.Contains(got[0].Message, "fn render is declared once, at src/lib.rs:1") {
		t.Fatalf("the finding names the owner: %q", got[0].Message)
	}
}

func TestRustSecondDeclarationInOwnerFileFails(t *testing.T) {
	got := rustRunAll(t, rustOnce(t, "src/lib.rs", "fn render"), map[string]string{
		"src/lib.rs": "fn render() {} fn render() {}\n",
	})
	if len(got) != 1 || got[0].Line != 1 {
		t.Fatalf("a second declaration beside its owner is still a duplicate: %+v", got)
	}
}

func TestRustEveryTopLevelKind(t *testing.T) {
	owner := `pub fn render<T>(value: T) -> T where T: Clone { value }
pub struct Palette<T> where T: Clone { value: T }
pub enum Tone { Light, Dark }
pub trait Convert where Self: Sized { fn convert(self); }
impl<T> Palette<T> where T: Clone {
    pub fn get(&self) -> &T { &self.value }
}
pub type Alias<T> = Option<T>;
pub const LIMIT: usize = 10;
pub static NAME: &str = "palette";
`
	dup := `fn render() {}
struct Palette;
enum Tone { Light }
trait Convert {}
impl Palette {}
type Alias = usize;
const LIMIT: usize = 20;
static NAME: &str = "copy";
`
	c := rustOnce(t,
		"src/lib.rs", "fn render",
		"src/lib.rs", "struct Palette",
		"src/lib.rs", "enum Tone",
		"src/lib.rs", "trait Convert",
		"src/lib.rs", "impl Palette",
		"src/lib.rs", "type Alias",
		"src/lib.rs", "const LIMIT",
		"src/lib.rs", "static NAME",
	)
	got := rustRunAll(t, c, map[string]string{"src/lib.rs": owner, "src/copy.rs": dup})
	if len(got) != 8 {
		t.Fatalf("every top-level kind is held to one declaration: %+v", got)
	}
	for _, m := range got {
		if m.Path != "src/copy.rs" || !strings.Contains(m.Message, "this second declaration duplicates it") {
			t.Fatalf("every kind must be found in its owner and duplicated in the copy: %+v", got)
		}
	}
}

func TestRustImplIdentityIncludesTraitAndSelfType(t *testing.T) {
	owner := "struct Palette;\nimpl Palette {}\nimpl Display for Palette {}\n"
	dup := "impl Palette {}\nimpl Display for Palette {}\n"
	c := rustOnce(t, "src/lib.rs", "impl Palette", "src/lib.rs", "impl Display for Palette")
	got := rustRunAll(t, c, map[string]string{"src/lib.rs": owner, "src/copy.rs": dup})
	if len(got) != 2 {
		t.Fatalf("inherent and trait impls have distinct identities: %+v", got)
	}
	for _, m := range got {
		if m.Path != "src/copy.rs" || !strings.Contains(m.Message, "this second declaration duplicates it") {
			t.Fatalf("both impls must be found in their owner and duplicated in the copy: %+v", got)
		}
	}
}

func TestRustGenericQualifiedImplWithWhereClause(t *testing.T) {
	owner := `struct Palette<T>(T);
impl<T> crate::Convert<T> for crate::Palette<T>
where
    T: crate::fmt::Display,
{
    fn fmt(&self) {}
}
`
	c := rustOnce(t, "src/lib.rs", "impl crate::Convert for crate::Palette")
	got := rustRunAll(t, c, map[string]string{
		"src/lib.rs":  owner,
		"src/copy.rs": "impl<T> crate::Convert<T> for crate::Palette<T> where T: crate::fmt::Display {}\n",
	})
	if len(got) != 1 || got[0].Path != "src/copy.rs" {
		t.Fatalf("generic qualified impl with a where clause duplicates its listed identity: %+v", got)
	}
}

func TestRustMembersNestedFunctionsAndReturnImplsAreNotTopLevelDeclarations(t *testing.T) {
	owner := "struct Palette;\nimpl Palette {}\n"
	other := `impl Other {
    fn render() {}
    type Alias = usize;
    const LIMIT: usize = 1;
}
fn make() -> impl Display { Palette }
fn outer() { fn render() {} }
const fn compute() {}
`
	c := rustOnce(t,
		"src/lib.rs", "impl Palette",
		"src/lib.rs", "fn render",
		"src/lib.rs", "type Alias",
		"src/lib.rs", "const LIMIT",
		"src/lib.rs", "const compute",
	)
	got := rustRunAll(t, c, map[string]string{"src/lib.rs": owner, "src/other.rs": other})
	for _, m := range got {
		if m.Path == "src/other.rs" {
			t.Fatalf("a nested or non-declaration use was counted: %+v", got)
		}
	}
}

func TestRustCommentsStringsAndMacroBodiesDeclareNothing(t *testing.T) {
	owner := "fn render() {}\nstruct Palette;\n"
	other := `// fn render() {}
/// struct Palette;
/* fn render() {} /* struct Palette; */ still comment */
const TEXT: &str = r#"fn render() {} struct Palette;"#;
macro_rules! generated {
    () => { fn render() {} struct Palette; };
}
generated!(fn render());
generated! { struct Palette; }
`
	got := rustRunAll(t, rustOnce(t, "src/lib.rs", "fn render", "src/lib.rs", "struct Palette"), map[string]string{
		"src/lib.rs":   owner,
		"src/other.rs": other,
	})
	if len(got) != 0 {
		t.Fatalf("text inside comments, strings or macro bodies declares nothing: %+v", got)
	}
}

func TestRustStaticMutAndRawIdentifierDeclarations(t *testing.T) {
	c := rustOnce(t, "src/lib.rs", "static NAME", "src/lib.rs", "fn r#type")
	got := rustRunAll(t, c, map[string]string{
		"src/lib.rs":  "pub static mut NAME: usize = 0;\npub fn r#type() {}\n",
		"src/copy.rs": "static mut NAME: usize = 1;\nfn r#type() {}\n",
	})
	if len(got) != 2 {
		t.Fatalf("static mut and raw identifiers retain their declaration identities: %+v", got)
	}
	for _, m := range got {
		if m.Path != "src/copy.rs" || !strings.Contains(m.Message, "this second declaration duplicates it") {
			t.Fatalf("both owner declarations must be found, with only the copies reported as duplicates: %+v", got)
		}
	}
}

func TestRustUnlistedDuplicatesAndDifferentKindsAreNotJudged(t *testing.T) {
	got := rustRunAll(t, rustOnce(t, "src/lib.rs", "fn render"), map[string]string{
		"src/lib.rs": "fn render() {}\n",
		"src/a.rs":   "fn helper() {}\nstruct render;\n",
		"src/b.rs":   "fn helper() {}\n",
	})
	if len(got) != 0 {
		t.Fatalf("only the listed kind and name are held to one declaration: %+v", got)
	}
}

func TestRustListedDeclarationMissingFromItsFileFails(t *testing.T) {
	got := rustRunAll(t, rustOnce(t, "src/lib.rs", "fn paint"), map[string]string{
		"src/lib.rs": "fn render() {}\n",
	})
	if len(got) != 1 || got[0].Path != "src/lib.rs" || !strings.Contains(got[0].Message, "declares no top-level fn paint") {
		t.Fatalf("a listed declaration its file does not declare is stale: %+v", got)
	}
}

func TestRustListedDeclarationMovedElsewhereFails(t *testing.T) {
	got := rustRunAll(t, rustOnce(t, "src/lib.rs", "fn render"), map[string]string{
		"src/lib.rs":   "",
		"src/moved.rs": "fn render() {}\n",
	})
	if len(got) != 2 {
		t.Fatalf("a declaration that left its listed file is stale there and misplaced here: %+v", got)
	}
}

func TestRustListedFileOutsideTheTreeIsNotJudged(t *testing.T) {
	got := rustRunAll(t, rustOnce(t, "src/lib.rs", "fn render", "src/absent.rs", "fn paint"), map[string]string{
		"src/lib.rs": "fn render() {}\n",
	})
	if len(got) != 0 {
		t.Fatalf("a listed file the tree does not hold says nothing about staleness: %+v", got)
	}
	got = rustRunAll(t, rustOnce(t, "src/absent.rs", "fn render"), map[string]string{
		"src/copy.rs": "fn render() {}\n",
	})
	if len(got) != 0 {
		t.Fatalf("with its owner file absent there is no owner to duplicate: %+v", got)
	}
}

func TestRustDeclaredOnceSkipsNonRustFiles(t *testing.T) {
	got := rustRunAll(t, rustOnce(t, "src/lib.rs", "fn render"), map[string]string{
		"src/lib.rs":  "fn render() {}\n",
		"src/copy.go": "fn render() {}\n",
	})
	if len(got) != 0 {
		t.Fatalf("a non-Rust file is outside this analyzer: %+v", got)
	}
}

func TestRustDeclaredOnceConfig(t *testing.T) {
	factory, ok := rules.Lookup(rustDeclaredOnce)
	if !ok {
		t.Fatalf("type %q not registered", rustDeclaredOnce)
	}
	for _, p := range []string{
		"",
		"declarations: []",
		"declarations:\n  - path: ' '\n    decl: fn render",
		"declarations:\n  - path: src/lib.rs\n    decl: function render",
		"declarations:\n  - path: src/lib.rs\n    decl: render",
		"declarations:\n  - path: src/lib.rs\n    decl: impl",
		"declarations:\n  - path: src/lib.rs\n    decl: impl Display Palette",
		"declarations:\n  - path: src/lib.rs\n    decl: fn render\n  - path: src/copy.rs\n    decl: fn render",
		"declarations:\n  - path: src/lib.rs\n    decl: fn render\nbogus: true",
	} {
		if _, err := factory(rustParamsNode(t, p)); err == nil {
			t.Errorf("params %q must be a config error", p)
		}
	}
}

func TestRustDeclaredOnceAcceptsEveryIdentityShape(t *testing.T) {
	for _, decl := range []string{
		"fn render", "struct Palette", "enum Tone", "trait Convert",
		"impl Palette", "impl Display for Palette", "impl crate::fmt::Display for crate::Palette",
		"type Alias", "const LIMIT", "static NAME",
	} {
		mustRustChecker(t, rustDeclaredOnce, "declarations:\n  - path: src/lib.rs\n    decl: "+decl)
	}
}

func TestRustDeclaredOnceIsAScopeBoundInvariant(t *testing.T) {
	c := rustOnce(t, "src/lib.rs", "fn render")
	if w, ok := c.(rules.WholeTreeInvariant); !ok || !w.WholeTreeInvariant() {
		t.Fatal("it counts across files, so it judges the whole tree")
	}
	if !rules.IsScopeBound(c) {
		t.Fatal("it reads only the files its scope admits")
	}
}
