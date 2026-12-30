package ui

import (
	"image"
	"math"
	"slices"
	"strconv"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/EfeKiziltas/syzygo/internal/document"
)

// AccessItem is a visible part of the window, in window pixels. IDs belong
// to the actual input targets and expire when they leave the active layer.
type AccessItem struct {
	ID                          uint64
	Bounds                      image.Rectangle
	Role, Label, Hint, Value    string
	Selected, Focused, CanPress bool
	OpensField                  bool
	Min, Max, Number            float64
	Selection                   TextRange
	Text                        *TextLayout
}

// AccessUpdate replaces the visible layer, including when it becomes empty.
// A partial update changes existing items in place, keeping order and focus.
type AccessUpdate struct {
	Items   []AccessItem
	Partial bool
}

// TextRange uses rune offsets, in reading order, with an exclusive end.
// The native adapter translates between Gio and the system's text indices.
type TextRange struct{ Start, End int }

type AccessAction struct {
	ID            uint64
	Action, Value string
	// EndsText means AppKit also sent the end of composition through
	// Gio. It separates keyboard input on either side of this action.
	EndsText bool
	// A selection or replacement applies only to the text the reader saw.
	Before    string
	Selection TextRange
}

// A menu command or shortcut can arrive between two reader actions.
// Preserve that boundary when Gio needs a frame to consume the first.
type accessEvent struct {
	AccessAction
	menu          MenuAction
	pointer       bool
	slide         *queuedSlide
	moveText      func() bool
	typing        readerKeys
	afterText     bool
	waitedForText bool
	quiet         bool
}

// A later row or Escape can close a panel after Gio has drawn it.
// Check the owner again before publishing or acting on its controls.
type accessPanel struct {
	settings document.ID
	open     *bool
}

type accessTarget struct {
	item   AccessItem
	tag    event.Tag
	panel  accessPanel
	row    int
	area   box
	number integer
	scale  float64
	step   int
}

type accessState struct {
	slide             *queuedSlide
	serial            uint64
	ids, next         map[event.Tag]uint64
	targets           []accessTarget
	items, previous   []AccessItem
	pending           []accessEvent
	text              readerInput
	unmarked          *widget.Editor
	desktop           TextRange
	resetFocus        bool
	tabs              int
	ready, committing bool
	quiet             bool
}

func (a *accessState) busy() bool {
	return a != nil && (a.committing || len(a.pending) > 0)
}

// EnableAccess enables a native accessibility tree on platforms where
// Gio's own semantics are insufficient. No native object retains a Go tag.
func (v *View) EnableAccess(enabled bool) {
	if !enabled {
		v.access = nil
		return
	}
	if v.access == nil {
		v.access = &accessState{ids: make(map[event.Tag]uint64), next: make(map[event.Tag]uint64)}
	}
}

// AccessItems lets the installation check find controls without consuming
// the native window's next update. Read only until the next layout.
func (v *View) AccessItems() []AccessItem {
	if v.access == nil {
		return nil
	}
	return v.access.items
}

// TakeAccess supplies the native window with changes since its last call.
// Both the full layer and partial updates are valid until the next layout.
func (v *View) TakeAccess() (AccessUpdate, bool) {
	a := v.access
	if a == nil || !a.ready {
		return AccessUpdate{}, false
	}
	a.ready = false
	if len(a.items) != len(a.previous) {
		return AccessUpdate{Items: a.items}, true
	}
	// Reuse the old buffer. We only overwrite entries already compared.
	changes := a.previous[:0]
	for i := range a.items {
		old, item := &a.previous[i], &a.items[i]
		if *old == *item {
			continue
		}
		if old.ID != item.ID || old.Role != item.Role || old.Focused != item.Focused {
			return AccessUpdate{Items: a.items}, true
		}
		changes = append(changes, *item)
	}
	return AccessUpdate{Items: changes, Partial: true}, len(changes) > 0
}

// QueueAccess is called on the window goroutine. Recheck the target after
// input, clipping, scrolling and modal changes before delivering the action.
func (v *View) QueueAccess(action AccessAction) {
	a := v.access
	if a == nil || v.CloseApproved || v.windowClose || action.ID == 0 {
		return
	}
	// Stop must reach playInput on the next frame even if earlier edits
	// still need several layouts. The current button retires on a change
	// of output, playback or modal state, so this cannot become a Play.
	if action.Action == "press" && v.session.WantPlay {
		if b := v.controls["play"]; b != nil && b.binding == true && a.ids[&b.Clickable] == action.ID {
			v.pressFromReader(&b.Clickable)
			// Stop takes effect now. Keep only the composition marker
			// so the next request cannot read past an earlier Save.
			if action.EndsText {
				a.pending = append(a.pending, accessEvent{AccessAction: AccessAction{EndsText: true}})
			}
			return
		}
	}
	a.pending = append(a.pending, accessEvent{AccessAction: action, quiet: v.changedOutput})
}

func (v *View) pressFromReader(b *widget.Clickable) {
	v.nav.readerPress = b
	// Play and Stop have different tags. The button changes before
	// navigation has seen the reader's focus on the old tag.
	if play := v.controls["play"]; play != nil && b == &play.Clickable {
		v.nav.restore = focusSite{tag: b, id: "play"}
	}
	b.Click()
}

func (a *accessState) reset() {
	if a != nil {
		clear(a.targets)
		a.targets = a.targets[:0]
	}
}

func (c canvas) expose(tag event.Tag, b box, item AccessItem) *accessTarget {
	a := c.access
	if a == nil || !c.gtx.Enabled() {
		return nil
	}
	a.targets = append(a.targets, accessTarget{item: item, tag: tag, panel: c.panel, row: c.slot, area: b})
	return &a.targets[len(a.targets)-1]
}

func (c canvas) exposeButton(w *control, id, name string, b box, role semantic.ClassOp, selected bool) {
	if c.access == nil {
		return
	}
	item := AccessItem{Label: name, Role: "button", Selected: selected, CanPress: true, OpensField: c.textButton}
	switch role {
	case semantic.CheckBox, semantic.Switch:
		item.Role = "checkbox"
	case semantic.RadioButton:
		item.Role = "radio"
	}
	switch id {
	case "limbNotice":
		item.Hint = limbHint
	case "overview":
		item.Hint = c.session.Score.Summary
	case "cycle":
		item.Role = "link"
		item.Hint = "Show the overview"
	case "play":
		item.Hint = c.output.detail
	case "metro":
		item.Hint = practiceTip
	case "click.play":
		item.Hint = countOnlyTip
	}
	c.expose(&w.Clickable, b, item)
}

// Keep instructions and warnings readable even when the drawn label
// has to shorten them. Static text never receives input.
func (c canvas) readLabel(id string, b box, text string, size int, col ink) {
	c.label(b, text, size, col)
	c.expose(id, b, AccessItem{Role: "text", Label: text})
}

// Replace the preceding press target when a field opens in its place.
func (c canvas) hideButton(tag event.Tag) {
	if a := c.access; a != nil && len(a.targets) > 0 && a.targets[len(a.targets)-1].tag == tag {
		a.targets = a.targets[:len(a.targets)-1]
	}
}

func (c canvas) exposeNumber(tag event.Tag, b box, name string, n integer, scale float64, text, help string) *accessTarget {
	if c.access == nil {
		return nil
	}
	value := float64(n.value) / scale
	item := AccessItem{Role: "slider", Label: name, Hint: help, Value: text, Number: value, Min: float64(n.low) / scale, Max: float64(n.high) / scale}
	t := c.expose(tag, b, item)
	if t != nil {
		t.number = n
		t.scale = scale
	}
	return t
}

func (c canvas) finishAccess(top int, heights []int, refresh bool) {
	a := c.access
	if a == nil {
		return
	}
	defer a.reset()
	// Any keys not taken by the original field have now expired.
	a.text = readerInput{}
	a.unmarked = nil
	a.resetFocus = false
	a.tabs = 0
	// Keep the last published layer for comparison even if the native
	// window skips a frame.
	if !a.ready {
		a.items, a.previous = a.previous, a.items
	}
	a.items = a.items[:0]
	a.ready = true
	clear(a.next)
	win := image.Rectangle{Max: c.gtx.Constraints.Max}
	if c.CloseApproved || c.modalOpen() != c.nav.modal {
		a.reset()
	}
	for i := range a.targets {
		target := &a.targets[i]
		p := target.panel
		if p.settings != 0 && p.settings != c.inspector || p.open != nil && !*p.open {
			continue
		}
		item := target.item
		r, clip := c.rect(target.area), win
		if target.row > 0 {
			r = r.Add(image.Pt(0, top+rowTop(c.list.Position, heights, target.row)))
			clip.Min.Y = top
		}
		// A conflict explanation can be taller than the viewport.
		// Expose its full text at the visible portion. Interactive
		// controls still require the whole target to be on screen.
		if item.Role == "text" {
			r = r.Intersect(clip)
		}
		if r.Empty() || !r.In(clip) {
			continue
		}
		item.Bounds = r
		item.Focused = c.gtx.Focused(target.tag)
		item.ID = a.ids[target.tag]
		if item.ID == 0 {
			a.serial++
			item.ID = a.serial
		}
		a.next[target.tag] = item.ID
		target.item.ID = item.ID
		a.items = append(a.items, item)
	}
	a.ids, a.next = a.next, a.ids
	// A menu command such as Undo can replace the pattern after Gio
	// measured these controls. Read the resulting values and positions
	// before applying the next request. A dialog already has a new layer.
	if len(a.pending) > 0 && !c.modalOpen() {
		// Moving focus before a pressed slider accepts its first
		// digits would discard the number. Menu commands already
		// wait for the next layout, after the digits.
		n := c.number
		enteringNumber := n != nil && n.delayed && len(n.history.first) > 0
		if refresh || a.pending[0].menu.Name == "" && enteringNumber {
			c.gtx.Execute(op.InvalidateCmd{})
			return
		}
	}
	a.dispatch(c)
}

// Follow the reader's action order, even when it moves up the screen.
// Gio consumes clicks and field edits during the next layout. A slider
// and its number also need that layout to see each other's latest value.
func (a *accessState) dispatch(c canvas) {
	a.committing = false
	for i, cmd := range a.pending {
		a.quiet = cmd.quiet
		if cmd.menu.Name != "" {
			// A delayed Undo cannot follow a button out of a closed panel.
			if cmd.ID != 0 {
				if item := a.item(cmd.ID); item == nil || !item.Focused {
					continue
				}
			}
			a.dispatchMenu(c, i, cmd)
			return
		}
		// A redraw can split the native request from its composition
		// marker. Give Gio one frame to deliver it so the next request
		// cannot mistake that marker for its own. Without text focus
		// Gio may drop it altogether.
		if cmd.EndsText && !cmd.afterText && !cmd.waitedForText {
			a.pending[i].waitedForText = true
			a.pending = slices.Delete(a.pending, 0, i)
			c.gtx.Execute(op.InvalidateCmd{})
			return
		}
		t := a.target(cmd.AccessAction)
		if t == nil {
			continue
		}
		takesTyping := t.item.takesTyping(cmd.Action)
		if t.item.Role == "button" && takesTyping && cmd.typing.cancelled() {
			// Escape arrived before the dialog opened. Leave focus on
			// its button without covering the editor.
			c.retireMenu()
			cmd.Action, cmd.typing = "focus", nil
		}
		site := c.editSite(t, cmd)
		if !t.deliver(c, cmd, site) {
			continue
		}
		c.gtx.Execute(op.InvalidateCmd{})
		if cmd.Action == "focus" && len(cmd.typing) == 0 {
			continue
		}

		// A click takes effect in the next layout. Keep the preview
		// decision with it and run its shortcuts before the next request.
		a.committing = site.tag == nil
		a.quiet = cmd.quiet && cmd.Action == "press"
		var next []accessEvent
		if !takesTyping && len(cmd.typing) > 0 {
			next = cmd.afterControl(c, site)
		}
		a.pending = slices.Replace(a.pending, 0, i+1, next...)
		return
	}
	clear(a.pending)
	a.pending = a.pending[:0]
	a.quiet = false
}

// Run the command after the current control has finished its edit.
// A file sheet may still have to wait for an earlier Save.
func (a *accessState) dispatchMenu(c canvas, i int, cmd accessEvent) {
	if c.asksPath(cmd.menu.Name) {
		if c.busy && c.working == saveFile && !c.windowClose && c.currentMenu(cmd.menu) {
			// The worker will wake the window to resume the queue.
			a.pending = slices.Delete(a.pending, 0, i)
			return
		}
		a.text = readerInput{file: cmd.menu, batches: cmd.typing}
	}
	c.menuEvents = append(c.menuEvents, cmd.menu)
	c.gtx.Execute(op.InvalidateCmd{})
	a.pending = slices.Delete(a.pending, 0, i+1)
}

// Recheck visibility after scrolling, moving a track or closing a panel.
// An immediate Stop has already reached its button and has no target.
func (a *accessState) target(cmd AccessAction) *accessTarget {
	if cmd.ID == 0 {
		return nil
	}
	for i := range a.targets {
		t := &a.targets[i]
		if t.item.ID == cmd.ID && t.item.Role != "text" && (cmd.Action != "press" || t.item.CanPress) {
			return t
		}
	}
	return nil
}

// A pad, mute, stepper or fader can edit the pattern immediately.
// A mouse click can also complete a toolbar command. A reader
// request on that button still needs a layout to press it.
func (c canvas) editSite(t *accessTarget, cmd accessEvent) focusSite {
	if c.lab != nil || c.modalOpen() || t.item.takesTyping(cmd.Action) {
		return focusSite{}
	}
	i := c.nav.find(focusSite{tag: t.tag})
	if i < 0 {
		return focusSite{}
	}
	site := c.nav.sites[i]
	if cmd.Action == "press" {
		target := c.buttonTap(site)
		if target.button == nil || target.command != "" && !cmd.pointer {
			return focusSite{}
		}
	} else if site.adjustment == 0 {
		return focusSite{}
	}
	return site
}

func (t *accessTarget) deliver(c canvas, cmd accessEvent, site focusSite) bool {
	focused := c.gtx.Focused(t.tag)
	stale := false
	switch {
	case site.tag != nil && cmd.Action == "press":
		if cmd.pointer {
			c.pointerFocus(c.gtx)
		} else {
			c.gtx.Execute(key.FocusCmd{Tag: t.tag})
			c.nav.last = site
		}
		c.buttonTap(site).apply(c, false)
	case cmd.pointer && cmd.Action == "press" && c.hasPathField():
		// A path edit may have retired Replace. Only the original
		// button can receive this click on the next layout.
		b, ok := t.tag.(*widget.Clickable)
		if !ok {
			return false
		}
		c.pointerFocus(c.gtx)
		b.Click()
	case cmd.pointer:
		if cmd.slide == nil || !cmd.slide.apply(c, site) {
			return false
		}
	case cmd.moveText != nil:
		if !focused || !cmd.moveText() && len(cmd.typing) == 0 {
			return false
		}
	case cmd.Action == "select" || cmd.Action == "replace":
		// Reject a stale range. Fresh typing still belongs to the field
		// if it remains visible and focused.
		stale = !t.editSelection(cmd.AccessAction)
		if stale && (len(cmd.typing) == 0 || !focused) {
			return false
		}
		c.gtx.Execute(key.FocusCmd{Tag: t.tag})
	default:
		if !t.act(c, cmd.AccessAction) {
			return false
		}
	}
	// Gio clears the desktop selection on a change of focus, even if
	// the reader returns to the field in this frame.
	a := c.access
	a.resetFocus = a.resetFocus || !focused
	if t.item.takesTyping(cmd.Action) {
		a.text = readerInput{id: cmd.ID, batches: cmd.typing, stale: stale}
	}
	return true
}

func selection(field *widget.Editor) TextRange {
	caret, anchor := field.Selection()
	return TextRange{min(caret, anchor), max(caret, anchor)}
}

func (a *accessTarget) editSelection(action AccessAction) bool {
	field, ok := a.tag.(*widget.Editor)
	if !ok || field.Text() != action.Before {
		return false
	}
	r := action.Selection
	if r.Start < 0 || r.End < r.Start || r.End > field.Len() {
		return false
	}
	if action.Action == "select" {
		field.SetCaret(r.End, r.Start)
		return true
	}
	// A keystroke or click may have moved the insertion point. Also
	// reject ranges that Gio adjusted to fit a whole grapheme.
	if selection(field) != r {
		return false
	}
	field.Insert(readerText(field, action.Value))
	return true
}

func (a *accessTarget) act(c canvas, action AccessAction) bool {
	focus := func() { c.gtx.Execute(key.FocusCmd{Tag: a.tag}) }
	switch action.Action {
	case "focus":
		focus()
		// The reader can open a sheet before the next navigation
		// pass. Return to this control when the sheet is cancelled.
		if i := c.nav.find(focusSite{tag: a.tag}); i >= 0 {
			c.nav.last = c.nav.sites[i]
		}
	case "press":
		focus()
		if b, ok := a.tag.(*widget.Clickable); ok {
			c.pressFromReader(b)
		}
	case "set", "increment", "decrement":
		if field, ok := a.tag.(*widget.Editor); ok && action.Action == "set" {
			focus()
			field.SetText(readerText(field, action.Value))
			return true
		}
		n := &a.number
		if n.set == nil {
			return false
		}
		value := n.value
		switch action.Action {
		case "set":
			v, err := strconv.ParseFloat(action.Value, 64)
			if err != nil || math.IsNaN(v) || v < a.item.Min || v > a.item.Max {
				return false
			}
			value = int(math.Round(v * a.scale))
		case "increment":
			value = min(n.high, value+max(1, a.step))
		case "decrement":
			value = max(n.low, value-max(1, a.step))
		}
		focus()
		if value >= n.low && value <= n.high && value != n.value {
			c.endEdit()
			n.set(value)
		}
	default:
		return false
	}
	return true
}
