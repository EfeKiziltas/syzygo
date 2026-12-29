//go:build !linux && !darwin

package storage

import "os"

// Rely on the portable file attributes where the status change time
// is unavailable.
func changeTime(os.FileInfo) int { return 0 }
