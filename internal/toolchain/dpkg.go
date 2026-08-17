package toolchain

import (
	"fmt"
	"os/exec"
	"sort"
	"strings"
)

// InstalledPackage represents a dpkg-installed package.
type InstalledPackage struct {
	Name    string
	Version string
}

// QueryInstalled returns all installed intel-oneapi-* packages.
func QueryInstalled() ([]InstalledPackage, error) {
	out, err := exec.Command("dpkg-query", "-W", "-f=${Package}\t${Version}\n", "intel-oneapi-*").Output()
	if err != nil {
		return nil, fmt.Errorf("dpkg-query failed: %w", err)
	}

	var pkgs []InstalledPackage
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) < 2 {
			continue
		}
		pkgs = append(pkgs, InstalledPackage{
			Name:    strings.TrimSpace(parts[0]),
			Version: strings.TrimSpace(parts[1]),
		})
	}

	sort.Slice(pkgs, func(i, j int) bool {
		return pkgs[i].Name < pkgs[j].Name
	})

	return pkgs, nil
}

// QueryPackage returns the installed version of a single package, or "" if not installed.
func QueryPackage(name string) (string, error) {
	out, err := exec.Command("dpkg-query", "-W", "-f=${Version}", name).Output()
	if err != nil {
		return "", nil // not installed
	}
	return strings.TrimSpace(string(out)), nil
}

// InstalledMap returns a name→version map of all installed oneAPI packages.
func InstalledMap() (map[string]string, error) {
	pkgs, err := QueryInstalled()
	if err != nil {
		return nil, err
	}
	m := make(map[string]string, len(pkgs))
	for _, p := range pkgs {
		m[p.Name] = p.Version
	}
	return m, nil
}
