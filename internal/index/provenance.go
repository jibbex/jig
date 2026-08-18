package index

import (
	"crypto/sha256"
	"encoding/binary"
	"path/filepath"
	"strings"
)

// DocType classifies a file by its role in a project.
type DocType string

const (
	DocSource        DocType = "source"
	DocSpec          DocType = "spec"
	DocArchitecture  DocType = "architecture"
	DocDecision      DocType = "decision"
	DocDocumentation DocType = "documentation"
)

// docTypeFromPath classifies a path by its position in a project.
func docTypeFromPath(path string) DocType {
	lower := strings.ToLower(filepath.ToSlash(path))
	switch {
	case strings.Contains(lower, "/specs/"):
		return DocSpec
	case strings.Contains(lower, "/architecture/"):
		return DocArchitecture
	case strings.Contains(lower, "/decisions/"):
		return DocDecision
	case isSourceFile(lower):
		return DocSource
	default:
		return DocDocumentation
	}
}

func isSourceFile(lower string) bool {
	for _, ext := range []string{
		".go", ".py", ".js", ".ts", ".tsx", ".jsx", ".rs", ".c", ".cc", ".cpp",
		".cxx", ".h", ".hpp", ".java", ".rb", ".sh", ".yaml", ".yml", ".json", ".toml",
	} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

// binaryExtensions are file types whose bytes are not text; embedding
// them produces meaningless vectors, so they are skipped at index time.
var binaryExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true,
	".ico": true, ".bmp": true, ".tiff": true, ".avif": true,
	".pdf": true,
	".doc": true, ".docx": true, ".xls": true, ".xlsx": true,
	".ppt": true, ".pptx": true, ".odt": true, ".ods": true, ".odp": true,
	".zip": true, ".gz": true, ".tar": true, ".tgz": true, ".bz2": true,
	".xz": true, ".7z": true, ".rar": true, ".jar": true,
	".woff": true, ".woff2": true, ".ttf": true, ".otf": true, ".eot": true,
	".wasm": true,
	".exe":  true, ".dll": true, ".so": true, ".dylib": true, ".o": true,
	".a": true, ".class": true, ".pyc": true, ".bin": true,
	".mp3": true, ".mp4": true, ".mov": true, ".avi": true, ".wav": true,
	".flac": true, ".ogg": true, ".webm": true,
}

// lockfileNames are dependency-manifest lockfiles: reproducible build
// pins with no knowledge worth retrieving.
var lockfileNames = map[string]bool{
	"bun.lock":          true,
	"package-lock.json": true,
	"yarn.lock":         true,
	"pnpm-lock.yaml":    true,
	"Cargo.lock":        true,
	"go.sum":            true,
	"composer.lock":     true,
	"Gemfile.lock":      true,
	"poetry.lock":       true,
	"Pipfile.lock":      true,
}

// isIndexableFile reports whether a path holds text content worth
// indexing. Binary assets and dependency lockfiles are excluded.
func isIndexableFile(path string) bool {
	if binaryExtensions[strings.ToLower(filepath.Ext(path))] {
		return false
	}
	return !lockfileNames[filepath.Base(path)]
}

// pointID derives a stable uint64 point ID from chunk content, so
// re-indexing the same chunk overwrites the same point instead of
// creating a duplicate.
func pointID(text string) uint64 {
	sum := sha256.Sum256([]byte(text))
	return binary.BigEndian.Uint64(sum[:8])
}
