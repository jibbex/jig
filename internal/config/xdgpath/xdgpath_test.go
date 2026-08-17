package xdgpath

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPathsDefaults(t *testing.T) {
	// Save and restore env
	save := envSnapshot()
	defer envRestore(save)

	clearXDGEnv()
	Reset()
	p := Paths()

	home, _ := os.UserHomeDir()

	if p.Data != filepath.Join(home, ".local", "share", "jig") {
		t.Errorf("Data = %q, want %q", p.Data, filepath.Join(home, ".local", "share", "jig"))
	}
	if p.Config != filepath.Join(home, ".config", "jig") {
		t.Errorf("Config = %q, want %q", p.Config, filepath.Join(home, ".config", "jig"))
	}
	if p.Cache != filepath.Join(home, ".cache", "jig") {
		t.Errorf("Cache = %q, want %q", p.Cache, filepath.Join(home, ".cache", "jig"))
	}
	if p.State != filepath.Join(home, ".local", "state", "jig") {
		t.Errorf("State = %q, want %q", p.State, filepath.Join(home, ".local", "state", "jig"))
	}
}

func TestPathsXDGOverride(t *testing.T) {
	save := envSnapshot()
	defer envRestore(save)

	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))

	Reset()
	p := Paths()

	if p.Data != filepath.Join(dir, "data", "jig") {
		t.Errorf("Data = %q", p.Data)
	}
	if p.Config != filepath.Join(dir, "config", "jig") {
		t.Errorf("Config = %q", p.Config)
	}
	if p.Cache != filepath.Join(dir, "cache", "jig") {
		t.Errorf("Cache = %q", p.Cache)
	}
	if p.State != filepath.Join(dir, "state", "jig") {
		t.Errorf("State = %q", p.State)
	}
}

func TestModelPath(t *testing.T) {
	got := ModelPath("meta-llama", "Llama-3.2-1B-Instruct", "model.gguf")
	want := filepath.Join(Models(), "meta-llama", "Llama-3.2-1B-Instruct", "model.gguf")
	if got != want {
		t.Errorf("ModelPath = %q, want %q", got, want)
	}
}

func TestBenchRunDir(t *testing.T) {
	got := BenchRunDir("run-001")
	want := filepath.Join(BenchRuns(), "run-001")
	if got != want {
		t.Errorf("BenchRunDir = %q, want %q", got, want)
	}
}

func TestEnsureDirs(t *testing.T) {
	save := envSnapshot()
	defer envRestore(save)

	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))

	Reset()

	if err := EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}

	for _, d := range []string{Data(), Config(), Cache(), State(), Models(), Build(), BenchRuns(), QdrantData(), LogsDir()} {
		info, err := os.Stat(d)
		if err != nil {
			t.Errorf("missing dir %s: %v", d, err)
			continue
		}
		if !info.IsDir() {
			t.Errorf("%s is not a directory", d)
		}
	}
}

// helpers

func envSnapshot() map[string]string {
	keys := []string{
		"XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME",
		"XDG_STATE_HOME", "XDG_RUNTIME_DIR",
	}
	s := make(map[string]string)
	for _, k := range keys {
		s[k] = os.Getenv(k)
	}
	return s
}

func envRestore(s map[string]string) {
	for k, v := range s {
		if v == "" {
			os.Unsetenv(k)
		} else {
			os.Setenv(k, v)
		}
	}
	Reset()
}

func clearXDGEnv() {
	for _, k := range []string{"XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "XDG_RUNTIME_DIR"} {
		os.Unsetenv(k)
	}
}
