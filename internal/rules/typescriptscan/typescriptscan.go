// Package typescriptscan implements lexical analyzers for TypeScript source.
// It recognizes declarations without resolving modules or types; files whose
// names do not end in .ts, .tsx, .mts or .cts yield no findings.
package typescriptscan

import (
	"strings"

	"github.com/buildfoundry-nz/formwork/internal/scan"
)

func isTypeScript(f *scan.File) bool {
	path := f.Path()
	for _, suffix := range []string{".ts", ".tsx", ".mts", ".cts"} {
		if strings.HasSuffix(path, suffix) {
			return true
		}
	}
	return false
}
