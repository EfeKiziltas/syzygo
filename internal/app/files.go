package app

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/export"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

// WriteFile renders an immutable snapshot. The caller can keep editing and
// playing the session while this runs. Practice clicks never enter an export.
func WriteFile(path string, p document.Pattern, kit instrument.Kit) (string, error) {
	return WriteFrom("", path, p, kit)
}

// WriteFrom also remembers the source name used for a printed overview.
func WriteFrom(source, path string, p document.Pattern, kit instrument.Kit) (string, error) {
	return FileJob{Source: source, Path: path, Pattern: p, Kit: kit}.Run()
}

// FileJob owns exactly the state selected by one Save or export request.
// A normal Save checks the previous snapshot. Explicit replacement is a
// separate operation and must be confirmed by the window first.
type FileJob struct {
	Source, Path string
	LocalDir     string
	Pattern      document.Pattern
	Kit          instrument.Kit
	Check        *document.Pattern
	Replace      *storage.Target
	Progress     func(int)
}

func (j FileJob) Run() (string, error) {
	path, source, p, kit := j.Path, j.Source, j.Pattern, j.Kit
	if storage.Reserved(j.LocalDir, path) {
		return "", fmt.Errorf("this file is reserved for recovery. Choose another destination")
	}
	format := strings.ToLower(filepath.Ext(path))
	switch format {
	case ".mid", ".midi", ".wav":
		if err := export.CheckTracks(p); err != nil {
			return "", err
		}
	}
	target, err := storage.Destination(path, j.Replace != nil || j.Check != nil)
	if err != nil {
		return "", err
	}
	if j.Replace != nil && !target.SameVersion(*j.Replace) {
		return "", fmt.Errorf("the destination has changed. Check it and try again")
	}
	if j.Check != nil {
		if err := target.CheckPattern(*j.Check, kit); err != nil {
			return "", err
		}
	}
	var summary string
	err = target.Write(func(w io.Writer) error {
		switch format {
		case ".json":
			summary = "Saved pattern"
			var drafts []string
			for i, t := range p.Tracks {
				if t.Error != "" {
					drafts = append(drafts, fmt.Sprint(i+1))
				}
			}
			if len(drafts) > 0 {
				summary = "Saved playable notes. Unfinished text remains on track " + strings.Join(drafts, ", ")
			}
			return storage.WritePattern(w, p, kit, filepath.Dir(target.Path()))
		case ".svg":
			summary = "Exported overview"
			return export.SVG(w, p, storage.Display(storage.Stem(source)))
		case ".mid", ".midi":
			summary = fmt.Sprintf("Exported %s of MIDI", p.ExportSpan().Label("beat"))
			return export.MIDI(w, p)
		case ".wav":
			var library Library
			var samples sampleCache
			batch, err := samples.collect(p, audio.Rate, reopen, true)
			if err != nil {
				return err
			}
			heard := p
			heard.Tracks = nil
			for i, t := range p.Tracks {
				if p.Audible(i) {
					heard.Tracks = append(heard.Tracks, t)
				}
			}
			plan := library.plan(heard, DefaultPractice(), batch)
			span := p.ExportSpan()
			tail, err := export.WAVWithProgress(w, plan, span, j.Progress)
			summary = fmt.Sprintf("Exported %s of audio plus %.2f s decay", span.Label("beat"), float64(tail)/audio.Rate)
			return err
		default:
			return fmt.Errorf("choose a .wav, .mid, .svg or .json destination")
		}
	})
	if err != nil {
		return "", err
	}
	return summary, nil
}
