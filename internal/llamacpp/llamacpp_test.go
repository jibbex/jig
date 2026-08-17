package llamacpp

import (
	"testing"
)

func TestDefaultBuildConfig(t *testing.T) {
	cfg := DefaultBuildConfig("/path/to/llama.cpp")

	if cfg.Generator != "Ninja" {
		t.Errorf("Generator = %q, want Ninja", cfg.Generator)
	}
	if cfg.MakeProgram != "ninja" {
		t.Errorf("MakeProgram = %q, want ninja", cfg.MakeProgram)
	}
	if cfg.CCompiler != "icx" {
		t.Errorf("CCompiler = %q, want icx", cfg.CCompiler)
	}
	if cfg.CXXCompiler != "icpx" {
		t.Errorf("CXXCompiler = %q, want icpx", cfg.CXXCompiler)
	}
	if !cfg.GGMLSYCL {
		t.Error("GGMLSYCL should be true by default")
	}
}

func TestCMakeArgs(t *testing.T) {
	cfg := DefaultBuildConfig("/src/llama.cpp")
	args := cfg.CMakeArgs()

	// Must contain -G Ninja (capital N) and -DCMAKE_MAKE_PROGRAM=ninja (lowercase)
	foundGenerator := false
	foundMakeProgram := false
	foundSYCL := false
	foundCCompiler := false
	foundCXXCompiler := false

	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "-G" && i+1 < len(args) && args[i+1] == "Ninja":
			foundGenerator = true
		case args[i] == "-DCMAKE_MAKE_PROGRAM=ninja":
			foundMakeProgram = true
		case args[i] == "-DGGML_SYCL=ON":
			foundSYCL = true
		case args[i] == "-DCMAKE_C_COMPILER=icx":
			foundCCompiler = true
		case args[i] == "-DCMAKE_CXX_COMPILER=icpx":
			foundCXXCompiler = true
		}
	}

	if !foundGenerator {
		t.Error("missing -G Ninja (capital N)")
	}
	if !foundMakeProgram {
		t.Error("missing -DCMAKE_MAKE_PROGRAM=ninja (lowercase)")
	}
	if !foundSYCL {
		t.Error("missing -DGGML_SYCL=ON")
	}
	if !foundCCompiler {
		t.Error("missing -DCMAKE_C_COMPILER=icx")
	}
	if !foundCXXCompiler {
		t.Error("missing -DCMAKE_CXX_COMPILER=icpx")
	}
}

func TestCMakeArgsExtraFlags(t *testing.T) {
	cfg := DefaultBuildConfig("/src")
	cfg.ExtraCMake = []string{"-DCMAKE_BUILD_TYPE=Release", "-DGGML_NATIVE=ON"}
	args := cfg.CMakeArgs()

	foundRelease := false
	foundNative := false
	for _, a := range args {
		if a == "-DCMAKE_BUILD_TYPE=Release" {
			foundRelease = true
		}
		if a == "-DGGML_NATIVE=ON" {
			foundNative = true
		}
	}
	if !foundRelease {
		t.Error("missing extra flag -DCMAKE_BUILD_TYPE=Release")
	}
	if !foundNative {
		t.Error("missing extra flag -DGGML_NATIVE=ON")
	}
}

func TestManifestRoundTrip(t *testing.T) {
	original := &Manifest{
		LlamaCppRev:   "abc123def",
		LlamaCppTag:   "b10217",
		CMakeFlags:    map[string]string{"GGML_SYCL": "ON", "CMAKE_C_COMPILER": "icx"},
		OneAPIVersion: map[string]string{"intel-oneapi-compiler-dpcpp-cpp": "2026.1.0-235"},
		CompilerVer:   "icpx (Intel) 2026.1.0",
		BuildTime:     "2026-08-17T20:00:00Z",
		OutputDir:     "/home/user/.local/share/jig/build/llama.cpp-sycl",
	}

	jsonStr := manifestToJSON(original)
	parsed, err := parseManifestJSON(jsonStr)
	if err != nil {
		t.Fatalf("parseManifestJSON: %v", err)
	}

	if parsed.LlamaCppRev != original.LlamaCppRev {
		t.Errorf("rev = %q, want %q", parsed.LlamaCppRev, original.LlamaCppRev)
	}
	if parsed.LlamaCppTag != original.LlamaCppTag {
		t.Errorf("tag = %q, want %q", parsed.LlamaCppTag, original.LlamaCppTag)
	}
	if parsed.CompilerVer != original.CompilerVer {
		t.Errorf("compiler = %q, want %q", parsed.CompilerVer, original.CompilerVer)
	}
	if parsed.BuildTime != original.BuildTime {
		t.Errorf("time = %q, want %q", parsed.BuildTime, original.BuildTime)
	}
	if parsed.OutputDir != original.OutputDir {
		t.Errorf("output = %q, want %q", parsed.OutputDir, original.OutputDir)
	}
}

func TestManifestToJSONValid(t *testing.T) {
	m := &Manifest{
		LlamaCppRev:   "rev123",
		LlamaCppTag:   "b10217",
		CMakeFlags:    map[string]string{"GGML_SYCL": "ON"},
		OneAPIVersion: map[string]string{},
		CompilerVer:   "icpx 2026.1",
		BuildTime:     "2026-08-17T20:00:00Z",
		OutputDir:     "/build",
	}

	jsonStr := manifestToJSON(m)

	if jsonStr == "" {
		t.Fatal("manifestToJSON returned empty string")
	}
	if jsonStr[0] != '{' {
		t.Errorf("JSON should start with {, got %c", jsonStr[0])
	}
}
