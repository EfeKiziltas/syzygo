# First working groove

This is a historical record of the first implementation. See
[the current checklist](parity.md) and [later results](parity-checks.md)
for changes since then.

At 100 BPM the ride, pedal hi-hat, snare and kick return to the start after
168 sixteenths. That is **42 beats, 10½ bars of 4/4 or 25.2 seconds**. There
are **52 limb meetings and no conflicts**. Changing track 2 to Bow · Open
gives nine conflicts. Returning it to Pedal · Chick clears all nine.

This records the first build at `6330c3f805ec292a4ff73b7147302ee242781ec8`.
The reference is [Syzygy v2.1.0 at `60c975a`](https://github.com/EfeKiziltas/syzygy/tree/60c975aa748ef3ec9b026d32175b480e99b1a53b).
The [checklist](parity.md) keeps partly tested features open. See
[Run from source](../README.md#run-from-source) and the
[repeatable checks](../TESTING.md#reproduce-the-first-checks).

## What was compared

The reference build used an isolated copy with a temporary home. The Rust
exporters read the default model from that copy. The Go tests take their
inputs from the normal editor and the embedded kit.

| Check | Result |
| --- | --- |
| [Startup and editing](../internal/ui/view_test.go) | A new session opens stopped and clean. Play, change the ride, Undo and Stop reach the mixer in order. The position advances through Undo. |
| [Analysis](../internal/analysis/score_test.go) | The starter and all nine conflict positions agree. A muted part still participates. The size limits accept exactly 2,000 beats or 20,000 slots. |
| [Pattern exchange](../internal/storage/pattern_test.go) | The Go reader recovered the starter from Rust JSON. The Rust reader loaded Go JSON and compared equal to its default model. |
| [Live playback and WAV](../internal/app/files_test.go) | From the same downbeat after a restart, all 1,209,600 frames before the next cycle matched the 16-bit export. Live buffer sizes varied between 1, 127, 256, 511 and 997 frames. |
| [Rust and Go exports](../internal/export/export_test.go) | The complete MIDI and WAV files matched byte for byte. The WAV includes 158,880 decay frames, for 1,368,480 mono frames at 48 kHz. |
| [Mixer and EQ](../internal/audio/golden_test.go) | All 180,000 dry and processed sample pairs matched the Rust scene bit for bit. The largest absolute difference from the independent double-precision EQ was 0.00001554. |

To verify a fresh render, compare these SHA-256 digests.

| Starter file | Digest |
| --- | --- |
| WAV | `d33962c893801af6c2bab48bac31bfad04183f6ecd0ba53876d36d6eff53a679` |
| MIDI | `21b13b0d000059e30efe15409169429f46888df9aed3e9cf134904500aeef6ab` |

## Where it ran

- **Linux x86-64, Debian 13.** Built the desktop and ran the suite with Go
  1.26.12 and 1.27.5. The latter also passed the race detector, Go vet,
  Staticcheck and module verification. Statement coverage with the optional
  Rust fixtures was 87.0%. The two command entry points and native output
  were exercised separately. Both fuzz targets ran for at least 30 seconds.
- **Window and output.** A Linux desktop process with a fresh home ran under
  Xvfb with software rendering and an ALSA null device. Space, a pad click,
  Undo, both export shortcuts and Quit worked. The title gained and lost its
  edited mark, the files matched the Rust exports and the process exited
  cleanly. The [interface image](images/syzygo-starter.png) comes from
  Gio's offscreen renderer. No physical speakers were used.
- **Emulated Linux ARM64.** The portable packages passed under QEMU, including
  both reference hashes, the file comparisons and the variable-buffer test.
- **macOS.** The command-line renderer cross-compiled for Apple silicon and
  Intel with cgo disabled. The desktop and Core Audio adapter still need a
  native build and listening tests.

The build network denied a download of `eliasnaur.com/font` used by Gio's
own tests, preventing `go mod tidy -diff` from completing. Both checksums
match the Go checksum database. Syzygo's builds and tests pass with
`-mod=readonly`.

## Mixer timing

[The busy workload](../internal/audio/mixer_test.go) uses 16 dense tracks,
64 ringing voices, track and master EQ, and 256-frame buffers at 48 kHz.
A buffer lasts 5.333 ms. On a shared AMD EPYC 9V74 host, five runs each
warmed 200 buffers and timed 2,000 using Go 1.27.5. The table gives the range
across runs.

| Measurement | Result |
| --- | --- |
| Median mix time | 0.057–0.060 ms |
| 99th percentile | 0.189–0.468 ms |
| Slowest buffer | 7.295 ms |
| Buffers over budget | 1 of 10,000 |
| Steady allocations | 0 bytes and 0 allocations per buffer |

The [reference player](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/player/src/player.rs)
ran between these trials. Its release medians were 0.078–0.080 ms. The Rust
measurement includes filling the stereo output. The Go measurement covers
the mono mixer alone. These figures cannot establish a speed advantage or
predict end-to-end output latency. The slow buffer needs investigation on a
quiet Mac with the device callback running.

## Next checks on a Mac

1. Build on Apple silicon and Intel. Start with a clean application home,
   check the first downbeat, edit and undo during playback and listen for
   gaps. Repeat with the metronome and count-in enabled.
2. Measure output latency and callback deadlines while dragging a fader,
   changing sounds and exporting. Compare with the pinned release on the
   same wired or built-in output. Check device loss and silent reconnection.
3. Exercise keyboard focus and VoiceOver at both window sizes. Test system
   menus and file pickers as those integrations land. Keep the existing
   application and its saved work independent throughout.
