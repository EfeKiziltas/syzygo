# Syzygo

A drum machine for practising polymetry and polyrhythm. Give each part a short
loop, hear the parts together and see where they meet. A seven-step ride and a
three-step kick, for example, come back to the start together after 21 steps.

**Project status — design and specification.** This repository contains the plan
for a Go and [Gio](https://github.com/gioui/gio) rewrite of
[Syzygy](https://github.com/EfeKiziltas/syzygy). There is no executable, Go
module or installation procedure yet. To play today, use
[Syzygy's releases](https://github.com/EfeKiziltas/syzygy/releases).

![Syzygo design concept with four independently repeating drum parts, transport, mixer and cycle overview](docs/images/syzygo-concept.png)

*Approved interface mockup. The note positions and playheads are illustrative.
The [starter groove](docs/compatibility.md#starter-groove) defines the musical
example.*

## What we are building

- **Write and practise.** Enter strokes by pad or text, mix loop lengths and
  tuplets, set independent tempos and practise with a count-in.
- **See the rhythm.** Follow each track and the whole cycle. Spot coincident
  strokes, hi-hat closures and conflicts between hands and feet.
- **Shape the sound.** Play the synthesised kit, bring WAV samples, edit shared
  instruments or make independent copies. Mix each track and the master.
- **Keep and share work.** Open existing patterns, undo edits, resume drafts,
  recover playable changes and export MIDI, WAV and SVG.

macOS on Apple silicon and Intel is the priority. Linux is useful for development
and automated testing. Linux desktop support is optional.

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

Prove that a small Gio window and a Go renderer can work together on a Mac.
Use the four-track starter groove at 100 BPM. Show **42 beats, 52 limb
meetings and no conflicts**. Edit a pad during playback, undo it, then render
one cycle to WAV with the same mixer. Measure timing and responsiveness on the
same hardware as the reference. This exercise will inform the device adapter
and the rest of the interface.

## Reference

The [feature parity checklist](docs/parity.md) targets
[Syzygy v2.1.0 at `60c975a`](https://github.com/EfeKiziltas/syzygy/tree/60c975aa748ef3ec9b026d32175b480e99b1a53b).
Syzygy remains a separate, read-only reference. Syzygo owns its implementation,
history and application data.
