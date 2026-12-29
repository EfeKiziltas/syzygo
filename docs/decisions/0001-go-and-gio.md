# 0001 · Go and Gio for a macOS drum machine

**Accepted.** This fixes the language, UI toolkit, visual direction and primary
platform. The [Mac trial](../macos.md) uses Core Audio with a direct
output unit and an Audio Queue fallback. Linux uses ALSA.

## Why

The maintainer wants an easier codebase to change, the timing and responsiveness
of Syzygy and a clearer interface for practice. macOS is the first target.
Linux is valuable for development and tests. A Linux desktop release is optional.

## Choice

Use Go for the musical engine, document, rendering and application logic. Use
[Gio](https://github.com/gioui/gio) for the interface. Keep native integration small and
isolated. The reference behaviour is [pinned separately](../compatibility.md#reference).

The [approved concept](../images/syzygo-concept.png) puts transport and master
controls at the top. Each track gets a colour, an instrument illustration,
large pads for one loop, length, rate and mix controls. Keep the cycle overview
below the tracks. Use an expandable inspector for detailed controls. Preserve
quick access to text notation, independent tempo, EQ, playing technique and
instrument editing. At narrow widths, preserve focus, scroll to the edited
control and keep the track identifiable. Offer light and dark appearances.

The mockup illustrates a view into the cycle. A partial view must leave the
whole cycle reachable. Zoom, paging, a level meter and specific icon treatments
are design ideas. Their presence in the picture creates no Rust parity claim.
Exact stroke positions come from the engine.

## Trade-offs and validation

Swift with AppKit offers direct Apple integration. A hybrid Rust engine and
Go UI could keep the original renderer, at the cost of a second toolchain and
a cross-language data boundary. Go and Gio keep the main application in one
language, with extra responsibility for audio deadlines and accessible custom
widgets.

The [output measurements](../parity-checks.md#device-negotiation) on a
hosted Intel Mac favoured the direct unit. Both paths use the same Go
renderer and ship with the OS. Keep the queue available for devices that
refuse the direct format. The [trial package](../parity-checks.md#universal-mac-trial)
contains both CPU slices, with an ad hoc signature for development.

Validate a representative screen on a physical Mac with keyboard input,
VoiceOver, menus, dialogs and both themes. Recheck timing under allocation
pressure and after device changes. Follow the
[performance protocol](../../TESTING.md#performance-and-device-tests).
