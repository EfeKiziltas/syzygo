# Syzygy compatibility

This is the target for Syzygo. Track implementation evidence in the
[parity checklist](parity.md). An internal rewrite or a different layout
is welcome where it preserves what the drummer can do, hear and reopen.

## Reference

Use [Syzygy v2.1.0](https://github.com/EfeKiziltas/syzygy/tree/60c975aa748ef3ec9b026d32175b480e99b1a53b)
at commit `60c975aa748ef3ec9b026d32175b480e99b1a53b`. Check the revision of any
local copy before comparing behaviour. This target stays fixed as `main` moves.
Check the [user guide][guide], [contributor guide][contrib], [scenarios][scenarios]
and named tests. If they disagree, capture an example and record the discrepancy
before changing the expected outcome.

[Starter](#starter-groove) · [Timing](#musical-time) · [Kit](#kit-and-techniques) ·
[Instruments](#editable-instruments) · [Files](#pattern-files) ·
[Local data](#local-data) · [Samples](#sample-files) · [Exports](#exports)

## Starter groove

First launch starts stopped, with a clean untitled document at 100 BPM.
All tracks follow the master at 1/16, with flat EQ, no mute or solo. The
master is at 100%. The metronome is off.

| Track | Preset and slot | Cell | Volume | Automatic assignment |
| --- | --- | --- | --- | --- |
| Ride | Bow · Bright, 0 | `X.x.x..` | 80% | Either hand |
| Hi-hat | Pedal · Chick, 9 | `X...` | 100% | Left foot |
| Snare | Centre · Crack, 0 | `....X...` | 100% | Either hand |
| Kick | Deep, 0 | `X..` | 100% | Right foot |

The least common multiple of 7, 4, 8 and 3 is 168 sixteenths. That is
**42 beats**, **10½ bars** in 4/4 and **25.2 seconds** at 100 BPM before
ring-out. The [overview tests][starter] expect **52 limb meetings and no
conflicts**. Select hi-hat slot 2 (Bow · Open). The 52 meetings remain and
tracks 1, 2 and 3 now need a third hand at nine instants. The zero-based
beat offsets are 1, 7, 11, 15, 21, 25, 29, 35 and 39. The first is shown
as Beat 2. The overview suggests “Choose the sound Pedal · Chick on track 2.”
Selecting it clears all nine conflicts.

## Musical time

| Concept | Meaning |
| --- | --- |
| Beat and tempo | One quarter note. Master and independent tempos are integer 20–400 BPM |
| Steps | `.` rest, `g` ghost, `x` stroke, `X` accent. Every slot consumes time |
| Cell | 1–32 steps. A draft can hold up to 256 characters and a separate last valid cell |
| Duration | Quarter, eighth, eighth triplet and sixteenth occupy 1, 1/2, 1/3 and 1/4 beat |
| Tuplet | N steps over M beats means M/N beats per step. Both integers 1–32, initially 5 over 4 |
| Independent clock | Scale by master BPM divided by track BPM in master beats. Running phase belongs to the track |
| Cycle | Earliest positive simultaneous return to step one. Use exact fractions and checked arithmetic |
| Events | Include the start of a requested interval and exclude the end. Round each exact time independently to its nearest audio frame, halves up |
| Overview | Needs tracks, no independent tempo, at most 20,000 steps across lanes and at most 2,000 beats. Explain unavailable or unrepresentable cycles before expansion |

The tuplet sets the spacing. The cell sets the repeat length. With five steps
over four beats, a four-step cell repeats after 3⅕ beats. Adding a fifth step
makes it repeat after four beats without changing the spacing.

Use the singular for one beat or bar and for a fraction of one.
One eighth note at 4/4 lasts ½ beat or ⅛ bar.
The realignment readout and export length can still use a calculable cycle when
the overview is unavailable. A live tempo change can invalidate the original
alignment of independent clocks until the next Play. Muting does not shorten
the cycle or erase written strokes.

Turning on Own BPM copies the master position, including a stroke due
on the current frame. When you [rejoin the master](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/sequencer.rs),
start with the first stroke at or after its exact position. Even at equal
BPM, a stroke on the old clock can fall just before this point and round
onto the same frame. Leave that stroke behind.

During a [count-in](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/sequencer.rs),
place the accents by counting backwards from the first beat of the groove.
The [display](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/model/wording.rs)
counts forward from one in each bar of the count-in. From the first
stroke, number the beats continuously from one. Changing the bar length
can move the accents. Keep the original number of beats until the next
Play. Switching the metronome off starts the tracks immediately. Use the
[output delay](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/model/position.rs)
to keep the last click visible whilst the first hit is still queued.

[Stop](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/sequencer.rs)
cancels the count, future strokes and unheard previews. Let a hit that
has started ring out through its strip and the master. Removing or
replacing its sound still gives it a three-millisecond fade, even if Stop
comes partway through. Play starts the clocks and the attack sequence
afresh. Earlier hits can still be heard under the new downbeat.

During playback, [Listen](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/sequencer/voice.rs)
adds an accent even when a written stroke lands on the same drum at
the same instant. Only the written stroke advances the choice of attack.
The tightest sounding hi-hat wins across both sets of hits. When all
64 voices are busy, a preview can give up its slot before it sounds.
Protect every written stroke through its first sample. Pressing Play
still cancels an unheard automatic preview from an edit.

Taking a track's [volume to zero](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/sequencer.rs)
cancels its unheard Listen accent, even if the fader comes back up
before the next buffer. This leaves requests for other tracks intact.
The master fader acts on the combined signal.

For a live [volume change](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/strip.rs),
move at a constant rate from the current level. A full-scale change takes
about 5 ms, a quarter-scale change about 1.25 ms. A second edit can turn the
ramp around before it reaches its target. The first plan sets levels
immediately. Later fader and EQ changes continue in silence, even before
the first Play. Apply EQ before volume on each
track and the master. Only the final output passes through the
[limiter](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/limiter.rs).
Through ±0.9 it leaves samples unchanged. Above that the curve approaches
full scale, with a single rounding of the final multiply and add.

## Kit and techniques

Preserve the [36 presets][kit] in their original zero-based slots, including
their designs. The [27 techniques][techniques] determine default note, limb
and hi-hat action. The table reads left to right from slot 0. Keep the two
orders together. Add presets at the end of a list.

| Stable kit ID | Ordered names | Corresponding GM notes |
| --- | --- | --- |
| `kick` | Deep, Punchy, Tight | 36, 36, 36 |
| `snare` | Crack, Fat, Rim, Rimshot, Edge, Cross-stick | 38, 38, 38, 38, 38, 37 |
| `hi_hat` | Closed, Half-open, Open, Edge closed, Edge half-open, Edge open, Bell closed, Bell half-open, Bell open, Chick, Splash | 42, 46, 46, 42, 46, 46, 42, 46, 46, 44, 46 |
| `ride` | Bright, Dark, Wash, Clear, Low, Ping, Crash | 51, 51, 51, 53, 53, 53, 51 |
| `cowbell` | Medium, Low, High | 56, 56, 56 |
| `tom` | Low, Mid, High, Low edge, Mid edge, High edge | 45, 47, 50, 45, 47, 50 |

Use the released technique IDs. An instrument and a technique can share an
identifier in distinct fields. For example, the old instrument `ride_bell`
maps slots 0–2 to `ride` slots 3–5. The modern technique `ride_bell` remains
the playing area and has note 53.

- Assign a free hand anew at each instant for flexible strokes. Default kick
  to RF and pedal or splash to LF. Allow either foot for pedal techniques,
  either hand for stick techniques and any limb for Other. Keep compatible
  explicit assignments when the sound changes.
- Count each instant played by at least two distinct limbs once. Flag each
  double-booked fixed limb and any extra demand on the remaining hands.
  Include exactly the implicated strokes. Check every written track even if
  muted. No judgement is made about travel time between strokes.
- All hats share a pair. For simultaneous audible strikes the priority is
  closed (including Chick), splash, half-open, open. Equal openings may sound
  together. Splash makes closing contact then rings open. A tighter strike
  shortens a looser wash. Show coincident written strokes and mark the looser
  ones. MIDI keeps both notes when both tracks are audible.

### Limb advice

For the selected conflict, try the [available choices][advice] in track order.
For a double booking, try Either hand for a fixed hand or the opposite foot
for a fixed foot. For too many hands, try the first sound on that instrument
that defaults to the right foot, then the first that defaults to the left.
Use the actual menu label, including on made instruments.

Check each proposed change over **the whole written cycle** with the
[same rules that detect conflicts][coordination]. Offer the first choice
that clears the selected conflict and creates none. A different set of tracks
in conflict at the same beat counts as a new conflict. An unrelated existing
conflict may remain. If no choice works, say “Move a hit to another step.”
Reconsider advice when an unselected pedal sound changes name or technique.

## Editable instruments

A [made instrument][instrument-file] has `name`, `colour`, `midi_key` and
1–16 uniquely named `sounds`. Trim names, require visible single-line
text and limit to 14 Unicode scalar values. The six colour IDs are `sand`,
`indigo`, `forest`, `crimson`, `silver` and `brown`. The first sound supplies
the base note. Other notes may override it. The GM percussion range is 35–81.

Each sound has a name, kind and optional knobs, file, articulation, MIDI
override and `use_preset_name` flag. Preserve manual names across preset
changes. A missing knob takes its minimum. Validate kind, keys, numeric ranges
and technique. All three kinds include `body` and `level` in the range 0–1.
Write the released keys. Omit unused Body for legacy readers.

| Kind | `seconds` | `pitch_hz` | Other controls, each 0–1 |
| --- | --- | --- | --- |
| `drum` | 0.05–3 | 25–600 | `drop`, `overtones`, `click`, `wires`, `brightness`, `punch` |
| `bell` | 0.05–4 | 100–3000 | `clank`, `overtones`, `stick`, `brightness` |
| `cymbal` | 0.05–6 | — | `stick`, `brightness`, `ping`, `wash`, `ring` |

## Pattern files

Read [versioned UTF-8 JSON][storage] with an optional leading byte order mark.
Write readable JSON with a final newline. Probe the version before decoding
new fields. Reject unknown versions, malformed structure, unknown fields
where the reference rejects them, invalid values and unavailable variants.
Identify the affected track starting at 1. Validate outgoing data against
the same limits before replacing a file.

| Field | Contract |
| --- | --- |
| Root | `version`, `bpm` and ordered `tracks` (0–16). Optional master `volume` and `eq` |
| Track | `instrument`, playable `cell`, `step` plus the optional fields below |
| `step` | `quarter`, `eighth`, `eighth_triplet`, `sixteenth` or `tuplet` with integer `strokes` and `beats` |
| `own_bpm` | Absent or null follows the master. An explicit value remains independent even at the same BPM |
| `sound` | Zero-based `builtin` slot (default 0), `file` for a slot-0 WAV or `file_at` with `variant` and `file` for another slot |
| `limb` | Omit for automatic. Otherwise a compatible `RH`, `LH`, `RF` or `LF` |
| `volume` and `eq` | Master and tracks each default to 100% and flat. Whole percent 0–100 and whole dB −12 to +12 for `low`, `mid` and `high`. Missing bands default to 0 |
| `muted` and `solo` | Default false. Write only true flags |
| `instrument_copy` | Local label for a made instrument, permitted from version 4. See below |

### Writer version selection

Use the **oldest version that preserves the document**. Evaluate these rows
from top to bottom. This describes the writer. Compare input acceptance with
the actual reader before rejecting an older file based on writer policy.

| Version | First matching condition |
| --- | --- |
| 4 | Independent copies of identical made instruments require different labels |
| 3 | Explicit limb, WAV replacing a nonzero slot, or a made sound using Body, a named technique, a preset-following name or a different MIDI note from the base |
| 1 | Every row uses kick, snare, hi-hat or ride, each in slots 0–2, with none of the above |
| 2 | Other supported patterns, including cowbell, tom, later kit slots or simple made instruments |

A kit sound stores its index. Its internal use of Body alone never requires a
newer version. A preset's slot, technique ID and released knob keys are durable
identifiers. The separate instrument list has its own version selection.

## Instrument sharing

The file embeds each made instrument's settings. Equal **as-written**
definitions with the same copy label, including an absent label, share edits.
The original has no label. Independent twins need distinct local labels. A
label alone cannot link unequal definitions. Reject a label on a kit row
or a pre-v4 file.

Resolve relationships before path normalisation can collapse distinct WAV
references. After moving a pattern, two former paths may denote the same file.
Re-saving that pattern must preserve which tracks receive the next knob edit.
Keep row and sound runtime identities out of JSON.

## File safety

- Limit patterns, local sessions, recovery patterns, kit and instrument lists
  to 1 MiB per file. Settings allow 64 KiB. Read regular files with a bound,
  including if they grow during the read. Reject oversized writes before
  replacing a prior copy.
- For track and made-sound WAVs inside the real pattern folder, write a
  non-empty relative path with `/` separators. Keep other paths absolute.
  Resolve relative paths once. Reject traversal with `..` and unrepresentable
  text paths. The user instrument list permits only absolute WAV paths.
- Ordinary pattern load, comparison and save follow an existing symbolic link
  and use the target's folder. Keep the link. Refuse saving through a dangling
  link. Local session files have their own stricter rule.
- Ordinary Save compares the current on-disk meaning with the last known
  file, including sharing. Ignore whitespace-only changes. Protect a changed,
  invalid, unreadable or newer file. A missing ordinary destination can be
  recreated. Save As is the explicit replacement path.
- For Save As and export, apply a replacement decision only to the
  selected name and file version. If the file changes while the question
  is open or the export is running, preserve the change and let the
  drummer try again.
- Show filenames on one line. Replace control and direction-control characters
  for display only. Preserve the actual path and existing file permissions.
  Never replace a read-only destination. Protect the primary recovery path,
  fallback and lock from Save As, including case variants in the same folder.
- Write a temporary sibling, flush, request sync, then replace atomically.
  Report a timeout or a reported write failure and leave the destination
  intact. Match [the reference error handling][files] for unsupported sync.
  Clean up normal failures. Forced termination can leave a temporary file.
  A completed replacement is no guarantee against every power failure.
- If a new name is taken during an export, preserve the arriving file.
  Try an exclusive rename first, then a hard link if exclusive rename
  is unavailable. If the volume supports neither, report the failure
  and leave the destination alone.
- If the destination folder moves during export, clean up the temporary
  file in the original folder. Ask the drummer to choose the folder again
  even if a different folder has taken its place.

## Local data

These formats support explicit compatibility testing. See the
[coexistence proposal](decisions/0003-coexistence.md) before choosing paths.
A test must never write the real Syzygy data directory.

| File | Version and contents | Failure behaviour |
| --- | --- | --- |
| [settings.json][settings] | v1, `metronome` object. Defaults below | A broken or newer file stays intact. Warn and suspend saving for that run |
| [instruments.json][shelf] | v1, or v2 when a made sound uses the newer features in the pattern v3 rule. `instruments` contains full definitions, unique trimmed names and absolute WAV paths | Lock, reread and compare before changing. Preserve concurrent changes, refuse stale replacement or deletion |
| [last-session.json][session] | `session_version` 1, nested versioned `pattern`, optional `file` and `drafts` pairs of zero-based track index and unfinished text | Revalidate before replacement. Reject symbolic links, unrelated, oversized or newer data. Warn and preserve it |
| [recovery.json][recovery] | Ordinary versioned pattern with only playable changes | Preserve unreadable copies, offer recoverable work and keep a separate fallback if needed |

**Practice settings.** Persist `on` (false), `sound` (`click`, `wood_block` or
`beep`, initially `click`), `volume` (80), `beats_per_bar` (1–16, initially
4), `count_in` (`off`, `one_bar` or `two_bars`, initially `one_bar`) and
`while_playing` (true, including when missing). Undo, patterns, sessions and
exports leave these personal preferences alone.

**Resume.** Only a clean session with an absolute destination and no drafts
reopens that file. Prefer its latest on-disk contents. On failure, restore
the saved snapshot as Untitled and explain why. Discard on quit normally keeps
the full draft as Untitled with the edited indicator. Open asks before
replacing it. Quit asks again only after another edit. Restoring a crash copy
opens an edited Untitled document and Quit asks before closing.

**Recovery.** Aim to keep playable edits within five seconds of the first
outstanding change. Retry failed writes after one minute. Protect ownership
with `recovery.lock`. A second instance warns and leaves the first instance's
recovery and next launch alone. Keep unreadable copies as `recovery-kept.json`,
then `recovery-kept-2.json` and so on without overwriting one. If blocked,
preserve the original and try `recovery-session.json`. Adopt that fallback on
a later launch when the primary location is clear. If both are blocked,
tell the drummer which edits are at risk before Discard.

## Sample files

- [Decode][decoder] uncompressed 8/16/24/32-bit integer PCM or 32-bit float
  WAV. Skip unrelated chunks and tolerate odd padding, extended format blocks
  and a partial trailing sample after complete frames. Recover available
  samples from an unfinished recording with zero RIFF and data lengths.
  Reject zero channels, invalid rates, source rates over 768 kHz, empty data,
  unsupported formats, premature end of declared audio and files over 50 MiB.
  Average channels, resample linearly and apply gain 0.5. Keep up to ten
  seconds and fade the last 50 ms when cutting a longer recording. Strength
  changes WAV gain only.
- [Cache][cache] decoded files by path and output rate. Remember failures.
  Recheck on change, explicit reselection and Play after failure. Opening and
  WAV export revalidate successful files. Re-read files loaded within three
  seconds of modification at those checks, even with matching metadata.
  Reuse identical content without interrupting ringing voices.
- An absent source can use the design as a live fallback with a warning.
  A previously loaded sample can continue playing after a failed refresh.
  WAV export requires the current source for each heard track. A muted or
  excluded track needs no file and adds no tail.

## Exports

MIDI and WAV cover one full cycle of **all** written tracks when representable
and at most 512 beats, otherwise 64 beats. Mute and solo determine which tracks
are heard. Zero volume and rests do not themselves count as muting. Refuse an
empty arrangement or one with no heard tracks. Practice clicks and count-in
stay out. Use an independent snapshot and the same safe replacement policy
as Save.

| Format | Required result |
| --- | --- |
| [MIDI][midi] | Standard MIDI File format 1. Tempo and 4/4 conductor track, then named heard tracks in order on channel 10. GM note per selected sound. Velocity 30/80/120 for ghost/stroke/accent |
| [WAV][wav] | 48 kHz mono signed 16-bit PCM. Stream through the live mixer including EQ, variation, hat closures and limiter. Append the longest heard sound length clamped to 1–10 seconds. Report that tail |
| [SVG][svg] | Light static overview at a nominal width of 1000. Use the open pattern's filename without the last extension, or Untitled. Include an accessible description, track colours, dimming, labels, beat boundaries, meetings, conflicts and hat marks. Escape user text |

For MIDI, take the least common multiple of the heard step denominators and
scale to the smallest multiple of it at least 96 ticks per beat. If it cannot
fit within 32,767, use 30,240 and round to nearest tick, halves up. Keep the
first hit per track per rounded tick, moving a last hit at the end back one
tick. Take the shorter of one step and 1/8 beat for the note duration. Round
to at least one tick and clip at the next hit or end. Put note-off before
note-on at the same tick. End all
tracks at the same tick. Refuse over 1,000,000 strokes or excessive tick spans.

For WAV, cap the musical span at 1,800 seconds. Decide which attacks are in
the span **before** frame rounding. Keep a last in-range hit that rounds to
the first tail frame. Never trigger the next cycle there. The SVG uses the
whole eligible overview, independent of the MIDI and WAV span limit.

[guide]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/README.md
[contrib]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/CONTRIBUTING.md
[scenarios]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/TESTING.md
[starter]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/model/overview_tests.rs
[advice]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/model/overview.rs
[coordination]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/engine/src/coordination.rs
[kit]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/assets/kit.json
[techniques]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/engine/src/articulation.rs
[instrument-file]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/instrument/file.rs
[storage]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/storage.rs
[files]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/files.rs
[settings]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/settings.rs
[shelf]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/instrument/shelf.rs
[session]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/storage/session.rs
[recovery]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/recovery.rs
[decoder]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/decode.rs
[cache]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/sound_library.rs
[midi]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/export/src/midi.rs
[wav]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/export/src/wav.rs
[svg]: https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/export/src/overview/svg.rs
