# Feature parity checklist

**Target** — [Syzygy v2.1.0 at `60c975a`][ref-baseline].
Each box describes an observable outcome to reproduce in Syzygo. The
[first milestone](first-milestone.md) records the original test setup.
See the [remaining Mac checks](parity-checks.md#checks-on-a-physical-mac)
for what still needs a device and a listener.
Use the [compatibility tables](compatibility.md) for precise values
and the [test plan](../TESTING.md) for reproducible checks. Links under
each heading point to the source of the expected behaviour. Evidence for
Syzygo belongs beside the individual check.

1. Choose a stable ID. Keep it when reordering. Add new IDs instead of
   recycling old ones.
2. Check a box only when the entire outcome is verified. Append a link to
   the Syzygo test or a recorded result identifying the revision and setup.
   Keep partial work open and list the remaining case.
3. Reopen a check on regression. Document an agreed difference and its reason
   separately. Leave the corresponding reference check open.

## Find a feature

| Area | Checks |
| --- | --- |
| Desktop | [Window and menus](#window-and-menus) · [Input and accessibility](#input-and-accessibility) · [Notices](#notices) |
| Write and practise | [Track editor](#track-editor) · [History](#history) · [Time](#musical-time) · [Transport](#transport) · [Metronome](#metronome) |
| Read the score | [Limbs and hats](#limbs-and-hats) · [Overview](#cycle-overview) |
| Make sounds | [Kit](#kit) · [Instrument editor](#instrument-editor) · [Library](#instrument-library) · [Audition](#audition) · [Synthesis](#synthesis) · [WAV input](#wav-input) |
| Hear it | [Mixer](#mixer) · [Device and delivery](#device-and-delivery) |
| Keep work | [Patterns](#patterns) · [Session](#session) · [Recovery](#recovery) |
| Share work | [Export jobs](#export-jobs) · [MIDI](#midi) · [WAV](#wav-output) · [SVG](#svg) |
| Companion and release | [Sound Lab](#sound-lab) · [Performance](#performance) · [Distribution](#distribution) |

## Window and menus

[Window tests][ref-app-app-window-tests] · [Native menus][ref-app-native-menu] · [Mac window][ref-app-main]

- [x] **APP-01** A fresh home opens the [four-track starter](compatibility.md#starter-groove) stopped, untitled and clean, with empty Undo and Redo. [Session](../internal/app/session_test.go) · [Desktop run](first-milestone.md#where-it-ran)
- [x] **APP-02** At 1000 × 736 points all four rows and Add track fit with the metronome off. At 820 × 480 all controls remain reachable. [Visible starter and compact controls](../internal/ui/viewport_test.go) · [Forward and reverse Tab](../internal/ui/navigation_test.go)
- [x] **APP-03** Constrain opening and minimum sizes to the actual work area. Reflow long text, tuplets, controls and notices without hiding the track list. [Work area on both Macs](parity-checks.md#menu-actions-and-file-sheets) · [Compact reflow](../internal/ui/viewport_test.go) · [Notices](../internal/ui/notices_test.go)
- [x] **APP-04** Follow the system light or dark appearance. Retain instrument identity, focus, selection, playhead and contrast in each theme. [Mac appearance](parity-checks.md#menu-actions-and-file-sheets) · [Focus and contrast](../internal/ui/theme_test.go) · [Desktop portal](../internal/native/appearance_linux_test.go)
- [x] **APP-05** The native app menu provides About with version, Services, Hide, Hide Others, Show All and Quit. Window provides Minimise, Zoom and Bring All to Front. [Native menu checks](../internal/native/check_darwin.m) · [Both Mac runs](parity-checks.md#menu-actions-and-file-sheets)
- [x] **APP-06** Menus and buttons reach the same Open (⌘O), Save (⌘S), Save As (⇧⌘S), MIDI (⌘E), WAV (⇧⌘E) and overview export actions. [AppKit and Gio](parity-checks.md#menu-actions-and-file-sheets) · [Commands and replies](../internal/ui/menu_test.go)
- [x] **APP-07** Edit exposes Undo (⌘Z), Redo (⇧⌘Z) and New Instrument with starting choices. Playback toggles Play and Stop. Help opens the project page. [AppKit and Gio](parity-checks.md#menu-actions-and-file-sheets) · [Commands and replies](../internal/ui/menu_test.go)
- [x] **APP-08** Quit (⌘Q) and closing the window use the same pending-edit, export and unsaved-work checks, including when minimised. [Minimised Quit](parity-checks.md#menu-actions-and-file-sheets) · [Final input](../internal/ui/home_test.go) · [Outstanding writes](../internal/ui/files_test.go)
- [x] **APP-09** While asking about unsaved work or recovery, only Quit and the project link remain active in the menus. Dismissing a question cannot replay a blocked request. [AppKit and Gio](parity-checks.md#menu-actions-and-file-sheets) · [Commands and replies](../internal/ui/menu_test.go)
- [x] **APP-10** The window title reflects the current filename or Untitled and its edited state. An unchanged frame sends no redundant title update. [Desktop title events](parity-checks.md#keyboard-notices-and-native-title) · [Untitled and edited state](../internal/app/session_test.go)

## Input and accessibility

[Keyboard][ref-app-app-keyboard-tests] · [Mixed input][ref-app-app-input-tests] · [Focus][ref-app-focus]

- [x] **KEY-01** Tab and reverse Tab reach every available control with a visible focus mark. Scroll the focused item into view at both target sizes. [Keyboard routes](../internal/ui/navigation_test.go) · [Window checks](parity-checks.md#keyboard-notices-and-native-title)
- [x] **KEY-02** Space operates transport when free. It types in a field or activates a keyboard-focused control instead when appropriate. Escape releases focus. [Keyboard routes](../internal/ui/navigation_test.go) · [Window checks](parity-checks.md#keyboard-notices-and-native-title)
- [x] **KEY-03** Navigate lists and preset grids with arrows, Enter and Escape. Return keyboard focus to the opener or chosen control. Mouse use leaves Space available where expected. [Keyboard routes](../internal/ui/navigation_test.go) · [Window checks](parity-checks.md#keyboard-notices-and-native-title)
- [x] **KEY-04** A long popup scrolls independently of the track list. A newly opened or copied inspector scrolls into view, starting at its top if too tall. [Measured rows](../internal/ui/viewport_test.go) · [Independent shelf scrolling](../internal/ui/navigation_test.go)
- [x] **KEY-05** Give each step, track action, numeric field and choice an accessible name, value, state and action. Expose the correct track number after moving. [Semantic descriptions](../internal/ui/detail_test.go) · [Choice and slider navigation](../internal/ui/navigation_test.go) · [Numeric fields](../internal/ui/input_test.go) · [Units and track numbers](../internal/ui/labels_test.go)
- [ ] **KEY-06** VoiceOver can identify selection, change a value, invoke a command and read conflict details. Covered, clipped and disabled controls cannot act.
  - [Build 161](parity-checks.md#build-161-on-a-macbook-pro) lost focus on closing track settings with VoiceOver. Repeat the [focus and spoken conflict checks](macos.md#check-voiceover) after the [first-frame fix](parity-checks.md#closing-track-settings-and-cancelling-a-replacement).
- [x] **KEY-07** Drag, type and nudge numeric controls by key. Honour the last digit or released drag before simultaneous Save, Play, Quit or assistive activation. [Final input on commands](../internal/ui/input_test.go) · [Save between arrows](../internal/ui/nudge_test.go) · [Save during a drag](../internal/ui/taps_test.go) · [Reader and fader](../internal/ui/reader_slide_test.go) · [Save from the instrument editor](../internal/ui/choice_input_test.go) · [Knob changes](../internal/ui/preview_test.go) · [Reader adjustments](../internal/ui/access_test.go)
- [x] **KEY-08** A surviving control keeps focus through Undo, Redo, a rename or a move. Transfer focus nearby when it disappears. A held key cannot remove a second item. [Focus, held keys and removal](../internal/ui/navigation_test.go) · [Reordering](../internal/ui/reorder_test.go)
- [x] **KEY-09** Discard stale presses across dialogs, dragging, preset replacement and reconnect. A fresh key or click still arrives exactly once. [First input after Cancel](../internal/ui/dismiss_test.go) · [Preset clicks](../internal/ui/navigation_test.go) · [Drag and release](../internal/ui/reorder_test.go) · [Reconnection](../internal/ui/view_test.go) · [Changes before a file click](../internal/ui/file_taps_test.go)
- [x] **KEY-10** Cancel a question to restore focus. Keys typed behind it and queued menu events cannot change the underlying pattern. [Cancel and blocked commands](../internal/ui/menu_test.go) · [Focus and keys](../internal/ui/navigation_test.go)

## Notices

[Notice rules][ref-app-notice] · [Interaction tests][ref-app-app-notice-tests]

- [x] **MSG-01** Distinguish success or information, warning and error. Offer named dismissal. Expire information and warnings after 30 seconds. Errors persist. [Independent notices and expiry](../internal/ui/notices_test.go)
- [x] **MSG-02** A result replaces the previous message on its topic only. Resolving a missing WAV warning cannot erase an independent export error. [Independent notices and expiry](../internal/ui/notices_test.go)
- [x] **MSG-03** A dismissed persistent condition stays dismissed until relevant circumstances change. An explicit failed action explains the problem again. [Independent notices and expiry](../internal/ui/notices_test.go)
- [x] **MSG-04** Show simultaneous startup, device, recovery and file problems without losing the underlying causes or access to the editor. [Independent notices and expiry](../internal/ui/notices_test.go)

## Track editor

[Model][ref-document-model] · [Step symbols][ref-engine-step] · [Controls][ref-app-app-ui-tests] · [Reordering][ref-app-app-reorder-tests]

- [x] **EDIT-01** Add up to 16 tracks. Choose the first unused kit instrument in catalogue order, then Kick. Start at `X...` in sixteenths, following the master. [Track defaults and limit](../internal/document/editor_test.go)
- [x] **EDIT-02** At capacity, disable every route to another track, including menu actions. Removal restores availability. Removing the last track leaves a usable empty editor. [Track and menu limits](../internal/ui/menu_test.go) · [Controls](../internal/ui/edit_test.go) · [Document checks](../internal/document/instrument_test.go)
- [x] **EDIT-03** Left click cycles rest → stroke → accent → ghost → rest. Right click clears. Pads and notation stay in agreement. [Pad and notation input](../internal/ui/edit_test.go)
- [x] **EDIT-04** Type `.`, `g`, `x` and `X` in any order. Accept 1–32 steps including all rests. Identify invalid symbols, empty cells and excess length. [Parser and fuzz cases](../internal/music/music_test.go) · [Field input](../internal/ui/edit_test.go)
- [x] **EDIT-05** While notation is invalid, keep its text up to 256 characters and play the last valid cell. Repair it by typing or editing the grid. Clear stale diagnostics. [Draft repair](../internal/ui/edit_test.go) · [Playback check](../internal/app/files_test.go) · [Undo and Save](../internal/ui/files_test.go)
- [x] **EDIT-06** Resize with the length controls. Add rests on the right, truncate from the end, and stop at 1 and 32. Keep notation synchronised. [Length limits](../internal/music/music_test.go) · [Resize controls](../internal/ui/edit_test.go) · [Typing and dragging](../internal/ui/input_test.go)
- [x] **EDIT-07** Show step widths in proportion to effective duration within display limits. Clamping a narrow or wide pad never changes timing. [Spacing and tuplet bounds](../internal/ui/edit_test.go) · [Exact time](../internal/music/music_test.go)
- [x] **EDIT-08** At the smallest width, rests remain visible and quieter than ghosts. Distinguish keyboard focus and the playing step even on the same rest. [Smallest pads](parity-checks.md#editor-input-and-focus)
- [x] **EDIT-09** Drag a handle to move a track, see the insertion line, scroll near the edge, drop in the indicated slot or cancel with Escape. [Pointer and keyboard moves](../internal/ui/reorder_test.go)
- [x] **EDIT-10** Move a focused handle one row per arrow press, keep it focused and visible, stop at each boundary and release it with Escape. [Pointer and keyboard moves](../internal/ui/reorder_test.go)
- [x] **EDIT-11** Reordering updates the overview, track numbers, saved order and exports. Keep sounds, independent clocks, open controls and pending actions with their original tracks. [Clock and saved order](../internal/ui/reorder_test.go) · [MIDI order](../internal/export/midi_test.go) · [Pending samples](../internal/ui/sample_test.go)
- [x] **EDIT-12** Finish a simultaneous field edit before moving or deleting its target. A delayed result for a removed track cannot land on its replacement. [Final edits](../internal/ui/reorder_test.go) · [Delayed results](../internal/ui/sample_test.go)
- [x] **EDIT-13** Hover over notation to see `X accent · x stroke · g ghost · . rest`. An unknown symbol stays visible with an error that names it and lists all four choices. Keep the key clear of the error at both window sizes. [Tooltip and diagnostic bounds](../internal/ui/detail_test.go) · [Desktop sizes](parity-checks.md#editor-input-and-focus)
- [x] **EDIT-14** Hover hints explain that M mutes this track and S plays only the soloed tracks. Keep track-specific accessible names. [Track hints](../internal/ui/tracks.go) · [Mute and solo](../internal/ui/edit_test.go)
- [x] **EDIT-15** Explain spacing on both tuplet numbers. Use the singular for one step and one beat independently. Show “Repeats after 1 step” or the plural length beside − and +. Changing either number leaves the length intact. Resizing the cell preserves spacing. [Spacing hints](../internal/ui/detail_test.go) · [Step and beat edits](../internal/ui/edit_test.go) · [Moving and resizing](../internal/ui/frame_test.go)

## History

[Undo grouping][ref-document-history] · [Editor tests][ref-app-app-edit-tests]

- [x] **UNDO-01** Undo and redo up to 100 pattern changes, including timing, sound, linking, limb, mix, order, addition and removal. Disable unavailable actions. [100 edits in both directions](../internal/document/editor_test.go) · [Control availability](../internal/ui/transport.go)
- [x] **UNDO-02** One drag or held nudge is one step. Consecutive typing in the same field groups until focus changes or a one-second pause. A later click or drag is separate. [Grouped edits and drags](../internal/ui/input_test.go)
- [x] **UNDO-03** A gesture ending back at its starting value consumes no step and preserves Redo. A committed new edit drops the old redo branch. [History and no-op gesture](../internal/document/editor_test.go)
- [x] **UNDO-04** Text-field Undo takes priority while editing text. Handle rapid Undo, Redo and menu events in order, including a final character in the same frame. [Text and rapid shortcuts](../internal/ui/input_test.go) · [Ordered menu actions](../internal/ui/menu_test.go) · [Tap, save and type](../internal/ui/taps_test.go)
- [x] **UNDO-05** Restore identities and selections even after swapping two identical rows or linking equal instruments. A removed row returns with its surviving UI state. [Equal rows](../internal/document/editor_test.go) · [Linked choices](../internal/document/instrument_test.go) · [Restored inspector](../internal/ui/reorder_test.go)
- [x] **UNDO-06** Continue playback through Undo and Redo with the restored mix and tempo. Refresh score, edited mark and recovery. Leave practice settings alone. [Live Undo and Redo](../internal/app/session_test.go) · [Stale recovery removal](../internal/app/local_test.go)
- [x] **UNDO-07** Save keeps history. Opening a document or restarting clears it. A failed or cancelled operation leaves the current history intact. [File and history checks](../internal/ui/files_test.go) · [Restarts](../internal/app/local_test.go)

## Musical time

[Pattern][ref-engine-pattern] · [Track][ref-engine-track] · [Clock tests][ref-audio-sequencer-timing-tests]

- [x] **TIME-01** Set master and individual tempos from 20 to 400 BPM. Bound UI input and reject invalid file values. A beat is one quarter note. [Tempo fields](../internal/ui/edit_test.go) · [Invalid files](../internal/storage/pattern_test.go)
- [x] **TIME-02** Offer quarter, eighth, eighth triplet and sixteenth in order, plus Tuplet starting at 5 over 4. Support both tuplet numbers from 1 to 32. [Spacing and tuplet bounds](../internal/ui/edit_test.go) · [Exact time](../internal/music/music_test.go)
- [x] **TIME-03** A five-step tuplet over four beats returns in four beats. Rests consume the same duration as hits. Fractional coincidences match exactly. [Exact grids](../internal/music/music_test.go) · [Fractional meetings](../internal/analysis/score_test.go)
- [x] **TIME-04** Loop each cell independently. Consecutive time windows include their start and exclude their end. No repeated or missed boundary strokes over long runs. [Clock and far-future step boundaries](../internal/audio/mixer_test.go) · [Split buffers](../internal/audio/voices_test.go)
- [x] **TIME-05** Compute the exact first common cycle including silent rows. Check 168 sixteenths, 42 beats and 10½ bars for the starter. Handle empty and unrepresentable cycles safely. [Cycle arithmetic and labels](../internal/music/music_test.go) · [Silent rows](../internal/document/editor_test.go) · [Starter lanes](../internal/analysis/score_test.go)
- [x] **TIME-06** Own tempo initially copies the master and remains independent even at equal BPM. Turning it off rejoins master time. Neither action resets unrelated clocks. [Own tempo](../internal/ui/edit_test.go) · [Switching clocks](../internal/audio/mixer_test.go) · [Count changes](../internal/audio/click_test.go)
- [x] **TIME-07** Changing master tempo preserves the musical position of following tracks and the speed of independent tracks. Check changes between buffers and during a count-in. [Own tempo](../internal/ui/edit_test.go) · [Switching clocks](../internal/audio/mixer_test.go) · [Count changes](../internal/audio/click_test.go)
- [x] **TIME-08** After a live tempo edit shifts relative phases, explain that the displayed alignment applies after the next Play. A pure reorder keeps alignment. Clear stale advice on restart or return to shared tempo. [Live alignment](../internal/app/alignment_test.go) · [Fractional beats and bars](../internal/music/music_test.go)
- [x] **TIME-09** Different frame sizes, rounding boundaries, high-rate tuplets and very long positions give the same ordered strokes without accumulating drift. [Clock and far-future step boundaries](../internal/audio/mixer_test.go) · [Split buffers](../internal/audio/voices_test.go)
- [x] **TIME-10** Display exact beats and bars, including common fraction glyphs, mixed numbers and singular units. Explain an unrepresentable cycle without displaying a misleading time. [Live alignment](../internal/app/alignment_test.go) · [Fractional beats and bars](../internal/music/music_test.go) · [Long cycles](../internal/ui/cycle_labels_test.go)

## Transport

[Play requests][ref-app-transport] · [Playback tests][ref-app-app-playback-tests] · [Position][ref-document-model-position]

- [x] **PLAY-01** Button, menu and free Space start or stop one groove. Each fresh Play starts from the beginning with the current settings. Stop ends playback or count-in. [Menu and reconnect](../internal/ui/menu_test.go) · [Space and button](../internal/ui/view_test.go) · [First buffer](../internal/player/player_test.go) · [Ringing hits](../internal/player/stop_test.go)
- [x] **PLAY-02** A second press cancels a pending Play, including one accepted before the first buffer. A repeated Stop cannot restart playback. [Pending Play and repeated Stop](../internal/player/player_test.go) · [Simultaneous and stale presses](../internal/ui/menu_test.go)
- [x] **PLAY-03** Keep editing during playback. Apply the last complete edit before a simultaneous Play. A simultaneous mute silences the very first hit, including on retry. [Same-frame controls and pending Play](../internal/ui/view_test.go) · [Stop during preparation](../internal/app/samples_test.go) · [Live edits and Undo on a Mac](../internal/native/playback_darwin_test.go)
- [x] **PLAY-04** Number beats from one across bar lines and show a separate playhead for each running track. Use reported output latency to follow what is heard. Remove playing indicators when stopped. [Reported and audible clocks](../internal/player/output_test.go) · [Track heads](../internal/ui/tracks.go) · [Count-in and tuplet boundaries](parity-checks.md#count-in-and-playheads)
- [x] **PLAY-05** After a move, removal or addition, follow the order actually adopted by the audio output. Redraw when the new positions arrive even after a delayed update. [Reported lane order](../internal/player/output_test.go) · [Live update](../internal/audio/mixer_test.go)
- [x] **PLAY-06** Honour the measurement option `--autoplay` at launch when possible. Normal launches and resumed sessions remain stopped. [Launch options](../cmd/syzygo/main_test.go) · [Linux launch](parity-checks.md#output-changes)
- [x] **PLAY-07** A Stop preceding a file dialog reaches the output first. Cancelling a waiting Play cannot leave it queued behind a dialog. [Same-frame controls and pending Play](../internal/ui/view_test.go) · [Stop during preparation](../internal/app/samples_test.go)

## Metronome

[Practice settings][ref-document-metronome] · [Window][ref-app-app-metronome-tests] · [Audio][ref-audio-sequencer-metronome-tests]

- [x] **MET-01** Start off. Reveal settings only while enabled. Use [the reference defaults](compatibility.md#local-data), retaining the choices when switched off. [Practice controls](../internal/ui/practice_test.go) · [Counting only](../internal/audio/click_test.go)
- [x] **MET-02** Select Click, Wood block or Beep. Changing the sound while stopped plays one preview. Prevent duplicate test clicks over a scheduled downbeat. [Sound changes](../internal/ui/preview_test.go) · [Single downbeat](../internal/player/preview_test.go)
- [x] **MET-03** Click on each master quarter note. Accent the first beat of bars from 1 to 16. Use the chosen bar length in realignment text, reverting to 4/4 when off. [All bar lengths](../internal/audio/click_test.go) · [Realignment](../internal/app/alignment_test.go)
- [x] **MET-04** Adjust click volume independently. Route clicks through master volume and EQ only. Reuse prepared clicks for gain changes, rebuilding for a changed sound or rate. [Routing](../internal/audio/click_test.go) · [Preparation](../internal/app/session_test.go)
- [x] **MET-05** Offer Off, 1 bar or 2 bars of count-in. Count forward with the click in each bar. Keep track heads stationary. Start all tracks together at its exact end, including own-tempo tracks. [Two bars and the first hit](../internal/ui/access_test.go) · [Live count-in](../internal/audio/click_test.go) · [Controls](../internal/ui/practice_test.go) · [Edited first hit](../internal/audio/mixer_test.go)
- [x] **MET-06** Stop cancels a count. A subsequent Play begins a full fresh count. Turning off the entire metronome during a count starts the tracks immediately. [Live count-in](../internal/audio/click_test.go) · [Controls](../internal/ui/practice_test.go) · [Edited first hit](../internal/audio/mixer_test.go)
- [x] **MET-07** A new count length applies at the next Play. Preserve the current count position through tempo changes. A pattern edited during the count starts with those edits. [Live count-in](../internal/audio/click_test.go) · [Controls](../internal/ui/practice_test.go) · [Edited first hit](../internal/audio/mixer_test.go)
- [x] **MET-08** Enable whilst already playing to join at the next beat without a count. Changing Click while playing takes effect on a beat without resetting the groove. [Live count-in](../internal/audio/click_test.go) · [Controls](../internal/ui/practice_test.go) · [Edited first hit](../internal/audio/mixer_test.go)
- [x] **MET-09** With count-in enabled, allow counting only. With no count-in, always click during playback and retain the prior preference for later. [Practice controls](../internal/ui/practice_test.go) · [Counting only](../internal/audio/click_test.go)
- [x] **MET-10** Let a ringing click finish or fade cleanly. Drop unheard previews on transport changes or device replacement. Do not lose or double a beat on volume changes. [Ringing and fading clicks](../internal/audio/click_test.go) · [Transport and device](../internal/ui/preview_test.go) · [Latest click](../internal/player/preview_test.go)
- [x] **MET-11** Persist changed settings when the edit settles and on exit. Reopen legacy settings without `while_playing` as true. Keep practice choices out of Undo, patterns and all exports. [Delayed writes and retry](../internal/app/local_test.go) · [Legacy settings](../internal/storage/local_test.go)
- [x] **MET-12** Warn on unreadable or newer settings and preserve the original. Report write failures, retry on a subsequent change or final save and avoid continuous idle writes. [Delayed writes and retry](../internal/app/local_test.go) · [Legacy settings](../internal/storage/local_test.go)
- [x] **MET-13** Two windows keep independent live metronome choices. The last saved change becomes the next launch's setting. Closing an unchanged window cannot overwrite it. [Two independent windows](../internal/app/local_test.go)
- [x] **MET-14** Hovering over the metronome switch explains that it offers a count-in, a click while playing or both, even when the settings are hidden. [Switch hint above the settings](../internal/ui/transport.go)

## Limbs and hats

[Coordination][ref-engine-coordination] · [Limb examples][ref-document-model-overview-tests] · [Hat tests][ref-audio-sequencer-hat-tests]

- [x] **LIMB-01** Offer Either hand and fixed hands for stick strokes, automatic and fixed feet for pedals, and any limb for Other. Start kick on RF and hat pedal on LF. [Limb controls](../internal/ui/overview_test.go) · [Other technique](../internal/ui/maker_test.go)
- [x] **LIMB-02** Changing technique keeps a compatible pin and clears an incompatible one. Undo restores the previous choice. A limb-only change redraws analysis with no change to samples. [Limb controls](../internal/ui/overview_test.go) · [Other technique](../internal/ui/maker_test.go)
- [x] **LIMB-03** Allocate spare hands anew at each exact instant. Count a meeting once when at least two distinct limbs meet. Mere rests and two demands on the same lone fixed limb do not count. [Fractional conflicts and alternatives](../internal/analysis/score_test.go)
- [x] **LIMB-04** Detect a double booking per fixed limb and too many simultaneous hand strokes. Report just the implicated tracks, steps, areas and beat, including fractional offsets. [Fractional conflicts and alternatives](../internal/analysis/score_test.go)
- [x] **LIMB-05** Analyse the whole written pattern including muted tracks. Preserve playback, saving and exports despite conflicts. Show the conflict count or “Limbs not checked” above the tracks, even when the overview is off screen. Clear the warning on a checked pattern with no conflicts or an empty pattern. [Muted conflict](../internal/app/files_test.go) · [Unavailable checks](../internal/export/svg_test.go) · [Warning and Undo](../internal/ui/overview_test.go)
- [x] **LIMB-06** Starter gives 52 meetings and zero conflicts. Switching Chick to Bow · Open gives all [nine expected conflicts](compatibility.md#starter-groove). [Starter conflict positions](../internal/analysis/score_test.go)
- [x] **LIMB-07** Open the warning and move through conflicts by keyboard or pointer. If an edit removes the selected conflict, keep a valid position. Expose the score summary and explanations without relying on colour. [Warning, summary and navigation](../internal/ui/overview_test.go) · [Selection after edits](../internal/app/session_test.go)
- [x] **LIMB-08** For a double booking, name the first track where Either hand or the other foot works [throughout the cycle](compatibility.md#limb-advice). Reject a choice that creates a new conflict, including one at the same beat. [Fractional conflicts and alternatives](../internal/analysis/score_test.go)
- [x] **LIMB-09** For too many hands, name a safe pedal sound available on the affected track. Switching the starter back to Pedal · Chick on track 2 clears all nine conflicts. [Advice](../internal/analysis/score_test.go) · [Sound change](../internal/ui/edit_test.go)
- [x] **LIMB-10** If no safe menu choice exists, suggest moving a hit. Check a foot occupied only on a later repeat and a made instrument with no pedal sound. An unrelated existing conflict need not block a safe choice. [Whole-cycle suggestions](../internal/analysis/score_test.go) · [Unavailable pedals](../internal/app/session_test.go)
- [x] **LIMB-11** Renaming, removing or changing the technique of an unselected pedal sound updates the advice even when the playing sound and score stay the same. [Unselected sounds](../internal/app/session_test.go)
- [x] **HAT-01** Stick and pedal strokes share the same pair across tracks, samples, previews and synthesised sounds. An unchanged timbre can still have a different hat action. [Changed hat action](../internal/player/preview_test.go) · [Recorded and synthesised mix](../internal/app/files_test.go)
- [x] **HAT-02** Resolve coincident audible hits in closed, splash, half-open, open priority order independent of row order. Equal openings can sound together. Splash then rings open. [Pair priority and silent closes](../internal/audio/hats_test.go) · [Tail fades](../internal/audio/voices_test.go)
- [x] **HAT-03** A tighter hit fades looser ringing voices through their own strips. Muted, excluded or zero-gain closes cannot choke a wash. Unmuting restores their effect. [Pair priority and silent closes](../internal/audio/hats_test.go) · [Tail fades](../internal/audio/voices_test.go)
- [x] **HAT-04** Preserve a scheduled close under preview and voice pressure. An unheard removed or reassigned preview cannot choke the next beat. Compare at buffer boundaries. [Voice pressure](../internal/audio/hats_test.go) · [Cancelled previews](../internal/player/preview_test.go)
- [x] **HAT-05** Keep written coincident strokes visible and mark looser ones. Send both audible MIDI notes. Match the acoustic closure in live output and WAV. [Written marks](../internal/analysis/score_test.go) · [Coincident notes](../internal/export/midi_test.go) · [Live and file comparison](../internal/app/files_test.go)

## Cycle overview

[Overview][ref-engine-overview] · [Layout][ref-export-overview-layout-tests] · [Screen][ref-app-ui-overview] · [Navigation tests][ref-app-app-ui-tests]

- [x] **VIEW-01** Unroll the complete cycle in track order with instrument colours, lane labels, numbered beats, proportional durations and a distinct end marker. [Shared layout](../internal/analysis/layout_test.go) · [Drawn score](../internal/export/svg_test.go)
- [x] **VIEW-02** Ring only simultaneous attacks. Join them with a green band across intervening rests. Include meetings at the first instant and each later meeting once. [Shared layout](../internal/analysis/layout_test.go) · [Drawn score](../internal/export/svg_test.go)
- [x] **VIEW-03** Draw diamonds only on conflicting strokes and slashes on coincident looser hats. Hover reveals the same track and step numbers used in the conflict text. [Overview interactions](../internal/ui/overview_test.go) · [Written marks](../internal/analysis/score_test.go)
- [x] **VIEW-04** Wrap long cycles on beats into equal-length lines. A split step has a rounded attack and a thin continuation. It never becomes two hits. [Shared layout](../internal/analysis/layout_test.go) · [Drawn score](../internal/export/svg_test.go)
- [x] **VIEW-05** Move the overview playhead in step with audible playback. Dim excluded lanes and their markings while preserving the written analysis. [Page changes](../internal/ui/overview_test.go) · [Audible position](../internal/player/output_test.go) · [Lane and mark colours](../internal/ui/overview.go)
- [x] **VIEW-06** Fold and reopen the overview without losing edits or playback. Keep it folded across edits. Undo refreshes the correct cycle, colours and marks. [Overview interactions](../internal/ui/overview_test.go) · [Written marks](../internal/analysis/score_test.go)
- [x] **VIEW-07** For no tracks prompt to add one. Explain independent tempo, too many steps, excessive length and arithmetic limits. Make the same availability decision for SVG. [Shared availability](../internal/export/svg_test.go) · [Empty editor](../internal/ui/overview_test.go)
- [x] **VIEW-08** Accept exactly 20,000 total steps or 2,000 beats when all other limits pass. Decline above either limit without constructing an oversized layout. [Cycle and slot limits](../internal/analysis/score_test.go)
- [x] **VIEW-09** The realignment time is an underlined link in both themes before hover. Expose its link role and “Show the overview” hint. Keep one Tab stop when it wraps, clear of the metronome. [Wrapped link and themes](parity-checks.md#assistive-input) · [Reading order and pointer](../internal/ui/overview_test.go) · [Role and hint](../internal/ui/access_test.go)
- [x] **VIEW-10** Clicking the link opens and scrolls to the overview or its explanation without taking keyboard focus. With no tracks, the link reads “Overview needs a track”. [Pointer and keyboard activation](../internal/ui/overview_test.go)
- [x] **VIEW-11** Enter, focused Space and screen reader activation move focus to the heading or explanation. Preserve focus and pending activation as the first beat appears. Playback continues. [Link focus and first beat](../internal/ui/overview_test.go) · [Assistive activation](../internal/ui/access_test.go) · [Mac focus](parity-checks.md#menu-actions-and-file-sheets)

## Kit

[Catalogue][ref-document-instrument-kit] · [Techniques][ref-engine-articulation] · [Pickers][ref-app-ui-pickers]

- [x] **KIT-01** Offer Kick, Snare, Hi-hat, Ride, Cowbell and Tom, in that order. Verify all [36 named presets and 27 techniques](compatibility.md#kit-and-techniques) against their released slots, labels and notes. [Order, labels and notes](../internal/instrument/kit_test.go) · [Preset selection](../internal/ui/edit_test.go)
- [x] **KIT-02** Kick and Cowbell each offer three timbres. Snare offers two centre sounds, rim, rimshot, edge and cross-stick. Retain different techniques even where GM notes coincide. [Playing areas and notes](../internal/instrument/kit_test.go) · [Preset selection](../internal/ui/edit_test.go)
- [x] **KIT-03** Offer bow, edge and bell rows with closed, half-open and open hats, plus Chick and Splash. Reach the whole grid by keyboard as well as pointer. [Hat grid and keyboard](../internal/ui/navigation_test.go) · [Every preset](../internal/ui/edit_test.go)
- [x] **KIT-04** A ride can use bow, bell or edge independently of other rides. Keep three bow sounds, three bell sounds and Crash. Tom has low, mid and high centre and edge pairs. [Every preset](../internal/ui/edit_test.go) · [Catalogue](../internal/instrument/kit_test.go)
- [x] **KIT-05** Switching instruments starts at the appropriate first sound, preserving a track WAV where applicable. Never reinterpret the previous instrument's slot as an unrelated stroke. [Switch and restore](../internal/storage/sound_test.go) · [Chosen sound](../internal/ui/sample_test.go)
- [x] **KIT-06** Display technique and sound together where needed. A WAV replacement still reveals the playing technique and MIDI note. Match score and MIDI part labels. [Recording details](../internal/ui/detail_test.go) · [Part labels](../internal/export/midi_test.go)
- [x] **KIT-07** Show an item once at its first applicable location. Distinguish built-in, supplied, saved and in-pattern instruments with identical names. Preserve selection through a move. [Namesakes, sources and moves](../internal/ui/choices_test.go)

## Instrument editor

[Inspector][ref-app-maker] · [Instrument operations][ref-app-app-maker-tests] · [Sound lists][ref-document-instrument-sounds]

- [x] **MAKE-01** New instrument from either menu or button starts a track with the chosen kit sound, opens its inspector, selects that sound and scrolls it into view. [Menu choice](../internal/ui/menu_test.go) · [Button choice](../internal/ui/maker_test.go) · [New track](../internal/document/instrument_test.go)
- [x] **MAKE-02** Make my own starts from the track's actual sound. Make a copy of an editable instrument preserves all its sounds and creates independent edit targets. Undo restores the previous link. [Sound identities and links](../internal/document/instrument_test.go) · [Two editors](../internal/ui/maker_test.go)
- [x] **MAKE-03** Open and close Edit instrument on individual tracks. Change a name and choose among six tints. Reflect changes in rows, pickers, overview and exported picture. [Colour and name](../internal/ui/maker_test.go) · [Printed score](../internal/export/svg_test.go)
- [x] **MAKE-04** Apply [name rules](compatibility.md#editable-instruments), offer distinct default and numbered names, keep existing namesakes distinguishable, and abandon an invalid rename without losing the previous name. [Names](../internal/instrument/made_test.go) · [Cancel and retry](../internal/ui/maker_test.go)
- [x] **MAKE-05** Select among 1–16 sounds. Add from kit and Duplicate append a distinct sound and select it on the initiating track. Respect both limits in every action. [Slot limit](../internal/instrument/made_test.go) · [Selected sound](../internal/document/instrument_test.go) · [Add and duplicate](../internal/ui/maker_test.go)
- [x] **MAKE-06** Remove the selected sound when another remains. Preserve others' selections by identity. A track losing its sound takes the successor or the new last sound. [Sound identities and links](../internal/document/instrument_test.go) · [Two editors](../internal/ui/maker_test.go)
- [x] **MAKE-07** Load preset replaces the selected design, technique and note. Preserve a personal name or update a preset-following name, including a numbered one. Reopening retains that distinction. [Following a kit name](../internal/storage/instrument_test.go) · [Replace in the editor](../internal/ui/maker_test.go)
- [x] **MAKE-08** Mark a matching preset using design, technique and note. A changed knob clears the match. Reopening the browser returns to the appropriate family and selection. [Preset, note and technique](../internal/instrument/made_test.go) · [Picker and sound editor](../internal/ui/maker_test.go)
- [x] **MAKE-09** Played as changes technique and standard note while retaining knobs. Other keeps the note and permits any hand or foot. Preserve a selected sample when changing technique. [Preset, note and technique](../internal/instrument/made_test.go) · [Picker and sound editor](../internal/ui/maker_test.go)
- [x] **MAKE-10** MIDI export note offers GM percussion 35–81, with names. A note-only change affects MIDI but neither the timbre nor an automatic preview. [GM notes](../internal/ui/maker_test.go) · [Silent edits](../internal/ui/preview_test.go) · [MIDI override](../internal/export/export_test.go)
- [x] **MAKE-11** Drive knob labels, units, help, ranges and defaults from the design. Display shares as percentages. Support dragging, typing, keyboard and assisted input. [Knob definition](../internal/instrument/knob.go) · [Editor and typing](../internal/ui/maker_test.go) · [Gestures](../internal/ui/preview_test.go) · [Assisted input](../internal/ui/access_test.go)
- [x] **MAKE-12** Shared tracks see one edit, even from two open inspectors. Merge simultaneous edits to different controls. Protect the current value when a gesture ends as another starts. [Simultaneous changes](../internal/document/instrument_test.go) · [Linked inspectors](../internal/ui/maker_test.go)
- [x] **MAKE-13** Preserve a surviving sound's focus, draft and selection as neighbours are removed. A new preset in the same slot retires old edits and queued actions. [Surviving and replaced sounds](../internal/ui/navigation_test.go)
- [x] **MAKE-14** In this pattern links to the indicated set of tracks. Linking equal copies still affects Undo and the edited mark. Temporarily equal settings never merge independent instruments. [Sound identities and links](../internal/document/instrument_test.go) · [Two editors](../internal/ui/maker_test.go)
- [x] **MAKE-15** Namesakes identify their first track and colour. Reorder, save, reopen, resume a draft and turn one knob. Only the intended group changes. [Namesakes after a move and restart](../internal/storage/instrument_test.go) · [Picker labels](../internal/ui/shelf.go)

## Instrument library

[Shelf][ref-document-instrument-shelf] · [Actions][ref-app-maker-footer]

- [x] **LIB-01** Save to my instruments makes an independent definition available to another pattern on the next launch. Loading it cannot silently link an existing pattern copy. [Working copy and retries](../internal/ui/maker_test.go) · [Locked shelf](../internal/storage/shelf_test.go)
- [x] **LIB-02** A name collision offers explicit replacement or a distinct Save As name. Cancel or fail the save without renaming the working instrument. [Working copy and retries](../internal/ui/maker_test.go) · [Locked shelf](../internal/storage/shelf_test.go)
- [x] **LIB-03** Remove a saved definition without altering existing pattern copies. Replacing a definition also leaves existing patterns alone. [Working copy and retries](../internal/ui/maker_test.go) · [Locked shelf](../internal/storage/shelf_test.go)
- [x] **LIB-04** Read and write shelf versions 1 and 2, using the oldest sufficient [local data format](compatibility.md#local-data). Check duplicate trimmed names, paths, count, ranges and size. [Versions and competing writers](../internal/storage/shelf_test.go) · [Embedded definitions](../internal/storage/instrument_test.go)
- [x] **LIB-05** Lock and reread the current shelf before changes. Keep unrelated concurrent edits. Reject stale deletion or replacement, including another window's new instrument with the same name. [Versions and competing writers](../internal/storage/shelf_test.go) · [Embedded definitions](../internal/storage/instrument_test.go)
- [x] **LIB-06** A busy lock, unreadable list, invalid file or failed write preserves the previous list and pattern. Explain disabled actions and permit a fresh, correctly targeted retry. [Working copy and retries](../internal/ui/maker_test.go) · [Locked shelf](../internal/storage/shelf_test.go)
- [x] **LIB-07** A held edit on any linked track reaches the saved instrument. A stale click, Undo, deletion or switch cannot redirect a pending Save As or Replace. [Working copy and retries](../internal/ui/maker_test.go) · [Locked shelf](../internal/storage/shelf_test.go)

## Audition

[Preview behaviour][ref-app-app-hearing-tests] · [Input timing][ref-app-app-input-tests]

- [x] **HEAR-01** With playback stopped, a changed sound or loaded WAV previews once on the selected track. A knob edit previews on release, after the last key settles or when leaving the control. [Audition and device changes](../internal/ui/preview_test.go) · [Mixed accents and cancellation](../internal/app/preview_test.go)
- [x] **HEAR-02** Listen plays one accent through the intended mix. Disable it for muted or excluded tracks. Explain unavailable output. [Audition and device changes](../internal/ui/preview_test.go) · [Mixed accents and cancellation](../internal/app/preview_test.go)
- [x] **HEAR-03** Suppress automatic previews for silent edits, unchanged values, an immediately undone change, Undo itself and file opening. While playing, only explicit Listen requests a hit. [Audition and device changes](../internal/ui/preview_test.go) · [Mixed accents and cancellation](../internal/app/preview_test.go) · [Listen on a written stroke](../internal/audio/contacts_test.go)
- [x] **HEAR-04** A click ending a text edit and requesting Listen yields one hit. An edit followed by Play cannot double the first beat. [Audition and device changes](../internal/ui/preview_test.go) · [Mixed accents and cancellation](../internal/app/preview_test.go)
- [x] **HEAR-05** Retry a refused preview after the new sound is delivered. Follow its track through moves, recheck mute, reject an obsolete preset or WAV and preserve unrelated requests. [Delayed delivery and moves](../internal/app/preview_test.go) · [Pending requests](../internal/player/preview_test.go) · [Zero volume before Listen](parity-checks.md#stop-and-restart)
- [x] **HEAR-06** Stop or device replacement drops stale previews. Confirm a fresh request still works after a change of device. [Audition and device changes](../internal/ui/preview_test.go) · [Mixed accents and cancellation](../internal/app/preview_test.go)

## Synthesis

[Designs][ref-audio-synth-design] · [Strikes][ref-audio-synth-strike] · [Sound checks][ref-audio-synth-flaw]

- [x] **SYN-01** Render all shipped presets from the published design parameters. Check reproducible output for a fixed design, strength, attack variant and rate. [Reference stream](../internal/synth/reference_test.go) · [Repeatability](../internal/synth/check_test.go) · [Results](parity-checks.md#six-output-rates)
- [x] **SYN-02** Drum synthesis responds to pitch, length, pitch drop, overtones, click, snare wires, brightness, punch, body and level. [Control response](../internal/synth/check_test.go) · [Knob ranges](../internal/instrument/made_test.go)
- [x] **SYN-03** Bell synthesis responds to pitch, length, clank, overtones, stick, brightness, body and level. Compare the ride bell with the cowbell. [Control response](../internal/synth/check_test.go) · [Knob ranges](../internal/instrument/made_test.go)
- [x] **SYN-04** Cymbal synthesis responds to length, brightness, stick, ping, wash, ring, body and level. Verify the [released ranges](compatibility.md#editable-instruments) for all three kinds. [Control response](../internal/synth/check_test.go) · [Knob ranges](../internal/instrument/made_test.go)
- [x] **SYN-05** Ghost, stroke and accent have distinct tone as well as loudness. Harder strikes brighten. Rests produce no voice. Check 0.2, 0.55 and 1.0 playback gains. [Attacks and gains](../internal/audio/contacts_test.go) · [Tail joins](../internal/synth/check_test.go)
- [x] **SYN-06** Where contacts vary, cycle through three attacks per track and strength. Only the first 20 ms vary, joining a shared tail smoothly. Listen uses the first variant. [Attacks and gains](../internal/audio/contacts_test.go) · [Tail joins](../internal/synth/check_test.go)
- [x] **SYN-07** A track move, tempo change or preview does not scramble scheduled attack rotation. Buffer splits inside contact and fade regions preserve the output. [Attacks and gains](../internal/audio/contacts_test.go) · [Tail joins](../internal/synth/check_test.go)
- [x] **SYN-08** Validate shipped sounds at all [six reference rates](../TESTING.md#comparing-reference-results). Catch non-finite, too quiet, too loud, uneven, cut-off, late and dull results. [Quality and deliberate faults](../internal/synth/check_test.go) · [Results](parity-checks.md#six-output-rates)
- [x] **SYN-09** Reuse prepared designs at the same rate across repeated edits and shared tracks. Retain needed alternatives, release abandoned ones and bound memory after many replacements. [Rendered design reuse and release](../internal/app/design_test.go) · [Preparing the first groove](parity-checks.md#preparing-the-first-groove)

## WAV input

[Decoder][ref-audio-decode] · [Cache][ref-document-sound-library] · [Selection][ref-document-model-model-tests]

- [x] **IN-01** Load WAV from the track menu. On a kit row replace the selected sound for that track only, keeping its technique, hat behaviour, note and fallback. Label the file. [Inspector controls](../internal/ui/sample_test.go) · [Preserved hat and MIDI](../internal/app/samples_test.go)
- [x] **IN-02** On a made instrument add or select a sound named from the file. Re-selecting a WAV respects a deliberately duplicated slot, fallback, note and technique. [Recording identity and duplication](../internal/instrument/made_test.go)
- [x] **IN-03** Make an instrument from a track with a WAV and retain its sound. Explain any track-level override. Use the knobs instead removes the sound's file and reveals its original design. [Recording to knobs](../internal/ui/maker_test.go) · [Copying the selected WAV](../internal/document/instrument_test.go)
- [x] **IN-04** Accept the [supported PCM formats](compatibility.md#sample-files), average channels, resample linearly to the requested rate and apply 0.5 input gain. Dynamics scale volume alone. [PCM, padding and unfinished recordings](../internal/synth/wav_test.go)
- [x] **IN-05** Accept the 50 MiB limit, refuse larger files before decoding and bound reads regardless of the header. Keep the first ten seconds of a long file with a short fade. [Size boundary](../internal/app/samples_test.go) · [Cut and fade](../internal/synth/wav_test.go)
- [x] **IN-06** Reject empty, truncated, unsupported or malformed input, zero channels or rate and source rates over 768 kHz. Report the offending file without breaking the pattern. [Decoder limits](../internal/synth/wav_test.go) · [Missing source](../internal/ui/sample_test.go)
- [x] **IN-07** Cache by file and rate. Avoid repeated reads of a known failure on ordinary frames. Recheck on a detected change, a fresh choice, Play after failure, Open and WAV export. [Cache, fallback and export checks](../internal/app/samples_test.go)
- [x] **IN-08** Recognise replacement with matching length and modification time. Revalidate recently written files at the three-second boundary. Identical audio continues ringing. [Cache, fallback and export checks](../internal/app/samples_test.go)
- [x] **IN-09** Deduplicate warnings for a shared failed file. Use the live fallback where needed. Keep a working buffer available after a failed refresh. Never silently substitute in WAV export. [Cache, fallback and export checks](../internal/app/samples_test.go)
- [x] **IN-10** A restored file reaches the first hit of Play, even after queue refusal. A refresh during export also updates playback. Clear the resolved warning only. [First hit after repair](../internal/app/samples_test.go) · [Live refresh after export](../internal/ui/files_test.go)
- [x] **IN-11** Remove unused files and failures from the cache. An old file dialog result cannot overwrite another track, preset or undone selection. [Cache cleanup](../internal/app/samples_test.go) · [Late dialog answers](../internal/ui/sample_test.go)
- [x] **IN-12** Read recordings with extra metadata, odd padded or unpadded chunks, extended format sections and complete samples in an unfinished file. Distinguish a finished empty WAV from a truncated one. [PCM, padding and unfinished recordings](../internal/synth/wav_test.go)

## Mixer

[Voices][ref-audio-sequencer-voice-tests] · [Sound replacement][ref-audio-sequencer-swap-tests] · [Mixer][ref-audio-mixer]

- [x] **MIX-01** Each track and the master expose 0–100% gain with a squared response. At 50% the gain is 0.25. Independent strips retain their settings. [Independent strips](../internal/ui/edit_test.go) · [Mute and solo](../internal/app/preview_test.go)
- [x] **MIX-02** Offer low, mid and high bands at ±12 dB in whole steps, nominally 200 Hz, 1 kHz and 5 kHz. Reset to flat. A folded strip shows when EQ is active. [Typed EQ and reset](../internal/ui/input_test.go) · [Band design](../internal/audio/strip.go) · [Track badge](../internal/ui/tracks.go)
- [x] **MIX-03** A neutral strip passes samples unchanged. Smooth gain and EQ transitions over about 5 ms without a click. A new track starts at its chosen level. [Strip and voice transitions](../internal/audio/voices_test.go) · [Live and file comparison](../internal/app/files_test.go) · [Changes in silence](../internal/player/preview_test.go)
- [x] **MIX-04** Mute silences its track. Any Solo excludes non-solo tracks. A muted solo stays silent and still excludes non-solo tracks. Unmute or clear Solo without losing volume or EQ. [Independent strips](../internal/ui/edit_test.go) · [Mute and solo](../internal/app/preview_test.go)
- [x] **MIX-05** A silent track starts no new voices. Keep its time moving and resume at the correct step. Distinguish zero gain from mute in eligibility for MIDI and WAV. [Muted clocks](../internal/audio/hats_test.go) · [Zero gain exports](../internal/app/files_test.go)
- [x] **MIX-06** Sum with headroom before the master. The single post-master limiter leaves magnitudes through 0.9 intact and bends louder peaks smoothly towards full scale. [Headroom and limiter](../internal/audio/voices_test.go)
- [x] **MIX-07** Support 64 ringing voices. Use a free voice first, then the oldest on the most populated track. On ties choose the oldest across tied tracks. [Voice allocation and stealing](../internal/audio/voices_test.go)
- [x] **MIX-08** A preview burst cannot displace a scheduled attack due now. Keep long, unrelated tails alive when busy tracks consume voices. [Preview pressure](../internal/audio/hats_test.go) · [Voice stealing](../internal/audio/voices_test.go)
- [x] **MIX-09** Remove or replace a ringing sound with a three-millisecond fade through its strip. Test a second swap during the fade, moves, muting, Stop and different render block sizes. [Strip and voice transitions](../internal/audio/voices_test.go) · [Live and file comparison](../internal/app/files_test.go) · [Stop during a fade](../internal/audio/stop_test.go) · [Six-rate comparison](parity-checks.md#stop-and-restart)
- [x] **MIX-10** Identical sounds continue ringing across a pattern swap. Unaffected tracks retain clock, gain, filter state and active voices. Verify both live and offline mixes. [Strip and voice transitions](../internal/audio/voices_test.go) · [Live and file comparison](../internal/app/files_test.go)

## Device and delivery

[Player][ref-player-player] · [Device][ref-player-device] · [Synchronisation][ref-app-audio-link]

- [x] **DEV-01** Start the default device silently at its supported sample rate. Request 256 frames within device limits and fall back to its default buffer if necessary. [Range and fallback](../internal/device/buffer_test.go) · [Silent open](../internal/device/device_test.go) · [Device monitor](../internal/device/monitor_test.go)
- [x] **DEV-02** Fill all output channels from the mono mix, including irregular and oversized buffers. Preserve the sample clock across internal splits. Report unsupported formats or failed stream startup clearly. [Mono, stereo and six channels](../internal/player/output_test.go) · [Format errors](../internal/device/buffer_test.go) · [Startup failure](../internal/device/monitor_test.go)
- [x] **DEV-03** Once known, expose actual buffer duration, output latency, count-in and per-track positions. Do not invent a latency value before the first report. [Clock and latency](../internal/player/output_test.go) · [Output report](../internal/device/device_test.go) · [Top bar](../internal/ui/detail_test.go) · [Accessible count-in](../internal/ui/access_test.go) · [Live tempo edits](parity-checks.md#count-in-and-playheads)
- [x] **DEV-04** If no device opens, explain why. Keep editing and offline export usable. Attempt reconnection about once a second and wake promptly for a lost device. [Device monitor](../internal/device/monitor_test.go) · [Offline desktop check](parity-checks.md#output-changes)
- [x] **DEV-05** Distinguish a recoverable underrun from a fatal stream error. Count underruns, report fatal loss, stop showing false progress and release obsolete devices. [ALSA recovery and loss](../internal/device/fault_linux_test.go) · [Obsolete streams](../internal/device/monitor_test.go) · [Window reset](../internal/ui/view_test.go)
- [x] **DEV-06** On immediate or delayed replacement discard stale Play, Stop, held keys, delayed clicks and previews. Prepare current sounds at the new rate, resend settings and wait silently for fresh input. [Replacement during preparation](../internal/app/output_test.go) · [Held transport controls](../internal/ui/view_test.go) · [Listen after loss](../internal/ui/preview_test.go) · [Silent reconnection](../internal/device/monitor_test.go)
- [x] **DEV-07** Send the full initial arrangement, tempo, master, strips and metronome. Subsequent unchanged frames send nothing. A strip edit alone needs no new arrangement. [Initial mix and strip reuse](../internal/app/output_test.go) · [Clock and EQ changes](../internal/app/session_test.go)
- [x] **DEV-08** Mark only accepted updates as sent. A refused arrangement or partial settings change retries against current intent, preserving other accepted work. No stale preset or removed strip returns. [Busy worker and last accepted mix](../internal/app/delivery_test.go) · [Playback delivery](parity-checks.md#playback-delivery)
- [x] **DEV-09** Reattempt a refused transport command on the next frame and then at most once per 50 ms while still wanted. An accepted Play awaiting its report is never submitted twice. [Next frame, 50 ms and cancellation](../internal/app/delivery_test.go) · [First report](../internal/player/player_test.go)
- [x] **DEV-10** Reserve room for Stop when the queue is full. Stop precedes pending edits and survives repeated refusal. Resource retirement during a burst cannot strand an accepted Stop. [Immediate Stop and retirement](../internal/player/player_test.go) · [Stop during pending edits](../internal/app/delivery_test.go) · [Concurrent inputs](../internal/ui/menu_test.go)
- [x] **DEV-11** Keep the UI awake while a command or first report is pending without busy-looping. A permanent device error is reported separately from a full queue. [Idle and playback timers](../internal/ui/view_test.go) · [Wake on failure](../internal/device/monitor_test.go)

## Patterns

[Reader and writer][ref-document-storage] · [Files][ref-document-files] · [Dialog tests][ref-app-app-document-tests]

- [x] **FILE-01** Open, Save and Save As use the right native dialogs. Start in the current folder and suggest the current stem or `pattern.json`. Save asks for a filename only when needed. [AppKit and Gio](parity-checks.md#menu-actions-and-file-sheets) · [Commands and replies](../internal/ui/menu_test.go)
- [x] **FILE-02** Ask before replacing unsaved work. Save, Discard, Cancel and Escape honour the action that opened the question. Cancelling a dialog or failing to open or save preserves the current work. [Save, open and draft checks](../internal/ui/files_test.go)
- [x] **FILE-03** Save a readable ordered JSON pattern and reopen it in both applications. Test optional leading UTF-8 BOM, older missing fields, no tracks and the 16-track limit. [Interchange](parity-checks.md#pattern-interchange) · [Legacy and empty documents](../internal/storage/pattern_test.go) · [Full document](../internal/storage/instrument_test.go)
- [x] **FILE-04** Read versions 1–4. A v1-compatible document stays v1. Use v2 for the additional kit slots, instruments and basic made sounds in the [writer table](compatibility.md#writer-version-selection). [Writer versions](../internal/storage/instrument_test.go) · [Kit and defaults](../internal/storage/pattern_test.go) · [Recording slots](../internal/storage/sound_test.go)
- [x] **FILE-05** Emit v3 for explicit limbs, later-slot WAV overrides or made sounds needing Body, an explicit technique, preset naming or per-sound note differences. A kit preset alone does not force v3. [Writer versions](../internal/storage/instrument_test.go) · [Kit and defaults](../internal/storage/pattern_test.go) · [Recording slots](../internal/storage/sound_test.go)
- [x] **FILE-06** Emit v4 only when necessary to preserve independent identical instruments. Check local `instrument_copy` labels, original unlabelled groups, links and unrelated equal copies after another edit. [Link, copy and relocation checks](../internal/storage/instrument_test.go)
- [x] **FILE-07** Migrate old `ride_bell` slots 0–2 to ride slots 3–5. Keep the chosen bell behind a WAV. Reject missing variants and invalid copy labels. [Original bell slots](../internal/storage/sound_test.go) · [Invalid labels](../internal/storage/pattern_test.go)
- [x] **FILE-08** Round-trip cells, steps, tuplets, master and own tempi, strips, true mute and solo flags, limbs, sound overrides and full embedded instruments. Exclude runtime IDs, practice settings and history. [Full model and interchange](../internal/storage/instrument_test.go) · [Versions and drafts](../internal/storage/pattern_test.go)
- [x] **FILE-09** Reject future or malformed versions, invalid encodings, unknown fields, invalid ranges, incompatible limbs and bad designs. Name the affected track or setting and preserve the prior document. [Malformed instruments](../internal/storage/instrument_test.go) · [Reader checks](../internal/storage/pattern_test.go) · [Failed open](../internal/ui/files_test.go)
- [x] **FILE-10** Save last playable cells during invalid typing. Name affected tracks, preserve their unfinished text and edited indicator, and clear the mark when corrected to what was saved. [Save, open and draft checks](../internal/ui/files_test.go)
- [x] **FILE-11** Save local track and instrument WAVs relative to the real pattern folder. Move the folder and reopen. Keep external paths absolute. Reject relative traversal or a path that cannot be represented. [Links, traversal and moving folders](../internal/storage/sound_test.go) · [Embedded sounds](../internal/storage/instrument_test.go)
- [x] **FILE-12** Open, compare and save through an existing symbolic link using the target folder. Keep the link intact. Refuse a dangling destination link. [Real folder and alias](../internal/storage/sound_test.go) · [Atomic updates](../internal/storage/atomic_test.go)
- [x] **FILE-13** Move a file so two prior paths become the same. Change tempo, save, reopen and edit one instrument. Preserve the original [sharing groups](compatibility.md#instrument-sharing). [Link, copy and relocation checks](../internal/storage/instrument_test.go)
- [x] **FILE-14** Ordinary Save detects external edits including a sharing-only change or incompatible replacement. Protect unreadable data, permit recreation of a missing ordinary file and support explicit Save As replacement. [Sharing change](../internal/storage/instrument_test.go) · [Ordinary and explicit saves](../internal/ui/files_test.go) · [External changes](../internal/storage/atomic_test.go) · [Changing the path](parity-checks.md#changing-the-path-in-syzygo)
- [x] **FILE-15** Bound reads to regular files, accept exact [size limits](compatibility.md#file-safety) and prevent oversize writes. Report a busy destination or disk failure without committing partial work. [Bounded reads and failed writes](../internal/storage/atomic_test.go) · [Oversized output](../internal/storage/sound_test.go)
- [x] **FILE-16** Use atomic sibling replacement. Simulate write, flush, sync timeout and rename failures. Keep old bytes intact and remove temporary output on normal failure or success. [Replacement and failure tests](../internal/storage/atomic_test.go) · [Creating a new file](parity-checks.md#creating-a-new-file)
- [x] **FILE-17** Preserve an existing file's permissions, reject read-only paths and support long names. Concurrent writes produce one complete file without mixing bytes. [Replacement and failure tests](../internal/storage/atomic_test.go)
- [x] **FILE-18** Display filenames safely on one line, replacing control and direction-control characters. Preserve the actual path used by dialogs, Open and Save. [Display and actual paths](../internal/ui/notices_test.go)

## Session

[Session format][ref-document-storage-session] · [Save points][ref-document-save-point] · [Restart tests][ref-app-app-edit-tests]

- [x] **SESSION-01** After Open or Save remember the named file. A clean restart opens its latest contents even after an outside edit. Start stopped with no undo or redo steps. [Named and missing file restarts](../internal/app/local_test.go)
- [x] **SESSION-02** A missing or unreadable named file produces a warning and its last known snapshot as Untitled. A subsequent Save asks where to write. [Named and missing file restarts](../internal/app/local_test.go)
- [x] **SESSION-03** Save changes on Quit proceeds only after saving successfully. If notation is unfinished, preserve the draft and explain why Open or Quit is waiting. [Pending saves](../internal/ui/files_test.go) · [Quit decisions](../internal/ui/home_test.go)
- [x] **SESSION-04** Discard on Open allows the switch. Discard on Quit leaves the original bytes intact and, when possible, resumes the complete draft as Untitled (edited). [Discard and reopen](../internal/ui/files_test.go) · [Draft restart](../internal/ui/home_test.go)
- [x] **SESSION-05** Restore each unfinished string beside its last playable cell. Rebuild validation feedback. A resumed draft has no automatic Save destination. [Draft restart and prompts](../internal/ui/home_test.go) · [Playable snapshot](../internal/storage/local_test.go) · [Invalid edits](../internal/app/local_test.go)
- [x] **SESSION-06** An unchanged resumed draft can close without a second question or recovery copy. A new edit, including invalid text alone, prompts again. Open still asks before replacing it. [Draft restart and prompts](../internal/ui/home_test.go) · [Playable snapshot](../internal/storage/local_test.go) · [Invalid edits](../internal/app/local_test.go)
- [x] **SESSION-07** A cancelled question preserves work. A delayed answer belongs only to its original question. Recheck storage availability on each new attempt. [Quit questions](../internal/ui/home_test.go) · [Storage rechecks](../internal/app/local_test.go)
- [x] **SESSION-08** Validate `session_version`, the embedded pattern and destination. Treat only absolute paths without drafts as candidates for automatic reopen. [Local file validation](../internal/storage/local_test.go) · [Blocked session](../internal/ui/home_test.go)
- [x] **SESSION-09** Recheck before writing. Protect symbolic links, unrelated patterns, corrupt, unversioned, newer and oversized session data. Explain the problem on startup. [Local file validation](../internal/storage/local_test.go) · [Blocked session](../internal/ui/home_test.go)
- [x] **SESSION-10** If full resume is blocked, distinguish a current playable recovery copy from stale or missing data. Warn exactly which playable edits or unfinished text Discard will lose. [Read-only and stale copies](../internal/storage/recovery_test.go) · [Draft risk](../internal/app/local_test.go)
- [x] **SESSION-11** When a file dialog, held key, final digit or completed export coincides with closing, use the final edit. Start no new work after the close decision is final. [Native close and final input](../internal/ui/home_test.go) · [Held edits](../internal/ui/input_test.go) · [Export completion](../internal/ui/files_test.go)

## Recovery

[Recovery storage][ref-document-recovery] · [Recovery tests][ref-app-app-recovery-tests] · [Exit handling][ref-app-app-keeping]

- [x] **REC-01** Keep unsaved playable changes in a separate pattern about five seconds after the first outstanding edit. Further typing cannot postpone it indefinitely. [Clock and restart tests](../internal/app/local_test.go)
- [x] **REC-02** Write while idle, hidden or about to open a blocking dialog. A system quit attempts to keep the latest changes immediately. Invalid text alone needs no recovery update. [Independent timer and system exit](../internal/app/local_test.go) · [Before file dialogs](../internal/ui/home_test.go)
- [x] **REC-03** Saving, undoing back to the saved state or opening another pattern removes the obsolete copy. A successful ordinary Discard into a session leaves only that session. [Clock and restart tests](../internal/app/local_test.go)
- [x] **REC-04** Offer valid work on next launch. Restore it as edited Untitled even when identical to the starter. Update tempo and sounds. Prompt on Quit until safe and retain recoverable work. [Recovery decision](../internal/app/local_test.go) · [Restored window](../internal/ui/home_test.go)
- [x] **REC-05** Declining a crash copy returns to the prior named file or startup state. Closing with the offer unanswered preserves both the offer and the underlying session. [Clock and restart tests](../internal/app/local_test.go)
- [x] **REC-06** A second instance seeing a busy recovery lock warns, writes no competing copy and leaves the next launch to the owner. Check lock release and unavailable storage separately. [Exclusive owner](../internal/storage/recovery_test.go) · [Second window](../internal/app/local_test.go)
- [x] **REC-07** An actual write failure stays visible and retries about once a minute until resolved or no copy is needed. A stale copy on disk must not be promised as current. [Failure and retry](../internal/app/local_test.go) · [Discard warning](../internal/ui/home_test.go)
- [x] **REC-08** Preserve unknown, corrupt and future recovery data under the next unused kept name. Never offer unusable data as a pattern or overwrite an earlier kept file. [Kept copies and fallback](../internal/storage/recovery_test.go)
- [x] **REC-09** If the primary cannot be moved, use the [fallback location](compatibility.md#local-data) when possible. If both are blocked preserve both. Adopt a waiting fallback only on a launch with the primary clear. [Kept copies and fallback](../internal/storage/recovery_test.go)
- [x] **REC-10** Opening the app's recovery copy as a pattern does not make it permanently saved. Save asks for a safe destination and housekeeping cannot destroy an unrelated pattern. [Explicit recovery open](../internal/app/local_test.go) · [Unrelated file protection](../internal/storage/recovery_test.go)
- [x] **REC-11** Refuse Save As over the active recovery file, fallback or lock, including case variants of those names in the same folder. Offer another destination. [Protected destinations](../internal/storage/recovery_test.go) · [Save As retry](../internal/ui/home_test.go)

## Export jobs

[Preparation][ref-document-exports] · [Background work][ref-app-app-exports] · [Close handling][ref-app-app-closing]

- [x] **OUT-01** Offer MIDI, WAV and Export overview. Suggest the pattern stem with `.mid`, `.wav` or `.svg`, falling back to `pattern.mid`, `pattern.wav` or `overview.svg`. Cancel cleanly. [Export dialog](../internal/ui/overview_test.go)
- [x] **OUT-02** MIDI and WAV use the full written cycle through 512 beats inclusive, otherwise 64 beats. Test an unrepresentable cycle and one lengthened by a muted track. [Shared export endpoints](../internal/export/midi_test.go)
- [x] **OUT-03** Refuse MIDI and WAV with no tracks or every track excluded by mute or solo. Give the correct reason. Preserve an existing destination and do not confuse volume zero with mute. [Empty, muted and zero gain](../internal/app/files_test.go)
- [x] **OUT-04** Use the last playable pattern, current selection and mix at request time. Later edits cannot leak into the export. Practice clicks and count-in never appear. [Frozen job and final-frame edits](../internal/ui/files_test.go) · [Practice-free WAV](../internal/export/export_test.go)
- [x] **OUT-05** Write in the background. Show progress, block overlapping exports and keep editing and playback responsive. Report completion, worker loss or error and re-enable available actions. [Worker loss and retry](../internal/ui/files_test.go) · [WAV progress](../internal/export/wav_test.go)
- [x] **OUT-06** A refused or failed export leaves the destination and current playback intact. Replace only on success. A reopened device or sound warning cannot hide the error. [Failed replacement](../internal/app/samples_test.go) · [Output and worker failures](../internal/ui/files_test.go)
- [x] **OUT-07** Normal Quit or window close waits for the job. A failure keeps the app open. Recheck changes made while waiting, including in the completion frame, before closing. [Frozen job and final-frame edits](../internal/ui/files_test.go) · [Practice-free WAV](../internal/export/export_test.go)

## MIDI

[Standard MIDI File][ref-export-midi] · [Export examples][ref-document-exports-tests]

- [x] **MIDI-01** Write format 1 with a conductor track, rounded tempo in microseconds per quarter note and a 4/4 signature independent of practice settings. [Decoded MIDI events](../internal/export/midi_test.go) · [Custom notes](../internal/export/export_test.go)
- [x] **MIDI-02** Keep heard tracks in document order with descriptive names, including mixed-instrument techniques. Exclude muted and non-soloed rows under Solo. Use percussion channel 10. [Decoded MIDI events](../internal/export/midi_test.go) · [Custom notes](../internal/export/export_test.go)
- [x] **MIDI-03** Use each selected sound's note, including custom notes and WAV-backed techniques. Ghost, normal and accent produce velocities 30, 80 and 120. Rests send no note. [Decoded MIDI events](../internal/export/midi_test.go) · [Custom notes](../internal/export/export_test.go)
- [x] **MIDI-04** Keep exact tuplet and own-tempo timing when possible. Check the [resolution and rounding rule](compatibility.md#exports) at the 96-tick minimum, 15-bit limit and 30,240-tick fallback. [Resolution, collision and file limits](../internal/export/midi_test.go) · [One track at a time](../internal/export/midi.go)
- [x] **MIDI-05** Put note-offs before note-ons at equal ticks. Clip duration to the next hit or end. Keep the first same-track hit per rounded tick, the final in-span hit and a common end for every track. [Resolution, collision and file limits](../internal/export/midi_test.go) · [One track at a time](../internal/export/midi.go)
- [x] **MIDI-06** Bound work to one track's notes at a time. Reject more than one million strokes, excessive delta times or write errors without emitting a partial destination. [Resolution, collision and file limits](../internal/export/midi_test.go) · [One track at a time](../internal/export/midi.go)

## WAV output

[WAV writer][ref-export-wav] · [Live equivalence][ref-document-exports-tests] · [Application tests][ref-app-app-export-tests]

- [x] **WAV-01** Stream 48 kHz mono signed 16-bit PCM in bounded chunks. Verify headers, rounded samples, silence on rests and the frame count at several tempos. [PCM and timing](../internal/export/wav_test.go) · [Independent reference](../internal/export/export_test.go)
- [x] **WAV-02** Compare one live cycle and an export from a common start. Check the first hit, every strength, custom samples, repeated attacks, closed hats, gain, EQ and limiting. [Two live mixes versus exported PCM](../internal/app/files_test.go)
- [x] **WAV-03** Keep a stroke strictly before the endpoint even if it rounds to the first tail frame. Reject a stroke exactly at the endpoint. Test a pedal and multiple steps rounding to that frame. [Pedal at the first tail frame](../internal/export/wav_test.go) · [Exact cut-off](../internal/audio/mixer_test.go)
- [x] **WAV-04** Append the longest heard sound length clamped to 1–10 seconds. Report the ring-out duration. Muted or excluded tracks contribute neither missing-file errors nor extra tail. [Tail limits](../internal/export/wav_test.go) · [Reported duration](../internal/app/files_test.go) · [Excluded WAVs](../internal/app/samples_test.go)
- [x] **WAV-05** Refuse a missing or bad audible WAV even if a cached sound remains available for playback. Stop at the first required failure. Do not synthesise a substitute for export. [Audible files and prior playback](../internal/app/samples_test.go)
- [x] **WAV-06** Reject invalid rates and spans exceeding 30 minutes at the writer boundary. Exercise a failing writer and demonstrate bounded extra memory on a long render. [Boundary and streaming tests](../internal/export/wav_test.go) · [30-minute measurement](parity-checks.md#streaming-wav)

## SVG

[SVG tests][ref-export-overview-svg-tests] · [Shared layout][ref-export-overview-layout-tests]

- [x] **SVG-01** Export a static, light overview of the entire eligible cycle, with room for its title, tempo and realignment subtitle. Match the reference 1000-unit page width. [SVG structure and title](../internal/export/svg_test.go) · [Export naming](../internal/ui/overview_test.go)
- [x] **SVG-02** Title the picture with the open pattern's filename stem or Untitled, even if the SVG is named differently. Preserve Unicode, escape external text and provide an accessible title, description and applicable legend. [SVG structure and title](../internal/export/svg_test.go) · [Export naming](../internal/ui/overview_test.go)
- [x] **SVG-03** Compare lane order, instrument and technique labels, colours, beat numbers, dimmed tracks and rings, attacks, wrapped continuations and cycle boundary against the screen layout. [Drawn lanes and markings](../internal/export/svg_test.go) · [Shared geometry](../internal/analysis/layout_test.go)
- [x] **SVG-04** Only participants get meeting rings, conflict diamonds and looser-hat slashes. Rests between attacks may be spanned by the band. Hide irrelevant legend entries. [Drawn lanes and markings](../internal/export/svg_test.go) · [Shared geometry](../internal/analysis/layout_test.go)
- [x] **SVG-05** A folded panel can still export a valid score. For unavailable layouts explain why and preserve the destination. Losing SVG eligibility cannot redirect a pending MIDI or WAV action. [Folded and unavailable export](../internal/ui/overview_test.go) · [No partial output](../internal/export/svg_test.go)

## Sound Lab

[Lab][ref-app-examples-sound-lab-main] · [Audition][ref-app-examples-sound-lab-audition] · [Window tests][ref-app-examples-sound-lab-window-tests] · [Saving][ref-app-examples-sound-lab-work]

Sound Lab is a separate contributor tool. Exercise its writes against a disposable
copy of **Syzygo** assets. Keep the original kit and personal library untouched.

- [x] **LAB-01** Start from a kit preset. Open an existing kit instrument, supplied instrument or draft. Reuse the main editor's sound controls, focus rules and preset browser. [Sound Lab window](../internal/ui/lab_test.go) · [Draft tests](../internal/lab/session_test.go)
- [x] **LAB-02** Park multiple drafts within the session. Switching away during a drag retains the value. Reopen the chosen draft on its selected sound with its own pending edits. [Sound Lab window](../internal/ui/lab_test.go) · [Draft tests](../internal/lab/session_test.go)
- [x] **LAB-03** Listen plays an accent. Alone plays `X.x.x.g.X.xgx.g.` through the three strengths. Play, Stop and Space retain their normal keyboard behaviour. [Alone and strengths](../internal/lab/session_test.go) · [Accent and transport](../internal/lab/playback_test.go) · [Space](../internal/ui/lab_test.go)
- [x] **LAB-04** In the groove uses the starter backing with the auditioned part substituted. Avoid doubling the instrument or requiring a third hand. Exercise both pedal and stick comparisons. [Every pair of kit sounds](../internal/lab/session_test.go)
- [x] **LAB-05** Switch between This instrument and a kit sound on the same part with the same backing. The heard sample, technique, hat closure and note come from the selected slot. Keep backing tails ringing. [Technique and note](../internal/lab/session_test.go) · [Backing tails](../internal/lab/playback_test.go)
- [x] **LAB-06** Reuse the two recent comparison sounds when switching back. Release older comparisons. A MIDI-only edit leaves the current comparison and sound alone. [Two recent designs](../internal/app/comparison_test.go) · [Unchanged audio](../internal/lab/playback_test.go)
- [x] **LAB-07** A delayed Listen, Save or Discard cannot follow a change of side, preset, draft or selection. Disable sound controls on device loss and preserve editing. [Stale actions](../internal/lab/session_test.go) · [Device loss and Discard](../internal/ui/lab_test.go) · [Pending Listen](../internal/lab/playback_test.go)
- [x] **LAB-08** Existing kit slots keep their labels, order and techniques. Load knobs changes the design only. A new kit slot must have a valid matching technique. [Protected controls](../internal/ui/lab_test.go) · [Kit slot checks](../internal/lab/saving_test.go)
- [x] **LAB-09** Save one instrument to the kit. Reject duplicate designs or ambiguous labels, incompatible techniques, note overrides and personal files. Preserve other instruments. [Kit rules](../internal/instrument/catalogue_test.go) · [Isolated writes](../internal/storage/catalogue_test.go) · [Checked draft](../internal/lab/saving_test.go)
- [x] **LAB-10** Save to the app adds a supplied editable instrument. Support explicit replace, a numbered new name and removal. Exclude personal WAVs and keep existing patterns independent. [Save, replace and remove](../internal/ui/lab_test.go) · [Independent copies](../internal/lab/saving_test.go) · [Supplied list](../internal/storage/catalogue_test.go)
- [x] **LAB-11** Copy code puts a reusable representation of the selected design and all knob values on the clipboard, including for non-kit uses such as a metronome click. [Clipboard](../internal/ui/lab_test.go) · [Parsed Go expressions](../internal/lab/session_test.go)
- [x] **LAB-12** Validate shipped sounds at all six rates off the window thread. Reuse successful unchanged checks, recheck changed or failed designs and validate the final written values. [Six-rate checks and reuse](../internal/lab/saving_test.go) · [Final values](../internal/storage/catalogue_test.go)
- [x] **LAB-13** Detect a competing writer, including while a draft is parked. Preserve compatible concurrent additions in their released order, follow the local selection and surface genuine conflicts. [Parked drafts and conflicting writers](../internal/lab/saving_test.go) · [Concurrent file writes](../internal/storage/catalogue_test.go)
- [x] **LAB-14** Keep Stop available while checking and saving. Show progress and errors. A failed or lost worker keeps the editor open with its changes available for retry. [Stop, edit, retry and close](../internal/ui/lab_test.go) · [Worker failures](../internal/lab/saving_test.go) · [Native window](parity-checks.md#sound-lab)
- [x] **LAB-15** Wait for an outstanding write on close. Include final digits, held edits and parked drafts in the loss warning. Allow Keep editing or Discard and close. Avoid prompting after clean saves. [Stop, edit, retry and close](../internal/ui/lab_test.go) · [Worker failures](../internal/lab/saving_test.go) · [Native window](parity-checks.md#sound-lab)

## Performance

[Render benchmark][ref-player-player] · [Redraw tests][ref-app-app-redraw-tests] · [Hardware tests][ref-app-app-hardware-tests] · [Output smoke test][ref-app-examples-smoke]

Use the [measurement protocol](../TESTING.md#performance-and-device-tests).
Identify physical devices and simulators separately.

- [x] **PERF-01** A settled idle window needs no continuous redraw. While playing, wake around visible changes and fresh buffer reports. Bound repaint frequency and honour pending timers. [Idle and playback timers](../internal/ui/view_test.go) · [Redraw counts](parity-checks.md#playback-redraws) · [Wake on failure](../internal/device/monitor_test.go)
- [x] **PERF-02** No new render allocations, blocking, locks, logging, file work or resource disposal on the callback. Exercise swaps, previews, maximum voices and large buffers. [Mixer allocations](../internal/audio/mixer_test.go) · [Full voice pool](../internal/audio/hats_test.go) · [Device buffers](../internal/player/output_test.go)
- [x] **PERF-03** Reproduce the 16-track reference workload at 48 kHz. Warm 200 buffers and time 2,000. On a quiet machine keep the median below one quarter of the 256-frame deadline. [Three measured runs](parity-checks.md#mixer-timing) · [Workload](../internal/audio/mixer_test.go)
- [x] **PERF-04** Measure worst case, p99, underruns, CPU and retained memory against the reference during background work and repeated edits. Investigate missed deadlines and unbounded growth. [Measurements and investigation](parity-checks.md#playback-under-load) · [ALSA underruns](parity-checks.md#underruns-at-a-virtual-output) · [Repeatable workload](../internal/player/pressure_test.go)
- [x] **PERF-05** Verify real playback and advancing position with the three-limb smoke pattern. Check measured output latency on a real wired or built-in Mac output against the 20 ms reference limit.
  - [Build 161 on M4 Pro built-in speakers at 48 kHz](parity-checks.md#build-161-on-a-macbook-pro) reached beat 53. Both three-second checks matched 144,000 frames with a maximum reported delay of 11.6875 ms. [Hosted timing](parity-checks.md#device-negotiation) is recorded separately.
- [x] **PERF-06** Verify sample reuse, cheap unchanged frames, bounded repeated work after queue refusal and streamed long exports. Measure delivery correctness alongside cost. [Costs and delivery](parity-checks.md#window-delivery-cost) · [Control labels](parity-checks.md#control-labels) · [Sample reuse](../internal/app/output_test.go) · [Thirty-minute export](parity-checks.md#streaming-wav)
- [x] **PERF-07** Listen to original and rewritten kit sounds singly and in the groove at several tempos. Record device, rate, any audible differences and the results of repeated strokes and chokes.
  - The maintainer accepted the [Mac listening results](parity-checks.md#build-161-on-a-macbook-pro). The review covered 56 pairs, including repeated strokes and pedal closures. All 114 [export pairs](parity-checks.md#kit-and-groove-comparison) and [two live cycles at six rates](parity-checks.md#live-loops-across-six-rates) match.
- [x] **PERF-08** After the first calculation, [check for changes and read the same conflict][ref-app-app-ui-tests] without new allocations. Include the step labels, suggestion and overview summary. [Cached conflict reads](../internal/app/session_test.go)

## Distribution

[Release process][ref-readme-md-releasing] · [Universal build][ref-scripts-build-macos-universal-sh] · [Release workflow][ref-github-workflows-release-yml]

Match the release outcome with suitable Go tooling. The original Rust commands
are reference material only.

- [x] **DIST-01** Document a clean source build, local launch, tests and a versioned downloadable macOS installation with clear troubleshooting for launch warnings and unavailable audio. [Clean build](../README.md#run-from-source) · [Download and troubleshooting](macos.md)
- [x] **DIST-02** Package a universal macOS app with icon, distinct identity, correct version, Apple silicon and Intel slices, required resources and a verified signature. Check for build-machine paths and unintended libraries. [Build and archive checks](parity-checks.md#universal-mac-trial) · [Reproduce locally](macos.md#make-a-trial-from-source)
- [ ] **DIST-03** Exercise portable checks in CI. Verify native menus, work area, file dialogs, keyboard, VoiceOver and sound on a Mac. Label untested hardware explicitly.
  - [Both Mac windows](parity-checks.md#sound-lab), [sheets and menus](parity-checks.md#menu-actions-and-file-sheets) and [the installed application](parity-checks.md#installed-editor) ran in CI. [Build 161](parity-checks.md#build-161-on-a-macbook-pro) confirmed file handling and physical playback. Recheck VoiceOver and the notice after cancelling a renamed export.
- [x] **DIST-04** Provide a non-publishing trial build. Check version against tag and verify bundled dependencies and the final ZIP. Keep release publication separate from routine testing. [Build and archive checks](parity-checks.md#universal-mac-trial) · [Reproduce locally](macos.md#make-a-trial-from-source)
- [x] **DIST-05** Install the actual archive in a clean environment. Check provenance, checksum, version, launch, editing, export, resume and playback. Report which architectures were run. [Installed editor on both architectures](parity-checks.md#installed-editor) · [Isolated session](../cmd/syzygo/check_test.go)

## Scope of the redesign

[Go and Gio](decisions/0001-go-and-gio.md) and the [interface concept](images/syzygo-concept.png)
set the design direction. Keep the tasks above about behaviour. A different
layout, additional zoom controls or a different implementation of the editor
does not by itself establish or invalidate parity. Track Linux desktop
support, migration tooling and other additions separately from the macOS
comparison. Record any deliberate divergence with its affected IDs, rationale
and evidence in the [decision log](decisions/README.md).

[ref-app-app-closing]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/closing.rs
[ref-app-app-document-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/document_tests.rs
[ref-app-app-edit-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/edit_tests.rs
[ref-app-app-export-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/export_tests.rs
[ref-app-app-exports]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/exports.rs
[ref-app-app-hardware-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/hardware_tests.rs
[ref-app-app-hearing-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/hearing_tests.rs
[ref-app-app-input-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/input_tests.rs
[ref-app-app-keeping]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/keeping.rs
[ref-app-app-keyboard-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/keyboard_tests.rs
[ref-app-app-maker-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/maker_tests.rs
[ref-app-app-metronome-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/metronome_tests.rs
[ref-app-app-notice-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/notice_tests.rs
[ref-app-app-playback-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/playback_tests.rs
[ref-app-app-recovery-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/recovery_tests.rs
[ref-app-app-redraw-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/redraw_tests.rs
[ref-app-app-reorder-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/reorder_tests.rs
[ref-app-app-ui-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/ui_tests.rs
[ref-app-app-window-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/window_tests.rs
[ref-app-audio-link]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/audio_link.rs
[ref-app-examples-smoke]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/examples/smoke.rs
[ref-app-examples-sound-lab-audition]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/examples/sound_lab/audition.rs
[ref-app-examples-sound-lab-main]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/examples/sound_lab/main.rs
[ref-app-examples-sound-lab-window-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/examples/sound_lab/window_tests.rs
[ref-app-examples-sound-lab-work]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/examples/sound_lab/work.rs
[ref-app-focus]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/focus.rs
[ref-app-main]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/main.rs
[ref-app-maker]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/maker.rs
[ref-app-maker-footer]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/maker_footer.rs
[ref-app-native-menu]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/native_menu.rs
[ref-app-notice]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/notice.rs
[ref-app-transport]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/transport.rs
[ref-app-ui-overview]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/ui/overview.rs
[ref-app-ui-pickers]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/ui/pickers.rs
[ref-audio-decode]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/decode.rs
[ref-audio-mixer]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/mixer.rs
[ref-audio-sequencer-hat-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/sequencer/hat_tests.rs
[ref-audio-sequencer-metronome-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/sequencer/metronome_tests.rs
[ref-audio-sequencer-swap-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/sequencer/swap_tests.rs
[ref-audio-sequencer-timing-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/sequencer/timing_tests.rs
[ref-audio-sequencer-voice-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/sequencer/voice_tests.rs
[ref-audio-synth-design]: https://github.com/EfeKiziltas/syzygy/tree/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/synth/design
[ref-audio-synth-flaw]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/synth/flaw.rs
[ref-audio-synth-strike]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/synth/strike.rs
[ref-document-exports]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/exports.rs
[ref-document-exports-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/exports/tests.rs
[ref-document-files]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/files.rs
[ref-document-history]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/history.rs
[ref-document-instrument-kit]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/instrument/kit.rs
[ref-document-instrument-shelf]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/instrument/shelf.rs
[ref-document-instrument-sounds]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/instrument/sounds.rs
[ref-document-metronome]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/metronome.rs
[ref-document-model]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/model.rs
[ref-document-model-model-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/model/model_tests.rs
[ref-document-model-overview-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/model/overview_tests.rs
[ref-document-model-position]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/model/position.rs
[ref-document-recovery]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/recovery.rs
[ref-document-save-point]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/save_point.rs
[ref-document-sound-library]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/sound_library.rs
[ref-document-storage]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/storage.rs
[ref-document-storage-session]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/storage/session.rs
[ref-engine-articulation]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/engine/src/articulation.rs
[ref-engine-coordination]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/engine/src/coordination.rs
[ref-engine-overview]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/engine/src/overview.rs
[ref-engine-pattern]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/engine/src/pattern.rs
[ref-engine-step]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/engine/src/step.rs
[ref-engine-track]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/engine/src/track.rs
[ref-export-midi]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/export/src/midi.rs
[ref-export-overview-layout-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/export/src/overview/layout_tests.rs
[ref-export-overview-svg-tests]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/export/src/overview/svg_tests.rs
[ref-export-wav]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/export/src/wav.rs
[ref-github-workflows-release-yml]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/.github/workflows/release.yml
[ref-baseline]: https://github.com/EfeKiziltas/syzygy/tree/60c975aa748ef3ec9b026d32175b480e99b1a53b
[ref-player-device]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/player/src/device.rs
[ref-player-player]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/player/src/player.rs
[ref-readme-md-releasing]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/README.md#releasing
[ref-scripts-build-macos-universal-sh]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/scripts/build-macos-universal.sh
