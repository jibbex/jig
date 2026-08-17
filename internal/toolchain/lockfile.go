// Package toolchain manages the oneAPI toolchain lockfile and
// provides environment capture for reproducible SYCL builds.
//
// oneAPI cannot be a git submodule — it is 8.7 GB of proprietary
// prebuilt APT packages. What a submodule provides (pinned version,
// declared in-repo, reproducible from checkout) is achieved here
// through a committed lockfile and a provision command.
package toolchain

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	yaml "go.yaml.in/yaml/v3"
)

// Lockfile is the parsed representation of toolchain.lock.
type Lockfile struct {
	OneAPI OneAPILock `yaml:"oneapi"`
}

// OneAPILock pins the APT repository and the exact package set.
type OneAPILock struct {
	Repo     string            `yaml:"repo"`
	Packages map[string]string `yaml:"packages"`
}

const defaultRepo = "https://apt.repos.intel.com/oneapi"

// yamlIndent matches the indentation of the committed toolchain.lock.
// yaml.v3 defaults to four spaces; leaving it unset would rewrite the
// whole file on the next lock.
const yamlIndent = 2

// NewLockfile returns an empty lockfile with the default repo.
func NewLockfile() Lockfile {
	return Lockfile{
		OneAPI: OneAPILock{
			Repo:     defaultRepo,
			Packages: make(map[string]string),
		},
	}
}

// MarshalLockfile emits the lockfile as YAML. Map keys are sorted and
// the indent is pinned to two spaces, so a committed lockfile does not
// churn between runs or on a library upgrade.
func MarshalLockfile(l Lockfile) ([]byte, error) {
	var buf bytes.Buffer

	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(yamlIndent)
	if err := enc.Encode(l); err != nil {
		return nil, fmt.Errorf("marshal lockfile: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("marshal lockfile: %w", err)
	}

	return buf.Bytes(), nil
}

// ParseLockfile parses YAML lockfile content into a Lockfile. Unknown
// and duplicate keys are rejected so a malformed lockfile fails loudly
// rather than silently pinning fewer packages than it appears to.
func ParseLockfile(data string) (Lockfile, error) {
	lf := NewLockfile()

	dec := yaml.NewDecoder(strings.NewReader(data))
	dec.KnownFields(true)

	// An empty lockfile is valid: nothing is pinned yet.
	if err := dec.Decode(&lf); err != nil && !errors.Is(err, io.EOF) {
		return Lockfile{}, fmt.Errorf("parse lockfile: %w", err)
	}
	if lf.OneAPI.Packages == nil {
		lf.OneAPI.Packages = make(map[string]string)
	}

	return lf, nil
}

// PackageDiff represents the result of comparing installed vs locked packages.
type PackageDiff struct {
	Matched []PackageMatch `json:"matched"`
	Missing []PackageEntry `json:"missing"`
	Drifted []PackageDrift `json:"drifted"`
	Extra   []PackageEntry `json:"extra"`
}

// PackageMatch is a package that is installed and matches the lock.
type PackageMatch struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// PackageEntry is a name→version pair.
type PackageEntry struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// PackageDrift is a package where installed and locked versions differ.
type PackageDrift struct {
	Name      string `json:"name"`
	Locked    string `json:"locked"`
	Installed string `json:"installed"`
}

// OK returns true if there is no drift and no missing packages.
func (d PackageDiff) OK() bool {
	return len(d.Missing) == 0 && len(d.Drifted) == 0
}

// Summary returns a human-readable one-liner.
func (d PackageDiff) Summary() string {
	parts := []string{fmt.Sprintf("%d matched", len(d.Matched))}
	if len(d.Missing) > 0 {
		parts = append(parts, fmt.Sprintf("%d missing", len(d.Missing)))
	}
	if len(d.Drifted) > 0 {
		parts = append(parts, fmt.Sprintf("%d drifted", len(d.Drifted)))
	}
	if len(d.Extra) > 0 {
		parts = append(parts, fmt.Sprintf("%d extra", len(d.Extra)))
	}
	return strings.Join(parts, ", ")
}
