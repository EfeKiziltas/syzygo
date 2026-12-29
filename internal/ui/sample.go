package ui

import (
	"fmt"
	"path/filepath"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func techniqueLabel(t document.Track) string {
	return fmt.Sprintf("%s · MIDI %d", strokeName(t.Sound), t.Sound.Note)
}

func soundLabel(t document.Track) string {
	if t.File != "" {
		return storage.Display(filepath.Base(t.File))
	}
	return t.Sound.Label
}

func (c canvas) sampleControls(y int, t document.Track, id, name string, tint ink) {
	c.label(box{31, y, 82, 28}, "Sample", 13, grey)
	e := c.session.Editor
	if c.opensField().chip(box{116, y, 104, 28}, id+"load", "Load WAV", name+"load WAV", false, tint) {
		c.chooseSample(t)
	}
	if t.File == "" && t.Recording() != "" {
		if c.chip(box{228, y, 83, 28}, id+"reload", "Reload", name+"reload WAV", false, tint) {
			c.session.ReloadSample()
		}
		c.label(box{325, y, c.width - 350, 28}, techniqueLabel(t)+"   ·   "+storage.Display(filepath.Base(t.Recording())), 13, tint)
		return
	}
	if t.File == "" {
		c.label(box{234, y, c.width - 266, 28}, techniqueLabel(t)+"   ·   Load a recording to use it for this sound.", 13, grey)
		return
	}
	if c.chip(box{228, y, 100, 28}, id+"restore", "Restore", name+"restore "+t.Sound.Label, false, tint) {
		e.EditTrack(t.ID, func(t *document.Track) { t.File = "" })
		c.hearChange(t)
	}
	if c.chip(box{336, y, 83, 28}, id+"reload", "Reload", name+"reload WAV", false, tint) {
		c.session.ReloadSample()
	}
	c.label(box{434, y, c.width - 470, 28}, techniqueLabel(t)+"   ·   "+soundLabel(t), 13, tint)
}

func (c canvas) chooseSample(t document.Track) {
	if c.busy || c.dialog != nil || c.CloseApproved {
		return
	}
	c.ask(loadSample)
	if t.Recording() != "" {
		c.dialog = newDialog(loadSample, t.Recording())
		c.dialog.native = c.nativePanels
	}
	c.dialog.target = c.session.Editor.Target(t)
}
