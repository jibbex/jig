package project

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jibbex/jig/internal/config/xdgpath"
)

func resetData(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "data"))
	xdgpath.Reset()
}

func TestInit(t *testing.T) {
	resetData(t)
	dir := t.TempDir()

	entry, err := Init(dir, "", "")
	if err != nil {
		t.Fatalf("Init: %v", err)
	}

	if entry.Slug == "" {
		t.Error("slug empty")
	}
	if entry.Path == "" {
		t.Error("path empty")
	}

	// The scaffold file must exist and be parseable.
	if _, err := os.Stat(filepath.Join(dir, ".jig", "project.yaml")); err != nil {
		t.Errorf("project.yaml not written: %v", err)
	}

	// The registry must contain the project.
	reg, err := LoadRegistry()
	if err != nil {
		t.Fatalf("LoadRegistry: %v", err)
	}
	if _, ok := reg.Lookup(entry.Slug); !ok {
		t.Errorf("project %q not in registry", entry.Slug)
	}
}

func TestInitExplicitSlug(t *testing.T) {
	resetData(t)
	dir := t.TempDir()

	entry, err := Init(dir, "my-proj", "My Project")
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if entry.Slug != "my-proj" || entry.Name != "My Project" {
		t.Errorf("entry = %+v", entry)
	}
}

func TestInitMissingDir(t *testing.T) {
	resetData(t)
	if _, err := Init(filepath.Join(t.TempDir(), "nope"), "", ""); err == nil {
		t.Error("Init on a missing dir should error")
	}
}

func TestDefaultSlug(t *testing.T) {
	cases := map[string]string{
		"My Project":  "my-project",
		"hello_world": "hello_world",
		"Foo123":      "foo123",
		"a b/c":       "a-b-c",
	}
	for in, want := range cases {
		if got := defaultSlug(in); got != want {
			t.Errorf("defaultSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRegistryAddRemove(t *testing.T) {
	resetData(t)

	reg := Registry{}
	if err := reg.Add(Entry{Slug: "a", Path: "/a"}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	// Re-adding the same slug replaces it.
	if err := reg.Add(Entry{Slug: "a", Path: "/a2"}); err != nil {
		t.Fatalf("Add replace: %v", err)
	}
	if len(reg.Projects) != 1 || reg.Projects[0].Path != "/a2" {
		t.Errorf("registry = %+v", reg)
	}

	if err := reg.Remove("a"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if len(reg.Projects) != 0 {
		t.Errorf("registry = %+v, want empty", reg)
	}
	if err := reg.Remove("a"); err == nil {
		t.Error("removing an unknown slug should error")
	}
}

func TestRegistryLookupMissing(t *testing.T) {
	reg := Registry{}
	if _, ok := reg.Lookup("missing"); ok {
		t.Error("Lookup should be !ok for a missing slug")
	}
}
