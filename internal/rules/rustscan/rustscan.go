// Package rustscan implements lexical analyzers for Rust source. It recognizes
// declarations without expanding macros or resolving names; files whose name
// does not end in .rs yield no findings.
package rustscan

import (
	"strings"

	"github.com/buildfoundry-nz/formwork/internal/scan"
)

func isRust(f *scan.File) bool {
	return strings.HasSuffix(f.Path(), ".rs")
}
