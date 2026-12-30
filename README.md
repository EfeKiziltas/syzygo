# Syzygo

A drum machine for practising polymetry and polyrhythm. Give each part a short
loop, hear the parts together and see where they meet. A seven-step ride and a
three-step kick, for example, come back to the start together after 21 steps.

Syzygo is a Go and [Gio](https://github.com/gioui/gio) rewrite of
[Syzygy](https://github.com/EfeKiziltas/syzygy). Start with a four-part
groove at 100 BPM, change a part while it loops, or make an instrument
from a kit sound or WAV recording. Share a pattern, MIDI file, WAV mix or
SVG score. See [verified features and remaining work](docs/parity.md).

**In development.** The [latest checks](docs/parity-checks.md) cover
the Linux desktop, the portable renderer and native Gio windows, menus and
file sheets on Apple silicon and Intel Macs. On a [MacBook Pro with an M4 Pro](docs/parity-checks.md#build-161-on-a-macbook-pro),
both playback checks stayed below 20 ms. The [remaining Mac checks](docs/parity-checks.md#checks-on-a-physical-mac)
cover VoiceOver and cancelling a renamed export.

![Syzygo playing the starter groove. The ride, hi-hat, snare and kick repeat independently above a paged view of the 42-beat cycle.](docs/images/syzygo-starter.png)

*The Gio interface during playback, rendered with a simulated output delay
by the [screenshot test](internal/ui/screenshots_test.go). See also the
[original design concept](docs/images/syzygo-concept.png).*

## Try it on macOS

See the [trial download and installation guide](docs/macos.md) for
the universal app, checksum, launch warnings and audio troubleshooting.
Pushes and pull requests run the Linux checks. To make a trial, open
[Check Syzygo](https://github.com/EfeKiziltas/syzygo/actions/workflows/check.yml)
and choose **Run workflow** on `main`. Leave the extra Mac tests unticked
for a quick build.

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

To build and test in a fresh directory, run

```sh
git clone https://github.com/EfeKiziltas/syzygo.git
cd syzygo
go mod download
go mod verify
go test -mod=readonly ./...
go build -mod=readonly ./cmd/syzygo
./syzygo
```

From the repository root, run `go run ./cmd/syzygo` to resume the last session or
`go run ./cmd/syzygo /path/to/groove.json` to open a specific pattern. Add `--autoplay` to request playback at launch.

The top bar shows output latency when the driver reports it. Hover over
**Play** or **Stop** for the sample rate, buffer duration and any underruns.
If the output device is unavailable, you can still edit, save and export.
Retry the output when it is ready, then press Play. Run
`go run ./cmd/syzygo --version` to identify the build.

Use `go run ./cmd/syzygo --check` for a short [installation check](docs/macos.md#check-the-installed-editor).
It opens its own window, plays into memory and deletes its temporary
pattern, exports and profile when it finishes.

To try the editor yourself with a separate session and instrument list,
run `go run -buildvcs=true ./cmd/syzygo --trial "$HOME/Syzygo Trial"`.
Choose a new folder. It keeps three [example patterns](docs/macos.md#try-the-editor-with-a-separate-profile),
your trial profile and any work you save there.

For the [audible output check](docs/macos.md#check-playback-and-output-delay),
lower the volume and run `go run -buildvcs=true ./cmd/syzygo --check-audio`.
This plays a three-second pattern on the default output and reports
position, queue delay and underruns.

The `-buildvcs=true` flag asks Go to include the Git revision in these
two reports. If you downloaded the source without Git, omit the flag.

The window follows the system appearance on macOS and the desktop colour
preference on Linux. Without a preference it uses the dark theme. The
compact layout fits 820 × 480 points. A smaller work area scales the controls
and text together.

### Choosing instruments

Open track settings and choose **More instruments**. A track number
links the part to an instrument in the pattern. **Saved** and **App**
start independent copies from the personal library or the collection
supplied with this build. **My instruments** manages personal copies.

### Try the starter

A first launch opens the starter. To return to it later, create a fresh
copy with `go run ./cmd/render starter.json` and open that file.

1. Press **Space** to play. Click a pad to cycle through rest, stroke, accent
   and ghost. Right-click to clear it. Click the BPM number to type a tempo.
2. Click a track name to change the instrument, sound, notation, rate, tempo,
   limb or EQ. Type `X` for an accent, `x` for a stroke, `g` for a ghost and
   `.` for a rest. Each part can have 1–32 steps. Use the handle at the
   left to move a track. Drag it, focus it and use the up and down arrows,
   or adjust the track position with VoiceOver.
3. Switch the hi-hat from **Pedal · Chick** to **Bow · Open**. Press
   **9 limb conflicts** below the pattern title to see where you would
   need a third hand. Hover over **Cycle overview** for a summary, even
   when it is folded. If a track has its own tempo or the cycle is too
   large, press **Limbs not checked** to see why. Whilst playing,
   use the arrows beside the beat range to inspect a different page.
   Choose **Follow** to return to the playhead. Undo the hi-hat change
   with **⌘Z** on macOS or **Ctrl+Z** on Linux. Add Shift to redo.
4. Press **⌘O** to open, **⌘S** to save, **⇧⌘S** for Save As,
   **⌘E** to export MIDI, **⇧⌘E** for WAV or **⌥⌘E** for the score.
   On macOS, use the File menu or the system file sheet. Linux uses Ctrl
   in place of Command and accepts a typed or pasted path. Escape cancels.
5. In a track's sound controls, try **Listen**, load a WAV or make an
   instrument. A shared instrument changes on every track that uses it.
   Use an independent copy to edit a single track. When typing an
   instrument name, sound name or knob value, **⌘S** applies the edit
   and saves the pattern. **Save to my instruments** keeps a separate
   copy for use in other patterns.

To try a tuplet, click a track’s **Rate** and choose **Tuplet**.
The default spaces five steps over four beats. A seven-step part
still repeats after seven steps. Hover over **5:4** for both counts.
Click the underlined beat and bar counts to open the overview.
When they are too long to fit, click **Cycle details** to see
the exact numbers, even if the chart is unavailable.

Turn on **Metronome** for a count-in. In 3/4 with two bars selected,
the counter shows 1, 2, 3 twice before the tracks start. During the
groove, the beat number keeps increasing and the dots show your place
in the bar.

Use **Tab** to move through a track's steps in order, even when they
wrap onto another line. **Shift-Tab** goes back. In the MIDI note
chooser, Tab follows note numbers and the arrow keys move across or
down the grid. Press Return on a number to select it for typing.

When the tracks or Sound Lab controls extend below the window, use
the wheel, drag the scrollbar or press Page Up and Page Down. With the
scrollbar focused, use the arrows for small steps and Home or End to
jump to the top or bottom. Escape returns Space to the transport.

Open a message above the tracks to read it in full. Long messages have
their own scrollbar and use the same keys. Escape closes the message.

Whilst typing, Undo and Redo apply to that field. If Undo restores
unfinished notation, the last playable steps stay on the pads and in
the mix. Press Escape to leave the field before using Undo on the whole
pattern.

### Keep your work

**Save updates the open file.** Use Save As to try changes on a separate
copy, especially when testing patterns from Syzygy. A changed file on disk
or an existing export needs an explicit decision before replacement.
Patterns keep the last playable steps. A WAV recording remains a separate
file, so keep it with the pattern when moving between computers.

On normal exit, Syzygo remembers the session, including unfinished notation.
A separate recovery copy protects unsaved playable changes after a crash.
It uses `~/Library/Application Support/Syzygo` on macOS and the `Syzygo`
folder under the user's configuration directory on Linux. Syzygy's own
settings and library stay separate.

### Render without a window or sound device

These commands create four files in the current directory. The renderer
uses the same mixer as playback and leaves out practice clicks.

```sh
go run ./cmd/render starter.json
go run ./cmd/render -in starter.json starter.wav
go run ./cmd/render -in starter.json starter.mid
go run ./cmd/render -in starter.json starter.svg
```

## Sound Lab

Run `go run ./cmd/soundlab` from the source folder to edit the kit or
the instruments supplied with future builds. To try it without changing
the source files, point the command at a disposable copy.

```sh
assets="$(mktemp -d)"
cp internal/instrument/kit.json internal/instrument/instruments.json "$assets/"
go run ./cmd/soundlab -assets "$assets"
```

![Sound Lab with the selected ride, accent pattern, comparison controls and eight knobs.](docs/images/sound-lab.png)

**New** starts from a kit preset. **Open** lists kit instruments, supplied
instruments and parked drafts. Changing drafts retains unsaved edits until
you close Sound Lab. **Listen** plays one accent. Press Space to loop the
part alone or in the starter groove. Choose a kit sound, then alternate
between that sound and **This instrument** to compare them on the same part.

**Save to kit** preserves released names and techniques. Duplicate a sound
and edit its design to add a new slot. **Save to app** adds an editable
instrument to More instruments. Existing patterns keep their own copies.
The first save checks all selected designs at six output rates. Rebuild
Syzygo after changing the source files. **Copy code** copies a Go expression
for the selected design. Personal WAV recordings stay in the pattern editor.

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

## Reference checks

The [starter groove](docs/compatibility.md#starter-groove) gives **42 beats,
52 limb meetings and no conflicts**. Its WAV and MIDI exports match the
pinned Rust build byte for byte in the [recorded checks](docs/first-milestone.md).
The [six-rate comparison](docs/parity-checks.md#six-output-rates) also
checks all 36 kit sounds against the original attacks and tails.

## Reference

The [feature parity checklist](docs/parity.md) targets
[Syzygy v2.1.0 at `60c975a`](https://github.com/EfeKiziltas/syzygy/tree/60c975aa748ef3ec9b026d32175b480e99b1a53b).
Syzygy remains a separate, read-only reference. Syzygo owns its implementation,
history and application data. The kit, sound designs, synthesis and audio
reference tests use material from that revision under
[Syzygy's MIT licence](docs/syzygy-LICENSE-MIT.txt).
