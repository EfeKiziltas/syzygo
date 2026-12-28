// Package buildinfo provides the same identity for the window and command line.
package buildinfo

import "runtime/debug"

// Release is supplied by the packaging script for a versioned build.
var Release string

func Version() string {
	if Release != "" {
		return Release
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" && len(setting.Value) >= 7 {
				return "Development (" + setting.Value[:7] + ")"
			}
		}
	}
	return "Development"
}
