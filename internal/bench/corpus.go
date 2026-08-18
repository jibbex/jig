package bench

import (
	"fmt"
	"strings"
)

// generateCorpus returns n deterministic texts of about words tokens,
// so benchmark runs are reproducible across machines and time.
func generateCorpus(n, words int) []string {
	out := make([]string, n)
	for i := 0; i < n; i++ {
		var b strings.Builder
		for w := 0; w < words; w++ {
			fmt.Fprintf(&b, "token%02d%03d ", i, w)
		}
		out[i] = b.String()
	}
	return out
}

// generateQueries returns n deterministic query strings.
func generateQueries(n int) []string {
	out := make([]string, n)
	for i := 0; i < n; i++ {
		out[i] = fmt.Sprintf("token%02d%03d token%02d%03d token%02d%03d", i, i+1, i+2, i+3, i+5, i+8)
	}
	return out
}
