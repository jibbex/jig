package bench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseSuite(t *testing.T) {
	s, err := ParseSuite([]byte("name: llm\nkind: llm\nsummary: x\nparams:\n  ctx: 4096\n"))
	if err != nil {
		t.Fatalf("ParseSuite: %v", err)
	}
	if s.Name != "llm" || s.Kind != KindLLM {
		t.Errorf("suite = %+v", s)
	}
	if _, ok := s.Params["ctx"]; !ok {
		t.Errorf("params missing ctx: %v", s.Params)
	}
}

func TestParseSuiteRequiresFields(t *testing.T) {
	if _, err := ParseSuite([]byte("kind: llm\n")); err == nil {
		t.Fatal("missing name should error")
	}
	if _, err := ParseSuite([]byte("name: x\n")); err == nil {
		t.Fatal("missing kind should error")
	}
}

func TestParseSuiteRejectsUnknownKey(t *testing.T) {
	if _, err := ParseSuite([]byte("name: x\nkind: llm\nbogus: 1\n")); err == nil {
		t.Fatal("unknown key should error")
	}
}

func TestLoadSuites(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.yaml"), []byte("name: a\nkind: llm\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.yaml"), []byte("name: b\nkind: embed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A non-yaml file must be ignored.
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	suites, err := LoadSuites(dir)
	if err != nil {
		t.Fatalf("LoadSuites: %v", err)
	}
	if len(suites) != 2 {
		t.Fatalf("len = %d, want 2", len(suites))
	}
	if suites[0].Name != "a" || suites[1].Name != "b" {
		t.Errorf("suites not sorted: %+v", suites)
	}
}

func TestCPUModelFrom(t *testing.T) {
	in := "processor\t: 0\nmodel name\t: Intel(R) Core(TM) Ultra 7 258V\nflags\t: fpu\n"
	if got := cpuModelFrom(in); got != "Intel(R) Core(TM) Ultra 7 258V" {
		t.Errorf("cpuModelFrom = %q", got)
	}
	if got := cpuModelFrom("nothing here\n"); got != "" {
		t.Errorf("cpuModelFrom = %q, want empty", got)
	}
}

func TestParseSyclLS(t *testing.T) {
	in := "\n[opencl:gpu:0] Intel(R) Arc(TM) Graphics\n[opencl:cpu:0] Intel(R) Core(TM)\n\n"
	devs := parseSyclLS(in)
	if len(devs) != 2 {
		t.Fatalf("len = %d, want 2: %v", len(devs), devs)
	}
}

func TestGPUFromDevices(t *testing.T) {
	devs := []string{"[opencl:cpu:0] Intel(R) Core(TM)", "[opencl:gpu:0] Intel(R) Arc(TM) Graphics"}
	if got := gpuFromDevices(devs); got != devs[1] {
		t.Errorf("gpuFromDevices = %q, want the Arc line", got)
	}
	if got := gpuFromDevices([]string{"[opencl:cpu:0] Core"}); got != "" {
		t.Errorf("gpuFromDevices = %q, want empty (no GPU)", got)
	}
}

func TestRegistry(t *testing.T) {
	r := NewRegistry()
	if _, ok := r.Runner(KindSystem); ok {
		t.Error("empty registry should have no runners")
	}
	r.Register(KindSystem, SystemRunner{})
	if _, ok := r.Runner(KindSystem); !ok {
		t.Error("runner not found after Register")
	}
	if _, ok := r.Runner(KindLLM); ok {
		t.Error("unregistered kind should be absent")
	}
}

func TestSystemRunnerRun(t *testing.T) {
	run, err := (SystemRunner{}).Run(Suite{Name: "system", Kind: KindSystem})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if run.RunID == "" {
		t.Error("RunID empty")
	}
	if run.Kind != KindSystem || run.Status != StatusOK {
		t.Errorf("run = %+v", run)
	}
	if run.System.OS == "" {
		t.Error("System.OS empty")
	}
}

func TestNewRunIDUnique(t *testing.T) {
	a := NewRunID()
	b := NewRunID()
	if a == b {
		t.Errorf("two NewRunID calls returned the same value %q", a)
	}
}
