# 0002 · One owner for edits and one owner for live rendering

**Proposed.** The [first implementation](../../ARCHITECTURE.md#what-runs-today)
uses a single pending playback plan. [Delivery tests](../../internal/player/player_test.go)
cover edits before the first buffer, Stop and a fresh Play.
[Shared sounds](../../internal/app/design_test.go) and [preview pressure](../../internal/audio/hats_test.go)
are exercised in the same design. Validate real device timing before
accepting this decision.

## Problem

A mouse click can finish a text edit and start playback in the same frame.
Changing one control can affect several tracks. An older queued action may
arrive after a preset has been replaced. The renderer cannot wait for any of
this to finish.

## Choice

Let the application own the editable document. Widgets, shortcuts and menus
request the same operations. Give tracks, editable instruments and sounds
stable identities. Store one editable definition per shared instrument. Track
references select which later edits travel together. Translating these links
to local file labels belongs in storage.

Give the live renderer exclusive ownership of clocks, ringing voices and
filter state. Send prepared, read-only data and bounded control changes.
Keep the playback coordinator responsible for the difference between
what the drummer wants, what the output has accepted and what it reports.
See the [edit sequence](../../ARCHITECTURE.md#one-edit-from-pad-to-speaker).

## Consequences

This costs explicit snapshot ownership and some copying. Slices and maps in
Go can share backing storage even when the containing value is copied. A
history entry or export must stay unchanged after later edits. Large immutable
samples can be reused. A global event bus would make ordering harder to inspect.
A shared lock around the document would put UI work on the audio deadline.

Revisit if profiling shows excessive copying, if unrelated edits rebuild
sounds, or if the first hit can precede the mute requested with Play. Start
with the [cross-component scenarios](../../TESTING.md#scenarios-that-cross-boundaries).
