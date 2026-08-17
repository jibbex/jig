package doctor

import (
	"strings"
	"testing"
)

func TestRunReturnsReport(t *testing.T) {
	r := Run()
	if len(r.Checks) == 0 {
		t.Fatal("Run() returned no checks")
	}

	// Every check must have a plane, name, and status
	for _, c := range r.Checks {
		if c.Plane == "" {
			t.Errorf("check missing plane: %+v", c)
		}
		if c.Name == "" {
			t.Errorf("check missing name: %+v", c)
		}
		if c.Status != StatusOK && c.Status != StatusWarn && c.Status != StatusFail {
			t.Errorf("check %s/%s has invalid status: %q", c.Plane, c.Name, c.Status)
		}
	}

	// Summary must add up
	total := r.Summary.OK + r.Summary.Warn + r.Summary.Fail
	if total != len(r.Checks) {
		t.Errorf("summary total %d != checks %d", total, len(r.Checks))
	}
}

func TestRunHasAllPlanes(t *testing.T) {
	r := Run()
	planes := make(map[string]bool)
	for _, c := range r.Checks {
		planes[c.Plane] = true
	}

	for _, want := range []string{"host", "services", "knowledge"} {
		if !planes[want] {
			t.Errorf("missing plane %q in report", want)
		}
	}
}

func TestRunIncludesGo(t *testing.T) {
	r := Run()
	found := false
	for _, c := range r.Checks {
		if c.Name == "go" {
			found = true
			break
		}
	}
	if !found {
		t.Error("report does not include a 'go' check")
	}
}

func TestFormatSize(t *testing.T) {
	tests := []struct {
		bytes int64
		want  string
	}{
		{512, "512 B"},
		{2048, "2.0 KB"},
		{241 * 1024 * 1024, "241.0 MB"},
		{8700 * 1024 * 1024, "8.5 GB"},
	}
	for _, tt := range tests {
		got := formatSize(tt.bytes)
		if !strings.HasPrefix(got, strings.Split(tt.want, " ")[0]) {
			t.Errorf("formatSize(%d) = %q, want %q", tt.bytes, got, tt.want)
		}
	}
}

func TestExtractMajorMinor(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"2026.1.0-235", "2026.1"},
		{"2023.1.0-151", "2023.1"},
		{"1.0", "1.0"},
		{"unknown", "unknown"},
	}
	for _, tt := range tests {
		got := extractMajorMinor(tt.input)
		if got != tt.want {
			t.Errorf("extractMajorMinor(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestDetectSkew(t *testing.T) {
	// No skew
	versions := map[string]string{
		"intel-oneapi-compiler-dpcpp-cpp": "2026.1.0-235",
		"intel-oneapi-mkl-devel":          "2026.1.0-236",
	}
	if skew := detectSkew(versions); skew != "" {
		t.Errorf("detectSkew returned %q for consistent versions", skew)
	}

	// Skew present
	versions = map[string]string{
		"intel-oneapi-compiler-dpcpp-cpp": "2026.1.0-235",
		"intel-oneapi-tbb-devel":          "2023.1.0-151",
	}
	if skew := detectSkew(versions); skew == "" {
		t.Error("detectSkew did not detect skew")
	}
}
