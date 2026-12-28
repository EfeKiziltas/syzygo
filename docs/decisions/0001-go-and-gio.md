# 0001 · Go and Gio for a macOS drum machine

**Accepted.** This fixes the language, UI toolkit, visual direction and primary
platform. The first build tries Core Audio on macOS and ALSA on Linux.
Final adapter selection and packaging remain open.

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

Validate a representative screen on a real Mac with keyboard input, VoiceOver,
menus, dialogs and both themes. Measure rendering under allocation pressure and
device changes. Compare a native adapter and any library considered on latency,
maintenance and packaging before selecting one. Follow the
[performance protocol](../../TESTING.md#performance-and-device-tests).
