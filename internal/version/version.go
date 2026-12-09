// Package version reports the build identity of the running Dyad binary.
package version

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
)

// Build identity. A release build overrides these with
//
//	-ldflags "-X github.com/albetnov/dyad/internal/version.Version=0.2.0 ..."
//
// When a value is left at its default the package may use the module build
// version embedded by the Go toolchain. It skips v0 module versions because
// those tags belong to Dyad Classic.
var (
	// Version is the release version, such as 0.2.0.
	Version = "dev"
	// Commit is the VCS revision the binary was built from.
	Commit = ""
	// Date is the RFC 3339 build timestamp.
	Date = ""
)

// Info is the resolved identity of the running binary.
type Info struct {
	Version string `json:"version"`
	Commit  string `json:"commit,omitempty"`
	Date    string `json:"date,omitempty"`
	Go      string `json:"go"`
}

// Current resolves the build identity, preferring linker values and falling
// back to the module build info.
func Current() Info {
	info := Info{
		Version: strings.TrimSpace(Version),
		Commit:  strings.TrimSpace(Commit),
		Date:    strings.TrimSpace(Date),
		Go:      runtime.Version(),
	}

	if build, ok := debug.ReadBuildInfo(); ok {
		if moduleVersion, ok := newDyadModuleVersion(build.Main.Version); ok &&
			(info.Version == "" || info.Version == "dev") {
			info.Version = strings.TrimPrefix(moduleVersion, "v")
		}
		for _, setting := range build.Settings {
			switch setting.Key {
			case "vcs.revision":
				if info.Commit == "" {
					info.Commit = setting.Value
				}
			case "vcs.time":
				if info.Date == "" {
					info.Date = setting.Value
				}
			}
		}
	}

	if info.Version == "" {
		info.Version = "dev"
	}
	return info
}

func newDyadModuleVersion(moduleVersion string) (string, bool) {
	moduleVersion = strings.TrimSpace(moduleVersion)
	if moduleVersion == "" || moduleVersion == "(devel)" {
		return "", false
	}
	moduleVersion = strings.TrimPrefix(moduleVersion, "v")
	major, _, ok := strings.Cut(moduleVersion, ".")
	if !ok || major == "0" {
		return "", false
	}
	return moduleVersion, true
}

// String renders the identity as "0.2.0 (commit abc1234, 2026-11-02)".
func (i Info) String() string {
	details := make([]string, 0, 2)
	if i.Commit != "" {
		details = append(details, "commit "+shortCommit(i.Commit))
	}
	if day := calendarDay(i.Date); day != "" {
		details = append(details, day)
	}
	if len(details) == 0 {
		return i.Version
	}
	return fmt.Sprintf("%s (%s)", i.Version, strings.Join(details, ", "))
}

// shortCommit trims a full revision to the seven characters git uses.
func shortCommit(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

// calendarDay returns the date part of an RFC 3339 timestamp.
func calendarDay(timestamp string) string {
	if at := strings.IndexByte(timestamp, 'T'); at > 0 {
		return timestamp[:at]
	}
	return timestamp
}
