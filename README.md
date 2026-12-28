# Syzygo

A drum machine for practising polymetry and polyrhythm. Give each part a short
loop, hear the parts together and see where they meet. A seven-step ride and a
three-step kick, for example, come back to the start together after 21 steps.

**First working build.** Syzygo is a Go and [Gio](https://github.com/gioui/gio)
rewrite of [Syzygy](https://github.com/EfeKiziltas/syzygy). It opens with a
four-part groove at 100 BPM. Play it, edit a part while it loops, undo the
edit and export the mix. The [first test results](docs/first-milestone.md)
cover Linux and the portable renderer. The macOS window and Core Audio output
still need testing on Apple silicon and Intel.

![Syzygo playing the starter groove. The ride, hi-hat, snare and kick repeat independently above a paged view of the 42-beat cycle.](docs/images/syzygo-starter.png)

*The Gio interface during playback, rendered by the
[screenshot test](internal/ui/screenshots_test.go). See also the
[original design concept](docs/images/syzygo-concept.png).*

## Run from source

Use Go 1.26 or newer. The [module](go.mod) pins Gio v0.10.3. The desktop
application uses cgo. On macOS install the Xcode Command Line Tools with
`xcode-select --install` if needed. On Debian or Ubuntu the development
packages include the following.

```sh
sudo apt install build-essential pkg-config libasound2-dev libwayland-dev \
  libxkbcommon-x11-dev libx11-xcb-dev libxcursor-dev libxfixes-dev \
  libvulkan-dev libegl-dev libgles-dev libffi-dev
```

From the repository root, run `go run ./cmd/syzygo` to open the starter or
`go run ./cmd/syzygo /path/to/groove.json` to open a built-in kit pattern.
Use `go build ./cmd/syzygo` to make a local executable. If the output device
is unavailable, you can still edit, save and export. Retry the output when
it is ready, then press Play.

### Try the starter

1. Press **Space** to play. Click a pad to cycle through rest, stroke, accent
   and ghost. Right-click to clear it. Click the BPM number to type a tempo.
2. Click a track name to change the instrument, sound, notation, rate, tempo,
   limb or EQ. Type `X` for an accent, `x` for a stroke, `g` for a ghost and
   `.` for a rest. Each part can have 1–32 steps.
3. Switch the hi-hat from **Pedal · Chick** to **Bow · Open**. The overview
   flags nine places where the pattern needs a third hand. Undo with
   **⌘Z** on macOS or **Ctrl+Z** on Linux. Add Shift to redo.
4. Use **⌘O** to open, **⌘S** to save a new copy, **⌘E** to export MIDI or
   **⌘⇧E** to export WAV. On Linux use Ctrl in place of Command. Enter a
   path in the dialog and press Return. Escape cancels.

**Use a new name for every save or export.** Existing files are left alone.
Saving needs a folder that supports hard links. It writes the last playable
steps. Unfinished text stays in the editor
and will be lost on close. There is no automatic session restore or recovery.
Patterns with custom instruments or WAV sources are refused. Instrument
editing, SVG, Sound Lab, native file pickers, light appearance and complete
keyboard and screen reader support are still ahead.

### Render without a window or sound device

These commands create three files in the current directory. The renderer
uses the same mixer as playback and leaves out practice clicks.

```sh
go run ./cmd/render starter.json
go run ./cmd/render -in starter.json starter.wav
go run ./cmd/render -in starter.json starter.mid
```

## Start here

| If you want to… | Read |
| --- | --- |
| See what remains to be built and verified | [Feature parity checklist](docs/parity.md) |
| Understand musical rules, file versions and exports | [Compatibility](docs/compatibility.md) |
| Trace an edit from a control to the speakers | [Architecture](ARCHITECTURE.md) |
| Understand the technology choices and the redesign | [Decisions](docs/decisions/README.md) |
| Make a small, reviewable change | [Contributing](CONTRIBUTING.md) |
| Check behaviour, latency and resource use | [Testing](TESTING.md) |
| Work on the repository as a coding agent | [Agent instructions](AGENTS.md) |

## First implementation milestone

The [starter groove](docs/compatibility.md#starter-groove) gives **42 beats,
52 limb meetings and no conflicts**. Its WAV and MIDI exports match the
pinned Rust build byte for byte in the [recorded checks](docs/first-milestone.md).
The next step is to play and edit the same pattern on a Mac, check the
device latency and compare responsiveness with Syzygy on the same hardware.

## Reference

The [feature parity checklist](docs/parity.md) targets
[Syzygy v2.1.0 at `60c975a`](https://github.com/EfeKiziltas/syzygy/tree/60c975aa748ef3ec9b026d32175b480e99b1a53b).
Syzygy remains a separate, read-only reference. Syzygo owns its implementation,
history and application data. The kit, sound designs, synthesis and audio
reference tests use material from that revision under
[Syzygy's MIT licence](docs/syzygy-LICENSE-MIT.txt).
