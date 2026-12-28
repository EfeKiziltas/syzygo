//go:build linux && !android

package native

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func TestDesktopAppearance(t *testing.T) {
	for i, want := range []appearance{dark, dark, light, dark} {
		signal := dbus.MakeVariant(uint32(i))
		if portalAppearance(signal) != want || portalAppearance(dbus.MakeVariant(signal)) != want {
			t.Fatalf("colour scheme %d", i)
		}
	}
}

// The test service only runs in the private bus created below. Never
// request the portal name on a developer's real desktop.
type testSettings struct{}

func (testSettings) Read(section, key string) (dbus.Variant, *dbus.Error) {
	if section != lookAndFeel || key != scheme {
		return dbus.Variant{}, dbus.MakeFailedError(errors.New("wrong key"))
	}
	return dbus.MakeVariant(dbus.MakeVariant(uint32(2))), nil
}

func TestPortalAppearance(t *testing.T) {
	if os.Getenv("SYZYGO_PORTAL_CHILD") != "private" {
		if _, err := exec.LookPath("dbus-run-session"); err != nil {
			t.Skip("no dbus-run-session")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "dbus-run-session", "--", os.Args[0], "-test.run=^TestPortalAppearance$")
		cmd.Env = append(os.Environ(), "SYZYGO_PORTAL_CHILD=private")
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, data)
		}
		return
	}
	const path dbus.ObjectPath = "/org/freedesktop/portal/desktop"
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer bus.Close()
	if err := bus.Export(testSettings{}, path, settings); err != nil {
		t.Fatal(err)
	}
	if reply, err := bus.RequestName(desktop, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal(reply, err)
	}
	events := make(chan appearance, 3)
	stop := watchAppearance(func(a appearance) { events <- a })
	defer stop()
	want := func(a appearance) {
		t.Helper()
		select {
		case got := <-events:
			if got != a {
				t.Fatal("appearance", got, "want", a)
			}
		case <-time.After(4 * time.Second):
			t.Fatal("no appearance change")
		}
	}
	want(light)
	for _, key := range []string{"contrast", scheme} {
		if err := bus.Emit(path, settings+".SettingChanged", lookAndFeel, key, dbus.MakeVariant(uint32(1))); err != nil {
			t.Fatal(err)
		}
	}
	want(dark)
	if err := bus.Emit(path, settings+".SettingChanged", lookAndFeel, scheme, dbus.MakeVariant(uint32(2))); err != nil {
		t.Fatal(err)
	}
	want(light)
}
