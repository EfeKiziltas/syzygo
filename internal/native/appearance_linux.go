//go:build linux && !android

package native

import (
	"context"
	"os"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	desktop     = "org.freedesktop.portal.Desktop"
	settings    = "org.freedesktop.portal.Settings"
	lookAndFeel = "org.freedesktop.appearance"
	scheme      = "color-scheme"
)

// An absent desktop portal or no preference leaves the original dark theme.
// Connect only to an existing session. No desktop services are required.
func watchAppearance(send func(appearance)) func() {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return func() {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		bus, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
		if err != nil {
			return
		}
		defer bus.Close()
		followDesktop(ctx, bus, send)
	}()
	return cancel
}

func followDesktop(ctx context.Context, bus *dbus.Conn, send func(appearance)) {
	const path dbus.ObjectPath = "/org/freedesktop/portal/desktop"
	signals := make(chan *dbus.Signal, 8)
	bus.Signal(signals)
	defer bus.RemoveSignal(signals)
	start, cancel := context.WithTimeout(ctx, 2*time.Second)
	err := bus.AddMatchSignalContext(start, dbus.WithMatchSender(desktop), dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(settings), dbus.WithMatchMember("SettingChanged"), dbus.WithMatchArg(0, lookAndFeel), dbus.WithMatchArg(1, scheme))
	var value dbus.Variant
	portal := bus.Object(desktop, path)
	if portal.CallWithContext(start, settings+".Read", 0, lookAndFeel, scheme).Store(&value) == nil {
		send(portalAppearance(value))
	}
	cancel()
	if err != nil {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case sig, ok := <-signals:
			if !ok {
				return
			}
			if sig == nil || sig.Name != settings+".SettingChanged" || len(sig.Body) != 3 || sig.Body[0] != lookAndFeel || sig.Body[1] != scheme {
				continue
			}
			if setting, ok := sig.Body[2].(dbus.Variant); ok {
				send(portalAppearance(setting))
			}
		}
	}
}

func portalAppearance(v dbus.Variant) appearance {
	// Settings.Read wraps the requested variant in a second variant.
	if inner, ok := v.Value().(dbus.Variant); ok {
		v = inner
	}
	if v.Value() == uint32(2) {
		return light
	}
	return dark
}
