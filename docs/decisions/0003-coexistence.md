# 0003 · Coexistence with Syzygy

**Proposed.** The safety requirement is to leave existing work under the
drummer's control. The import experience is still open.

The [writer](../../internal/storage/write.go) can update the selected
file after a freshness check. [Local state](../../internal/storage/local.go)
lives in Syzygo's own configuration folder.

## Choice

Use a separate application identity and data directory. On macOS the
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
