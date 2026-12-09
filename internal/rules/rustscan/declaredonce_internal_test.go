package rustscan

import "testing"

func TestScanRustDeclarationsSkipsFunctionSignatureAndBody(t *testing.T) {
	src := []byte("fn make() -> impl Display { fn nested() {} }\n")
	got := scanRustDeclarations(src)
	if len(got) != 1 || got[0].id != "fn make" {
		t.Fatalf("function return types and bodies are not top-level declarations: %+v", got)
	}
}
