// Package buildinfo holds the version, commit and date the binary was built
// from. The linker sets them; tools/dist/ldflags.sh prints the flags for the
// current tree:
//
//	go build -ldflags "$(tools/dist/ldflags.sh)" ./cmd/nsop
//
// A release reports its tag without the v (0.1.0); any other build reports
// what git describe says about its commit (0.1.0-3-gabc1234, or the short
// commit before the first tag). A build without the flags reports dev.
package buildinfo

import (
	"fmt"
	"runtime"
)

var (
	Version = "dev"
	// Commit is the abbreviated commit hash.
	Commit = "unknown"
	// Date is the commit time in UTC, RFC 3339, so that two builds of one
	// commit are identical.
	Date = "unknown"
)

// String describes the build on one line:
// "nsop 0.1.0 (commit abc1234def56, built 2026-12-05T17:47:02Z, go1.27.4 linux/amd64)".
func String() string {
	return fmt.Sprintf("nsop %s (commit %s, built %s, %s %s/%s)",
		Version, Commit, Date, runtime.Version(), runtime.GOOS, runtime.GOARCH)
}
