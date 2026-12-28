# Checks for the next desktop build

These checks use the [pinned Syzygy release](compatibility.md#reference), a
separate export of its source and temporary data directories. All results
below were obtained on Linux. See the [parity list](parity.md) for what
remains, including checks that need a Mac.

## Pattern interchange

At Syzygo revision `9304b2b`, a standalone harness linked against
`syzygy-document` 2.1.0 loaded each file written by `cmd/render`, saved it,
reopened it in Rust and compared the two models including sharing. Go then
loaded that saved file and wrote it again. The two Go files matched byte for
byte in all four cases. For each file the Rust and Go MIDI exports matched
byte for byte, as did their 48 kHz mono WAV exports, including decay.

| Version | Inputs at 127 BPM, each track playing `Xg.x` in sixteenths |
| --- | --- |
| 1 | Ride with a local 44.1 kHz stereo 24-bit PCM recording at slot zero |
| 2 | A Shaker with one cymbal design, no Body or explicit technique, and a Tom at slot four |
| 3 | Linked Bęben tracks playing a snare edge and a recorded ride bell, plus a recorded pedal hi-hat at slot nine |
| 4 | Four Bęben rows in two independent pairs, including a separate copy label, a left-hand pin and a muted track |

The recording was a short deterministic PCM test signal. The comparison
covers decoding and rendering. It does not measure a physical device or
the acoustic quality of the sounds.

[Pattern checks](../internal/storage/pattern_test.go) cover the byte order
mark, older defaults and an empty track list. [Instrument checks](../internal/storage/instrument_test.go)
cover 16 tracks, copy labels, a move that makes two sample paths equal,
reopening, a subsequent level change and a resumed draft. To repeat the
optional Go half of the comparison, set `SYZYGO_MADE_REFERENCE_DIR` to a
directory with the original `1.go.json` through `4.go.json` files and the
Rust rewrites `1.go.rust.json` through `4.go.rust.json` in the same folder.

## Desktop restart

The Linux desktop test used a separate home and XDG configuration folder,
Xvfb and an ALSA null device. On a starter pattern it verified MIDI and WAV
against the Rust exports and SVG against the standalone Go renderer. It
changed the first ride step and enabled the metronome, waited for recovery
and settings on disk, then terminated only the test process. On the next
launch, Restore opened the change as edited Untitled. Discard on quit kept
the local session. The following launch reopened the draft with no second
recovery question. [Window tests](../internal/ui/home_test.go) also cover
invalid text, cancellation, blocked storage and a protected filename.
