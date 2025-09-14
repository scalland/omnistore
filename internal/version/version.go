// Package version provides version information for the omnistore library.
package version

import (
	"runtime"
	"runtime/debug"
)

// Version is the current version of omnistore.
// This is set at build time using -ldflags.
var Version = "v0.1.0-dev"

// BuildInfo contains build-time information.
type BuildInfo struct {
	Version   string
	GitCommit string
	BuildTime string
	GoVersion string
}

// Get returns the current version and build information.
func Get() BuildInfo {
	info := BuildInfo{
		Version:   Version,
		GoVersion: runtime.GOARCH + "/" + runtime.GOOS,
	}

	// Try to get build info from debug.ReadBuildInfo if available
	if buildInfo, ok := debug.ReadBuildInfo(); ok {
		info.GoVersion = buildInfo.GoVersion

		// Look for VCS information
		for _, setting := range buildInfo.Settings {
			switch setting.Key {
			case "vcs.revision":
				if len(setting.Value) >= 7 {
					info.GitCommit = setting.Value[:7]
				} else {
					info.GitCommit = setting.Value
				}
			case "vcs.time":
				info.BuildTime = setting.Value
			}
		}
	}

	return info
}

// String returns a human-readable version string.
func (b BuildInfo) String() string {
	version := b.Version
	if b.GitCommit != "" {
		version += " (" + b.GitCommit + ")"
	}
	return version
}

// Detailed returns a detailed version string with all available information.
func (b BuildInfo) Detailed() string {
	result := "omnistore " + b.Version
	if b.GitCommit != "" {
		result += "\nGit Commit: " + b.GitCommit
	}
	if b.BuildTime != "" {
		result += "\nBuild Time: " + b.BuildTime
	}
	result += "\nGo Version: " + b.GoVersion
	return result
}
