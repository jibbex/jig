// Package buildinfo identifies the running jig binary. Artefacts that
// jig writes record it, so a stale binary that silently produces stale
// output can be spotted rather than guessed at.
package buildinfo

import (
	"runtime/debug"
	"strings"
)

// Version is the release version. The Makefile overrides it at link
// time with `git describe`; a plain `go build` leaves it as the
// development default.
var Version = "0.1.0-dev"

// Info identifies one build of jig.
type Info struct {
	Version string `json:"version"`
	// Revision is the git commit, embedded by the toolchain itself
	// rather than passed in — it is empty only when built outside a
	// repository or with -buildvcs=false.
	Revision string `json:"revision,omitempty"`
	// Modified reports that the working tree had uncommitted changes,
	// which makes Revision insufficient to identify the source.
	Modified bool `json:"modified,omitempty"`
}

// Get returns the identity of the running binary.
func Get() Info {
	info := Info{Version: Version}

	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return info
	}

	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			info.Revision = s.Value
		case "vcs.modified":
			info.Modified = s.Value == "true"
		}
	}

	return info
}

// SameBuild reports whether two identities came from the same source.
// A modified working tree never matches anything, including itself:
// the revision no longer pins the contents.
func (i Info) SameBuild(other Info) bool {
	if i.Modified || other.Modified {
		return false
	}
	return i.SameRevision(other)
}

// SameRevision compares the committed source the two builds came from,
// ignoring whether either working tree was dirty. Together with
// SameBuild it separates "definitely a different build" from "same
// commit, but a modified tree means it cannot be confirmed".
func (i Info) SameRevision(other Info) bool {
	if i.Revision != "" && other.Revision != "" {
		return i.Revision == other.Revision
	}
	return i.Version == other.Version
}

// String renders the identity for display.
func (i Info) String() string {
	var b strings.Builder
	b.WriteString(i.Version)

	if i.Revision != "" {
		b.WriteString(" (")
		b.WriteString(shortRev(i.Revision))
		if i.Modified {
			b.WriteString(", dirty")
		}
		b.WriteString(")")
		return b.String()
	}

	if i.Modified {
		b.WriteString(" (dirty)")
	}
	return b.String()
}

func shortRev(rev string) string {
	const n = 12
	if len(rev) > n {
		return rev[:n]
	}
	return rev
}
