package preprocess

import (
	"strings"
	"testing"
)

func TestDecommentTypeScript(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"line comment blanked": {
			in:   "const value = 1; // trailing comment\n",
			want: "const value = 1; " + sp("// trailing comment") + "\n",
		},
		"block comment blanked": {
			in:   "const value = /* comment */ 1;\n",
			want: "const value = " + sp("/* comment */") + " 1;\n",
		},
		"doc comment blanked": {
			in:   "/** Documentation\nmore */\nfunction documented() {}\n",
			want: sp("/** Documentation") + "\n" + sp("more */") + "\nfunction documented() {}\n",
		},
		"block comments do not nest": {
			in:   "/* outer /* inner */ const value = 1;\n",
			want: sp("/* outer /* inner */") + " const value = 1;\n",
		},
		"unterminated block comment runs to EOF": {
			in:   "const value = 1; /* never\nclosed\n",
			want: "const value = 1; " + sp("/* never") + "\n" + sp("closed") + "\n",
		},
		"double quoted string contents blanked": {
			in:   `const s = "a\"b // not a comment"; // real` + "\n",
			want: `const s = "` + sp(`a\"b // not a comment`) + `"; ` + sp("// real") + "\n",
		},
		"single quoted string contents blanked": {
			in:   `const s = 'it\'s /* text */'; // real` + "\n",
			want: `const s = '` + sp(`it\'s /* text */`) + `'; ` + sp("// real") + "\n",
		},
		"unterminated string stops at newline": {
			in:   "const s = 'broken\nconst value = 1; // real\n",
			want: "const s = '" + sp("broken") + "\nconst value = 1; " + sp("// real") + "\n",
		},
		"template text blanked": {
			in:   "const s = `hello // not a comment`; // real\n",
			want: "const s = `" + sp("hello // not a comment") + "`; " + sp("// real") + "\n",
		},
		"template interpolation remains executable": {
			in:   "const s = `hello ${name /* real */}`; // real\n",
			want: "const s = `" + sp("hello ") + "${name " + sp("/* real */") + "}`; " + sp("// real") + "\n",
		},
		"nested template interpolation": {
			in:   "const s = `outer ${`inner ${value}`}`;\n",
			want: "const s = `" + sp("outer ") + "${`" + sp("inner ") + "${value}`}`;\n",
		},
		"template braces in text stay blank": {
			in:   "const s = `{ /* text */ } ${value}`;\n",
			want: "const s = `" + sp("{ /* text */ } ") + "${value}`;\n",
		},
		"regular expression contents blanked": {
			in:   `const pattern = /https?:\/\/example[/*]+/gi; // real` + "\n",
			want: `const pattern = /` + sp(`https?:\/\/example[/*]+`) + `/gi; ` + sp("// real") + "\n",
		},
		"regular expression after return": {
			in:   `function match() { return /\/\//; } // real` + "\n",
			want: `function match() { return /` + sp(`\/\/`) + `/; } ` + sp("// real") + "\n",
		},
		"division does not open a regular expression": {
			in:   "const ratio = total / count; // real\n",
			want: "const ratio = total / count; " + sp("// real") + "\n",
		},
		"multiline template preserves line positions": {
			in:   "const s = `first\n// second`;\nconst value = 1;\n",
			want: "const s = `" + sp("first") + "\n" + sp("// second") + "`;\nconst value = 1;\n",
		},
		"standalone CR preserved": {
			in:   "a /* comment\rmore */ b\r// line\rc\n",
			want: "a " + sp("/* comment") + "\r" + sp("more */") + " b\r" + sp("// line") + "\rc\n",
		},
		"empty input": {in: "", want: ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := string(DecommentTypeScript([]byte(c.in)))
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

func TestDecommentTypeScriptDoesNotMutateInput(t *testing.T) {
	in := []byte("const value = 1; // comment\n")
	orig := string(in)
	_ = DecommentTypeScript(in)
	if string(in) != orig {
		t.Fatal("input mutated")
	}
}

func TestDecommentTypeScriptRegistered(t *testing.T) {
	if _, ok := Lookup("decomment-typescript"); !ok {
		t.Fatal("decomment-typescript is not registered")
	}
}
