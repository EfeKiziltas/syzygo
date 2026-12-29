package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// startTrial gives the interactive editor its own patterns and profile.
// Unlike --check, the drummer can save work here, so keep it after Quit.
func startTrial(s *app.Session, dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return "", fmt.Errorf("choose a new folder: %w", err)
	}

	starter := document.Starter(s.Kit)
	path := filepath.Join(dir, "Starter.json")
	if _, err := app.WriteFile(path, starter, s.Kit); err != nil {
		return "", fmt.Errorf("write starter: %w", err)
	}
	// A hand plays the open hi-hat instead of the pedal, so VoiceOver
	// can describe nine conflicts without the user editing any steps.
	example := starter.Clone()
	example.Tracks[1].Sound = s.Kit[instrument.HiHat][2]
	if _, err := app.WriteFile(filepath.Join(dir, "VoiceOver.json"), example, s.Kit); err != nil {
		return "", fmt.Errorf("write conflict pattern: %w", err)
	}
	if _, err := app.WriteFile(filepath.Join(dir, "ThreeLimbs.json"), document.ThreeLimbs(s.Kit), s.Kit); err != nil {
		return "", fmt.Errorf("write playback pattern: %w", err)
	}
	s.Open(starter, path)
	return filepath.Join(dir, "profile"), nil
}
