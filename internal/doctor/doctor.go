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
	"github.com/jibbex/jig/internal/llamacpp"
	"github.com/jibbex/jig/internal/qdrant"
	"github.com/jibbex/jig/internal/service"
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
	Checks  []Check `json:"checks"`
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

	// Services plane
	r.add(checkQdrantContainer())
	r.add(checkQdrantWorking())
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

// repoRoot walks up from the working directory to the jig checkout,
// identified by a go.mod alongside third_party/. Reports "." when jig
// runs outside its own repository.
func repoRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "third_party")); err == nil {
				return dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "."
		}
		dir = parent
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

	// Also try running it via bash with setvars sourced. setvars.sh prints
	// its own banner to stdout, so it must be discarded here or the banner
	// would be counted as devices.
	out, err := exec.Command("bash", "-c", "source /opt/intel/oneapi/setvars.sh --force >/dev/null 2>&1 && sycl-ls 2>/dev/null").Output()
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
	submodule := filepath.Join(repoRoot(), "third_party", "llama.cpp")
	if _, err := os.Stat(submodule); err != nil {
		return Check{
			Plane:   "host",
			Name:    "llama.cpp-checkout",
			Status:  StatusWarn,
			Message: "llama.cpp submodule not checked out — run: git submodule update --init",
		}
	}

	out, err := exec.Command("git", "-C", submodule, "describe", "--tags").Output()
	if err != nil {
		return Check{
			Plane:   "host",
			Name:    "llama.cpp-checkout",
			Status:  StatusWarn,
			Message: "llama.cpp present but git describe failed",
			Detail:  map[string]string{"path": submodule},
		}
	}
	tag := strings.TrimSpace(string(out))
	return Check{
		Plane:   "host",
		Name:    "llama.cpp-checkout",
		Status:  StatusOK,
		Message: "llama.cpp at " + tag,
		Detail:  map[string]string{"path": submodule, "tag": tag},
	}
}

func checkLlamaCppBuild() Check {
	info := llamacpp.GatherInfo()

	if info.Manifest == nil {
		msg := "No SYCL build found — run: jig llama build"
		if info.ManifestError != "" {
			msg = "Build manifest unreadable: " + info.ManifestError
		}
		return Check{
			Plane: "host", Name: "llama.cpp-build", Status: StatusWarn, Message: msg,
			Detail: map[string]string{"build_dir": info.BuildDir},
		}
	}

	if !info.SYCLLinked {
		return Check{
			Plane: "host", Name: "llama.cpp-build", Status: StatusFail,
			Message: "build does not link SYCL — it may have silently fallen back to CPU",
			Detail:  map[string]string{"build_dir": info.BuildDir},
		}
	}

	status := StatusOK
	msg := "SYCL build present"
	if info.Stale {
		status = StatusWarn
		msg = "SYCL build present but stale — re-run: jig llama build"
	}
	return Check{
		Plane: "host", Name: "llama.cpp-build", Status: status, Message: msg,
		Detail: map[string]string{"build_dir": info.BuildDir, "revision": info.Manifest.LlamaCppRev},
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
			"path":  modelsDir,
			"count": fmt.Sprintf("%d", count),
		},
	}
}

// --- Services plane checks ---

func checkQdrantContainer() Check {
	st, err := service.QdrantStatus()
	if err != nil {
		return Check{Plane: "services", Name: "qdrant", Status: StatusWarn, Message: "Cannot query Qdrant: " + err.Error()}
	}
	if !st.Running {
		return Check{Plane: "services", Name: "qdrant", Status: StatusWarn, Message: "Qdrant not running — run: jig service qdrant start"}
	}
	return Check{Plane: "services", Name: "qdrant", Status: StatusOK, Message: "Qdrant running", Detail: map[string]string{"status": st.Detail}}
}

// checkQdrantWorking verifies the Qdrant API actually serves, not just
// that a container is running.
func checkQdrantWorking() Check {
	client := qdrant.New("http://127.0.0.1:6333")
	if _, err := client.ListCollections(); err != nil {
		return Check{Plane: "services", Name: "qdrant-working", Status: StatusWarn, Message: "Qdrant API not responding: " + err.Error()}
	}
	return Check{Plane: "services", Name: "qdrant-working", Status: StatusOK, Message: "Qdrant API responds"}
}

func checkEmbedServer() Check {
	st, err := service.EmbedStatus()
	if err != nil {
		return Check{Plane: "services", Name: "embed-server", Status: StatusWarn, Message: err.Error()}
	}
	if !st.Running {
		return Check{Plane: "services", Name: "embed-server", Status: StatusWarn, Message: "Embedding server not running — run: jig service embed start"}
	}
	if !st.Healthy {
		return Check{Plane: "services", Name: "embed-server", Status: StatusWarn, Message: "Embedding server running but not healthy", Detail: map[string]string{"port": fmt.Sprintf("%d", st.Port)}}
	}
	return Check{Plane: "services", Name: "embed-server", Status: StatusOK, Message: "Embedding server healthy", Detail: map[string]string{"port": fmt.Sprintf("%d", st.Port)}}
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
