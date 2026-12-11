package typescriptscan

import "testing"

func TestScanTypeScriptDeclarationsSkipsFunctionSignatureAndBody(t *testing.T) {
	src := []byte("function make<T>(value: T): () => void { function nested() {} }\n")
	got := scanTypeScriptDeclarations(src)
	if len(got) != 1 || got[0].id != "function make" {
		t.Fatalf("function return types and bodies are not top-level declarations: %+v", got)
	}
}

func TestScanTypeScriptDeclarationsResumesAfterArrowFunctionBody(t *testing.T) {
	src := []byte("const render = () => { class Nested {} }\nclass Palette {}\n")
	got := scanTypeScriptDeclarations(src)
	if len(got) != 2 || got[0].id != "const render" || got[1].id != "class Palette" {
		t.Fatalf("an initializer body does not hide the next declaration: %+v", got)
	}
}
