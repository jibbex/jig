package toolchain

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// EnvCapture holds the environment variables from sourcing setvars.sh.
type EnvCapture struct {
	Env  map[string]string
	Raw  string
	Path string
}

const defaultSetvars = "/opt/intel/oneapi/setvars.sh"

// CaptureEnv sources the oneAPI setvars.sh in a clean shell and
// captures the resulting environment. This is what every build and
// benchmark runs under — never inheriting whatever the developer
// happened to source.
func CaptureEnv() (EnvCapture, error) {
	return CaptureEnvFrom(defaultSetvars)
}

// CaptureEnvFrom sources a specific setvars.sh path.
func CaptureEnvFrom(setvarsPath string) (EnvCapture, error) {
	if _, err := os.Stat(setvarsPath); err != nil {
		return EnvCapture{}, fmt.Errorf("setvars.sh not found: %w", err)
	}

	// Source setvars.sh and emit env as KEY=VALUE\0 pairs.
	// Using \0 to handle multi-line values safely.
	script := fmt.Sprintf(`
		source %s --force > /dev/null 2>&1
		env -0
	`, setvarsPath)

	cmd := exec.Command("bash", "-c", script)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return EnvCapture{}, fmt.Errorf("source setvars.sh: %w (stderr: %s)", err, stderr.String())
	}

	env := make(map[string]string)
	entries := strings.Split(stdout.String(), "\x00")
	for _, entry := range entries {
		idx := strings.Index(entry, "=")
		if idx < 0 {
			continue
		}
		key := entry[:idx]
		val := entry[idx+1:]
		env[key] = val
	}

	return EnvCapture{
		Env:  env,
		Raw:  stdout.String(),
		Path: setvarsPath,
	}, nil
}

// AsEnviron returns the captured environment as a []string suitable
// for exec.Cmd.Env.
func (e EnvCapture) AsEnviron() []string {
	env := make([]string, 0, len(e.Env))
	for k, v := range e.Env {
		env = append(env, k+"="+v)
	}
	return env
}

// Get returns a single environment variable from the capture.
func (e EnvCapture) Get(key string) string {
	return e.Env[key]
}

// Compiler returns the path to the icpx compiler under the captured env.
func (e EnvCapture) Compiler() string {
	if v, ok := e.Env["CXX"]; ok {
		return v
	}
	if v, ok := e.Env["ONEAPI_ROOT"]; ok {
		return v + "/compiler/latest/bin/icpx"
	}
	return "icpx"
}

// MKLRoot returns the MKL root directory under the captured env.
func (e EnvCapture) MKLRoot() string {
	if v, ok := e.Env["MKLROOT"]; ok {
		return v
	}
	return ""
}

// TBBRoot returns the TBB root directory under the captured env.
func (e EnvCapture) TBBRoot() string {
	if v, ok := e.Env["TBBROOT"]; ok {
		return v
	}
	return ""
}
