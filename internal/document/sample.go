package document

import (
	"errors"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// SoundTarget follows a track through a move. A different document,
// selected sound, recording, Undo or Redo invalidates the question.
type SoundTarget struct {
	owner *Editor
	epoch uint64
	id    ID
	sound *instrument.Preset
	file  string
}

func (e *Editor) Target(t Track) SoundTarget {
	return SoundTarget{e, e.epoch, t.ID, t.Sound, t.File}
}

func (e *Editor) LoadSample(target SoundTarget, path string) error {
	i := e.current.Index(target.id)
	if target.owner != e || target.epoch != e.epoch || i < 0 || e.current.Tracks[i].Sound != target.sound || e.current.Tracks[i].File != target.file {
		return errors.New("the selected sound changed. Cancel and choose the track again")
	}
	e.EditTrack(target.id, func(t *Track) { t.File = path })
	return nil
}
