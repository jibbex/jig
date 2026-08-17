// Package model manages the model registry, resolution, import, pull,
// and verification. Models live under $XDG_DATA_HOME/jig/models/
// and are referenced everywhere else by logical name.
package model

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jibbex/jig/internal/config/xdgpath"
	yaml "go.yaml.in/yaml/v3"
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
	Name       string `json:"name"`
	Publisher  string `json:"publisher"`
	Repo       string `json:"repo"`
	File       string `json:"file"`
	SHA256     string `json:"sha256"`
	Size       int64  `json:"size"`
	Source     string `json:"source"`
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

// LoadRegistry reads the model registry from the given path.
func LoadRegistry(path string) (Registry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Registry{}, fmt.Errorf("read %s: %w", path, err)
	}
	return ParseRegistry(string(data))
}

// ParseRegistry parses YAML registry content. Unknown and duplicate
// keys are rejected: a misspelled field would otherwise leave the
// corresponding entry silently empty.
func ParseRegistry(data string) (Registry, error) {
	var reg Registry

	dec := yaml.NewDecoder(strings.NewReader(data))
	dec.KnownFields(true)

	// An empty registry is valid: no models are declared yet.
	if err := dec.Decode(&reg); err != nil && !errors.Is(err, io.EOF) {
		return Registry{}, fmt.Errorf("parse registry: %w", err)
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

// MarshalRegistry emits the registry as YAML. The indent is pinned to
// two spaces to match the committed benchmarks/models.yaml; yaml.v3
// would otherwise default to four and rewrite the whole file.
func MarshalRegistry(r Registry) ([]byte, error) {
	var buf bytes.Buffer

	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(r); err != nil {
		return nil, fmt.Errorf("marshal registry: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("marshal registry: %w", err)
	}

	return buf.Bytes(), nil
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

// ErrHashMismatch reports a file whose contents do not match the hash
// the registry declares for that model.
var ErrHashMismatch = errors.New("sha256 mismatch")

// Import adopts a pre-existing file by hashing it in place and
// registering it. This avoids re-downloading ~1 GB when a model
// is already on disk.
//
// When the registry declares a sha256 for the entry, a source file
// that does not match it is rejected rather than adopted: an import
// that recorded whatever it found would make the later Verify
// tautological.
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

	if entry.SHA256 != "" && entry.SHA256 != hash {
		return nil, fmt.Errorf("%w: %s declares %s, %s hashes to %s",
			ErrHashMismatch, entry.Name, entry.SHA256, sourcePath, hash)
	}

	// Link or copy. Either path reproduces the source bytes exactly,
	// so the hash above still describes dst afterwards.
	if sourcePath != dst {
		if _, err := os.Stat(dst); err == nil {
			// Something is already installed at dst. It is only the
			// same model if it hashes the same; adopting the source's
			// hash for a different file would produce a sidecar that
			// describes bytes that are not there.
			dstHash, err := HashFile(dst)
			if err != nil {
				return nil, fmt.Errorf("hash existing model: %w", err)
			}
			if dstHash != hash {
				return nil, fmt.Errorf("%w: %s already holds a different file (%s); remove it first with: jig model rm %s",
					ErrHashMismatch, dst, dstHash, entry.Name)
			}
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
		ImportedAt: time.Now().UTC().Format(time.RFC3339),
	}

	if err := writeMeta(entry.MetaPath(), meta); err != nil {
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
