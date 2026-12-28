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

// Selected rechecks a pending action against its original sound.
func (e *Editor) Selected(target SoundTarget) (Track, error) {
	i := e.current.Index(target.id)
	if target.owner == e && target.epoch == e.epoch && i >= 0 {
		t := e.current.Tracks[i]
		if t.File == target.file && (t.Sound == target.sound || t.Sound.ID != 0 && t.Sound.ID == target.sound.ID) {
			return t, nil
		}
	}
	return Track{}, errors.New("the selected sound changed. Cancel and choose the track again")
}

func (e *Editor) LoadSample(target SoundTarget, path string) error {
	row, err := e.Selected(target)
	if err != nil {
		return err
	}
	if row.Made != nil {
		return e.revise(target, func(m *instrument.Made, slot int) (int, error) { return m.AddFile(slot, path) })
	}
	e.EditTrack(target.id, func(t *Track) { t.File = path })
	return nil
}
