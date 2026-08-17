package llamacpp

import (
	"encoding/json"
	"maps"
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

// setvars.sh prints a multi-line banner; only the compiler version
// itself belongs in the manifest.
func TestLastNonEmptyLine(t *testing.T) {
	banner := `:: initializing oneAPI environment ...
   args: Using "$@" for setvars.sh arguments: --force
:: compiler -- latest
:: oneAPI environment initialized ::

Intel(R) oneAPI DPC++/C++ Compiler 2026.1.0 (2026.1.0.20260617)
`
	want := "Intel(R) oneAPI DPC++/C++ Compiler 2026.1.0 (2026.1.0.20260617)"
	if got := lastNonEmptyLine(banner); got != want {
		t.Errorf("lastNonEmptyLine = %q, want %q", got, want)
	}

	if got := lastNonEmptyLine(""); got != "" {
		t.Errorf("lastNonEmptyLine(empty) = %q, want empty", got)
	}
	if got := lastNonEmptyLine("  \n\n  \n"); got != "" {
		t.Errorf("lastNonEmptyLine(blank) = %q, want empty", got)
	}
	if got := lastNonEmptyLine("only line"); got != "only line" {
		t.Errorf("lastNonEmptyLine = %q, want %q", got, "only line")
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

	jsonStr, err := manifestToJSON(original)
	if err != nil {
		t.Fatalf("manifestToJSON: %v", err)
	}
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

	if !maps.Equal(parsed.CMakeFlags, original.CMakeFlags) {
		t.Errorf("cmake_flags = %v, want %v", parsed.CMakeFlags, original.CMakeFlags)
	}
	if !maps.Equal(parsed.OneAPIVersion, original.OneAPIVersion) {
		t.Errorf("oneapi_version = %v, want %v", parsed.OneAPIVersion, original.OneAPIVersion)
	}
}

// Manifest fields carry filesystem paths and compiler banners, which
// may contain quotes or backslashes. Those must survive a round trip
// rather than truncating the value or corrupting the document.
func TestManifestRoundTripEscaping(t *testing.T) {
	original := &Manifest{
		LlamaCppTag:   `tag "quoted"`,
		CompilerVer:   `icpx (Intel) "2026.1.0" \ build`,
		OutputDir:     `/home/user/dir with "quotes"/and\backslash`,
		CMakeFlags:    map[string]string{`FLAG"X`: `va\lue"`},
		OneAPIVersion: map[string]string{},
	}

	jsonStr, err := manifestToJSON(original)
	if err != nil {
		t.Fatalf("manifestToJSON: %v", err)
	}
	if !json.Valid([]byte(jsonStr)) {
		t.Fatalf("manifestToJSON produced invalid JSON:\n%s", jsonStr)
	}

	parsed, err := parseManifestJSON(jsonStr)
	if err != nil {
		t.Fatalf("parseManifestJSON: %v", err)
	}
	if parsed.CompilerVer != original.CompilerVer {
		t.Errorf("compiler = %q, want %q", parsed.CompilerVer, original.CompilerVer)
	}
	if parsed.OutputDir != original.OutputDir {
		t.Errorf("output = %q, want %q", parsed.OutputDir, original.OutputDir)
	}
	if !maps.Equal(parsed.CMakeFlags, original.CMakeFlags) {
		t.Errorf("cmake_flags = %v, want %v", parsed.CMakeFlags, original.CMakeFlags)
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

	jsonStr, err := manifestToJSON(m)
	if err != nil {
		t.Fatalf("manifestToJSON: %v", err)
	}
	if !json.Valid([]byte(jsonStr)) {
		t.Errorf("manifestToJSON produced invalid JSON:\n%s", jsonStr)
	}
}
