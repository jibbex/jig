// Package toolchain manages the oneAPI toolchain lockfile and
// provides environment capture for reproducible SYCL builds.
//
// oneAPI cannot be a git submodule — it is 8.7 GB of proprietary
// prebuilt APT packages. What a submodule provides (pinned version,
// declared in-repo, reproducible from checkout) is achieved here
// through a committed lockfile and a provision command.
package toolchain

import (
	"fmt"
	"sort"
	"strings"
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

// NewLockfile returns an empty lockfile with the default repo.
func NewLockfile() Lockfile {
	return Lockfile{
		OneAPI: OneAPILock{
			Repo:     defaultRepo,
			Packages: make(map[string]string),
		},
	}
}

// MarshalYAML emits the lockfile as YAML. Sorted for determinism.
func (l Lockfile) MarshalYAML() string {
	var b strings.Builder
	b.WriteString("oneapi:\n")
	b.WriteString("  repo: ")
	b.WriteString(l.OneAPI.Repo)
	b.WriteString("\n")
	b.WriteString("  packages:\n")

	keys := make([]string, 0, len(l.OneAPI.Packages))
	for k := range l.OneAPI.Packages {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		b.WriteString("    ")
		b.WriteString(k)
		b.WriteString(": ")
		b.WriteString(l.OneAPI.Packages[k])
		b.WriteString("\n")
	}
	return b.String()
}

// ParseLockfile parses YAML lockfile content into a Lockfile.
func ParseLockfile(data string) (Lockfile, error) {
	lf := NewLockfile()

	lines := strings.Split(data, "\n")
	inPackages := false

	for _, line := range lines {
		trimmed := strings.TrimRight(line, "\r")

		// strip comments
		if idx := strings.Index(trimmed, "#"); idx >= 0 {
			trimmed = trimmed[:idx]
		}

		if strings.TrimSpace(trimmed) == "" {
			continue
		}

		// Detect section by indentation
		indent := len(trimmed) - len(strings.TrimLeft(trimmed, " "))
		trimmed = strings.TrimSpace(trimmed)

		if indent == 0 && trimmed == "oneapi:" {
			inPackages = false
			continue
		}

		if indent == 2 {
			if strings.HasPrefix(trimmed, "repo:") {
				lf.OneAPI.Repo = strings.TrimSpace(strings.TrimPrefix(trimmed, "repo:"))
				inPackages = false
			} else if trimmed == "packages:" {
				inPackages = true
			}
			continue
		}

		if indent == 4 && inPackages {
			colon := strings.Index(trimmed, ":")
			if colon < 0 {
				continue
			}
			pkg := strings.TrimSpace(trimmed[:colon])
			ver := strings.TrimSpace(trimmed[colon+1:])
			if pkg != "" && ver != "" {
				lf.OneAPI.Packages[pkg] = ver
			}
		}
	}

	return lf, nil
}

// PackageDiff represents the result of comparing installed vs locked packages.
type PackageDiff struct {
	Matched  []PackageMatch `json:"matched"`
	Missing  []PackageEntry `json:"missing"`
	Drifted  []PackageDrift `json:"drifted"`
	Extra    []PackageEntry `json:"extra"`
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
	Name       string `json:"name"`
	Locked     string `json:"locked"`
	Installed  string `json:"installed"`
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
