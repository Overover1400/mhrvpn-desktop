package version

import "fmt"

// These are overridden at build time via -ldflags
//   go build -ldflags "-X github.com/.../version.Version=1.0.0 -X .../version.Commit=abc123"
var (
	Version = "1.0.0-dev"
	Commit  = "unknown"
	Date    = "unknown"
)

// String returns a human-friendly version banner.
func String() string {
	return fmt.Sprintf("MasterHttpRelayVPN %s (commit %s, built %s)", Version, Commit, Date)
}
