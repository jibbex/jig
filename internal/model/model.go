// Package model manages the model registry, resolution, import, pull,
// and verification. Models live under $XDG_DATA_HOME/jig/models/
// and are referenced everywhere else by logical name.
package model

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jibbex/jig/internal/config/xdgpath"
)

// Role is the model's purpose: llm or embed.
type Role string

const (
	RoleLLM   Role = "llm"
	RoleEmbed Role = "embed"
)

// Entry is a single model in the registry.
type Entry struct {
	Name      string `yaml:"name" json:"name"`
	Publisher string `yaml:"publisher" json:"publisher"`
	Repo      string `yaml:"repo" json:"repo"`
	File      string `yaml:"file" json:"file"`
	Quant     string `yaml:"quant" json:"quant"`
	Role      Role   `yaml:"role" json:"role"`
	SHA256    string `yaml:"sha256" json:"sha256"`
	Source    string `yaml:"source" json:"source"`
}

// Registry is the full model list.
type Registry struct {
	Entries []Entry `yaml:"models" json:"models"`
}

// ModelMeta is the sidecar metadata written next to each model file.
type ModelMeta struct {
	Name      string `json:"name"`
	Publisher string `json:"publisher"`
	Repo      string `json:"repo"`
	File      string `json:"file"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	Source    string `json:"source"`
	ImportedAt string `json:"imported_at"`
}

// ResolvePath returns the filesystem path for a model entry.
func (e Entry) ResolvePath() string {
	return xdgpath.ModelPath(e.Publisher, e.Repo, e.File)
}

// MetaPath returns the sidecar metadata path.
func (e Entry) MetaPath() string {
	return xdgpath.ModelMetaPath(e.Publisher, e.Repo, e.File)
}

// Exists reports whether the model file is on disk.
func (e Entry) Exists() bool {
	_, err := os.Stat(e.ResolvePath())
	return err == nil
}

// LoadRegistry reads benchmarks/models.yaml from the given path.
func LoadRegistry(path string) (Registry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Registry{}, fmt.Errorf("read models.yaml: %w", err)
	}
	return ParseRegistry(string(data))
}

// ParseRegistry parses YAML registry content.
func ParseRegistry(data string) (Registry, error) {
	var reg Registry
	lines := strings.Split(data, "\n")
	inModels := false

	for _, line := range lines {
		// strip comments
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if line == "models:" {
			inModels = true
			continue
		}

		if !inModels {
			continue
		}

		// Each entry starts with "- name:"
		if strings.HasPrefix(line, "- name:") {
			entry := Entry{}
			entry.Name = strings.TrimSpace(strings.TrimPrefix(line, "- name:"))
			reg.Entries = append(reg.Entries, entry)
			continue
		}

		// Subsequent fields for the last entry
		if len(reg.Entries) == 0 {
			continue
		}
		entry := &reg.Entries[len(reg.Entries)-1]

		for _, field := range []string{"publisher:", "repo:", "file:", "quant:", "role:", "sha256:", "source:"} {
			if strings.HasPrefix(line, field) {
				val := strings.TrimSpace(strings.TrimPrefix(line, field))
				val = trimQuotes(val)
				switch field {
				case "publisher:":
					entry.Publisher = val
				case "repo:":
					entry.Repo = val
				case "file:":
					entry.File = val
				case "quant:":
					entry.Quant = val
				case "role:":
					entry.Role = Role(val)
				case "sha256:":
					entry.SHA256 = val
				case "source:":
					entry.Source = val
				}
				break
			}
		}
	}

	return reg, nil
}

// Lookup finds a model by logical name.
func (r Registry) Lookup(name string) (Entry, bool) {
	for _, e := range r.Entries {
		if e.Name == name {
			return e, true
		}
	}
	return Entry{}, false
}

// LookupByRole returns all models with the given role.
func (r Registry) LookupByRole(role Role) []Entry {
	var result []Entry
	for _, e := range r.Entries {
		if e.Role == role {
			result = append(result, e)
		}
	}
	return result
}

// MarshalYAML emits the registry as YAML.
func (r Registry) MarshalYAML() string {
	var b strings.Builder
	b.WriteString("models:\n")
	for _, e := range r.Entries {
		b.WriteString("  - name: ")
		b.WriteString(e.Name)
		b.WriteString("\n")
		b.WriteString("    publisher: ")
		b.WriteString(e.Publisher)
		b.WriteString("\n")
		b.WriteString("    repo: ")
		b.WriteString(e.Repo)
		b.WriteString("\n")
		b.WriteString("    file: ")
		b.WriteString(e.File)
		b.WriteString("\n")
		b.WriteString("    quant: ")
		b.WriteString(e.Quant)
		b.WriteString("\n")
		b.WriteString("    role: ")
		b.WriteString(string(e.Role))
		b.WriteString("\n")
		b.WriteString("    sha256: ")
		b.WriteString(e.SHA256)
		b.WriteString("\n")
		b.WriteString("    source: ")
		b.WriteString(e.Source)
		b.WriteString("\n")
	}
	return b.String()
}

// HashFile computes the SHA-256 of a file.
func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("hash %s: %w", path, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Import adopts a pre-existing file by hashing it in place and
// registering it. This avoids re-downloading ~1 GB when a model
// is already on disk.
func Import(entry Entry, sourcePath string) (*ModelMeta, error) {
	// Resolve symlinks — HF cache uses snapshots/ symlinks pointing to blobs/
	resolved, err := filepath.EvalSymlinks(sourcePath)
	if err != nil {
		return nil, fmt.Errorf("resolve symlink: %w", err)
	}
	sourcePath = resolved

	dst := entry.ResolvePath()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return nil, fmt.Errorf("create model dir: %w", err)
	}

	// Hash the source file
	hash, err := HashFile(sourcePath)
	if err != nil {
		return nil, fmt.Errorf("hash source: %w", err)
	}

	// Link or copy
	if sourcePath != dst {
		if _, err := os.Stat(dst); err == nil {
			// already exists, skip copy
		} else {
			// Try hard link first, fall back to copy
			if err := os.Link(sourcePath, dst); err != nil {
				if err := copyFile(sourcePath, dst); err != nil {
					return nil, fmt.Errorf("copy model: %w", err)
				}
			}
		}
	}

	// Write sidecar metadata
	info, err := os.Stat(dst)
	if err != nil {
		return nil, fmt.Errorf("stat imported model: %w", err)
	}
	meta := &ModelMeta{
		Name:       entry.Name,
		Publisher:  entry.Publisher,
		Repo:       entry.Repo,
		File:       entry.File,
		SHA256:     hash,
		Size:       info.Size(),
		Source:     "import",
		ImportedAt: filepath.Base(sourcePath),
	}

	metaPath := entry.MetaPath()
	metaData := metaToJSON(meta)
	if err := os.WriteFile(metaPath, []byte(metaData), 0o644); err != nil {
		return nil, fmt.Errorf("write meta: %w", err)
	}

	return meta, nil
}

// Verify checks a model's hash against its sidecar metadata.
func Verify(entry Entry) (bool, string, error) {
	path := entry.ResolvePath()
	if _, err := os.Stat(path); err != nil {
		return false, "", fmt.Errorf("model not found: %s", path)
	}

	hash, err := HashFile(path)
	if err != nil {
		return false, "", err
	}

	// Load sidecar meta
	meta, err := loadMeta(entry.MetaPath())
	if err != nil {
		return false, hash, fmt.Errorf("no sidecar metadata: %w", err)
	}

	if meta.SHA256 != hash {
		return false, hash, nil
	}

	// If registry has a sha256, check that too
	if entry.SHA256 != "" && entry.SHA256 != hash {
		return false, hash, nil
	}

	return true, hash, nil
}

// ListInstalled returns entries that have files on disk.
func ListInstalled(reg Registry) []Entry {
	var installed []Entry
	for _, e := range reg.Entries {
		if e.Exists() {
			installed = append(installed, e)
		}
	}
	return installed
}

func copyFile(src, dst string) error {
	srcF, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcF.Close()

	dstF, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer dstF.Close()

	_, err = io.Copy(dstF, srcF)
	return err
}

func trimQuotes(s string) string {
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	return s
}
