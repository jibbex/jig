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

// pointID derives a stable uint64 point ID from chunk content, so
// re-indexing the same chunk overwrites the same point instead of
// creating a duplicate.
func pointID(text string) uint64 {
	sum := sha256.Sum256([]byte(text))
	return binary.BigEndian.Uint64(sum[:8])
}
