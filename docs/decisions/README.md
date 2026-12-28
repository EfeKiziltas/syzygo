# Architecture decisions

Use a short record for a choice that is expensive to reverse, affects several
parts of the app or changes what existing files mean. Routine implementation
choices belong next to the code.

| Record | Status | Question |
| --- | --- | --- |
| [0001 · Go, Gio and macOS](0001-go-and-gio.md) | Accepted | Which tools, platforms and interface are we designing for? |
| [0002 · Editing and playback](0002-editing-and-playback.md) | Proposed | Who owns mutable state, and what crosses the audio boundary? |
| [0003 · Coexistence with Syzygy](0003-coexistence.md) | Proposed | How do we open old work and keep local data safe? |

**Accepted** records a direction the maintainer has chosen. **Proposed** means
the decision still needs evidence or agreement. **Superseded** links to a later
record explaining the change. These statuses describe design decisions.
[Parity](../parity.md) tracks working software.

## Adding a record

Use the next number and a short descriptive filename. Give the question, status,
constraints, choice, alternatives considered, cost and a way to revisit the
decision. Link the record here and update the current
[architecture](../../ARCHITECTURE.md). Preserve earlier reasoning when a
decision changes.
