package ui

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/EfeKiziltas/syzygo/internal/document"
)

// The window owns the gesture boundary. The editor owns the snapshots.
// Only one control can group edits at a time.
type editGesture struct {
	owner  event.Tag
	last   time.Time
	length document.LengthEdit
}

const typingPause = time.Second

func (v *View) beginEdit(owner event.Tag, typedAt time.Time) {
	if v.edit.owner != owner {
		v.endEdit()
		v.session.Editor.Begin()
	} else if !typedAt.IsZero() && typedAt.Sub(v.edit.last) >= typingPause {
		v.session.Editor.Begin()
	}
	// A pause starts another Undo step. The part stays available
	// for the rest of the same length edit until focus changes.
	v.edit.owner, v.edit.last = owner, typedAt
}

func (g *editGesture) resize(t *document.Track, steps int) {
	if g.owner == nil {
		// A single click on plus or minus is a complete edit.
		t.SetCell(t.Cell.Resize(steps))
		return
	}
	g.length.Resize(t, steps)
}

func (v *View) endEdit() {
	if v.edit.owner != nil {
		v.session.Editor.End()
		v.edit = editGesture{}
		if v.drag != nil {
			v.drag.tag.down = false
			v.drag = nil
		}
	}
}

// A number stays local to the field until it is in range. A binding refers
// to the document and a stable row identity, never to a displayed index.
type integer struct {
	value, low, high int
	set              func(int)
}

type numberEdit struct {
	integer
	source               setting
	id                   string
	field                widget.Editor
	history              textHistory
	valid, seen, delayed bool
}

// Read each field up to the press that ends it. The final digit, a tap
// and the first letter in another field can all arrive before a redraw.
func (v *View) readInputs(gtx layout.Context) {
	v.released = nil
	if d := v.drag; d != nil {
		v.trackDrag(gtx, d.tag, d.integer, d.span)
	}
	r := v.rows[v.inspector]
	previous := v.nav.focused(gtx)
	var first pointer.Event
	var changed bool
	readTaps := v.canReadTaps()
	if readTaps {
		down := v.saveNotice.down
		changed, first = v.nextChange(gtx, previous, true)
		if first.Kind != 0 && v.startTap(gtx, down, first) && v.readTaps(gtx, r) {
			return
		}
	}
	var number, notation fieldFocus
	var click pointer.Event
	if changed || v.nav.file.Name != "" {
		number, notation = v.leaveField(gtx, previous, r)
	} else {
		// Only look for shortcuts when the first pass stopped at
		// a pointer event or left input for the reader.
		number, notation, click = v.fieldTransfer(gtx, r, !readTaps || first.Kind != 0)
	}
	if v.number != nil {
		v.number.seen = false
		v.readNumber(gtx, number)
	}
	if click.Kind == pointer.Release && gtx.Focused(fieldButton{}) && v.finishFirstNumber(gtx, r, click) {
		notation = enteringField | pressedField
	}
	if notation&enteringField != 0 && v.saveNotice.down.Kind == pointer.Press && v.tapAfterField(gtx) {
		v.releaseFocus(gtx)
		v.readNotation(gtx, r, notation|leavingField|keysOnly)
		v.finishTaps(gtx)
		return
	}
	if v.nav.file.Name != "" && notation&enteringField != 0 {
		notation |= leavingField
	}
	v.readNotation(gtx, r, notation)
}

// Finish an entire number edit that falls between two clicks.
// Use the binding the drummer actually pressed. The second field
// keeps its own click. Report whether it is the line of notation.
func (v *View) finishFirstNumber(gtx layout.Context, r *rowState, first pointer.Event) bool {
	site := v.nav.numberAt(first)
	if site.tag == nil {
		return false
	}
	target, focus := v.afterNumber(gtx, r, site)
	if target == nil {
		return false
	}
	w := v.controls[site.id]
	if w == nil || &w.Clickable != site.tag || !w.Clicked(gtx) {
		return false
	}
	// Retire the matching press too. A drag edits the number itself
	// and must not open the text field on release.
	gtx.Event(presses(&w.secondary))
	n := v.nav.adjustments[site.adjustment-1].bind(canvas{View: v, gtx: gtx})
	if n.set == nil {
		return false
	}
	n.value = v.trackDrag(gtx, &w.drag, n, 0)
	gtx.Execute(key.FocusCmd{Tag: target})
	if v.released != &w.drag {
		v.endEdit()
		v.number = newNumber(site.id, n)
		v.readNumber(gtx, enteringField|leavingField|fromButton|focus)
	}
	if focus&keysOnly != 0 {
		v.finishTaps(gtx)
	}
	return r != nil && target == &r.notation
}

func (v *View) readNotation(gtx layout.Context, r *rowState, notation fieldFocus) {
	if r == nil || (notation&leavingField == 0 && !gtx.Focused(&r.notation)) {
		return
	}
	// The last pad press, Undo or length edit can still be waiting
	// for a redraw. Type into the part as it stands now.
	p := v.session.Editor.Pattern()
	i := p.Index(v.inspector)
	if i < 0 {
		return
	}
	r.syncNotation(p.Tracks[i].Notation(), true)
	if notation&enteringField != 0 && v.nav.file.Name == "" {
		if fieldClick(gtx, r).Kind == pointer.Release {
			gtx.Execute(key.FocusCmd{Tag: fieldButton{}})
			notation |= leavingField
		} else if v.nextField(gtx, v.nav.focused(gtx)) {
			notation |= leavingField
		}
	}
	done := v.readPatternKeys(gtx, &r.notation, &r.history, notation, func(entry *fieldValue) {
		if value := entry.draft(); value != r.last {
			v.beginEdit(&r.notation, gtx.Now)
			r.last = value
			v.session.Editor.EditTrack(v.inspector, func(row *document.Track) { row.Type(value) })
			gtx.Execute(op.InvalidateCmd{})
		}
	})
	if done && gtx.Focused(&r.notation) {
		v.releaseFocus(gtx)
	}
}

// Save on a named pattern leaves the field open. If the drummer keeps
// typing, take the snapshot before that next edit. A trailing Save still
// waits for other controls, such as a pad tapped during this frame.
func (v *View) readPatternKeys(gtx layout.Context, e *widget.Editor, h *textHistory, focus fieldFocus, commit func(*fieldValue)) bool {
	if v.access != nil && v.access.unmarked == e {
		focus |= leavingField
	}
	// Even a mouse leaving the old field can advance Gio past the
	// first letter of a filename. Finish the keys in the old field.
	if v.nav.file.Name != "" {
		focus |= keysOnly
	}
	var save func(bool)
	if v.lab == nil && !v.busy && v.session.Path != "" {
		queued := len(v.menuEvents) != 0
		save = func(more bool) {
			// A reader press opening this field has already landed.
			// Only earlier actions still in the queue take precedence.
			if more && !queued && !v.access.beforeKeys(e) {
				v.save()
				return
			}
			v.queueCommand(MenuAction{Name: "save", Version: v.menuVersion})
		}
	}
	_, done := v.readKeys(gtx, e, h, focus, fieldActions{commit: commit, save: save})
	return done
}

func (v *View) readNumber(gtx layout.Context, focus fieldFocus) {
	n := v.number
	if n.delayed {
		focus |= enteringField
		n.delayed = false
	}
	done := v.readPatternKeys(gtx, &n.field, &n.history, focus, func(entry *fieldValue) {
		i, err := strconv.Atoi(entry.text)
		n.valid = err == nil && i >= n.low && i <= n.high
		if n.valid {
			entry.number = i
		}
		if entry.number != n.value {
			v.beginEdit(&n.field, gtx.Now)
			n.set(entry.number)
			n.value = entry.number
		}
		gtx.Execute(op.InvalidateCmd{})
	})
	// Even when Cancel beats the redraw that would have shown the
	// file dialog, finish the number and return to its button.
	if a := v.access; a != nil && a.text.file.Name != "" && v.currentMenu(a.text.file) && a.text.batches.cancelled() {
		done = true
		v.nav.restore = focusSite{tag: &n.field, id: n.id}
	}
	if done || !gtx.Focused(&n.field) {
		if gtx.Focused(&n.field) {
			v.releaseFocus(gtx)
		}
		v.number = nil
		v.endEdit()
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (v *View) finishInputs(gtx layout.Context) {
	// Keep commands sent just after a click. Gio checks the previous
	// frame's filters before delivering them to a new field.
	gtx.Event(editCommands...)
	// Never deliver an outstanding Paste after leaving a field, even
	// when the same editor regains focus before the clipboard replies.
	if k := v.textInput; k != nil {
		if !k.seen || !gtx.Focused(k.field) {
			v.textInput = nil
		}
		k.seen = false
	}
	// Gio can defer focus until the next frame when the button was
	// already focused. Let the field consume that event in readInputs.
	if n := v.number; n != nil && (!n.seen || v.modalOpen()) {
		v.number = nil
		gtx.Execute(op.InvalidateCmd{})
	}
	if owner := v.edit.owner; owner != nil && v.drag == nil && !gtx.Focused(owner) {
		v.endEdit()
	}
}

type numberStyle int

const (
	plain numberStyle = iota
	spacing
	tempo
	percent
	decibels
)

const spacingTip = "Changes step spacing. Use the length controls to change the repeat."

func (s numberStyle) unit() string {
	return [...]string{"", "", "BPM", "%", "dB"}[s]
}

// Read the number's input before drawing either it or a paired fader.
// Both need the same starting value for the reader's next adjustment.
func (c canvas) readAmount(id string, n integer, scrub bool) integer {
	w := c.controls[id]
	if w == nil || !w.enabled || !c.gtx.Enabled() || w.binding != c.binding {
		return n
	}
	n.value = c.nudge(&w.Clickable, n)
	if scrub {
		n.value = c.trackDrag(c.gtx, &w.drag, n, 0)
	}
	return n
}

// The tempo and the smaller steppers share the same button behaviour.
func (c canvas) stepValue(id, minus, plus string, n integer) integer {
	n = c.readAmount(id, n, true)
	if n.value > n.low && c.takeClick(c.controls[minus]) {
		n.add(-1)
	}
	if n.value < n.high && c.takeClick(c.controls[plus]) {
		n.add(1)
	}
	return n
}

func (c canvas) numberField(b box, name string, edit *numberEdit) {
	help := ""
	if c.access != nil {
		help = fmt.Sprintf("Enter a number from %d to %d.", edit.low, edit.high)
		if !edit.valid {
			help = "Outside the allowed range. " + help
		}
	}
	c.editBox(b, &edit.field, name, help, !edit.valid)
}

func (c canvas) amount(b box, id, name string, style numberStyle, source setting, n integer) {
	if edit := c.number; edit != nil && edit.id == id {
		edit.seen = true
		edit.integer = n
		if b.h > 34 {
			b.y += (b.h - 34) / 2
			b.h = 34
		}
		c.numberField(b, name, edit)
		return
	}
	value := strconv.Itoa(n.value)
	label, suffix := value, ""
	size := 14
	align := layout.Center
	switch style {
	case tempo:
		size = 27
		suffix = " BPM"
	case percent:
		label += "%"
		suffix = " percent"
		align = layout.E
	case decibels:
		label = fmt.Sprintf("%+d dB", n.value)
		suffix = " dB"
		size = 12
	}
	desc := name + " " + value + suffix + " · Type or use arrow keys"
	pressed, _ := c.opensField().hit(b, id, desc, true)
	w := c.controls[id]
	c.hideButton(&w.Clickable)
	if (style == plain || style == spacing || style == tempo) && c.scrub(b, w) {
		pressed = false
	}
	if pressed {
		edit := c.openNumber(id, source, n, c.access.keysForPress(&w.Clickable))
		if c.number == edit {
			// The field replaces this Tab stop until the edit is finished.
			c.nav.sites = c.nav.sites[:len(c.nav.sites)-1]
			c.numberField(b, name, edit)
			return
		}
		n.value = edit.value
		if c.nav.file.Name != "" {
			c.nav.last = c.nav.sites[len(c.nav.sites)-1]
			c.nav.pointer = false
		}
	}
	if c.gtx.Enabled() {
		c.nav.adjustable(adjustment{setting: source})
	}
	if t := c.exposeNumber(&w.Clickable, b, name, n, 1, style.unit(), "Press to type a value"); t != nil {
		t.item.CanPress, t.item.OpensField = true, true
	}
	weight := font.Medium
	if style == tempo {
		weight = font.Bold
	}
	if w.Hovered() {
		c.fill(b.inset(1), 4, alpha(foreground, 15))
		tip := spacingTip
		if style != spacing {
			tip = fmt.Sprintf("Type a value from %d to %d or use the arrow keys", n.low, n.high)
		}
		c.hint(b, id, tip)
	}
	c.text(b, label, size, weight, foreground, align)
}

func newNumber(id string, n integer) *numberEdit {
	value := strconv.Itoa(n.value)
	edit := &numberEdit{integer: n, id: id, seen: true, valid: true}
	e := &edit.field
	e.SingleLine, e.Submit = true, true
	e.Filter = "0123456789"
	if n.low < 0 {
		e.Filter += "-+"
	}
	e.MaxLen = max(len(strconv.Itoa(n.high)), len(strconv.Itoa(n.low)))
	edit.history.open(e, value)
	edit.history.current().number = n.value
	e.SetCaret(0, len(value))
	return edit
}

func (c canvas) openNumber(id string, source setting, n integer, first readerKeys) *numberEdit {
	edit := newNumber(id, n)
	edit.source = source
	edit.history.first = first
	e := &edit.field
	c.number = edit
	edit.delayed = !c.focusField(e)
	if !edit.delayed {
		focus := enteringField | fromButton
		if c.nextField(c.gtx, focusSite{}) {
			// A file shortcut has already moved focus on again.
			// Its text belongs to the filename alone.
			focus = enteringField | leavingField
		}
		c.readNumber(c.gtx, focus)
	}
	if c.number == edit {
		c.nav.restore = focusSite{tag: e}
	}
	return edit
}

var adjustmentKeys = [...]event.Filter{
	withRelease(nil, key.NameLeftArrow), withRelease(nil, key.NameRightArrow),
	withRelease(nil, key.NameUpArrow), withRelease(nil, key.NameDownArrow),
	withRelease(nil, key.NameHome), withRelease(nil, key.NameEnd),
}

func isNudge(name key.Name) bool {
	switch name {
	case key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow, key.NameHome, key.NameEnd:
		return true
	}
	return false
}

// An arrow, Undo, Save and another arrow can all precede one redraw.
// Take the snapshot at the shortcut and recheck the control after Undo.
func (c canvas) editKey(site focusSite, k key.Event) bool {
	switch k.Name {
	case "Z":
		if c.lab != nil || c.modalOpen() || c.CloseApproved || len(c.menuEvents) != 0 {
			return false
		}
		if k.State == key.Press {
			// A reader can move to a fader before Gio releases the
			// old editor. Undo and the next arrow belong to the fader.
			c.patternHistory(historyCommand(k))
			c.gtx.Execute(op.InvalidateCmd{})
		}
	case "S":
		if k.Modifiers != key.ModShortcut || c.lab != nil || c.modalOpen() || len(c.menuEvents) != 0 || c.session.Path == "" {
			return false
		}
		if k.State == key.Press {
			c.save()
		}
	default:
		if site.adjustment == 0 || !isNudge(k.Name) {
			return false
		}
		if n := c.nav.adjustments[site.adjustment-1].bind(c); n.set != nil {
			c.nudgeKey(site.tag, &n, k)
		}
	}
	return true
}

// Arrow repeat is a single history entry, even across many frames.
func (c canvas) nudge(tag event.Tag, n integer) int {
	if !c.gtx.Focused(tag) {
		return n.value
	}
	for {
		ev, ok := c.gtx.Event(adjustmentKeys[:]...)
		if !ok {
			return n.value
		}
		c.nudgeKey(tag, &n, ev.(key.Event))
	}
}

func (c canvas) nudgeKey(tag event.Tag, n *integer, k key.Event) {
	if k.State == key.Release {
		if c.edit.owner == tag {
			c.endEdit()
		}
		return
	}
	if k.Modifiers != 0 {
		return
	}
	switch k.Name {
	case key.NameLeftArrow, key.NameDownArrow:
		n.value--
	case key.NameRightArrow, key.NameUpArrow:
		n.value++
	case key.NameHome:
		n.value = n.low
	case key.NameEnd:
		n.value = n.high
	default:
		return
	}
	n.value = min(n.high, max(n.low, n.value))
	c.beginEdit(tag, time.Time{})
	n.set(n.value)
	c.gtx.Execute(op.InvalidateCmd{})
}

// Dragging a tempo or step count adjusts it relative to the initial value.
// A short click still selects the complete number for typing.
func (c canvas) scrub(b box, w *control) bool {
	defer clip.Rect(c.rect(b)).Push(c.gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(c.gtx.Ops).Pop()
	event.Op(c.gtx.Ops, &w.drag)
	return c.released == &w.drag
}

type dragHandle struct{ down bool }

// A zero span means a relative drag on a number. Sliders map the position
// to their full range. The binding lives only until release or cancellation.
type dragEdit struct {
	integer
	tag           *dragHandle
	pointer       pointer.ID
	span, initial int
	start         float32
	moved         bool
}

func (v *View) trackDrag(gtx layout.Context, tag *dragHandle, n integer, span int) int {
	// Read movement and Save together. A gesture reader looking only for
	// pointer events could consume a later position before the shortcut.
	input := pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel}
	for {
		var save event.Filter
		if tag.down && v.lab == nil && v.session.Path != "" && !v.busy && len(v.menuEvents) == 0 && !v.access.busy() {
			save = namedSave
		}
		ev, ok := gtx.Event(input, save)
		if !ok {
			return n.value
		}
		if k, ok := ev.(key.Event); ok {
			if k.State == key.Press {
				v.save()
			}
			continue
		}
		e := ev.(pointer.Event)
		if e.Kind == pointer.Press {
			if tag.down || e.Source == pointer.Mouse && e.Buttons != pointer.ButtonPrimary {
				continue
			}
			v.pointerFocus(gtx)
			v.beginEdit(tag, time.Time{})
			tag.down = true
			v.drag = &dragEdit{integer: n, tag: tag, span: span, initial: n.value, start: e.Position.X, pointer: e.PointerID}
		}
		d := v.drag
		if d == nil || d.tag != tag {
			continue
		}
		// Gio cancels the handler without a pointer ID.
		if e.Kind == pointer.Cancel {
			v.endEdit()
			return n.value
		}
		if e.PointerID != d.pointer {
			continue
		}
		// Match Gio's horizontal drag threshold before taking the pointer.
		if e.Kind == pointer.Drag && e.Priority < pointer.Grabbed && math.Abs(float64(e.Position.X-d.start)) > float64(gtx.Dp(3)) {
			gtx.Execute(pointer.GrabCmd{Tag: tag, ID: e.PointerID})
		}
		next := d.initial
		if d.span == 0 {
			next += int(gtx.Metric.PxToDp(int(e.Position.X-d.start))) / 5
		} else {
			ratio := float64(e.Position.X) / float64(d.span)
			next = d.low + int(math.Round(ratio*float64(d.high-d.low)))
		}
		next = min(d.high, max(d.low, next))
		if next != d.value {
			d.value, n.value, d.moved = next, next, true
			d.set(next)
			gtx.Execute(op.InvalidateCmd{})
		}
		if e.Kind == pointer.Release {
			if d.moved {
				v.released = tag
			}
			v.endEdit()
			// Another press can start a separate edit after Save.
			return n.value
		}
	}
}
