// Package version holds build metadata injected at link time.
//
//	go build -ldflags "-X code.dev.nativeit.net/nativeit/ferry/internal/version.Version=v1.2.3 ..."
package version

import (
	"fmt"
	"runtime"
)

var (
	// Version is the semantic version, e.g. v1.2.3 or v1.3.0-rc.1.
	Version = "v0.0.0-dev"
	// Commit is the short git commit hash.
	Commit = "unknown"
	// Date is the build date in RFC 3339.
	Date = "unknown"
)

// String returns a human readable version line.
func String() string {
	return fmt.Sprintf("ferry %s (commit %s, built %s, %s/%s, %s)",
		Version, Commit, Date, runtime.GOOS, runtime.GOARCH, runtime.Version())
}
