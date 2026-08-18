package index

import "testing"

func TestDocTypeFromPath(t *testing.T) {
	cases := map[string]DocType{
		"docs/specs/auth.md":            DocSpec,
		"docs/architecture/overview.md": DocArchitecture,
		"docs/decisions/0001-use-x.md":  DocDecision,
		"src/main.go":                   DocSource,
		"internal/config/config.go":     DocSource,
		"README.md":                     DocDocumentation,
		"docs/getting-started.md":       DocDocumentation,
	}
	for path, want := range cases {
		if got := docTypeFromPath(path); got != want {
			t.Errorf("docTypeFromPath(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestIsIndexableFile(t *testing.T) {
	cases := map[string]bool{
		"README.md":             true,
		"src/main.go":           true,
		"docs/specs/compute.md": true,
		"dist/assets/app.js":    true, // text, but the dist dir is skipped by collectFiles
		"logo.png":              false,
		"report.docx":           false,
		"font.woff2":            false,
		"pglite.wasm":           false,
		"archive.zip":           false,
		"bun.lock":              false,
		"package-lock.json":     false,
		"Cargo.lock":            false,
		"go.sum":                false,
		"IMAGE.JPG":             false, // extension match is case-insensitive
		"no-extension":          true,
	}
	for path, want := range cases {
		if got := isIndexableFile(path); got != want {
			t.Errorf("isIndexableFile(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestPointID(t *testing.T) {
	if pointID("a") != pointID("a") {
		t.Error("pointID is not deterministic")
	}
	if pointID("a") == pointID("b") {
		t.Error("different content should produce different IDs")
	}
}
