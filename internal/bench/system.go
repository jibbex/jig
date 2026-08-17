package bench

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/jibbex/jig/internal/buildinfo"
	"github.com/jibbex/jig/internal/llamacpp"
	"github.com/jibbex/jig/internal/toolchain"
)

// SystemFingerprint captures enough about the host to reproduce a
// benchmark run and interpret its results later.
type SystemFingerprint struct {
	OS          string            `json:"os"`
	CPU         string            `json:"cpu,omitempty"`
	GPU         string            `json:"gpu,omitempty"`
	Devices     []string          `json:"devices,omitempty"`
	LlamaCppRev string            `json:"llama_cpp_rev,omitempty"`
	LlamaCppTag string            `json:"llama_cpp_tag,omitempty"`
	OneAPI      map[string]string `json:"oneapi,omitempty"`
	Compiler    string            `json:"compiler,omitempty"`
	Jig         buildinfo.Info    `json:"jig"`
	CapturedAt  string            `json:"captured_at"`
}

// SystemRunner runs a "system" suite: it captures the fingerprint and
// produces no per-model results.
type SystemRunner struct{}

func (SystemRunner) Run(s Suite) (*Run, error) {
	return &Run{
		RunID:     NewRunID(),
		Suite:     s.Name,
		Kind:      KindSystem,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
		Status:    StatusOK,
		System:    CaptureSystem(),
	}, nil
}

// CaptureSystem gathers the reproducible host metadata. Every field is
// best-effort: a missing optional tool leaves the field empty rather
// than failing the whole capture.
func CaptureSystem() SystemFingerprint {
	fp := SystemFingerprint{
		OS:         runtime.GOOS + "/" + runtime.GOARCH,
		CPU:        cpuModel(),
		Jig:        buildinfo.Get(),
		CapturedAt: time.Now().UTC().Format(time.RFC3339),
	}

	if devs := syclDevices(); len(devs) > 0 {
		fp.Devices = devs
		fp.GPU = gpuFromDevices(devs)
	}

	if info := llamacpp.GatherInfo(); info.Manifest != nil {
		fp.LlamaCppRev = info.Manifest.LlamaCppRev
		fp.LlamaCppTag = info.Manifest.LlamaCppTag
		fp.Compiler = info.Manifest.CompilerVer
	}

	if lf, err := toolchain.ReadLockfile(toolchain.LockfilePath()); err == nil {
		fp.OneAPI = lf.OneAPI.Packages
	}

	return fp
}

// cpuModel returns the CPU model name from /proc/cpuinfo.
func cpuModel() string {
	data, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return ""
	}
	return cpuModelFrom(string(data))
}

// cpuModelFrom extracts the model name from cpuinfo text.
func cpuModelFrom(cpuinfo string) string {
	for _, line := range strings.Split(cpuinfo, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "model name") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 {
			return strings.TrimSpace(parts[1])
		}
	}
	return ""
}

// syclDevices lists the SYCL devices via sycl-ls under the oneAPI env.
func syclDevices() []string {
	const script = "source /opt/intel/oneapi/setvars.sh --force >/dev/null 2>&1 && sycl-ls 2>/dev/null"
	out, err := exec.Command("bash", "-c", script).Output()
	if err != nil {
		return nil
	}
	return parseSyclLS(string(out))
}

// parseSyclLS splits sycl-ls output into device lines.
func parseSyclLS(out string) []string {
	var devs []string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			devs = append(devs, line)
		}
	}
	return devs
}

// gpuFromDevices returns the first device line that names a GPU.
func gpuFromDevices(devs []string) string {
	for _, d := range devs {
		lower := strings.ToLower(d)
		if strings.Contains(lower, "arc") || strings.Contains(lower, "gpu") {
			return d
		}
	}
	return ""
}
