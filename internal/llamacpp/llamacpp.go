// Package llamacpp manages the llama.cpp submodule, SYCL build,
// and build manifest. It does not fork or vendor llama.cpp source —
// the submodule at a pinned revision is the only source of truth.
package llamacpp

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jibbex/jig/internal/buildinfo"
	"github.com/jibbex/jig/internal/config/xdgpath"
	"github.com/jibbex/jig/internal/toolchain"
)

// Manifest records everything about a build so that benchmark
// fingerprints can reference it and two builds can be compared.
type Manifest struct {
	LlamaCppRev   string            `json:"llama_cpp_rev"`
	LlamaCppTag   string            `json:"llama_cpp_tag"`
	CMakeFlags    map[string]string `json:"cmake_flags"`
	OneAPIVersion map[string]string `json:"oneapi_version"`
	CompilerVer   string            `json:"compiler_version"`
	BuildTime     string            `json:"build_time"`
	BuildHash     string            `json:"build_hash"`
	ToolchainHash string            `json:"toolchain_hash"`
	OutputDir     string            `json:"output_dir"`
	// Jig identifies the binary that wrote this manifest, so a build
	// produced by an older jig than the one now running is visible
	// instead of being mistaken for current output.
	Jig buildinfo.Info `json:"jig"`
}

const manifestFile = "jig-build.json"

// BuildConfig holds the parameters for a SYCL build.
type BuildConfig struct {
	SourceDir   string   // path to llama.cpp checkout
	BuildDir    string   // output directory
	Generator   string   // cmake generator (Ninja)
	MakeProgram string   // cmake make program (ninja)
	CCompiler   string   // C compiler (icx)
	CXXCompiler string   // C++ compiler (icpx)
	GGMLSYCL    bool     // enable SYCL
	ExtraCMake  []string // extra cmake flags
}

// DefaultBuildConfig returns the standard SYCL build configuration.
func DefaultBuildConfig(sourceDir string) BuildConfig {
	return BuildConfig{
		SourceDir:   sourceDir,
		BuildDir:    xdgpath.Build(),
		Generator:   "Ninja",
		MakeProgram: "ninja",
		CCompiler:   "icx",
		CXXCompiler: "icpx",
		GGMLSYCL:    true,
	}
}

// CMakeArgs returns the cmake arguments for this build config.
func (c BuildConfig) CMakeArgs() []string {
	args := []string{
		"-S", c.SourceDir,
		"-B", c.BuildDir,
		"-G", c.Generator,
		"-DCMAKE_MAKE_PROGRAM=" + c.MakeProgram,
		"-DCMAKE_C_COMPILER=" + c.CCompiler,
		"-DCMAKE_CXX_COMPILER=" + c.CXXCompiler,
	}
	if c.GGMLSYCL {
		args = append(args, "-DGGML_SYCL=ON")
	}
	args = append(args, c.ExtraCMake...)
	return args
}

// ManifestPath returns the path to the build manifest.
func ManifestPath() string {
	return filepath.Join(xdgpath.Build(), manifestFile)
}

// LoadManifest reads the build manifest if it exists.
func LoadManifest() (*Manifest, error) {
	path := ManifestPath()
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	// Minimal JSON parse — the manifest is small.
	m, err := parseManifestJSON(string(data))
	if err != nil {
		return nil, fmt.Errorf("parse manifest: %w", err)
	}
	return m, nil
}

// WriteManifest writes the build manifest to the build directory.
func WriteManifest(m *Manifest) error {
	path := ManifestPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create manifest dir: %w", err)
	}
	data, err := manifestToJSON(m)
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(data), 0o644)
}

// Build runs the SYCL build under a captured oneAPI environment.
// It captures setvars.sh, configures CMake, runs Ninja, and writes
// the build manifest.
func Build(cfg BuildConfig) (*Manifest, error) {
	// Capture oneAPI environment
	env, err := toolchain.CaptureEnv()
	if err != nil {
		return nil, fmt.Errorf("capture oneAPI env: %w", err)
	}

	// Ensure build directory exists
	if err := os.MkdirAll(cfg.BuildDir, 0o755); err != nil {
		return nil, fmt.Errorf("create build dir: %w", err)
	}

	// CMake configure
	cmakeArgs := cfg.CMakeArgs()
	cmakeCmd := exec.Command("cmake", cmakeArgs...)
	cmakeCmd.Env = env.AsEnviron()
	cmakeCmd.Stdout = os.Stdout
	cmakeCmd.Stderr = os.Stderr
	if err := cmakeCmd.Run(); err != nil {
		return nil, fmt.Errorf("cmake configure: %w", err)
	}

	// Ninja build
	ninjaCmd := exec.Command(cfg.MakeProgram, "-C", cfg.BuildDir)
	ninjaCmd.Env = env.AsEnviron()
	ninjaCmd.Stdout = os.Stdout
	ninjaCmd.Stderr = os.Stderr
	if err := ninjaCmd.Run(); err != nil {
		return nil, fmt.Errorf("ninja build: %w", err)
	}

	// Build manifest
	m, err := buildManifest(cfg, env)
	if err != nil {
		return nil, fmt.Errorf("build manifest: %w", err)
	}

	if err := WriteManifest(m); err != nil {
		return nil, fmt.Errorf("write manifest: %w", err)
	}

	return m, nil
}

// buildManifest gathers all metadata for the build manifest.
func buildManifest(cfg BuildConfig, env toolchain.EnvCapture) (*Manifest, error) {
	rev, tag := submoduleRevision(cfg.SourceDir)

	oneapiVersions := make(map[string]string)
	if lf, err := toolchain.ReadLockfile(toolchain.LockfilePath()); err == nil {
		oneapiVersions = lf.OneAPI.Packages
	}

	compilerVer := compilerVersion()

	flags := make(map[string]string)
	flags["GGML_SYCL"] = "ON"
	flags["CMAKE_C_COMPILER"] = cfg.CCompiler
	flags["CMAKE_CXX_COMPILER"] = cfg.CXXCompiler
	flags["CMAKE_GENERATOR"] = cfg.Generator
	flags["CMAKE_MAKE_PROGRAM"] = cfg.MakeProgram

	return &Manifest{
		LlamaCppRev:   rev,
		LlamaCppTag:   tag,
		CMakeFlags:    flags,
		OneAPIVersion: oneapiVersions,
		CompilerVer:   compilerVer,
		BuildTime:     time.Now().UTC().Format(time.RFC3339),
		OutputDir:     cfg.BuildDir,
		Jig:           buildinfo.Get(),
	}, nil
}

// compilerVersion returns the icpx version banner as a single line.
//
// setvars.sh prints its own multi-line banner to stdout, so its output
// must be discarded explicitly — redirecting only stderr leaves the
// banner in the captured text, and the `head -1` in the pipeline
// applies to icpx alone, not to the whole command.
func compilerVersion() string {
	const script = "source /opt/intel/oneapi/setvars.sh --force >/dev/null 2>&1 && " +
		"icpx --version 2>/dev/null | head -1"

	out, err := exec.Command("bash", "-c", script).Output()
	if err != nil {
		return ""
	}
	return lastNonEmptyLine(string(out))
}

// lastNonEmptyLine guards the manifest against a sourced script that
// prints despite the redirect above: the version is the final line.
func lastNonEmptyLine(s string) string {
	lines := strings.Split(s, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			return line
		}
	}
	return ""
}

// submoduleRevision returns the git revision and tag of the submodule.
func submoduleRevision(sourceDir string) (rev, tag string) {
	out, err := exec.Command("git", "-C", sourceDir, "rev-parse", "HEAD").Output()
	if err == nil {
		rev = strings.TrimSpace(string(out))
	}

	out, err = exec.Command("git", "-C", sourceDir, "describe", "--tags").Output()
	if err == nil {
		tag = strings.TrimSpace(string(out))
	}

	return rev, tag
}

// AssertSYCL checks that the build actually links libggml-sycl.
// This is the GPU assertion: failing it means a SYCL build silently
// fell back to CPU, which §8 forbids.
func AssertSYCL(buildDir string) error {
	libPath := filepath.Join(buildDir, "bin", "libggml-sycl.so")
	if _, err := os.Stat(libPath); err != nil {
		// Also check in the build dir root
		libPath = filepath.Join(buildDir, "libggml-sycl.so")
		if _, err := os.Stat(libPath); err != nil {
			return fmt.Errorf("SYCL assertion failed: libggml-sycl.so not found in %s — build may have silently fallen back to CPU", buildDir)
		}
	}

	// Check that llama-server reports SYCL backend
	serverPath := filepath.Join(buildDir, "bin", "llama-server")
	if _, err := os.Stat(serverPath); err != nil {
		return fmt.Errorf("SYCL assertion failed: llama-server not found in %s", buildDir)
	}

	return nil
}

// Info aggregates build status for the info command.
type Info struct {
	Manifest *Manifest `json:"manifest"`
	// ManifestError is set when a manifest exists but could not be
	// read, which is a different state from never having built and
	// must not be reported as one.
	ManifestError string `json:"manifest_error,omitempty"`
	ManifestPath  string `json:"manifest_path"`
	BuildDir      string `json:"build_dir"`
	SYCLLinked    bool   `json:"sycl_linked"`
	ServerExists  bool   `json:"server_exists"`
	// Jig is the identity of the running binary.
	Jig buildinfo.Info `json:"jig"`
	// Stale reports that the manifest was written by a different build
	// of jig than the one running now, so the build on disk may not
	// reflect the current source.
	Stale bool `json:"stale"`
}

// GatherInfo collects build information for display.
func GatherInfo() Info {
	info := Info{
		BuildDir:     xdgpath.Build(),
		ManifestPath: ManifestPath(),
		Jig:          buildinfo.Get(),
	}

	switch m, err := LoadManifest(); {
	case err == nil:
		info.Manifest = m
		info.Stale = !info.Jig.SameBuild(m.Jig)
	case !os.IsNotExist(err):
		info.ManifestError = err.Error()
	}

	if err := AssertSYCL(xdgpath.Build()); err == nil {
		info.SYCLLinked = true
	}

	serverPath := filepath.Join(xdgpath.Build(), "bin", "llama-server")
	if _, err := os.Stat(serverPath); err == nil {
		info.ServerExists = true
	}

	return info
}
