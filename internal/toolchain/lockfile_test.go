package toolchain

import (
	"testing"
)

func TestParseAndMarshalRoundTrip(t *testing.T) {
	input := `oneapi:
  repo: https://apt.repos.intel.com/oneapi
  packages:
    intel-oneapi-compiler-dpcpp-cpp: 2026.1.0-235
    intel-oneapi-mkl-devel: 2026.1.0-236
    intel-oneapi-tbb-devel: 2023.1.0-151
`
	lf, err := ParseLockfile(input)
	if err != nil {
		t.Fatalf("ParseLockfile: %v", err)
	}

	if lf.OneAPI.Repo != "https://apt.repos.intel.com/oneapi" {
		t.Errorf("repo = %q", lf.OneAPI.Repo)
	}

	if len(lf.OneAPI.Packages) != 3 {
		t.Fatalf("expected 3 packages, got %d", len(lf.OneAPI.Packages))
	}

	if v := lf.OneAPI.Packages["intel-oneapi-compiler-dpcpp-cpp"]; v != "2026.1.0-235" {
		t.Errorf("compiler version = %q", v)
	}
	if v := lf.OneAPI.Packages["intel-oneapi-tbb-devel"]; v != "2023.1.0-151" {
		t.Errorf("tbb version = %q", v)
	}

	// Marshal and re-parse
	out, err := MarshalLockfile(lf)
	if err != nil {
		t.Fatalf("MarshalLockfile: %v", err)
	}
	lf2, err := ParseLockfile(string(out))
	if err != nil {
		t.Fatalf("re-parse: %v", err)
	}

	if len(lf2.OneAPI.Packages) != 3 {
		t.Errorf("round-trip lost packages: %d", len(lf2.OneAPI.Packages))
	}
	for k, v := range lf.OneAPI.Packages {
		if lf2.OneAPI.Packages[k] != v {
			t.Errorf("round-trip mismatch for %s: %q != %q", k, lf2.OneAPI.Packages[k], v)
		}
	}
}

func TestParseLockfileWithComments(t *testing.T) {
	input := `oneapi:
  repo: https://apt.repos.intel.com/oneapi
  packages:
    intel-oneapi-compiler-dpcpp-cpp: 2026.1.0-235  # the compiler
    intel-oneapi-mkl-devel: 2026.1.0-236
    intel-oneapi-tbb-devel: 2023.1.0-151   # note the skew
`
	lf, err := ParseLockfile(input)
	if err != nil {
		t.Fatalf("ParseLockfile: %v", err)
	}

	if v := lf.OneAPI.Packages["intel-oneapi-compiler-dpcpp-cpp"]; v != "2026.1.0-235" {
		t.Errorf("compiler version = %q (comment not stripped)", v)
	}
	if v := lf.OneAPI.Packages["intel-oneapi-tbb-devel"]; v != "2023.1.0-151" {
		t.Errorf("tbb version = %q (comment not stripped)", v)
	}
}

func TestParseLockfileEmpty(t *testing.T) {
	lf, err := ParseLockfile("")
	if err != nil {
		t.Fatalf("ParseLockfile(empty): %v", err)
	}
	if len(lf.OneAPI.Packages) != 0 {
		t.Errorf("expected 0 packages, got %d", len(lf.OneAPI.Packages))
	}
}

func TestMarshalIsDeterministic(t *testing.T) {
	lf := NewLockfile()
	lf.OneAPI.Packages["c-pkg"] = "1.0"
	lf.OneAPI.Packages["a-pkg"] = "2.0"
	lf.OneAPI.Packages["b-pkg"] = "3.0"

	out1, err := MarshalLockfile(lf)
	if err != nil {
		t.Fatalf("MarshalLockfile: %v", err)
	}
	out2, err := MarshalLockfile(lf)
	if err != nil {
		t.Fatalf("MarshalLockfile: %v", err)
	}

	if string(out1) != string(out2) {
		t.Error("MarshalLockfile is not deterministic")
	}

	// Check ordering: a-pkg should come before b-pkg before c-pkg.
	// Versions are quoted because these test values would otherwise
	// round-trip as YAML floats rather than strings; real oneAPI
	// versions like 2026.1.0-235 are unambiguous and stay bare.
	expected := `oneapi:
  repo: https://apt.repos.intel.com/oneapi
  packages:
    a-pkg: "2.0"
    b-pkg: "3.0"
    c-pkg: "1.0"
`
	if string(out1) != expected {
		t.Errorf("MarshalLockfile = %q, want %q", out1, expected)
	}
}
