package toolchain

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/jibbex/jig/internal/config/xdgpath"
)

// LockfilePath returns the path to toolchain.lock. It looks in the
// current directory first (repo root), then falls back to the XDG
// config directory for out-of-tree usage.
func LockfilePath() string {
	cwd, err := os.Getwd()
	if err == nil {
		p := filepath.Join(cwd, "toolchain.lock")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return filepath.Join(xdgpath.Config(), "toolchain.lock")
}

// WriteLockfile writes the lockfile to the given path.
func WriteLockfile(path string, lf Lockfile) error {
	content, err := MarshalLockfile(lf)
	if err != nil {
		return err
	}
	return os.WriteFile(path, content, 0o644)
}

// ReadLockfile reads and parses a lockfile from the given path.
func ReadLockfile(path string) (Lockfile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Lockfile{}, fmt.Errorf("read lockfile %s: %w", path, err)
	}
	return ParseLockfile(string(data))
}

// Verify compares the installed package set against the lockfile.
func Verify() (PackageDiff, Lockfile, error) {
	path := LockfilePath()
	lf, err := ReadLockfile(path)
	if err != nil {
		return PackageDiff{}, Lockfile{}, fmt.Errorf("read lockfile: %w", err)
	}

	installed, err := InstalledMap()
	if err != nil {
		return PackageDiff{}, lf, fmt.Errorf("query installed: %w", err)
	}

	diff := Diff(lf, installed)
	return diff, lf, nil
}

// InstallResult records what happened during provisioning.
type InstallResult struct {
	Installed []string `json:"installed"`
	Upgraded  []string `json:"upgraded"`
	Skipped   []string `json:"skipped"`
	Errors    []string `json:"errors,omitempty"`
}

// Install provisions the pinned package set from Intel's APT repository.
func Install(lf Lockfile) (InstallResult, error) {
	var result InstallResult

	if err := ensureAptRepo(lf.OneAPI.Repo); err != nil {
		return result, fmt.Errorf("configure apt repo: %w", err)
	}

	if err := runApt("update"); err != nil {
		return result, fmt.Errorf("apt-get update: %w", err)
	}

	for name, ver := range lf.OneAPI.Packages {
		pkg := fmt.Sprintf("%s=%s", name, ver)
		if err := runApt("install", "-y", pkg); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", pkg, err))
			continue
		}
		result.Installed = append(result.Installed, pkg)
	}

	return result, nil
}

func ensureAptRepo(repoURL string) error {
	keyringPath := "/usr/share/keyrings/intel-oneapi-archive-keyring.gpg"
	sourcePath := "/etc/apt/sources.list.d/oneAPI.list"

	if _, err := os.Stat(sourcePath); err == nil {
		return nil
	}

	keyURL := repoURL + "/intel-oneapi-archive-keyring.gpg"
	cmd := exec.Command("bash", "-c", fmt.Sprintf("curl -fsSL %s -o %s", keyURL, keyringPath))
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("download key: %w (%s)", err, string(out))
	}

	sourceLine := fmt.Sprintf("deb [signed-by=%s] %s all main\n", keyringPath, repoURL)
	if err := os.WriteFile(sourcePath, []byte(sourceLine), 0o644); err != nil {
		return fmt.Errorf("write source list: %w", err)
	}

	return nil
}

func runApt(args ...string) error {
	all := append([]string{"apt-get"}, args...)
	cmd := exec.Command("sudo", all...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
