package document

import (
	"slices"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

const historyLimit = 100

// Editor has a single writer. Published snapshots and their preset data
// remain immutable. At most sixteen small track values change hands per edit.
type Editor struct {
	current    Pattern
	undo, redo []Pattern
	gesture    *Pattern
	next       ID
	epoch      uint64
}

func New(p Pattern) *Editor {
	e := &Editor{current: p.Clone()}
	for _, t := range p.Tracks {
		e.next = max(e.next, t.ID)
	}
	return e
}

// Pattern is read-only. To edit, use Change or EditTrack.
func (e *Editor) Pattern() Pattern { return e.current }

// Retains reports whether a track still has a route back into the editor.
// The window can forget its field selection once the last snapshot expires.
func (e *Editor) Retains(id ID) bool {
	if e.current.Index(id) >= 0 || e.gesture != nil && e.gesture.Index(id) >= 0 {
		return true
	}
	for _, history := range [][]Pattern{e.undo, e.redo} {
		for i := len(history) - 1; i >= 0; i-- {
			if history[i].Index(id) >= 0 {
				return true
			}
		}
	}
	return false
}

func (e *Editor) Change(edit func(*Pattern)) bool {
	next := e.current.Clone()
	edit(&next)
	if e.current.Equal(next) {
		return false
	}
	if e.gesture == nil {
		e.record(e.current)
	}
	e.current = next
	return true
}

func (e *Editor) EditTrack(id ID, edit func(*Track)) bool {
	i := e.current.Index(id)
	if i < 0 {
		return false
	}
	return e.Change(func(p *Pattern) { edit(&p.Tracks[i]) })
}

// LengthEdit keeps the original steps for the duration of a drag or
// a number edit. A temporary reduction to one step while typing 12
// must not discard the other strokes. A later edit starts afresh.
type LengthEdit struct {
	id             ID
	original, last music.Cell
	notation       string
}

func (l *LengthEdit) Resize(t *Track, steps int) {
	// Start again if a pad or another editor changed the part.
	if l.id != t.ID || l.last != t.Cell || t.Error != "" {
		l.id, l.original, l.notation = t.ID, t.Cell, t.Notation()
	}
	l.last = l.original.Resize(steps)
	t.SetCell(l.last)
	if l.last == l.original && l.notation != string(l.original) {
		t.Type(l.notation)
	}
}

func (e *Editor) Add(kit instrument.Kit) bool {
	if len(e.current.Tracks) >= MaxTracks {
		return false
	}
	choice := instrument.Kick
	for _, f := range instrument.Families {
		if !slices.ContainsFunc(e.current.Tracks, func(t Track) bool { return t.Made == nil && t.Sound.Family == f }) {
			choice = f
			break
		}
	}
	e.next++
	return e.Change(func(p *Pattern) {
		p.Tracks = append(p.Tracks, Track{ID: e.next, Sound: kit[choice][0], Grid: music.Sixteenth, Cell: "X...", Strip: Strip{Volume: 100}})
	})
}

func (e *Editor) Remove(id ID) bool {
	i := e.current.Index(id)
	if i < 0 {
		return false
	}
	return e.Change(func(p *Pattern) { p.Tracks = slices.Delete(p.Tracks, i, i+1) })
}

// Move uses the target index in the final order.
func (e *Editor) Move(id ID, to int) bool {
	i := e.current.Index(id)
	if i < 0 || to < 0 || to >= len(e.current.Tracks) || i == to {
		return false
	}
	return e.Change(func(p *Pattern) {
		t := p.Tracks[i]
		p.Tracks = slices.Insert(slices.Delete(p.Tracks, i, i+1), to, t)
	})
}

func (e *Editor) record(before Pattern) {
	if len(e.undo) == historyLimit {
		e.undo = slices.Delete(e.undo, 0, 1)
	}
	e.undo = append(e.undo, before)
	e.redo = nil
}

// A gesture that returns to the starting value preserves both history stacks.
func (e *Editor) Begin() {
	e.End()
	before := e.current
	e.gesture = &before
}

func (e *Editor) End() {
	if e.gesture != nil && !e.gesture.Equal(e.current) {
		e.record(*e.gesture)
	}
	e.gesture = nil
}

func (e *Editor) CanUndo() bool {
	return len(e.undo) > 0 || (e.gesture != nil && !e.gesture.Equal(e.current))
}
func (e *Editor) CanRedo() bool {
	return len(e.redo) > 0 && (e.gesture == nil || e.gesture.Equal(e.current))
}

func (e *Editor) Undo() bool {
	e.End()
	return e.restore(&e.undo, &e.redo)
}
func (e *Editor) Redo() bool {
	e.End()
	return e.restore(&e.redo, &e.undo)
}
func (e *Editor) restore(from, to *[]Pattern) bool {
	i := len(*from) - 1
	if i < 0 {
		return false
	}
	*to = append(*to, e.current)
	e.epoch++
	e.current = (*from)[i]
	*from = slices.Delete(*from, i, i+1)
	return true
}
