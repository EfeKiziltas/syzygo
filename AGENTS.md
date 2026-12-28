# Working on Syzygo

Applies throughout this repository. Read [the project status](README.md) first.
Use British English and describe what a drummer sees, hears or does.

## Before changing anything

1. Confirm the checkout, branch and working tree. Work in **Syzygo**. Preserve
   unrelated edits. The separate Rust project **Syzygy** is a read-only
   behavioural reference. If a reference build is needed, use an isolated copy
   at the [pinned revision](docs/compatibility.md#reference) and a temporary home.
   When updating the reference, verify the upstream tag and branch on GitHub.
   Review the intervening changes before updating links, checks and examples.
2. Respect the scope of the request. While the task is documentation only, leave
   source, module files, dependencies and build automation alone.
3. Find the relevant [parity IDs](docs/parity.md) and read the matching
   [contract](docs/compatibility.md), [owner](ARCHITECTURE.md) and
   [decision](docs/decisions/README.md). State what should change, what must
   survive the next edit and how to verify both. Flag conflicting evidence.
4. For a bug, reproduce the failure first when feasible. For a new rule, name
   one owner and trace its readers. Prefer a small change at that owner.

## Whilst implementing

- Follow [Contributing](CONTRIBUTING.md). Use one Go module, focused internal
  packages, ordinary functions and explicit errors. Introduce a dependency or
  abstraction only for a concrete need. Keep new types and interfaces small.
- Keep musical time exact until conversion to device frames, MIDI ticks or
  screen coordinates. Share the mixer between live audio and WAV, and the score
  layout between Gio and SVG.
- Keep editing rules out of widgets. Use stable identities for rows, instruments
  and sounds. Recheck delayed actions against their target. Distinguish shared
  edits from equal sound settings. Keep drafts, playable data, practice settings
  and transient window state separate.
- Keep the audio callback bounded. No allocation, blocking, locks, logging, file
  access, resource disposal or unbounded work there. Prepare sounds elsewhere.
  Keep Stop available under load and distinguish pending, accepted and reported
  playback. A replacement device starts silent.
- Preserve user files on failure. Use temporary folders, fake clocks and fake
  outputs in tests. Never use a real user's library or recovery data as a fixture.
- Keep the accepted visual direction and the existing keyboard, accessibility
  and narrow-window behaviours together. The concept image is illustrative.

## Before handing back

- Follow the relevant [verification steps](TESTING.md). Inspect the whole diff
  and untracked files. For text changes check links, headings, checklist IDs
  and the accuracy of claims. Run the Go checks once the project has Go code.
- Change a parity box only with evidence for all its conditions. Reference
  behaviour, a mockup and a successful build alone do not establish parity.
- Keep docs and decisions current where behaviour or ownership changed. Report
  what changed, checks performed, any failures and what remains unverified.
  Distinguish simulation, cross-compilation, native Mac testing and listening.
- Keep local commits focused. Publish, push, open a pull request, tag or release
  only when requested. Keep Syzygy's files, remotes and history untouched.
