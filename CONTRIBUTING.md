# Contributing to Syzygo

Start with the change a drummer should notice. Find its
[parity check](docs/parity.md), read the relevant
[compatibility rules](docs/compatibility.md) and identify the
[package that owns the behaviour](ARCHITECTURE.md#who-owns-each-rule).

At this stage the repository contains design documents. There is no toolchain
requirement to review Markdown. When implementation starts, record the supported
Go version, Gio version, platform prerequisites and working build commands in
[the README](README.md) with the first buildable application.

## A small change from start to finish

1. Check the branch and existing diff. Describe one observable outcome and one
   thing that should stay unchanged. Decide how to demonstrate both.
2. Reproduce a defect with a focused test, or write a small example of the new
   behaviour. Use the reference for comparison and derive important expectations
   independently. Keep any reference run isolated from the original checkout.
3. Put the rule and its validation with the value or operation that owns it.
   Follow caller, failure, retry and undo paths. Check the next edit or launch.
4. Run the relevant [checks](TESTING.md). Inspect the diff, including new files.
   Keep commits small, working and reviewable. Separate unrelated refactoring,
   formatting, dependency upgrades and intentional sound changes.
5. Explain what changed for the drummer, include evidence and identify remaining
   gaps. Update documentation and checklist entries affected by the change.

## Where a change belongs

| Change | Start here | Follow through |
| --- | --- | --- |
| Another timbre for an existing technique | Append a kit preset | Check historical slots, preview, Sound Lab, sound tests and exports |
| Another synthesis knob | One definition of its stable key, unit, range, label and default | Apply it in the synth. Check the inspector, old files, shelf, samples and format selection |
| A playing technique | Instrument catalogue | Default limb, permitted alternatives, hat behaviour, export note, labels and legacy mapping |
| A track option someone should hear in a shared pattern | Document | Undo, save, recovery, playback and applicable MIDI, WAV and overview paths |
| A personal practice preference | Practice settings | Next launch and live behaviour. Keep pattern, history and exports unchanged |
| An expanded inspector or new visual density | UI | Focus, hit areas, narrow windows, both themes, keyboard and VoiceOver |

For a changed sound, compare single hits and repeated strokes at several
strengths. Keep released kit slots stable. Document any intended audible change
and explain why a reference output changed before replacing a fixture.

## Go conventions

- Prefer the standard library, one module and small packages named for their
  work. Start with concrete values and functions. Put an interface with the
  caller that needs substitution. Avoid catch-all utility packages and layers
  whose only job is forwarding calls.
- Name units and identities explicitly. Make zero values useful when possible.
  Validate external data before use. Document units, ownership and invariants
  on exported operations. Comments should explain the reason for a decision.
- Check errors where recovery is possible. Wrap with operation and file or
  track context. Preserve the underlying cause. Show one actionable message
  to the user. Invalid input, a busy device and a full disk are normal errors.
- Treat a copied slice, map or pointer as shared until ownership is clear.
  Use a value copy or an explicit clone where history must remain independent.
  Reuse immutable samples. Keep map iteration out of order-sensitive results.
- Keep ordinary work synchronous until blocking or profiling justifies a
  worker. Define its owner, cancellation, completion and stale-result handling.
  Keep frame and callback work bounded. Measure before adding a cache.
- Prefer readable loops and table tests. Introduce generics only where a
  shared algorithm is easier to understand with them. Use explicit lists and
  completeness tests for choices Go cannot check exhaustively.
- Explain new dependencies in terms of user benefit, maintenance, licence,
  platform support and build impact. Isolate native code at the device or
  window boundary. Keep an account of provenance for any reused assets.

Use [Effective Go](https://go.dev/doc/effective_go) and
[Go Code Review Comments](https://go.dev/wiki/CodeReviewComments) for common
idioms. Write user-facing text in plain British English.

## Review questions

- Can another contributor find the owner of the rule and make the next
  similar change without tracing the entire application?
- Does the change preserve the last valid pattern, draft, user file and
  playback position where expected? Can a stale action target the wrong row?
- Which work runs on an idle frame, a slider drag, a queue retry or an audio
  buffer? What evidence justifies a change to that cost?
- Does a meaningful assertion fail if the new rule is broken in an isolated
  copy? Is the test still useful after an internal refactor?

Keep routine guidance here, verification in [Testing](TESTING.md), and
long-lived choices in [decisions](docs/decisions/README.md).
