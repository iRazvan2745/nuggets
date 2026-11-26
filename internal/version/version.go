// Package version is the build's version, stamped at build time with
// -ldflags "-X pkg.bar/nuggets/internal/version.Version=2026.11-3": the build commit's month and
// its count among that month's commits, so versions order by age. Hub and worker images built from
// one commit share it, so a worker with an older version than its hub's is outdated.
package version

// Version is "dev" for unstamped builds, which are never reported as outdated.
var Version = "dev"

// Header carries a worker's version when it connects to the hub.
const Header = "X-Nuggets-Version"
