// Package doctor implements tri-state diagnostics across all planes.
// Each check returns one of: ok, warn, or fail, with a human-readable
// message and structured detail for JSON output.
package doctor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/jibbex/jig/internal/config/xdgpath"
)

// Status is the tri-state result of a diagnostic check.
type Status string

const (
	StatusOK   Status = "ok"
	StatusWarn Status = "warn"
	StatusFail Status = "fail"
)

// Check is a single diagnostic result.
type Check struct {
	Plane   string            `json:"plane"`
	Name    string            `json:"name"`
	Status  Status            `json:"status"`
	Message string            `json:"message"`
	Detail  map[string]string `json:"detail,omitempty"`
}

// Report is the full diagnostic report.
type Report struct {
	Checks []Check `json:"checks"`
	Summary struct {
		OK   int `json:"ok"`
		Warn int `json:"warn"`
		Fail int `json:"fail"`
	} `json:"summary"`
}

// Run executes all diagnostic checks and returns the report.
func Run() Report {
	var r Report

	// Host plane
	r.add(checkGoVersion())
	r.add(checkCMake())
	r.add(checkNinja())
	r.add(checkDocker())
	r.add(checkDockerCompose())
	r.add(checkOneAPI())
	r.add(checkSyclLS())
	r.add(checkLlamaCppCheckout())
	r.add(checkLlamaCppBuild())
	r.add(checkModelStore())
	r.add(checkOldDataRoot())

	// Services plane
	r.add(checkQdrantContainer())
	r.add(checkEmbedServer())

	// Knowledge plane (minimal at phase 1)
	r.add(checkQdrantData())

	r.summarize()
	return r
}

func (r *Report) add(c Check) {
	r.Checks = append(r.Checks, c)
}

func (r *Report) summarize() {
	for _, c := range r.Checks {
		switch c.Status {
		case StatusOK:
			r.Summary.OK++
		case StatusWarn:
			r.Summary.Warn++
		case StatusFail:
			r.Summary.Fail++
		}
	}
}

// --- Host plane checks ---

func checkGoVersion() Check {
	exe, err := exec.LookPath("go")
	if err != nil {
		// Check the known location
		exe = "/usr/local/go/bin/go"
		if _, err := os.Stat(exe); err != nil {
			return Check{Plane: "host", Name: "go", Status: StatusFail, Message: "Go toolchain not found"}
		}
	}
	out, err := exec.Command(exe, "version").Output()
	if err != nil {
		return Check{Plane: "host", Name: "go", Status: StatusFail, Message: fmt.Sprintf("go version failed: %v", err)}
	}
	ver := strings.TrimSpace(string(out))
	return Check{
		Plane:   "host",
		Name:    "go",
		Status:  StatusOK,
		Message: ver,
		Detail:  map[string]string{"path": exe},
	}
}

func checkCMake() Check {
	exe, err := exec.LookPath("cmake")
	if err != nil {
		return Check{Plane: "host", Name: "cmake", Status: StatusFail, Message: "cmake not found in PATH"}
	}
	out, err := exec.Command(exe, "--version").Output()
	if err != nil {
		return Check{Plane: "host", Name: "cmake", Status: StatusWarn, Message: "cmake found but version query failed"}
	}
	line := strings.Split(strings.TrimSpace(string(out)), "\n")[0]
	return Check{
		Plane:   "host",
		Name:    "cmake",
		Status:  StatusOK,
		Message: line,
		Detail:  map[string]string{"path": exe},
	}
}

func checkNinja() Check {
	exe, err := exec.LookPath("ninja")
	if err != nil {
		return Check{Plane: "host", Name: "ninja", Status: StatusFail, Message: "ninja not found in PATH"}
	}
	out, err := exec.Command(exe, "--version").Output()
	if err != nil {
		return Check{Plane: "host", Name: "ninja", Status: StatusWarn, Message: "ninja found but version query failed"}
	}
	return Check{
		Plane:   "host",
		Name:    "ninja",
		Status:  StatusOK,
		Message: strings.TrimSpace(string(out)),
		Detail:  map[string]string{"path": exe},
	}
}

func checkDocker() Check {
	exe, err := exec.LookPath("docker")
	if err != nil {
		return Check{Plane: "host", Name: "docker", Status: StatusFail, Message: "docker not found in PATH"}
	}
	out, err := exec.Command(exe, "--version").Output()
	if err != nil {
		return Check{Plane: "host", Name: "docker", Status: StatusWarn, Message: "docker found but version query failed"}
	}
	return Check{
		Plane:   "host",
		Name:    "docker",
		Status:  StatusOK,
		Message: strings.TrimSpace(string(out)),
		Detail:  map[string]string{"path": exe},
	}
}

func checkDockerCompose() Check {
	exe, err := exec.LookPath("docker")
	if err != nil {
		return Check{Plane: "host", Name: "docker-compose", Status: StatusFail, Message: "docker not found"}
	}
	out, err := exec.Command(exe, "compose", "version").Output()
	if err != nil {
		return Check{Plane: "host", Name: "docker-compose", Status: StatusWarn, Message: "docker compose subcommand failed"}
	}
	return Check{
		Plane:   "host",
		Name:    "docker-compose",
		Status:  StatusOK,
		Message: strings.TrimSpace(string(out)),
		Detail:  map[string]string{"path": exe},
	}
}

func checkOneAPI() Check {
	setvars := "/opt/intel/oneapi/setvars.sh"
	if _, err := os.Stat(setvars); err != nil {
		return Check{
			Plane:   "host",
			Name:    "oneapi",
			Status:  StatusWarn,
			Message: "oneAPI setvars.sh not found at /opt/intel/oneapi",
			Detail:  map[string]string{"setvars": setvars},
		}
	}

	// Check key packages via dpkg
	details := make(map[string]string)
	pkgs := []string{
		"intel-oneapi-compiler-dpcpp-cpp",
		"intel-oneapi-mkl-devel",
		"intel-oneapi-tbb-devel",
	}
	allOk := true
	for _, pkg := range pkgs {
		out, err := exec.Command("dpkg", "-s", pkg).Output()
		if err != nil {
			details[pkg] = "not installed"
			allOk = false
			continue
		}
		ver := extractDpkgVersion(string(out))
		if ver == "" {
			details[pkg] = "installed (version unknown)"
		} else {
			details[pkg] = ver
		}
	}

	if !allOk {
		return Check{Plane: "host", Name: "oneapi", Status: StatusWarn, Message: "oneAPI present but some packages missing", Detail: details}
	}

	// Check for version skew across the key packages
	versions := make(map[string]string)
	for _, pkg := range pkgs {
		if v, ok := details[pkg]; ok {
			versions[pkg] = v
		}
	}
	skew := detectSkew(versions)
	if skew != "" {
		return Check{
			Plane:   "host",
			Name:    "oneapi",
			Status:  StatusWarn,
			Message: "oneAPI package versions are inconsistent: " + skew,
			Detail:  details,
		}
	}

	return Check{
		Plane:   "host",
		Name:    "oneapi",
		Status:  StatusOK,
		Message: "oneAPI installed, setvars.sh present",
		Detail:  details,
	}
}

func extractDpkgVersion(dpkgOutput string) string {
	for _, line := range strings.Split(dpkgOutput, "\n") {
		if strings.HasPrefix(line, "Version:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "Version:"))
		}
	}
	return ""
}

func detectSkew(versions map[string]string) string {
	// Extract major.minor from each version string
	seen := make(map[string]bool)
	for _, ver := range versions {
		mm := extractMajorMinor(ver)
		if mm != "" {
			seen[mm] = true
			if len(seen) > 1 {
				var parts []string
				for p, v := range versions {
					parts = append(parts, p+"="+v)
				}
				return strings.Join(parts, ", ")
			}
		}
	}
	return ""
}

func extractMajorMinor(ver string) string {
	// Version strings look like 2026.1.0-235
	parts := strings.SplitN(ver, ".", 3)
	if len(parts) < 2 {
		return ver
	}
	return parts[0] + "." + parts[1]
}

func checkSyclLS() Check {
	// sycl-ls is only available after sourcing setvars.sh
	// Try the known location
	candidates := []string{
		"/opt/intel/oneapi/compiler/latest/env-variables/sycl-ls",
	}
	found := ""
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			found = c
			break
		}
	}

	// Also try running it via bash with setvars sourced
	out, err := exec.Command("bash", "-c", "source /opt/intel/oneapi/setvars.sh --force 2>/dev/null && sycl-ls 2>/dev/null").Output()
	if err != nil || len(out) == 0 {
		if found != "" {
			return Check{
				Plane:   "host",
				Name:    "sycl-ls",
				Status:  StatusWarn,
				Message: "sycl-ls binary present but could not execute (needs oneAPI environment)",
				Detail:  map[string]string{"path": found},
			}
		}
		return Check{
			Plane:   "host",
			Name:    "sycl-ls",
			Status:  StatusWarn,
			Message: "sycl-ls not available (source oneAPI setvars.sh first)",
		}
	}

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	devices := make([]string, 0, len(lines))
	hasGPU := false
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		devices = append(devices, line)
		if strings.Contains(strings.ToLower(line), "arc") || strings.Contains(strings.ToLower(line), "gpu") {
			hasGPU = true
		}
	}

	status := StatusOK
	msg := fmt.Sprintf("%d SYCL devices detected", len(devices))
	if !hasGPU {
		status = StatusWarn
		msg += " (no GPU device found)"
	}

	return Check{
		Plane:   "host",
		Name:    "sycl-ls",
		Status:  status,
		Message: msg,
		Detail:  map[string]string{"devices": strings.Join(devices, "\n")},
	}
}

func checkLlamaCppCheckout() Check {
	// Check ~/projects/llama.cpp
	home, _ := os.UserHomeDir()
	checkout := filepath.Join(home, "projects", "llama.cpp")
	if _, err := os.Stat(checkout); err != nil {
		return Check{
			Plane:   "host",
			Name:    "llama.cpp-checkout",
			Status:  StatusWarn,
			Message: "llama.cpp checkout not found at " + checkout,
		}
	}

	// Check git revision
	out, err := exec.Command("git", "-C", checkout, "describe", "--tags").Output()
	if err != nil {
		return Check{
			Plane:   "host",
			Name:    "llama.cpp-checkout",
			Status:  StatusWarn,
			Message: "llama.cpp checkout exists but git describe failed",
			Detail:  map[string]string{"path": checkout},
		}
	}
	tag := strings.TrimSpace(string(out))
	return Check{
		Plane:   "host",
		Name:    "llama.cpp-checkout",
		Status:  StatusOK,
		Message: "llama.cpp at " + tag,
		Detail: map[string]string{
			"path": checkout,
			"tag":  tag,
		},
	}
}

func checkLlamaCppBuild() Check {
	// Check the old build directory and the jig build directory
	buildDir := xdgpath.Build()
	oldBuild := filepath.Join(os.Getenv("HOME"), ".local-ai", "build", "llama.cpp-sycl")

	// Check if any build exists
	manifest := filepath.Join(buildDir, "jig-build.json")
	if _, err := os.Stat(manifest); err == nil {
		return Check{
			Plane:   "host",
			Name:    "llama.cpp-build",
			Status:  StatusOK,
			Message: "SYCL build manifest found",
			Detail: map[string]string{
				"build_dir":  buildDir,
				"manifest":   manifest,
			},
		}
	}

	// Check old build
	oldServer := filepath.Join(oldBuild, "bin", "llama-server")
	if _, err := os.Stat(oldServer); err == nil {
		return Check{
			Plane:   "host",
			Name:    "llama.cpp-build",
			Status:  StatusWarn,
			Message: "Old SYCL build exists at ~/.local-ai/build — not yet migrated to XDG path",
			Detail: map[string]string{
				"old_build":   oldBuild,
				"jig_build":    buildDir,
				"old_server":  oldServer,
			},
		}
	}

	return Check{
		Plane:   "host",
		Name:    "llama.cpp-build",
		Status:  StatusWarn,
		Message: "No SYCL build found — run: jig llama build",
		Detail:  map[string]string{"build_dir": buildDir},
	}
}

func checkModelStore() Check {
	modelsDir := xdgpath.Models()
	info, err := os.Stat(modelsDir)
	if err != nil {
		return Check{
			Plane:   "host",
			Name:    "model-store",
			Status:  StatusWarn,
			Message: "Model store directory does not exist",
			Detail:  map[string]string{"path": modelsDir},
		}
	}
	if !info.IsDir() {
		return Check{
			Plane:   "host",
			Name:    "model-store",
			Status:  StatusFail,
			Message: "Model store path exists but is not a directory",
			Detail:  map[string]string{"path": modelsDir},
		}
	}

	entries, err := os.ReadDir(modelsDir)
	if err != nil {
		return Check{
			Plane:   "host",
			Name:    "model-store",
			Status:  StatusWarn,
			Message: "Cannot read model store directory",
			Detail:  map[string]string{"path": modelsDir},
		}
	}

	count := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sub, err := os.ReadDir(filepath.Join(modelsDir, e.Name()))
		if err != nil {
			continue
		}
		for _, s := range sub {
			if !s.IsDir() {
				continue
			}
			files, err := os.ReadDir(filepath.Join(modelsDir, e.Name(), s.Name()))
			if err != nil {
				continue
			}
			for _, f := range files {
				if !f.IsDir() && strings.HasSuffix(f.Name(), ".gguf") {
					count++
				}
			}
		}
	}

	status := StatusOK
	msg := fmt.Sprintf("%d models in store", count)
	if count == 0 {
		status = StatusWarn
		msg = "Model store is empty — run: jig model import or jig model pull"
	}

	return Check{
		Plane:   "host",
		Name:    "model-store",
		Status:  status,
		Message: msg,
		Detail: map[string]string{
			"path":   modelsDir,
			"count":  fmt.Sprintf("%d", count),
		},
	}
}

func checkOldDataRoot() Check {
	home, _ := os.UserHomeDir()
	oldRoot := filepath.Join(home, ".local-ai")
	if _, err := os.Stat(oldRoot); err != nil {
		return Check{
			Plane:   "host",
			Name:    "old-data-root",
			Status:  StatusOK,
			Message: "No stale ~/.local-ai directory",
		}
	}

	entries, _ := os.ReadDir(oldRoot)
	size := dirSize(oldRoot)

	return Check{
		Plane:   "host",
		Name:    "old-data-root",
		Status:  StatusWarn,
		Message: fmt.Sprintf("Stale ~/.local-ai directory exists (%d entries, %s) — migrate to XDG path", len(entries), formatSize(size)),
		Detail: map[string]string{
			"path":     oldRoot,
			"entries":  fmt.Sprintf("%d", len(entries)),
			"size":     formatSize(size),
		},
	}
}

func dirSize(path string) int64 {
	var size int64
	filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		if !info.IsDir() {
			size += info.Size()
		}
		return nil
	})
	return size
}

func formatSize(bytes int64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
	)
	switch {
	case bytes >= GB:
		return fmt.Sprintf("%.1f GB", float64(bytes)/GB)
	case bytes >= MB:
		return fmt.Sprintf("%.1f MB", float64(bytes)/MB)
	case bytes >= KB:
		return fmt.Sprintf("%.1f KB", float64(bytes)/KB)
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

// --- Services plane checks ---

func checkQdrantContainer() Check {
	// Check via docker
	out, err := exec.Command("docker", "ps", "-a", "--format", "{{.Names}}\t{{.Status}}\t{{.Image}}", "--filter", "name=qdrant").Output()
	if err != nil {
		return Check{
			Plane:   "services",
			Name:    "qdrant",
			Status:  StatusWarn,
			Message: "Cannot query Docker for Qdrant containers",
		}
	}

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	containers := make([]string, 0)
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		containers = append(containers, line)
	}

	if len(containers) == 0 {
		return Check{
			Plane:   "services",
			Name:    "qdrant",
			Status:  StatusWarn,
			Message: "No Qdrant containers found — run: jig service up qdrant",
		}
	}

	// Check for the old-named container
	hasOld := false
	hasJig := false
	for _, c := range containers {
		if strings.Contains(c, "local-ai-qdrant") {
			hasOld = true
		}
		if strings.Contains(c, "jig-qdrant") {
			hasJig = true
		}
	}

	if hasOld && !hasJig {
		return Check{
			Plane:   "services",
			Name:    "qdrant",
			Status:  StatusWarn,
			Message: "Old 'local-ai-qdrant' container running — needs rename to jig-qdrant",
			Detail:  map[string]string{"containers": strings.Join(containers, "\n")},
		}
	}

	if hasJig {
		return Check{
			Plane:   "services",
			Name:    "qdrant",
			Status:  StatusOK,
			Message: "jig-qdrant container running",
			Detail:  map[string]string{"containers": strings.Join(containers, "\n")},
		}
	}

	// Some qdrant container exists
	return Check{
		Plane:   "services",
		Name:    "qdrant",
		Status:  StatusWarn,
		Message: "Qdrant container exists but is not jig-qdrant",
		Detail:  map[string]string{"containers": strings.Join(containers, "\n")},
	}
}

func checkEmbedServer() Check {
	// Check if llama-server is running on :8181
	out, err := exec.Command("curl", "-sf", "http://127.0.0.1:8181/health").Output()
	if err != nil {
		return Check{
			Plane:   "services",
			Name:    "embed-server",
			Status:  StatusWarn,
			Message: "Embedding server not responding on :8181",
		}
	}

	resp := strings.TrimSpace(string(out))
	if !strings.Contains(resp, "ok") {
		return Check{
			Plane:   "services",
			Name:    "embed-server",
			Status:  StatusWarn,
			Message: "Embedding server responded but status unclear: " + resp,
		}
	}

	// Check if it's managed by jig or standalone
	return Check{
		Plane:   "services",
		Name:    "embed-server",
		Status:  StatusWarn,
		Message: "Embedding server alive on :8181 but not managed by jig (standalone process)",
		Detail:  map[string]string{"url": "http://127.0.0.1:8181", "response": resp},
	}
}

func checkQdrantData() Check {
	qdrantDir := xdgpath.QdrantData()
	if _, err := os.Stat(qdrantDir); err != nil {
		return Check{
			Plane:   "knowledge",
			Name:    "qdrant-data",
			Status:  StatusWarn,
			Message: "Qdrant data directory does not exist",
			Detail:  map[string]string{"path": qdrantDir},
		}
	}
	return Check{
		Plane:   "knowledge",
		Name:    "qdrant-data",
		Status:  StatusOK,
		Message: "Qdrant data directory exists",
		Detail:  map[string]string{"path": qdrantDir},
	}
}

// Platform returns the OS/arch string for the report.
func Platform() string {
	return runtime.GOOS + "/" + runtime.GOARCH
}
