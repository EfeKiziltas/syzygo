# 0003 · Coexistence with Syzygy

**Proposed.** The safety requirement is to leave existing work under the
drummer's control. The import experience is still open.

The [first writer](../../internal/storage/write.go) creates a new file for
each save and export. The current build reads only a selected pattern and
does not persist application state. The rules below cover later releases.

## Choice

Use a separate application identity and data directory. On macOS the proposed
directory is `~/Library/Application Support/Syzygo/`. Resolve it through the
platform, including in tests with an isolated home. Keep all locks, local
settings, instrument lists, sessions and recovery copies there.

Open a user-selected Syzygy pattern directly. Preserve its format and resolve
its samples relative to the correct file. A normal Save may update that
selected pattern subject to the [save rules](../compatibility.md#file-safety).
Use Save As for an independent copy. Never scan, rewrite or claim the existing
Syzygy data directory on first launch.

## Consequences

Sharing a directory would make settings appear immediately but could let two
apps compete for recovery ownership. Separate directories allow both to run.
Bringing a library, settings or a prior draft across should be an explicit
copy with validation, a conflict policy and original files left intact.
A migration assistant would be a new feature. File compatibility is testable
with isolated fixtures before such a tool exists.

Revisit after trying both apps with independent test homes, missing WAVs,
duplicate instruments and a named session whose original pattern has changed.
Check that a failed import leaves both prior copies untouched.
