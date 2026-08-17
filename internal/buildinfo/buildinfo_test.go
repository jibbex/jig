package buildinfo

import "testing"

func TestGetReportsVersion(t *testing.T) {
	if got := Get().Version; got == "" {
		t.Error("Version is empty")
	}
}

func TestString(t *testing.T) {
	tests := []struct {
		name string
		info Info
		want string
	}{
		{
			name: "version only",
			info: Info{Version: "0.1.0-dev"},
			want: "0.1.0-dev",
		},
		{
			name: "with revision",
			info: Info{Version: "v1.2.3", Revision: "abcdef0123456789abcdef"},
			want: "v1.2.3 (abcdef012345)",
		},
		{
			name: "dirty with revision",
			info: Info{Version: "v1.2.3", Revision: "abcdef0123456789", Modified: true},
			want: "v1.2.3 (abcdef012345, dirty)",
		},
		{
			name: "dirty without revision",
			info: Info{Version: "v1.2.3", Modified: true},
			want: "v1.2.3 (dirty)",
		},
		{
			name: "short revision is not truncated",
			info: Info{Version: "v1", Revision: "abc"},
			want: "v1 (abc)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.info.String(); got != tt.want {
				t.Errorf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}

// SameRevision must ignore the dirty flag, so callers can tell an
// unverifiable build apart from a genuinely different one.
func TestSameRevisionIgnoresModified(t *testing.T) {
	a := Info{Version: "v1", Revision: "abc", Modified: true}
	b := Info{Version: "v1", Revision: "abc"}

	if !a.SameRevision(b) {
		t.Error("SameRevision should ignore Modified")
	}
	if a.SameBuild(b) {
		t.Error("SameBuild should still reject a dirty tree")
	}

	c := Info{Version: "v1", Revision: "def"}
	if a.SameRevision(c) {
		t.Error("SameRevision should reject a different revision")
	}
}

func TestSameBuild(t *testing.T) {
	tests := []struct {
		name string
		a, b Info
		want bool
	}{
		{
			name: "identical revisions match",
			a:    Info{Version: "v1", Revision: "abc"},
			b:    Info{Version: "v1", Revision: "abc"},
			want: true,
		},
		{
			name: "revision wins over matching version",
			a:    Info{Version: "v1", Revision: "abc"},
			b:    Info{Version: "v1", Revision: "def"},
			want: false,
		},
		{
			name: "falls back to version when no revision",
			a:    Info{Version: "v1"},
			b:    Info{Version: "v1"},
			want: true,
		},
		{
			name: "differing versions without revision",
			a:    Info{Version: "v1"},
			b:    Info{Version: "v2"},
			want: false,
		},
		{
			// This is the case that matters: a dirty tree means the
			// revision no longer identifies the source, so a rebuild
			// can differ without the revision changing.
			name: "dirty never matches, even itself",
			a:    Info{Version: "v1", Revision: "abc", Modified: true},
			b:    Info{Version: "v1", Revision: "abc", Modified: true},
			want: false,
		},
		{
			name: "one side dirty",
			a:    Info{Version: "v1", Revision: "abc"},
			b:    Info{Version: "v1", Revision: "abc", Modified: true},
			want: false,
		},
		{
			name: "one side missing revision",
			a:    Info{Version: "v1", Revision: "abc"},
			b:    Info{Version: "v1"},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.a.SameBuild(tt.b); got != tt.want {
				t.Errorf("SameBuild() = %v, want %v", got, tt.want)
			}
		})
	}
}
