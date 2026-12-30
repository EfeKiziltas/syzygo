package ui

import (
	"fmt"
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/EfeKiziltas/syzygo/internal/document"
)

// Handle pointer events in window coordinates. A list can stop laying out
// the source row before the pointer reaches the other end of the score.
type reorder struct {
	tag            struct{ id byte }
	pointer        pointer.ID
	from           document.ID
	start, y       int
	to, line       int
	dragging, drop bool
	keyMove        document.ID
	keyTo          int
	held           key.Name
	reveal         bool
}

func (r *reorder) cancel() {
	r.from, r.keyMove = 0, 0
	r.dragging, r.drop = false, false
	r.held = ""
}

// A moved handle can lose focus before the user releases the arrow.
// Drain its repeats before another control can receive them.
func (r *reorder) suppressRepeat(gtx layout.Context) {
	for r.held != "" {
		e, ok := gtx.Event(withRelease(nil, r.held))
		if !ok {
			return
		}
		if e.(key.Event).State == key.Release {
			r.held = ""
		}
	}
}

func (c canvas) grip(g geometry, id document.ID, i int, labels *rowLabels) {
	b := box{g.left - 5, g.row/2 - 19, 19, 38}
	target := labels.grip.id
	count := len(c.session.Editor.Pattern().Tracks)
	c.hit(b, target, labels.grip.name, count > 1)
	r := &c.order
	col := grey
	if count < 2 {
		col = subdued
	} else if r.dragging && r.from == id {
		col = mint
	}
	for row := range 3 {
		for colIndex := range 2 {
			c.dot(b.x+5+colIndex*7, b.y+11+row*8, 1, col)
		}
	}
	if count < 2 || !c.gtx.Enabled() {
		return
	}
	area := clip.Rect(c.rect(b)).Push(c.gtx.Ops)
	pointer.CursorGrab.Add(c.gtx.Ops)
	area.Pop()
	tag := &c.controls[target].Clickable
	if c.access != nil {
		c.hideButton(tag)
		if r.from == 0 {
			// VoiceOver supplies a one-based position. The reader acts
			// after layout, with focus already on the handle.
			v := c.View
			n := integer{i + 1, 1, count, func(position int) {
				if v.order.from == 0 {
					v.moveTrack(id, position-1, true)
				}
			}}
			if labels.total != count {
				labels.total = count
				labels.positionValue = fmt.Sprintf("%d of %d", i+1, count)
			}
			c.exposeNumber(tag, b, labels.positionName, n, 1, labels.positionValue, "Decrease to move up. Increase to move down.")
		}
	}
	if !c.gtx.Focused(tag) {
		return
	}
	for {
		e, ok := c.gtx.Event(withRelease(tag, key.NameUpArrow), withRelease(tag, key.NameDownArrow))
		if !ok {
			break
		}
		k, ok := e.(key.Event)
		if !ok {
			continue
		}
		if k.State == key.Release {
			if k.Name == r.held {
				r.held = ""
			}
			continue
		}
		if r.held == k.Name || r.from != 0 || k.Modifiers != 0 {
			continue
		}
		r.held = k.Name
		next := i
		if r.keyMove == id {
			next = r.keyTo
		}
		if k.Name == key.NameDownArrow {
			next++
		} else {
			next--
		}
		if next >= 0 && next < len(c.session.Editor.Pattern().Tracks) {
			r.keyMove, r.keyTo = id, next
		}
	}
}

// A row can contain multiple lines of pads, settings and a sound editor.
// Use the actual measured heights, including a partially visible first row.
type rowBounds struct {
	i, top, end int
}

func (r *reorder) destination(rows []rowBounds, src int) {
	if len(rows) == 0 {
		return
	}
	slot := rows[0].i
	line := rows[0].top
	for _, row := range rows {
		if r.y < (row.top+row.end)/2 {
			break
		}
		slot, line = row.i+1, row.end
	}
	// The slot is measured before lifting the source from the list.
	if slot > src {
		slot--
	}
	r.to, r.line = slot, line
}

func (c canvas) reorderTracks(p document.Pattern, g geometry, heights []int, top, bottom int) {
	r := &c.order
	if !c.gtx.Enabled() || len(p.Tracks) < 2 {
		r.cancel()
		return
	}
	pos := c.list.Position
	var bounds [document.MaxTracks]rowBounds
	rows := bounds[:0]
	y := top - pos.Offset
	for i := pos.First; i < pos.First+pos.Count; i++ {
		if i >= 1 && i <= len(p.Tracks) {
			rows = append(rows, rowBounds{i - 1, y, y + heights[i]})
		}
		y += heights[i]
	}
	if r.keyMove != 0 {
		// If the handle remains visible after the swap, leave the rest of
		// the list in place. A taller neighbour may push it out of view.
		r.reveal = true
		src := p.Index(r.keyMove)
		for _, row := range rows {
			if row.i != r.keyTo {
				continue
			}
			after := row.top
			if src < r.keyTo {
				after = row.end - heights[src+1]
			}
			r.reveal = after < top || after+c.px(g.row) > bottom
		}
	}
	area := clip.Rect(image.Rect(c.px(g.left-5), top, c.px(g.left+14), bottom)).Push(c.gtx.Ops)
	pass := pointer.PassOp{}.Push(c.gtx.Ops)
	event.Op(c.gtx.Ops, &r.tag)
	pass.Pop()
	area.Pop()
	for {
		ev, ok := c.gtx.Event(pointer.Filter{Target: &r.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e := ev.(pointer.Event)
		y := e.Position.Round().Y
		switch e.Kind {
		case pointer.Press:
			if r.from != 0 || e.Source == pointer.Mouse && e.Buttons != pointer.ButtonPrimary {
				continue
			}
			for _, row := range rows {
				if dy := y - row.top - c.px(g.row/2); dy >= -c.px(19) && dy < c.px(19) {
					r.from, r.to = p.Tracks[row.i].ID, row.i
					r.start, r.y, r.pointer = y, y, e.PointerID
					c.gtx.Execute(pointer.GrabCmd{Tag: &r.tag, ID: e.PointerID})
					c.releaseFocus(c.gtx)
					c.endEdit()
					break
				}
			}
		case pointer.Drag, pointer.Release:
			if r.from == 0 || r.pointer != e.PointerID {
				continue
			}
			if dy := y - r.start; dy >= c.px(4) || dy <= -c.px(4) {
				r.dragging = true
			}
			if e.Kind == pointer.Release {
				if !r.dragging {
					r.cancel()
					continue
				}
				r.drop = true
				// A stationary release commits the line shown on the last frame.
				if y == r.y {
					continue
				}
			}
			r.y = y
			r.destination(rows, p.Index(r.from))
		case pointer.Cancel:
			r.cancel()
		}
	}
	if !r.dragging || r.drop {
		return
	}
	from := p.Index(r.from)
	if from < 0 {
		r.cancel()
		return
	}
	r.destination(rows, from)
	if len(rows) > 0 && from != r.to {
		y := c.dp(max(top+c.px(2), min(bottom-c.px(2), r.line)))
		c.fill(box{g.left, y - 1, c.width - 2*g.left, 3}, 1, mint)
		c.dot(g.left, y, 4, mint)
	}
	pointer.CursorGrabbing.Add(c.gtx.Ops)
	if len(rows) == 0 {
		return
	}
	margin := c.px(38)
	delta := 0
	if r.y < top+margin && (rows[0].i > 0 || rows[0].top < top) {
		delta = -min(c.px(24), max(1, (top+margin-r.y)/2))
	} else if last := rows[len(rows)-1]; r.y > bottom-margin && (last.i+1 < len(p.Tracks) || last.end > bottom) {
		delta = min(c.px(24), max(1, (r.y-bottom+margin)/2))
	}
	if delta != 0 {
		c.list.Position.Offset += delta
		c.gtx.Execute(op.InvalidateCmd{At: c.gtx.Now.Add(time.Second / 60)})
	}
}

// Apply the move after the last edit on the old row and before Save or Play.
func (v *View) finishMove(gtx layout.Context) {
	r := &v.order
	if !r.drop && r.keyMove == 0 {
		return
	}
	id, to := r.keyMove, r.keyTo
	keyboard := !r.drop
	if !keyboard {
		id, to = r.from, r.to
	}
	r.from, r.keyMove, r.drop, r.dragging = 0, 0, false, false
	if !v.moveTrack(id, to, keyboard && r.reveal) {
		return
	}
	if keyboard {
		tag := v.controls[fmt.Sprintf("%d/grip", id)]
		if tag != nil {
			gtx.Execute(key.FocusCmd{Tag: &tag.Clickable})
		}
	}
	gtx.Execute(op.InvalidateCmd{})
}

func (v *View) moveTrack(id document.ID, to int, reveal bool) bool {
	v.endEdit()
	if !v.session.Editor.Move(id, to) {
		return false
	}
	if reveal {
		// Scroll by identity so an expanded neighbour cannot bury the handle.
		v.reveal = id
	}
	return true
}
