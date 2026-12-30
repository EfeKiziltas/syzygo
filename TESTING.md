# Testing Syzygo

A passing check should tell us what a drummer can rely on. Use the
[parity checklist](docs/parity.md) to pick an outcome, the
[compatibility guide](docs/compatibility.md) to get the numbers and the
[pinned reference](docs/compatibility.md#reference) to investigate surprises.
See the [first milestone](docs/first-milestone.md) for recorded results,
environment and open platform checks. Later scenarios describe the full
parity target. Some of them still need a test or an implementation.

## Checks by change

| Change | Evidence to collect |
| --- | --- |
| Documentation | Render Markdown, follow links and anchors, check unique parity IDs and verify facts against the pinned source |
| Musical logic | Table-driven unit tests, boundary cases, exact rational examples, independent properties and fuzz regressions |
| Editor or application | Scripted sequences with a fake clock, dialog responses, queue capacity and device reports |
| Storage | Historical fixtures, round trips in both directions, failing writes, permission changes and a second writer in temporary directories |
| Audio or synthesis | Golden scene, chunk independence, allocation checks, deadlines and listening notes |
| UI | Input and focus tests, meaningful screenshots, real macOS controls and VoiceOver |
| Release | Verify both architectures, install the packaged app in a clean environment and exercise real output |

For document-only work, inspect new files as well as tracked diffs. A new task
box starts unchecked. Verify each checked box has evidence and each link reaches
the intended revision. No Go installation is needed for these steps.

## Go checks

The [workflow](.github/workflows/check.yml) uses Ubuntu for pushes to
`main` and for pull requests. A [manual run](docs/macos.md#download-and-verify)
also packages the universal Mac trial. Select **Test the trial on both
Apple silicon and Intel Macs** to include the native jobs described below.

Run from the repository root after installing the
[build prerequisites](README.md#run-from-source). The usual tests use temporary
files and simulated inputs and require no window or audio hardware.

| Command | Expectation |
| --- | --- |
| `gofmt -l .` | No project Go files listed |
| `go mod verify` | Downloaded modules pass checksum verification |
| `go mod tidy -diff` | No missing or surplus requirements or checksums, including test dependencies |
| `go vet ./...` | No unexplained diagnostics |
| `go test ./...` | Portable tests pass without user files or an audio device |
| `go test -race -timeout=15m ./...` | Exercise concurrent paths on a supported host |
| `go test -coverprofile=coverage.out ./...` | Review uncovered behaviours with `go tool cover -func=coverage.out` |
| `staticcheck ./...` and `govulncheck ./...` | Review findings using pinned tool versions once the tools are installed |

The race detector slows both synthesis and layout. The UI tests can
take [more than ten minutes on a shared Intel Mac](https://github.com/EfeKiziltas/syzygo/actions/runs/52696680826/job/163086410276).
The timeout applies to a whole package. It does not change individual
checks for late buffers or unresponsive controls.

Use `go test -bench=. -benchmem -count=5` in the affected package. Use
`go test -fuzz=FuzzName -fuzztime=30s` there with one actual target name.
Seed fuzzers with old JSON, tuplets, extreme ratios and truncated WAV headers.
Keep small, reproducible failing inputs. Separate long fuzz runs, profiling
and native hardware checks from normal unit tests. Keep reports out of commits.

Aim for high coverage of core behaviour. Go statement coverage and the
[Rust line and function gate](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/COVERAGE.md)
measure different things. For a critical rule, break that rule in an isolated
copy, check that the expected assertion fails, then discard the copy. A build
failure gives no evidence about runtime behaviour.

## Comparing newer builds

[Additional comparisons](docs/parity-checks.md) document the kit capture,
pattern round trips, window checks and long WAV render. Run the long
writer test separately from the race detector when measuring allocations.

```sh
go test -count=1 -run TestKitQuality ./internal/synth
go test -count=1 -run TestAudioCheckSamples ./cmd/syzygo
SYZYGO_ALL_RATES=1 go test -count=1 -run TestLiveLoops ./internal/export
SYZYGO_ALL_RATES=1 go test -count=1 -run TestRingingAfterStop ./internal/app
SYZYGO_LONG_WAV=1 go test -count=1 -v -run TestThirtyMinuteWAV ./internal/export
go test -run 'TestReconnectDuringRead|TestIncrementalPreparation' ./internal/app
go test -run 'TestBurstBeforeFirstReport|TestIrregularOutput' ./internal/player
go test -run 'TestPlayRetry|TestStopBeforeRetry|TestSupersededArrangement' ./internal/app
go test -run 'TestSameDisplayedCommandOnlyOnce|TestIdlePlaybackAndDialogTiming' ./internal/ui
go test -run '^TestAccessUpdatesDuringPlayback$' ./internal/ui
GOMAXPROCS=1 go test -run '^$' -bench '^BenchmarkPrepareStarter$' -benchmem -count=5 ./internal/app
go test -count=1 -run '^TestRinging(Rise|End)$' ./internal/synth
go test -run '^$' -bench '^BenchmarkDelivery$' -benchmem -count=5 ./internal/app
GOMAXPROCS=2 go test -run '^$' -bench '^BenchmarkEditorFrame$' -benchmem -benchtime=1400x -count=5 ./internal/ui
```

The [starter benchmark](internal/app/output_test.go) prepares four
parts from an empty sound cache at each reference rate. Compare the
same rate across builds on the same host. The result excludes opening
the device, window events and the time until a listener hears a beat.
Push checks record two runs at 44.1, 48 and 192 kHz on each test host.
Run the [ringing checks](internal/synth/sound_test.go) on both Intel
and Apple silicon when changing synthesis. They check a soft attack
sample by sample and a tone that ends partway through a group of four.
The [delivery benchmark](internal/app/delivery_test.go) covers edits,
retries and reuse with a recording already selected.

The [editor benchmark](internal/ui/frame_test.go) uses the Gio input
router, the accessibility tree and the same playback report for each
frame. AllPads checks for all 512 pads in the accessibility tree
before timing a 16-track pattern. Score scrolls the same pattern to
the cycle overview with its conflicts. Compare allocation counts and
time separately. To check a drawing change, render the same screenshot
set in both revisions and compare the PNGs. Capture with the same Go
version, fonts and graphics driver.

## Check AppKit on a Mac

Run `go test -tags appkitcheck -count=1 -timeout=3m -v ./internal/native`
in a logged-in desktop session. Each window runs in its own process,
as it does when you start the two commands. `TestAppKitWindow` opens a Gio window, checks focus from
AppKit, uses Command-Z and Up Arrow, checks that the track handle stays
focused on a move, types unfinished notation and reads its warning.
It clicks at the right edge of the notation and types `g` immediately,
both on entering the field and with seven steps selected. The ghost
note should follow the last rest. Undo should restore the seven steps
and put the caret at the end. With all seven steps selected, the test
clicks tempo and enters `127` immediately. Undo should select `100` again
and the part must still read `X.x.x..`. The test also types `X` in the same turn
as a cursor move. Left Arrow inserts an accent before the last rest. Shift-Left
replaces that rest. Command-A replaces all seven steps, even immediately
after Command-Z. Undo should restore the original part and its selection.
It selects one character, replaces the stroke with a ghost note and
checks the insertion point. The hidden field must refuse further edits.
The test also tries macOS's accessibility client API. After an AppKit
press on **Play**, it looks for focus on **Stop** and presses it.
Focus should return to **Play**. It presses the old **Stop** reference
again to check that playback cannot restart. It holds Space on **Mute**,
tabs to **Solo**, then sends a repeated press and release to the window.
Both controls must stay off. A fresh press should turn on Solo once.
In the compact window with all 16 tracks in use, Shift-Tab from
**Open** must reach **Next conflict**. From **Cycle overview**,
Shift-Tab should reach the last track's settings. Tab should return
to the overview.

After Command-Z it reads the focused slider at 100 BPM, adjusts it
and reads back 101 BPM. It finds the selected accent, presses **Undo**
and checks for 100 BPM. It presses the first pad four times to cycle
from accent through ghost, rest and stroke and back to accent. Each
press checks the focused button's label, next action and selection.
Only the rest should be unselected. It moves the first track down and back up,
reading the focused track's name, position and range after each move.
It distinguishes the volume fader from the editable number and opens
the number. AppKit inserts `7🥁3 percent` through the text input client.
Check for 73% and the caret after the 3. Command-Z should select `80`
again. The accessibility client then replaces that selection with `51`
and presses Undo.
The test focuses **Close track settings** and sends Return after an
invalid edit and again after a valid ghost note. Check the first frame
without the Close button. AppKit should already report **Track 1 settings**
as the focused element. Waiting for the next redraw can hide a lost
focus announcement. With the invalid draft, the client also reads
the warning below the track. After Undo and reopening settings,
the client requests keyboard focus on the notation field. It checks
the current steps and the help that explains each letter and the full
stop. It reads the selected `x`, finds its screen rectangle, then asks
which character lies at its centre. It replaces the `x` with `g`, checks
the caret and selects the ghost note.
AppKit then requests a change immediately after closing the settings.
On reopening, the field should still show `X.g.x..`, even after another
edit through the old field.

After Undo, AppKit selects the third step and types `g` in the same
turn. It starts with focus on a button, repeats with all seven steps
selected and then visits **Mute** on the way back to the third step.
In each case check for `X.g.x..`, the caret after the ghost and just
the original `x` selected after Undo.

The test clicks the tempo and immediately enters `127`. It then types
a ghost over the seven selected steps, undoes it, presses the tempo
through accessibility and enters `127`, all in one AppKit callback.
It repeats the press with the number already focused. Check for 127 BPM,
the original seven steps and the selected `100` after Undo. In the
tempo field, replacing `100` with `20` through accessibility and typing
a zero must give `200`. Undo twice to get `20` and then the original
selected `100`. Then type `9`, select the third step through the
reader and immediately type `g`. Leaving tempo incomplete must keep
100 BPM. Undo should restore the selected `x`.

AppKit also pastes and replaces text containing a null character. The
field must keep both sides of it, report its position and keep playing
the original steps. Deleting the null character restores the seven steps.
The client follows the overview link. With the in-memory player on
the first beat, it presses **Next beats** to read beats 15–28, then
**Follow playhead** to read beats 1–14 again. Focus must return to
**Next beats**. The client follows **Limbs not checked** to the reason
for an independent tempo and **9 limb conflicts** to the overview.
Playback must continue. AppKit reads the summary on **Cycle overview**
for both the starter and the nine-conflict pattern. The client
checks the first two conflict numbers alongside the
full text of each conflict. It addresses only its own process and never
prompts for permission. Look for `Accessibility client read` or
`Accessibility client unavailable` in the log.

In the compact window the client checks the scrollbar's orientation,
range and initial reading of 0%. It scrolls down and back up, trying
the original first pad both out of view and when the row returns.
Both presses must leave the pattern unchanged.

On Macs that allow observers the client listens for a value change
after adjusting the tempo, replacing the stroke, turning the page,
resuming playback tracking, pressing **Next conflict** and scrolling
in each direction. It also checks for focus changes on entering the
notation field, following the overview link and pressing both limb warnings,
and a selection change after selecting the ghost. All four pad presses
must report a title change, including the two that also change whether
the pad is selected. Expect sixteen
`received change notification` messages. If the observer is unavailable,
the test logs the error and still tries the actions.
Check [VoiceOver](docs/macos.md#check-voiceover)
separately to hear what the reader speaks.

The test reads successive conflicts and cancels an Open sheet on the
second one. The first update sent to AppKit must already focus
**Next conflict**. The client then checks it too. A press on the old
button must leave the explanation at beat 8. The test also scrolls the
compact window back and forth and rejects a reference to a step that
went out of view. It cancels each sheet, as [AppKit requires a person
to confirm](https://developer.apple.com/documentation/appkit/nssavepanel/ok%28_%3A%29).
While the panel is open, it calls Syzygo's filename delegate directly.
Check that the delegate recognises the existing JSON file when the
extension is omitted and leaves a typed `.MIDI` extension intact.
For Save As and the three exports, the test also feeds the suggested
names to the normal file workers in a temporary folder. It loads the
exported WAV as a recording, cancels and then confirms reopening the
saved pattern. A different file arrives at the MIDI destination before
export. Its bytes must survive until the test presses **Replace** in
Syzygo. In another trial, AppKit sets the path to `Étoile.mid`
through accessibility and clicks the old **Replace** in the same
callback. Look for the new path and **Export**. A second rename and
Escape should close the dialog without writing either new name or
changing `Existing.mid`. Check that the editor shows no export error.
An actual change by another writer should still report a failure.
The test also checks a theme change and a dirty quit. At the end,
the test presses Play, increments the tempo, chooses Save and requests
a window close together. It reads the temporary pattern back after the
window has closed and checks for 101 BPM.

`TestAppKitFileInput` uses a fresh temporary pattern. It clicks the
second ride pad, invokes Save and clicks the first pad. The file should
contain `Xxx.x..` and the editor should show `gxx.x..`. A second pair
of taps with Undo between them should leave `gXx.x..`. The test undoes
the edits one by one, checks the file and saves the restored starter.

With the first volume fader focused, AppKit sends Down, Save and
Down again in one turn. Check for 79% on disk and 78% in the editor.
Undo once to clear the edited mark and compare the file with the
pattern. Undo again to restore 80%. Select the tempo, then decrease
the volume through accessibility. Follow it immediately with Undo,
Up and Save. Check for 81% in the file, 100 BPM and focus on volume.
Undo the last arrow and save the starter.

Decrease volume once through accessibility, press the mouse button
on Mute, invoke Save and release. The file should hold 79% with the
track audible. Expect the same level with Mute on in the editor.
Undo the click and compare the file with the editor, then undo the
fader change and save the starter.

Try the same edits with a click on the toolbar's Save button between
them. Decrease the fader first, then repeat with Mute first. Expect
79% unmuted in the first file and 80% muted in the second. Both times
the editor should show 79% muted. Compare the file again after Undo.

Decrease volume once through accessibility, press the left end of
the fader, invoke Save and release at the right end. Expect 0% on
disk and 100% in the editor. Undo the whole drag to get 79%, then
undo the reader adjustment to get 80%.

Decrease volume through accessibility, click Open and immediately
click Mute and ask to decrease volume again. The file sheet should
block both later edits. After Cancel the ride should play at 79%
and keyboard focus should be clear. Undo once and compare with the
saved starter.

It clicks the end of the unfocused part, types `g`, invokes Open and types `x`.
After Cancel it should read `X.x.x..g` with the caret at the end.
It undoes the ghost note. It repeats the edit and Open command with
an accessibility selection of the third step. This time Cancel should
leave `X.g.x..` with the caret just after the ghost. Undo should
select the original third step.

With all seven steps selected, it then types `g`, invokes a File menu
item and types `x` before the next redraw. It cancels Open, Save As
and each of the three export sheets. The first update after each
cancellation must focus **Track 1 notation**. Only the ghost note
should remain, with the caret after it. Undo should restore the
selected seven steps. The test then saves
a ghost and immediately after Undo saves the original part. It reopens
both versions from disk and checks the selection. Finally it types
another ghost, saves and immediately undoes the change. The seven steps
should be selected again with an unsaved change. Redo should restore
the saved ghost and clear the edited mark.

The test then clicks the pad, saves, clicks into notation and types
`g` in one turn of the AppKit event loop. The first file should contain
a rest and the editor should read `.g`. After Undo, close and reopen the
track settings and try again. This time the file should contain `x`
and the editor should read `xg`. In both cases check that the caret
follows the ghost and that Undo restores the file contents.

The test mutes the part and invokes Save just before the
reader replaces `x` with `g`. Undo should restore the saved, muted
stroke. It then types the ghost, saves and immediately presses Mute
through accessibility. The unmuted part should contain `g`. Undo
should restore just the mute and leave the ghost on disk. Check the
file after both Undo commands.

Finally choose **Make my own** and press the ride's **96 %** Stick
value. Check that Save is available while Open, Save As, Export MIDI
and Play are unavailable. The test types `40` and invokes Save in a
single AppKit callback, without pressing Return. It reopens the file
and checks for 40% Stick and a clean editor.

The [portable sheet tests](internal/native/window_test.go) simulate
edits while the system question is open and after the answer is queued.
The [Gio tests](internal/ui/menu_test.go) change the destination while
**Replace** is visible. A stale press must leave the new bytes intact.
Check that a fresh decision can still replace the file.
The [file input tests](internal/ui/file_taps_test.go) also change the
path through accessibility just before a mouse click. A click between
two edits should export under the first name. Escape should leave no
export. After a rename, a click on the previous **Replace** button
must leave both paths alone. A fresh **Save** should write the copy.
Try entering two names with **Export**, Return or keypad Enter between
them. Only the first name should appear on disk. A paste delivered
before an accessibility press should reach the file. An invalid
extension should stay visible for correction and Undo.

The [Sound Lab test](internal/native/lab_darwin_test.go) clicks the
sound name and types `r` immediately. It clicks the **Length** value
and enters `1.25`. It repeats both edits with accessibility presses.
Each field should show the new text with the caret at the end.
Escape should leave the ride unchanged and return focus to the
button pressed through accessibility. The test also checks the
separate menus, starts and stops a kick in memory, saves to a temporary
copy of the supplied list, parks a two-sound instrument and checks the
discard question and Undo. Leave the windows alone during the tests.
The two checks above use no personal session files, GPU renderer or
physical sound device.

To connect the rendered editor to Core Audio as in the two Mac jobs,
quit Syzygo and run

```sh
SYZYGO_TEST_SILENCE=1 go test -tags appkitcheck -count=1 -timeout=3m -v -run '^TestAppKitCoreAudio$' ./internal/native
```

The [window check](internal/native/playback_darwin_test.go) uses the
starter at 100 BPM with each track muted and the master at zero.
It presses Play, reads beats 2 and 3 from AppKit and compares them with
the delay-adjusted position used to draw each frame. The audio device
can already be playing the next beat when the test reads the label.
It presses Stop through the accessibility client, using the menu
command if that client is unavailable.
On the next Play it raises the tempo to 101 BPM, changes the opening
ride accent to a ghost and undoes both edits. Each `Live edit` line
should show an advancing beat and the same part in the editor and
the mixer. The last line should show `100 BPM` and `modified false`.
This second run should stay silent too.

On the third Play, the test enables the metronome and selects a
two-bar count-in with three beats per bar. Expect `AppKit Count-in`
1, 2, 3 twice, then `AppKit Beat 1`. The four track positions stay at
zero during the count and join the master on the first beat. The
master volume stays at zero throughout.

Look for `AppKit Beat` and a non-zero buffer count with `Signal:false`.
Compare the underrun totals at Play and after Stop. With the direct
output, `Editor callbacks` shows how many buffers were already late
when the callback started and how many missed the first sample during
rendering. The queue fallback has no direct callback measurements.
A Mac without a default output skips this check.

`Editor frames` divides the time from Play to Stop between event
waits and commands, Gio layout, frame submission and native updates.
Compare each duration with its count of new underruns. The count
shows when the window observed a jump. It cannot establish the cause.

Both editor tests use the installed app's [background check](internal/device/monitor.go)
every 125 ms. A change of output or stalled clock fails the test.
Look for `Background output checks` at the end of each run. The count
and longest query cover the entire window session, including Stop.
The checks run alongside the window, so their times overlap the frames.

**The next check makes sound.** Lower the output volume first and
leave `SYZYGO_TEST_SILENCE` unset. The hosted Mac jobs run this check
separately after the silent test.

```sh
SYZYGO_TEST_AUDIO=1 go test -tags appkitcheck -count=1 -timeout=3m -v -run '^TestAppKitThreeLimbs$' ./internal/native
```

The editor plays the same kick, pedal hi-hat and ride bell as
[the trial](docs/macos.md#check-playback-and-output-delay) for about
ten seconds. The parts meet again after 15 beats, on **Beat 16**.
Look for **Beat 17** after 16 beats, then Stop and `Signal:true`.
The test checks every redraw for the next beat. Skipping a beat or
reporting the wrong one fails the check. Each of the 16 readings
checks the track positions and compares the live buffer's peak with
the same frames in an uninterrupted render.
At any of the six
[reference rates](docs/parity-checks.md#three-limb-playback-at-six-rates)
expect `Three-part mix matched Syzygy v2.1.0`. This covers the first
three seconds. Listen for each part on the Mac you use to play.

Test the final app separately with
VoiceOver, a recording, real output and a second display where available.

For a [trial build](docs/macos.md#check-the-installed-editor), run
`--check` from the installed executable. Both Mac jobs
download the same archive, verify it in a fresh folder and run this check
there. The diagnostic uses the normal window renderer and file workers.
It supplies temporary destinations to the file panels, and reads the
mix in memory. Check the [101 BPM reference exports](docs/parity-checks.md#installed-editor)
before changing the expected digests. [The portable test](cmd/syzygo/check_test.go)
also cuts each file in half, changes the tempo or a final byte, and
removes the saved file. Each damaged export and a fallback to an untitled
session must fail the check.

For an [interactive trial](docs/macos.md#try-the-editor-with-a-separate-profile)
use `--trial` with a new folder. [The command tests](cmd/syzygo/trial_test.go)
check the three patterns, refusal of existing paths and the last session
after an edit. Confirm file choices and spoken feedback in that window.

On the hosted runners, the installed app also plays the
[three-limb audio check](docs/macos.md#check-playback-and-output-delay).
The [sample comparison](docs/parity-checks.md#three-limb-playback-at-six-rates)
also runs without an audio device.
Look for timing warnings in each job, even if it passed. A driver can
report a built-in route in a virtual machine. Record physical playback
and listening separately.

## Check Sound Lab

Run `go test -count=1 ./internal/lab` and `go test -count=1 -run TestLab ./internal/ui`.
The tests copy the kit into temporary folders. The full tests include real
six-rate synthesis. The Gio [save](internal/ui/lab_test.go),
[knob and output change](internal/ui/preview_test.go) checks use
`testing/synctest` so their notification deadlines advance only when
the workers are blocked.
The competing-writer tests control the check results to exercise more
file histories without waiting for each synthesis pass.

For manual checks use the [disposable folder](README.md#sound-lab). Choose
a kick from New, press Space, change the backing and compare with a pedal
hi-hat. Check that the other parts keep ringing. Edit a knob, open a second
instrument and resume the first draft. Use Save to app, try a numbered
copy and open it again. Compare the source kit with the disposable kit.
Repeat with two windows editing the same kit family. The second save
must request review before publishing the combined result. Close with
unsaved work and check both choices.

## Reproduce the first checks

The [cycle comparison](internal/app/files_test.go) checks every PCM frame
of live playback after an edit, Undo and restart. The
[reference scene](internal/audio/golden_test.go) compares dry and processed
sample hashes on every normal run. Both checks are self-contained.

```sh
go test -count=1 -run TestLiveCycleMatchesWAV ./internal/app
go test -count=1 -run TestReferenceScene ./internal/audio
go test -run '^$' -fuzz '^FuzzCell$' -fuzztime=30s ./internal/music
go test -run '^$' -fuzz '^FuzzPattern$' -fuzztime=30s ./internal/storage
go test -run '^$' -bench '^Benchmark(Busy|Sparse)$' -benchmem -count=5 ./internal/audio
SYZYGO_MEASURE_BUFFERS=1 go test -count=5 -v -run '^TestBufferTiming$' ./internal/audio
```

The [Gio event tests](internal/ui/view_test.go) simulate input and time.
To inspect real layout output with a working graphics backend, run
`SYZYGO_SCREENSHOTS="$PWD/screenshots" go test -count=1 -run '^TestScreenshots$' ./internal/ui`.
On a headless Linux machine with Mesa, also set `EGL_PLATFORM=surfaceless`
and `LIBGL_ALWAYS_SOFTWARE=1`. Linux CI runs this check. It compares
reused pad, border and instrument drawings with fresh paths after
changes to steps, sound family, tint, theme, geometry and display scale.
Inspect the default, narrow, expanded, playing, conflict and export
views. The PNG files are local review material.

Measure the [same five layouts](internal/ui/frame_test.go) with and
without drawing. For the second command use a working graphics backend
as above. It waits for the full picture to be read back after each
frame, so include the backend and screen size when reporting results.
Neither benchmark opens an audio device.

```sh
go test -run '^$' -bench '^BenchmarkEditorFrame$' -benchmem ./internal/ui
SYZYGO_MEASURE_DRAWING=1 go test -run '^$' -bench '^BenchmarkDrawFrame$' -benchtime=9x -benchmem ./internal/ui
```

**The device check can make sound.** Lower the output level before running
`SYZYGO_TEST_AUDIO=1 go test -count=1 -v ./internal/device`. On Linux, an
ALSA null device can exercise the writer without producing sound. Record
whether the test used a real output. The check confirms that position advances
and Stop takes effect. It cannot establish audible quality or latency.

On macOS `SYZYGO_TEST_SILENCE=1 go test -count=1 -v -run '^TestCoreAudioClock$' ./internal/device`
opens the default Core Audio output twice with an empty pattern. On a
third opening [16 tracks](internal/device/edits_test.go) play overlapping
one-second samples of silence at 290 and 300 BPM. Check all 64 fader
edits reach the renderer in order and each track keeps its own time.
The last opening exercises the queue fallback. Both the third and last
opening also halve the master tempo whilst a silent track stays at
300 BPM. Check how many readings covered samples already queued at the
old tempo. A short queue can empty between readings. Inspect the
reported backend, route, buffer and delay on each opening.
Compare the device buffer before opening, during playback and after
closing with the frames delivered to each callback. The hardware
figure should use the device period while the stream is open.
For the direct unit the test checks that the startup
measurement is separate and that the number of timed callbacks matches
the number of playback buffers. The first silent callback records elapsed
time before calling Go, before mixing and after rendering. Only the
diagnostic takes these extra readings. Compare [late arrivals and late renders](docs/macos.md#check-playback-and-output-delay)
before attributing an underrun to the mixer. A host without an output skips this
check. Neither a skip nor the silent check counts as a listening test.
The install jobs run `--check-audio` on the GitHub-hosted Macs only.
When an output is available they run it again in a fresh process
on the same host. Compare the first silent buffer and jumps before
Play on both launches. Each run reports VM timing or underruns as
warnings. A stalled transport, failed Stop or crash fails the job.
A silent, incomplete or incorrect mix also fails the job, even if the
same run reports an underrun.
After the source checks pass, a failure in one playback or AppKit step
still leaves the others and the Go tests running. Inspect each result.
The Mac job uses its output for one check at a time.

For an independent comparison, set `SYZYGO_REFERENCE_DIR` to an absolute
directory containing exports from an isolated copy of the
[pinned Rust revision](docs/compatibility.md#reference). Run
`go test -count=1 -v -run 'TestReference|TestRustStarter' ./internal/storage ./internal/export ./internal/audio`.
The directory must contain these files.

| File | Expected content |
| --- | --- |
| `starter-rust.json` | The default pattern saved by Syzygy |
| `starter-rust.mid` and `starter-rust.wav` | Syzygy's whole-cycle exports with default settings |
| `golden-rust.raw` | 180,000 frames from the [Rust scene](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/tests/golden.rs), each containing little-endian dry float32, processed float32 and independent float64 EQ output in that order |

These checks compare independently generated data. Keep inputs outside
the repository. Replacing them with output from the Go implementation would
hide compatibility errors.

## Scenarios that cross boundaries

Use a temporary application directory and known test samples. Give a simulated
device separate controls for command acceptance, first buffer, loss and
replacement. Advance a fake clock deliberately instead of sleeping.

1. **Play the starter.** Check [the four rows](docs/compatibility.md#starter-groove).
   Derive the cycle from the lengths independently. Assert the exact attack
   times and the first hit of the next cycle. Replace the pedal with the open
   bow and check all nine conflicts. Compare the screen and parsed SVG.
   Follow the suggested sound change on track 2 and verify all nine disappear.
2. **Edit whilst starting.** Mute the ride and press Play in one update. Refuse
   the first submission. Retry after another edit. Confirm the latest mix
   precedes exactly one accepted Play and the first hit respects it. Press
   Stop after acceptance but before the first report. Repeat with device loss.
3. **Reopen and turn a knob.** A and C share an instrument. B owns an equal
   copy. Identify tracks by different cells. Move B above A, save, reopen and
   edit A. Only A and C change. Undo, link B, undo again. Repeat via session
   resume and with two formerly different paths resolving to the same WAV.
   Enumerate all 256 assignments of four rows to four instrument labels.
4. **Type, save and discard.** Change `X..` to `Xxx` then `Xxx?`. Save writes
   `Xxx`. The editor keeps the draft and its warning. In a separate run discard
   on quit without saving. Test a writable session, a blocked session with
   current or stale recovery, and neither writable. Compare the warning with
   what a fresh process restores and compare the original file bytes.
5. **Replace a sound under a control.** Press Listen, replace its preset from
   a linked track, then release. Ignore the stale request. A fresh press works
   exactly once. An unrelated pending preview survives the edit. Repeat with
   Undo and a focused button, followed by Space.
6. **Lose and restore a WAV.** Reopen after removal. Live playback warns and
   substitutes. Export over a known file must fail without modifying it.
   Restore the WAV and press Play with a full queue. Check the first hit, the
   cleared warning and the still-visible export error. Repeat with immediate
   and delayed device replacement, which both require a fresh Play.
7. **Finish a write.** Edit during export and request Quit. The export keeps
   its original input. The close decision sees the latest edit. Force a write
   failure and check the prior destination, error visibility and next retry.
   Test Save separately with an external edit to only the sharing relationship.
8. **Check a suggested foot change.** Give three kick tracks `Xg`, `x.` and
   `.x`. Pin only track 3 to the left foot. The first two tracks collide on
   the right foot. Switching track 1 would create a conflict on the next step,
   so the advice must name track 2. Change track 2 to `xx`. Now both switches
   fail and the advice must suggest moving a hit. For each offered choice,
   apply it in the editor and recompute the full score independently.
9. **Follow realignment.** Fold the overview, start playback and focus the
   link before the first beat arrives. After it appears, press Space. Check
   that playback continues and the overview opens, scrolls into view and
   receives focus. Repeat with a queued screen reader activation. Give one
   track its own tempo and confirm the link leads to the explanation.

## Comparing reference results

Record both revisions, fixture inputs, platform, sample rate, start position,
buffer sizes, expected result and observed differences. Run any Rust build
from a disposable copy. Keep the two applications' writable homes separate.
Verify old files open in Syzygo and the Rust reader accepts compatible output.
Compare stored meaning, including the next edit, across reopenings.

- Compare exact stroke times and limb sets before rounding. Parse MIDI into
  ordered events and SVG into labelled shapes. Compare WAV sample positions,
  PCM conversion and tail separately. Include a stroke immediately before the
  export boundary that rounds onto the first tail frame.
- Recreate the [48 kHz reference scene](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/tests/golden.rs).
  Preserve the dry and processed sample comparisons. The independent
  double-precision EQ check uses a worst absolute difference below `0.0005`.
  That threshold belongs to that check alone. Investigate any cross-language
  discrepancy before accepting a new baseline. Compare single-block and
  irregularly split renders.
- Check every kit sound and strength at 44.1, 48, 88.2, 96, 176.4 and 192 kHz.
  Compare attack, peak, decay, brightness, repeated strikes and hi-hat closure.
  Listen to isolated hits, sixteenths at 140 BPM and eighths at 164 BPM.
  Use the [114 patterns and reference digests](docs/parity-checks.md#kit-and-groove-comparison).
  Record what a person actually heard [on their output](docs/macos.md#compare-the-sounds).
- Use the [21 reference views](https://github.com/EfeKiziltas/syzygy/tree/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/tests/snapshots)
  as scenarios for the new design. Review both themes at 1000 × 736, 820 × 480,
  narrower available space and wide layouts. Include long names, count-in,
  busy mixes, EQ, an inspector, focus, notices and wrapped overview lanes.
  Record the Gio baselines separately. Check real menu shortcuts, file dialogs
  and [VoiceOver on macOS](docs/macos.md#check-voiceover).

## Performance and device tests

Compare like-for-like release builds on the same machine and output. Record
OS, CPU, build options, sample rate, actual buffer size, workload and run
count. Keep race detection, coverage and profiling out of timing runs.

- Match the [busy-buffer test](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/player/src/player.rs).
  Use 16 dense sixteenth-note rows at 300 BPM, alternating independent tempos,
  one-second tails, active track and master EQ. Warm up 200 buffers and measure
  2,000. At 48 kHz, 256 frames allow 5.33 ms. The reference requires a median
  below a quarter of that deadline (about 1.33 ms) on a quiet machine. Shared
  CI can exercise the work without asserting wall-clock timing.
- Check zero steady-state callback allocations, including command delivery,
  swaps and previews. Also report p99, worst time, missed deadlines and
  underruns under background allocation pressure, slider drags and export.
  A fast median can hide audible gaps.
  Run the [paced test](internal/player/pressure_test.go) once with
  `SYZYGO_MEASURE_LOAD=quiet go test -count=1 -v -run '^TestPacedBuffers$' ./internal/player`
  and again with `SYZYGO_MEASURE_LOAD=load`. Each run takes about 11 seconds.
  `late` counts finishes after a simulated deadline. Of these, `started_late`
  counts callbacks that had already missed the deadline when they began.
  `slow` counts calls taking at least a whole period. Read actual underruns
  from the device.
  `TestDenseEdits` compares the live samples and exported WAV with Syzygy
  at both tempo settings without waiting for the clock.
- Main-branch and manual [checks](.github/workflows/check.yml) include
  three busy-buffer runs and both paced runs on Linux. The optional Mac
  jobs repeat these measurements on each host.
  The loaded run makes 667 edits, allocates in the background and exports
  four WAVs. Inspect **Measure first playback preparation and 16-track delivery**. The
  tests check the audio against the reference even when the host runs late.
- Count file reads, sample builds and redraws on first use, idle, drag,
  repeated replacement and refused delivery. Change each cache input alone.
  Measure retained memory separately from cumulative allocations. Use CPU,
  heap and execution profiles to explain regressions.
- On a real Mac test default and changed output, the 256-frame request and
  fallback, reconnect, Stop, accurate playheads and the
  [20 ms reported latency target](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/hardware_tests.rs)
  on built-in or wired output. Run the [three-limb audio check](docs/macos.md#check-playback-and-output-delay)
  at a low volume. Identify Bluetooth separately. Test the actual
  packaged app as well as the development build.

## Reporting evidence

For each completed ID link the test or a durable result recording the
revision, setup, expected and actual outcome, and verification environment.
Identify simulated output, cross-builds, native runs and human listening
separately. Leave a box open when any part is unverified. Keep an unexpected
failure visible while working on a different case.
