# Syzygo architecture

A drummer should be able to edit a loop without interrupting the groove.
A contributor should be able to change that edit without understanding the
device driver.

[Decisions](docs/decisions/README.md) record the choices and open questions.
[Compatibility](docs/compatibility.md) defines the results to preserve.
The [parity checklist](docs/parity.md) links each verified result to its evidence.

## What runs today

- [The desktop entry point](cmd/syzygo/main.go) owns the Gio window and
  device lifetime. The [monitor](internal/device/monitor.go) opens a fresh,
  silent player for each connection. One worker opens, monitors and
  closes the stream. It checks the route after opening and watches for
  errors before the next window frame can collect the player. A loss
  takes precedence over a connection waiting for that frame. A stopped
  preview needs one delivery without moving the playhead. Idle silence
  needs none. On loss, the monitor releases the stream even if the
  window is minimised. Reopening waits for the old stream to close.
  The [Core Audio route](internal/device/queue_darwin.c) includes the
  device, rate, output channel count and selected port when reported.
  A period change alone keeps the connection. The same comparison
  guards restoration of the previous period on close.
  A [worker](internal/app/load.go)
  prepares selected sounds on demand at that player's rate. The window
  remains usable without an output.
- [The editor](internal/document/editor.go) copies at most 16 rows per
  change. History shares read-only presets. Each track keeps valid steps
  separate from unfinished notation. The [session](internal/app/session.go)
  owns the last saved snapshot and the practice settings. It rebuilds the
  [score](internal/analysis/score.go) only when a written part changes.
- At the end of a frame, the session prepares a complete playback plan when
  needed. The [player](internal/player/player.go) publishes a single
  playback request through an atomic pointer. A new Play advances a
  generation. Edits retain the generation and Stop clears the request.
  Whilst stopped a second pointer carries the latest settings for
  [sounds still ringing](internal/player/stop_test.go) and [changes in
  silence](internal/player/idle_test.go). It cannot trigger a stroke,
  advance a clock or resume playback. The single renderer adopts
  changes at a buffer boundary and publishes position, peak and the plan it
  actually used. The UI can distinguish a request from a rendered buffer.
  The renderer publishes [integer clocks](internal/audio/clock.go).
  `State` reports the end of the last delivered buffer. The [direct
  unit](internal/device/clock.go), [ALSA writer](internal/device/device_linux.go)
  and [Core Audio queue](internal/device/queue_darwin.c) publish its clock,
  peak and delay together. A buffer waiting to be written or refused
  by the queue cannot move a playhead. Both windows use
  `AudibleState`, which subtracts the [reported delay](internal/player/output.go)
  at each track's tempo before converting to beats. When the device
  still has samples at a previous tempo, the window looks up the
  [clocks at that edit](internal/player/tempo.go) by track identity.
  Only the last 16 clock changes are kept. They contain no samples or
  plans. For older positions the window uses the earliest retained tempo.
  Physical output latency still needs measuring on a Mac.
- A [diagnostic player](internal/player/output.go) reserves space for
  three seconds of mono samples at configuration time. It copies them
  before channel expansion and exposes only the prefix accepted by the
  driver. The [three-part check](internal/app/smoke.go) compares that
  prefix with Syzygy after Stop. At 192 kHz the storage costs 2,304,000
  bytes. Ordinary playback keeps no such copy.
- Each [prepared mix](internal/app/prepare.go) has an immutable list of
  parts and a fixed set of strip settings. A fader edit reuses all parts,
  samples and filter coefficients. The application coalesces sound requests
  while a worker is busy. A later Stop cancels a waiting Play immediately.
- [Home](internal/app/home.go) keeps session drafts, practice settings and
  timed recovery separate from saved patterns. The window owns the current
  checkpoint. A single worker handles disk access and the recovery lock.
- [Desktop file jobs](internal/ui/files.go) capture a snapshot and return
  their result to the window. [The command-line renderer](cmd/render/main.go)
  calls the same [writer](internal/app/files.go) synchronously. WAV uses
  a separate mixer with the same code and no practice click. MIDI consumes
  the written timings directly. SVG and Gio share the [score layout](internal/analysis/layout.go).
  The [Mac sheet](internal/native/menu_darwin.m) and the portable
  **Replace** question capture the current file before asking for a
  decision. [Storage](internal/storage/write.go) checks the selected
  name, resolved path and [file version](internal/storage/read.go)
  before encoding and before committing a completed temporary file. For a new
  name the writer and recovery service both request an exclusive rename.
  The [Mac](internal/storage/rename_darwin.go) and [Linux](internal/storage/rename_linux.go)
  calls use the existing BSD-licensed `golang.org/x/sys` module. This
  allows a drive that lacks hard links to accept a new file without
  risking an overwrite. No extra system library is required.

## Who owns each rule

Both windows use the same [event loop](internal/native/run.go). Sound Lab
binds the shared instrument editor to one draft at a time. It keeps two
recent comparison sounds and the current backing on a preparation worker.
A separate worker checks the designs and writes one catalogue change.
Each draft keeps its own baseline so a save cannot approve changes to a
parked draft. The contributor tool never starts the personal session service.

| Package | Owns | Needs from elsewhere |
| --- | --- | --- |
| `music` | Valid steps, cells, tempo, rational durations, cycle and stroke times | No UI, device, file or audio types |
| `instrument` | Kit identities, presets, playing techniques, limbs, MIDI mapping and design parameters | Plain musical values |
| `analysis` | Exact meetings, conflicts, limb advice, hi-hat markers and one device-independent overview layout | Written parts, timing, limbs, available pedal sounds and display dimensions |
| `document` | Ordered tracks, draft text, editable instruments, links, history and mix decisions | Musical and instrument values |
| `synth` | Drum, bell and cymbal rendering, strengths, attack variations and sample preparation | Design parameters, decoded input and sample rate |
| `audio` | Sample clocks, sequencing, metronome, voices, track strips, master and limiter | Prepared sounds, timing, playing techniques and mix values |
| `player` | Transport requests, bounded delivery and timing reports | Audio renderer and prepared updates |
| `device` | Core Audio or ALSA stream, buffer delivery, errors and disposal | Player and the native sound system |
| `storage` | Versioned readers and writers, path handling, atomic replacement, session and recovery files | Document snapshots, validation and file system |
| `export` | Span rules, MIDI events, streamed WAV and SVG encoding | A fixed selection of tracks, shared renderer or shared overview layout |
| `app` | Coordinates edits, playback preparation, sound cache, save state and file operations | Musical values, snapshots, player, storage and export |
| `lab` | Drafts, backing, comparison, catalogue checks and competing edits | Shared editor, sound preparation, player, kit and supplied files |
| `native` | Both window lifecycles, AppKit menus, platform events and file sheets | Gio window, UI commands, device monitor and kit labels |
| `ui` | Gio widgets, focus, layout, themes, accessibility and command routing | Visible application state and operations |

Read the table from the consumer towards its inputs. Keep imports acyclic.
For example, the app turns a document into the values the renderer needs.
The renderer never imports the app or the editor. The UI supplies a view
width to the shared layout and draws its result. SVG asks for a print width.
Neither renderer decides where an attack belongs.

## One edit from pad to speaker

Consider muting the ride at the same instant as pressing Play. The steps
below describe the full target, including native menus, recovery and latency
compensation. The current [session test](internal/app/session_test.go)
exercises a mute before the first buffer, an edit during playback and Undo.

1. Gio resolves focus and collects input. Menu, key and button requests refer
   to the same application operations. Keep the action shown at the time of
   the press. A delayed Stop must never become Play.
2. The app resolves the stable track identity. The document applies the mute,
   retaining the track's volume and EQ. Complete pending text edits and
   recheck targets before moving or removing rows.
3. Derive the new playable pattern, audible tracks and practice settings.
   History sees one gesture. The save indicator and recovery use the relevant
   document state. The overview keeps the written ride and dims it.
4. Publish the current settings with Play. Stop can cancel a pending request
   without waiting for space. The first buffer must contain no ride attack.
5. The renderer reports position. Both windows [schedule the next frame](internal/ui/redraw.go)
   from the audible position, each track's next step and the output period.
   A visible moving cursor or level meter needs regular updates. Recheck
   promptly while the reported mix is behind an edit. Undo restores the
   previous document through the same path without restarting the other tracks.

Use direct calls and explicit results. Keep input ordering in one place. A
widget has no reason to write files or notify every consumer of a mute.

For the focused text field, [textKeys](internal/ui/text_keys.go) passes
keystrokes and clipboard replies to the same Gio editor in order. A letter
typed immediately after Select All, a cursor move or Undo can still carry
the old insertion point. Apply the command first. If the letter uses the
previous insertion point, move it and the following caret to match the
new selection. Honour an explicit replacement elsewhere in the text.
Keep each command separate from adjacent typing in the field history.
Group consecutive insertions until the next command, selection change,
change of focus or one-second pause. A redraw alone must leave the
group intact.

A reader can select a step just before a drummer types on the keyboard.
The [field](internal/ui/text_access.go) keeps each run of typing with
the selection that preceded it. The window checks that
the field is still visible. Keep the desktop selection with each group
of keys. Gio clears that selection when focus moves, even if the reader
returns to the same field before the next redraw. Apply the reader's
change first, then use the same keyboard handling and Undo history as
for direct typing. Drop the keys if the field has disappeared. If the
selection describes outdated text in the active field, ignore that
selection and keep typing at the current caret in the same Undo step.

[AppKit](internal/native/access_darwin.m) ends composition through Gio
with each reader action. A press can open the tempo field or leave
the notation for Mute before AppKit sees the change. Read the keys
at Gio's current focus and use the end of composition to separate
the two runs of typing. A redraw can split the reader request from
that marker. Allow one more frame for the marker to arrive. After
a loss of focus, Gio can drop the marker altogether.
An ordinary insertion also clears composition between the edit and
the new caret. That belongs to the insertion. Keep Save and Undo with
the preceding selection even when the reader stays in one field.
A Tab after a change of field moves from the new one.

Keep [commands](internal/ui/reader_commands.go) in order when
leaving a button, including when Open follows them. Save writes
the edits so far. A fader can receive Undo and the next arrow before
Gio releases the old text field. Use the pattern history once the
new control has accepted the action.
For a button still waiting to act, check it still has focus before
delivering Undo. Keep a completed toolbar click on its side of
the reader action. For example, clicking Save before lowering the
volume writes the original level and leaves the new one unsaved.
The toolbar's Undo and Redo use pattern history even if Gio still
shows a field in focus. A click takes the following keys with it.
If its target disappears, retire the click and its keys together.
Record a reader's change of focus straight away. A file button can
open a sheet before the next navigation pass. Finish earlier edits
and keep later keys with the filename. Discard reader requests for
covered controls. Cancel returns focus to the control that opened
the sheet by keyboard or reader. A mouse click leaves Space free for
playback. Export offers the formats in Gio before the native sheet.

Read [file shortcuts](internal/ui/text_focus.go) alongside the next
pointer press. A number or a line of notation can open and close
in one frame. Even leaving the field can advance Gio past the start
of a filename. The first completed file click wins, regardless of
toolbar layout. [Finish earlier edits](internal/ui/menu.go) before
disabling the controls the sheet covers. While waiting for the
reader, discard [later clicks](internal/ui/taps.go) on those controls.

Stop must reach the player on the next frame, even when the reader
has other edits waiting. Leave its composition marker in the queue
so that a later command stays in sequence. The marker has no target
and cannot press Play.

A reader press on an editable number can precede its first digit by
less than a frame. Keep the digits with the press until that button
opens its field and the field takes keyboard focus. A Tab, Return or
Escape can already be waiting behind the digits. Finish the edit
before moving on.

Apply successive replacements in order, even within one frame. A
mistyped step leaves the last valid notes playing. Field Undo restores
the notation and selection. If the restored text is invalid, keep playing
the most recent valid notes, just as when typing. A number outside its
range is temporary. Keep the accepted value with its digits so that
undoing back to an unfinished tempo also restores its previous speed.

A reusable Gio input router lets the editor handle its ordinary commands
and report the resulting selection, surrounding text and clipboard writes
to the window. The window handles selection and dragging. The
[press target](internal/ui/text_focus.go) over each field marks when the
click came in. Apply earlier keystrokes, let Gio move the caret, then
process later keystrokes. On moving from tempo to notation, finish the
number and use the latest pattern, including a pad change or new length.
The first letter belongs at the click even if the desktop still reports
the selection in the number.

Gio drops text that arrives without a focus target. When no control has
focus, an idle target keeps events available until the window resolves
a click. It is outside the Tab order, accepts no edits and leaves Space
available for playback.

An [editable number](internal/ui/input.go) starts as a button. Reserve
text on press and open the editor on a click. A drag can still change
the number without opening an editor. Keep each control's identity
with its Tab stop. Read arrows, Save and Undo in input order. Look
up the value again after Undo, including the instrument and sound ID
for a knob. Save can capture a value partway through a held arrow
without breaking its single Undo step. Return and Space share that
input order. On activation, let the field take the next digit before the old
button can consume it. A second Return submits the value.

Two clicks can open separate fields between redraws. Keep each
number's visible bounds with its binding until the next input pass.
Use window coordinates even for a scrolled row. Check the original
button received a click and finish its edit before moving to the
second field, regardless of which row Gio draws first. A number
that gains focus on the next frame still needs its initial selection.
When a tap separates two visits to the same field, leave the second
click for the return. The old editor may still be visible after a
change. Reopen the number with its current value and start a fresh
text history, so Undo leaves the intervening tap intact.

The [length edit](internal/document/editor.go) keeps the original steps
and any unfinished notation until the gesture ends. Typing `12` can
briefly show a one-step part. Extend the original part to twelve even
if there was a pause between digits. Ending the edit adopts the new
length. A separate increase then adds rests.

The [instrument editor](internal/ui/maker.go) and Sound Lab use the
same handover when a button opens a name or knob field. Keep focus
until the new field can take it. A press from a screen reader is
delivered at the end of one layout and applied during the next one.
Typing can arrive even before that first layout. Keep the keys with
the press and use the button recorded for Cancel to check which
dialog should receive them. An immediate Return can apply the text.
An immediate Escape should leave focus on the button. A second press
behind the new dialog must leave its text and target alone.

While [editing a pattern instrument](internal/ui/choice_input.go),
allow Save alongside the text commands. Open, Save As, export and
playback stay unavailable. Apply the name or knob value at the time
of Save, even if Return and Save arrive in the same frame. Keep an
invalid value available for correction. A later digit can start
another edit before the first write finishes. On Untitled, hand that
typing to the filename field. Escape after Save cancels the request
for a filename and leaves the applied edit in the pattern. Cancel
before Save retires the command with its dialog.

When quitting, finish [instrument edits](internal/ui/close.go) and
Load WAV before checking for unsaved work. A valid final name or knob
value counts even without Return. Keep an invalid field open so the
drummer can correct or cancel it. A rounded knob label must never replace
the precise value just because the field opened.

The [file worker](internal/ui/files.go) takes a snapshot. Whilst it writes,
keep local instrument choices available and reserve library changes for
when the worker is free. On failure cancel any pending Quit, including a
request from the same frame. Keep an active instrument edit in front of
the retry dialog until the drummer finishes or cancels that edit.

For a [file shortcut](internal/ui/text_focus.go), use the same change
of focus to separate a final stroke from the first filename character.
A field can open and close within one frame. Stop at each change so
Return, a new value and Save As take effect in that order. Finish the
old field's focus events before a pending click can reclaim focus.
Gio may then deliver the rest of the input on the next frame. The
portable path field accepts that typing, Escape and Undo. Retire
keystrokes intended for a native sheet even if it closes before
the next redraw. When a file command waits behind a reader edit, keep
any filename keystrokes with the command. An earlier Save can start
after Open has already been accepted. Wait for the write to finish
before opening the sheet. Retire later requests for the covered controls
even if a change of output or Quit then cancels Open. If Escape cancels
the portable dialog before it opens, leave the editor's controls available.

If Save and Open reach the keyboard handler together, reserve the
filename and the control to return to on Cancel. Allow typing and Cancel
in the portable dialog while Save finishes. Wait for success before
showing the native sheet or allowing a second file operation. A new
command received while the file menu is disabled stays disabled.

Ordinary Save on a named pattern leaves keyboard input with the
editor. In a number or a part, finish typing up to
that Save before applying a later edit or Undo. The file worker keeps
that snapshot. If Save comes last, let the other controls finish first
so the file includes a tap or fader move from the same frame.
If Save comes first, the button or fader marks its press in the
input queue so Save can use the pattern from before that press.
For a button, wait for a release on the original control before
asking Gio for the click. Otherwise a cancelled press could take
the next click and include it in a file saved between the two.
Let the file job run whilst a track is held. Delay the first Save
notice until release to keep the pad under the pointer. Always
show errors straight away.

Use a distinct clipboard target for as long as that field keeps focus
and its history is current. Changing a pad, closing the settings or
entering another field retires the target. When upgrading Gio, check
the filters in `editCommands` against `widget.Editor`.

## What survives a change

| State | Owner and lifetime | Example |
| --- | --- | --- |
| Editable document | Single writer on the application loop, history by gesture | Draft `Xxx?` beside the last playable `Xxx` |
| Saved musical work | Storage projection of the playable document | Sound relationships, selected WAV, EQ and mute |
| Practice settings | App, across launches, outside pattern history | Metronome and count-in |
| Window | Gio, keyed by stable identity | Focus, open inspector, drag and scroll position |
| [Text field](internal/ui/text_history.go) | UI, up to 100 local edits since the document supplied the value | Undo a correction and restore the selected letters |
| Prepared playback | App prepares it, player accepts it | Timing, immutable samples and strip values |
| Live audio | Renderer alone | Running phases, voices, filter memories and gain ramps |
| File job | Worker until completion | The exact pattern and settings selected for an export |

Keep the definition of “same” local to its use. Two independently editable
instruments may share rendered samples. Linking them changes the saved document
and Undo even when the audio is identical. Moving identical rows changes which
row receives input. A limb correction affects conflicts without changing the
sound. A changed WAV can require fresh audio without a document edit.

Use the same conflict check to test [limb advice](docs/compatibility.md#limb-advice)
across a full cycle. Renaming an unselected pedal sound can change the advice
while leaving the score and audio untouched.
The [written score](internal/analysis/score.go) supplies the cached beat
count, the limb warning above the tracks and the overview description.
A blank pattern has no warning. A hidden chart for a non-empty pattern
must say that the limbs have yet to be checked.
The [cycle summary](internal/app/alignment.go) depends on the exact cycle,
the length of a bar and whether the parts realign after the next Play.
Keep its short and spoken versions together until one of these changes.

Use stable references for tracks and editable instruments. A replaced sound
gets a fresh identity so a pending preview cannot target its successor. Preserve
surviving identities through reordering and undo. Keep transient identifiers
out of the file format. See [sharing](docs/compatibility.md#instrument-sharing).

## Audio and concurrency

- Build the playback description from validated values. Prepare sounds and
  buffers outside the callback. A volume edit reuses existing sounds. A
  sample-rate change prepares matching ones. Retain only bounded, useful
  cache entries and release old resources away from rendering.
- Keep live playback and WAV on the same mixing path. Each run owns its own
  clocks and voices. Live output may warn and substitute a missing sound. WAV
  must refuse an audible missing source. Clicks belong only to practice.
- Keep pending, accepted and reported playback separate. If the single
  preparation worker is busy, [FlushAt](internal/app/session.go) retries
  Play next frame and then at most once per 50 ms, using the latest edit.
  Once the atomic request holds Play, only a new edit can update it. An
  audio report can arrive later. Stop clears the request immediately
  without waiting for preparation, a queue slot or garbage collection.
  Discard old commands and previews when replacing a device. Reapply the
  current pattern and settings, then wait for a fresh Play.
- Bound the work and storage at the callback boundary. Reserve a way to Stop.
  Avoid allocation, disposal, locks, blocking channel operations, logging and
  file access. Report counters to a non-audio reader. Measure delays under
  garbage collection even when the renderer itself allocates nothing.
- Bound worker count and queue size. Give each goroutine an owner and an exit
  condition. Workers receive independent snapshots. Return tagged results to
  the owner, check freshness and preserve unrelated errors. A later edit
  cannot change an active export. A normal quit waits for its result.

## Interface boundaries

Keep musical and editing tests runnable with no window. Fake a clock, output
or file dialog at the consuming boundary when a scenario needs precise control.
Use temporary files for real encoding, replacement and locking behaviour.
Keep platform code small enough to test the rest without a Mac.

The native adapter queues appearance changes, menu actions and file sheet
answers for the window goroutine. In the active pattern window,
[AppKit](internal/native/menu_darwin.m) sends Undo, Redo and File commands
to Gio as keystrokes. A menu update can lag behind a click. Keep the
command between the taps or keystrokes on either side of it. Sound Lab
also uses this route for Undo and Redo in a text field.
The menu definition supplies the binding even if
macOS displays a different shortcut. AppKit sends the press and release
together. For Command–Option–E, the adapter also calls the standard
`noop:` selector. Gio v0.10.3 delivers the pending key once through
`doCommandBySelector:` if the input method consumed the press as an
accent. A [focused field](internal/ui/text_focus.go) also recognises
Export Overview from the release if the press never reached it.

Each view holds its own theme. Choose
both light and dark colours where a drawing style is defined. The Linux
adapter uses the same D-Bus library as Gio for the desktop settings portal.
Without a session bus the editor remains usable offline.

The [window](internal/ui/view.go) collects key presses alongside
[menu actions](internal/ui/menu.go). Read Play and Stop in time to draw
the new button. Finish local edits and track moves before taking a
snapshot, undoing or deciding whether to close. When a command restores
a different pattern, measure its controls again before processing the
next reader adjustment.

[Taps](internal/ui/taps.go) can arrive in a different order from the
rows being drawn. Use the last visible positions to find the control,
then require the control's own pointer event. A pad changes on release,
a right click clears it on press and a fader changes as it moves.
Read Save alongside those events, keeping a drag in one Undo step.
If the [fader](internal/ui/drag.go) has to wait for an earlier reader
edit, keep its press, the last movement on either side of Save and
its release or cancellation. Use the width at the time of the press.
Check the fader is still present before applying the drag. A held
gesture reads up to its release before the next reader action.
In a [file dialog](internal/ui/files.go), keep a mouse click in order
with accessibility edits to the path, even if the sheet closed with
no focused field. Bind the button to the dialog, format and file it
offered to replace. Editing that name retires the old decision.
Escape belongs to the dialog and cancels before the field can submit.

Resolve [numbers](internal/ui/settings.go) against the current pattern
by track ID after typing or Undo. A removed track has no binding.

Keep the last [slider reading](internal/ui/controls.go) in display units
for both Gio and AppKit. A sound length of 125 hundredths reads as 1.25 s.
Reuse [wording](internal/ui/input.go) only while the control name, style
and value agree. Moving a track changes its number. Adding another track
changes the total in the position control even if the first track stays put.

[Cancel](internal/ui/dismiss.go) reads the visible dialog's controls
before drawing either window. Discard its remaining keys and restore the
uncovered controls in that frame. Give the input method the restored
selection before the next character arrives.

Reuse the instrument inspector in Sound Lab. Share semantic control labels,
theme colours and focus rules across input methods. Keep an accessible
representation of canvas-drawn steps. Derive the notation key, error messages,
step names for screen readers and parser choices from the same step definitions
in `music`. A new display density may affect hit areas and drawing, never the
number or timing of strokes.

The [view](internal/ui/access.go) keeps the last layer delivered to
AppKit. Send changed values or bounds by control ID while the order,
roles and focus stay the same. Otherwise send the whole layer, including
an empty one when a sheet covers the window. [AppKit](internal/native/access_darwin.m)
owns native elements and retires them when their controls disappear.

## How to change the design

Test ownership by tracing the [next likely change](CONTRIBUTING.md#where-a-change-belongs).
If adding a knob needs edits to several manually synchronised lists, consolidate
its definition. If a practice preference reaches a pattern file, fix the
projection that let it through. Record a [decision](docs/decisions/README.md)
when the cost or contract changes across packages.
