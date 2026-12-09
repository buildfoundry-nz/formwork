package preprocess

import (
	"strings"
	"testing"
)

func TestDecommentRust(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"line comment blanked": {
			in:   "fn main() {} // trailing comment\n",
			want: "fn main() {} " + sp("// trailing comment") + "\n",
		},
		"outer doc line comment blanked": {
			in:   "/// Documentation\nfn documented() {}\n",
			want: sp("/// Documentation") + "\nfn documented() {}\n",
		},
		"inner doc line comment blanked": {
			in:   "//! Crate documentation\n",
			want: sp("//! Crate documentation") + "\n",
		},
		"nested block comment blanked": {
			in:   "a /* outer /* inner */ still outer */ b\n",
			want: "a " + sp("/* outer /* inner */ still outer */") + " b\n",
		},
		"outer doc block comment blanked": {
			in:   "/** Documentation\nmore */\nfn documented() {}\n",
			want: sp("/** Documentation") + "\n" + sp("more */") + "\nfn documented() {}\n",
		},
		"inner doc block comment blanked": {
			in:   "/*! Crate documentation */\n",
			want: sp("/*! Crate documentation */") + "\n",
		},
		"unterminated block comment runs to EOF": {
			in:   "a /* never /* nested\nclosed\n",
			want: "a " + sp("/* never /* nested") + "\n" + sp("closed") + "\n",
		},
		"interpreted string contents blanked": {
			in:   `let s = "a\"b // not a comment"; // real` + "\n",
			want: `let s = "` + sp(`a\"b // not a comment`) + `"; ` + sp("// real") + "\n",
		},
		"raw string contents blanked": {
			in:   `let s = r#"// not a comment /* either */"#; // real` + "\n",
			want: `let s = r#"` + sp(`// not a comment /* either */`) + `"#; ` + sp("// real") + "\n",
		},
		"raw string with several hashes blanked": {
			in:   "let s = r##\"contains \"# and // text\"##;\n",
			want: "let s = r##\"" + sp(`contains "# and // text`) + "\"##;\n",
		},
		"raw byte string contents blanked": {
			in:   `let s = br#"/* bytes */"#;` + "\n",
			want: `let s = br#"` + sp("/* bytes */") + `"#;` + "\n",
		},
		"raw C string contents blanked": {
			in:   `let s = cr#"// C bytes"#;` + "\n",
			want: `let s = cr#"` + sp("// C bytes") + `"#;` + "\n",
		},
		"byte string contents blanked": {
			in:   `let s = b"bytes // text";` + "\n",
			want: `let s = b"` + sp("bytes // text") + `";` + "\n",
		},
		"character contents blanked": {
			in:   "let slash = '/'; let escaped = '\\''; // real\n",
			want: "let slash = ' '; let escaped = '" + sp(`\'`) + "'; " + sp("// real") + "\n",
		},
		"Unicode character contents blanked": {
			in:   "let crab = '🦀'; // real\n",
			want: "let crab = '" + sp("🦀") + "'; " + sp("// real") + "\n",
		},
		"unterminated raw string contents run to EOF": {
			in:   "let s = r#\"first\n// second",
			want: "let s = r#\"" + sp("first") + "\n" + sp("// second"),
		},
		"lifetime is not a character literal": {
			in:   "fn borrow<'a>(x: &'a str) {} // real\n",
			want: "fn borrow<'a>(x: &'a str) {} " + sp("// real") + "\n",
		},
		"raw identifier is not a raw string": {
			in:   "let r#type = 1; // real\n",
			want: "let r#type = 1; " + sp("// real") + "\n",
		},
		"multiline literals preserve line positions": {
			in:   "let s = r#\"first\n// second\"#;\nlet x = 1;\n",
			want: "let s = r#\"" + sp("first") + "\n" + sp("// second") + "\"#;\nlet x = 1;\n",
		},
		"standalone CR preserved": {
			in:   "a /* comment\rmore */ b\r// line\rc\n",
			want: "a " + sp("/* comment") + "\r" + sp("more */") + " b\r" + sp("// line") + "\rc\n",
		},
		"empty input": {in: "", want: ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := string(DecommentRust([]byte(c.in)))
			if got != c.want {
				t.Fatalf("got  %q\nwant %q", got, c.want)
			}
			if len(got) != len(c.in) {
				t.Fatalf("byte length changed: %d -> %d", len(c.in), len(got))
			}
			if strings.Count(got, "\n") != strings.Count(c.in, "\n") {
				t.Fatalf("line count changed: %d -> %d", strings.Count(c.in, "\n"), strings.Count(got, "\n"))
			}
		})
	}
}

func TestDecommentRustDoesNotMutateInput(t *testing.T) {
	in := []byte("fn main() {} // comment\n")
	orig := string(in)
	_ = DecommentRust(in)
	if string(in) != orig {
		t.Fatal("input mutated")
	}
}

func TestDecommentRustRegistered(t *testing.T) {
	if _, ok := Lookup("decomment-rust"); !ok {
		t.Fatal("decomment-rust is not registered")
	}
}
