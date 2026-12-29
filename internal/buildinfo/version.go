// Package buildinfo provides the same identity for the window and command line.
package buildinfo

import "runtime/debug"

// Release is supplied by the packaging script for a versioned build.
var Release string

func Version() string {
	if Release != "" {
		return Release
	}
	if revision := Revision(); len(revision) >= 7 {
		return "Development (" + revision[:7] + ")"
	}
	return "Development"
}

// Revision distinguishes trials built from different commits of the same
// release. A source tree without version information has no revision.
func Revision() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" {
				return setting.Value
			}
		}
	}
	return ""
}
