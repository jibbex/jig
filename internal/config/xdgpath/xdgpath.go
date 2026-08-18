// Package xdgpath is the single source of truth for every persistent
// filesystem location jig uses. No other package should construct paths.
package xdgpath

import (
	"fmt"
	"os"
	"path/filepath"
)

const appName = "jig"

// DirSet holds all resolved filesystem locations.
type DirSet struct {
	Data   string // $XDG_DATA_HOME/jig
	Config string // $XDG_CONFIG_HOME/jig
	Cache  string // $XDG_CACHE_HOME/jig
	State  string // $XDG_STATE_HOME/jig
	Run    string // $XDG_RUNTIME_DIR/jig
}

var resolved DirSet

func init() {
	resolved = resolve()
}

// Paths returns the resolved set of XDG base directories.
func Paths() DirSet {
	return resolved
}

// Data returns the data root: $XDG_DATA_HOME/jig
func Data() string { return resolved.Data }

// Config returns the config root: $XDG_CONFIG_HOME/jig
func Config() string { return resolved.Config }

// Cache returns the cache root: $XDG_CACHE_HOME/jig
func Cache() string { return resolved.Cache }

// State returns the state root: $XDG_STATE_HOME/jig
func State() string { return resolved.State }

// Run returns the runtime root: $XDG_RUNTIME_DIR/jig
func Run() string { return resolved.Run }

// Models returns the model store directory.
func Models() string { return filepath.Join(resolved.Data, "models") }

// Build returns the llama.cpp build directory.
func Build() string { return filepath.Join(resolved.Data, "build", "llama.cpp-sycl") }

// BenchRuns returns the benchmark runs directory.
func BenchRuns() string { return filepath.Join(resolved.Data, "bench", "runs") }

// QdrantData returns the Qdrant volume directory.
func QdrantData() string { return filepath.Join(resolved.Data, "qdrant") }

// ProjectsFile returns the consumer project registry path.
func ProjectsFile() string { return filepath.Join(resolved.Data, "projects.json") }

// ConfigFile returns the main config file path.
func ConfigFile() string { return filepath.Join(resolved.Config, "config.yaml") }

// ModelsRegistryFile returns the installed model registry path. An
// installed jig reads the registry from here; a jig run inside the
// repository falls back to benchmarks/models.yaml.
func ModelsRegistryFile() string { return filepath.Join(resolved.Config, "models.yaml") }

// SuitesDir returns the benchmark suite directory for an installed jig.
func SuitesDir() string { return filepath.Join(resolved.Config, "suites") }

// PromptsDir returns the prompt template directory for an installed jig.
func PromptsDir() string { return filepath.Join(resolved.Config, "prompts") }

// LogsDir returns the log directory.
func LogsDir() string { return filepath.Join(resolved.State, "logs") }

// EmbedStateFile returns the embedding server state file path.
func EmbedStateFile() string { return filepath.Join(resolved.Run, "embed-server.json") }

// EmbedLogFile returns the embedding server log path.
func EmbedLogFile() string { return filepath.Join(LogsDir(), "embed-server.log") }

// ModelPath resolves a logical model reference to a filesystem path.
// Format: models/<publisher>/<repo>/<file>.gguf
func ModelPath(publisher, repo, file string) string {
	return filepath.Join(Models(), publisher, repo, file)
}

// ModelMetaPath returns the sidecar metadata file for a model.
func ModelMetaPath(publisher, repo, file string) string {
	return ModelPath(publisher, repo, file) + ".json"
}

// BenchRunDir returns the directory for a specific benchmark run.
func BenchRunDir(runID string) string {
	return filepath.Join(BenchRuns(), runID)
}

// EnsureDirs creates all base directories if they do not exist.
func EnsureDirs() error {
	dirs := []string{
		resolved.Data,
		resolved.Config,
		resolved.Cache,
		resolved.State,
		resolved.Run,
		Models(),
		Build(),
		BenchRuns(),
		QdrantData(),
		LogsDir(),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("create dir %s: %w", d, err)
		}
	}
	return nil
}

func resolve() DirSet {
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.Getenv("HOME")
	}

	return DirSet{
		Data:   xdg("XDG_DATA_HOME", filepath.Join(home, ".local", "share"), appName),
		Config: xdg("XDG_CONFIG_HOME", filepath.Join(home, ".config"), appName),
		Cache:  xdg("XDG_CACHE_HOME", filepath.Join(home, ".cache"), appName),
		State:  xdg("XDG_STATE_HOME", filepath.Join(home, ".local", "state"), appName),
		Run:    xdgRuntime(appName),
	}
}

func xdg(env, fallback, app string) string {
	v := os.Getenv(env)
	if v == "" {
		v = fallback
	}
	return filepath.Join(v, app)
}

func xdgRuntime(app string) string {
	v := os.Getenv("XDG_RUNTIME_DIR")
	if v == "" {
		uid := os.Getuid()
		v = fmt.Sprintf("/run/user/%d", uid)
		if _, err := os.Stat(v); os.IsNotExist(err) {
			v = filepath.Join(os.TempDir(), fmt.Sprintf("%s-%d", app, uid))
		}
	}
	return filepath.Join(v, app)
}

// Reset re-resolves paths from environment. Only for tests.
func Reset() {
	resolved = resolve()
}
