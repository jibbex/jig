package toolchain

import (
	"fmt"
	"sort"
	"strings"
)

// Diff compares the installed package set against the lockfile.
// It reports matched, missing (locked but not installed), drifted
// (installed but wrong version), and extra (installed but not locked).
func Diff(lf Lockfile, installed map[string]string) PackageDiff {
	var diff PackageDiff

	// Locked packages: check against installed
	lockedKeys := make([]string, 0, len(lf.OneAPI.Packages))
	for k := range lf.OneAPI.Packages {
		lockedKeys = append(lockedKeys, k)
	}
	sort.Strings(lockedKeys)

	for _, name := range lockedKeys {
		lockedVer := lf.OneAPI.Packages[name]
		instVer, ok := installed[name]
		if !ok {
			diff.Missing = append(diff.Missing, PackageEntry{Name: name, Version: lockedVer})
		} else if instVer == lockedVer {
			diff.Matched = append(diff.Matched, PackageMatch{Name: name, Version: instVer})
		} else {
			diff.Drifted = append(diff.Drifted, PackageDrift{
				Name:      name,
				Locked:    lockedVer,
				Installed: instVer,
			})
		}
	}

	// Extra: installed packages not in the lock
	for name, ver := range installed {
		if _, ok := lf.OneAPI.Packages[name]; !ok {
			diff.Extra = append(diff.Extra, PackageEntry{Name: name, Version: ver})
		}
	}
	sort.Slice(diff.Extra, func(i, j int) bool {
		return diff.Extra[i].Name < diff.Extra[j].Name
	})

	return diff
}

// CaptureLockfile builds a Lockfile from the currently installed oneAPI packages.
// Only the core build-critical packages are included — not all 110 APT packages.
func CaptureLockfile() (Lockfile, error) {
	installed, err := InstalledMap()
	if err != nil {
		return Lockfile{}, fmt.Errorf("query installed packages: %w", err)
	}

	// Core packages needed for a SYCL build. We capture the full set
	// of top-level packages (not -dev sub-packages which are dependencies).
	corePkgs := []string{
		"intel-oneapi-compiler-dpcpp-cpp",
		"intel-oneapi-mkl-devel",
		"intel-oneapi-tbb-devel",
		"intel-oneapi-openmp-2026.1",
		"intel-oneapi-common-vars",
		"intel-oneapi-common-oneapi-vars",
		"intel-oneapi-ccl-devel",
	}

	lf := NewLockfile()
	for _, pkg := range corePkgs {
		// Try exact name first
		if ver, ok := installed[pkg]; ok {
			lf.OneAPI.Packages[pkg] = ver
			continue
		}
		// Try with version suffix
		for name, ver := range installed {
			if name == pkg || strings.HasPrefix(name, pkg) {
				lf.OneAPI.Packages[pkg] = ver
				break
			}
		}
	}

	// If we got nothing, capture all oneapi packages
	if len(lf.OneAPI.Packages) == 0 {
		for name, ver := range installed {
			lf.OneAPI.Packages[name] = ver
		}
	}

	return lf, nil
}
