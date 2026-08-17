package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jibbex/jig/internal/config/xdgpath"
)

// An installed jig runs from wherever the user happens to be, so the
// registry must resolve without a jig checkout in the working
// directory's ancestry.
func TestRegistryPathFallsBackToConfigDir(t *testing.T) {
	t.Chdir(t.TempDir())

	cfgHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfgHome)
	xdgpath.Reset()
	t.Cleanup(xdgpath.Reset)

	installed := xdgpath.ModelsRegistryFile()
	if err := os.MkdirAll(filepath.Dir(installed), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(installed, []byte("models:\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := registryPath()
	if err != nil {
		t.Fatalf("registryPath: %v", err)
	}
	if got != installed {
		t.Errorf("registryPath = %q, want %q", got, installed)
	}
}

func TestRegistryPathErrorsWhenMissing(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	xdgpath.Reset()
	t.Cleanup(xdgpath.Reset)

	if _, err := registryPath(); err == nil {
		t.Fatal("registryPath succeeded with no registry anywhere")
	}
}

func TestRegistryPathEnvOverride(t *testing.T) {
	custom := filepath.Join(t.TempDir(), "custom.yaml")
	t.Setenv("JIG_MODELS_REGISTRY", custom)

	got, err := registryPath()
	if err != nil {
		t.Fatalf("registryPath: %v", err)
	}
	if got != custom {
		t.Errorf("registryPath = %q, want %q", got, custom)
	}
}

// Inside the checkout, the working copy of the registry wins so that
// edits take effect without an install step.
func TestRegistryPathPrefersRepoCheckout(t *testing.T) {
	root, ok := findRepoRoot()
	if !ok {
		t.Skip("not running inside the jig checkout")
	}

	got, err := registryPath()
	if err != nil {
		t.Fatalf("registryPath: %v", err)
	}
	want := filepath.Join(root, "benchmarks", "models.yaml")
	if got != want {
		t.Errorf("registryPath = %q, want %q", got, want)
	}
}

// findRepoRoot must locate the checkout from a nested directory, not
// just from the root itself.
func TestFindRepoRootFromSubdirectory(t *testing.T) {
	root, ok := findRepoRoot()
	if !ok {
		t.Skip("not running inside the jig checkout")
	}

	nested := filepath.Join(root, "internal", "model")
	t.Chdir(nested)

	got, ok := findRepoRoot()
	if !ok {
		t.Fatalf("findRepoRoot failed from %s", nested)
	}
	if got != root {
		t.Errorf("findRepoRoot = %q, want %q", got, root)
	}
}

func TestFindRepoRootOutsideCheckout(t *testing.T) {
	t.Chdir(t.TempDir())

	if root, ok := findRepoRoot(); ok {
		t.Errorf("findRepoRoot found %q outside any checkout", root)
	}
}
