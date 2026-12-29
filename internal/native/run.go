package native

import (
	"errors"

	gio "gioui.org/app"
	"gioui.org/op"

	"github.com/EfeKiziltas/syzygo/internal/device"
	"github.com/EfeKiziltas/syzygo/internal/player"
	"github.com/EfeKiziltas/syzygo/internal/ui"
)

// Run owns the shared Gio event loop and device monitor. Both the
// pattern window and Sound Lab connect a replacement output silently.
func (platform *Window) Run(autoplay bool) error {
	w, view := platform.window, platform.editor
	title := view.Title()
	w.Option(gio.Title(title), gio.MinSize(ui.MinWidth, ui.MinHeight))
	monitor := device.NewMonitor(func(p *player.Player) (device.Stream, error) { return device.Open(p) }, w.Invalidate)

	var ops op.Ops
	minimised := false
	for {
		switch e := platform.NextEvent().(type) {
		case gio.DestroyEvent:
			view.Stop()
			monitor.Close()
			return errors.Join(e.Err, view.Close())
		case gio.ConfigEvent:
			minimised = e.Config.Mode == gio.Minimized
		case *gio.ClosingEvent:
			if !platform.requestClose() {
				e.Abort()
				if minimised {
					w.Option(gio.Windowed.Option())
				}
			}
		case gio.FrameEvent:
			gtx := gio.NewContext(&ops, e)
			change, next := monitor.Poll(gtx.Now, view.Retry)
			view.Retry = false
			if change.Err != nil {
				view.Output(change.Err)
				autoplay = false
			} else if change.Player != nil {
				view.Connect(change.Player, autoplay)
				autoplay = false
			}
			if !next.IsZero() {
				gtx.Execute(op.InvalidateCmd{At: next})
			}
			platform.BeforeFrame()
			view.Layout(gtx)
			e.Frame(gtx.Ops)
			if next := view.Title(); next != title {
				title = next
				w.Option(gio.Title(title))
			}
			platform.AfterFrame()
		}
	}
}
