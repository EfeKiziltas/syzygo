// Package buildinfo provides the same identity for the window and command line.
package buildinfo

import "runtime/debug"

// Release is supplied by the packaging script for a versioned build.
var Release string

func Version() string {
	return describe(Release, Revision(), setting("vcs.modified") == "true")
}

func describe(release, revision string, modified bool) string {
	if release != "" {
		return release
	}
	if len(revision) >= 7 {
		short := revision[:7]
		if modified {
			short += ", local changes"
		}
		return "Development (" + short + ")"
	}
	return "Development"
}

// Revision distinguishes trials built from different commits of the same
// release. A source tree without version information has no revision.
func Revision() string {
	return setting("vcs.revision")
}

func setting(name string) string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == name {
				return setting.Value
			}
		}
	}
	return ""
}
