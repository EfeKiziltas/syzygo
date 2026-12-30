# Checks for the next desktop build

These checks use the [pinned Syzygy release](compatibility.md#reference), a
separate export of its source and temporary data directories. Results are
from Linux unless stated. The [parity list](parity.md) links the tests
for each feature.

## Checks on a physical Mac

Start with a [separate trial folder](macos.md#try-the-editor-with-a-separate-profile).
Use the [trial notes](macos.md#trial-notes) to record the Syzygo
revision, macOS version and processor. For sound,
lower the volume and note the device and sample rate.

| Open item | What to check | Evidence so far |
| --- | --- | --- |
| [KEY-06](parity.md#input-and-accessibility) | [Listen to VoiceOver](macos.md#check-voiceover) on closing both drafts and reading the conflicts at beats 2 and 8. | [Accessibility actions and focus](#assistive-input) |
| [DIST-03](parity.md#distribution) | Confirm focus with VoiceOver and [cancel a renamed export](macos.md#check-file-choices) in the installed app. | [Build 161](#build-161-on-a-macbook-pro), [editor](#installed-editor) and [Sound Lab](#sound-lab) |

### Build 161 on a MacBook Pro

The local verification report covers the signed universal trial from
[run 161](https://github.com/EfeKiziltas/syzygo/actions/runs/52796361506)
at `1fa29bd69eccd73cf5b30c301497b150bdd351cf`. The MacBook Pro ran
macOS 27.3.1 on an M4 Pro with built-in speakers at 48 kHz. The local
trial did not cover Intel hardware, other outputs, a second display or
the exact compact window size.

**PERF-05.** Both runs of [the three-second check](macos.md#check-playback-and-output-delay)
exited successfully. Each matched all 144,000 reference frames and
reported 565 playback buffers, no late first samples and no underruns.
The longest reported delay was 11.6875 ms and the device buffer time
was 7.5833 ms in each run. Both passed the 20 ms limit independently.
These are Core Audio timings. The test did not measure acoustic delay.

In the editor, `ThreeLimbs.json` reached beat 53 in about 32 seconds.
The tester soloed kick, pedal hi-hat and ride bell in turn, restored
the mix and stopped playback. Captured system audio included all three
parts and the final decay. The editor counted one underrun before Play.
The count stayed at one throughout playback, solo changes and Stop.
Neither separate run reproduced it. Its cause is unknown.

**PERF-07.** All 114 pairs of 48 kHz WAV exports from Syzygy v2.1.0 and
Syzygo `f0d72eec` matched byte for byte. The audio code was unchanged
in build 161. All 72 rolls passed the numerical strength checks.
The Mac session reviewed 10 pairs through captured system audio and 46
through direct audio previews. It reported no audible difference across
the 36 individual sounds, 14 rolls and six grooves, including pedal
closures and full mixes at 140 and 164 BPM. The maintainer separately
found the sound acceptable and accepted this coverage. The exact clips
and output used for that earlier personal listening were unspecified.

**DIST-03 and KEY-06.** Menus, zoom, scrolling, Save As, MIDI replacement
and cancellation, WAV loading and reopening worked. The exported files
matched the expected digests. Pasting `Pasted-Étoile.mid` and pressing
Return used the intended destination. VoiceOver read the selected accent,
tempo changes, track moves and selected letters. The accessibility tree
contained both conflict explanations. Full spoken delivery still needs
confirmation. The report also identified the two problems below.

### Closing track settings and cancelling a replacement

After both `x?x` and `X.g.x..`, Return on **Close track settings** moved
VoiceOver to **Master equalizer**. Turning VoiceOver off restored the
expected return to **Track 1 settings**. With build 161's code, the
[Gio regression test](../internal/ui/access_test.go) found no focused
element in the first update without Close at 820 × 480 and 1000 × 736.
The opener gained focus one frame later. The editor now handles Close
before drawing the row. AppKit publishes the restored focus before
announcing the layout change. The [native check](../internal/native/check_darwin_test.go)
inspects the first frame after Return. Repeat with VoiceOver enabled.

In build 161, renaming a replacement and pressing Escape preserved
the original MIDI file and wrote no copy, but left a “file already
exists” error. The [replacement test](../internal/ui/menu_test.go)
reproduced this after a sheet reply. The editor now keeps the question
in the dialog. A change to the file by another writer still raises an
error. Confirm cancellation in the installed app.

## Pattern interchange

At Syzygo revision `9304b2b`, a standalone harness linked against
`syzygy-document` 2.1.0 loaded each file written by `cmd/render`, saved it,
reopened it in Rust and compared the two models including sharing. Go then
loaded that saved file and wrote it again. The two Go files matched byte for
byte in all four cases. For each file the Rust and Go MIDI exports matched
byte for byte, as did their 48 kHz mono WAV exports, including decay.

| Version | Inputs at 127 BPM, each track playing `Xg.x` in sixteenths |
| --- | --- |
| 1 | Ride with a local 44.1 kHz stereo 24-bit PCM recording at slot zero |
| 2 | A Shaker with one cymbal design, no Body or explicit technique, and a Tom at slot four |
| 3 | Linked Bęben tracks playing a snare edge and a recorded ride bell, plus a recorded pedal hi-hat at slot nine |
| 4 | Four Bęben rows in two independent pairs, including a separate copy label, a left-hand pin and a muted track |

The recording was a short deterministic PCM test signal. The comparison
covers decoding and rendering. It does not measure a physical device or
the acoustic quality of the sounds.

[Pattern checks](../internal/storage/pattern_test.go) cover the byte order
mark, older defaults and an empty track list. [Instrument checks](../internal/storage/instrument_test.go)
cover 16 tracks, copy labels, a move that makes two sample paths equal,
reopening, a subsequent level change and a resumed draft. To repeat the
optional Go half of the comparison, set `SYZYGO_MADE_REFERENCE_DIR` to a
directory with the original `1.go.json` through `4.go.json` files and the
Rust rewrites `1.go.rust.json` through `4.go.rust.json` in the same folder.

### Creating a new file

The [first save](../internal/storage/write_test.go) used to require
hard links. On Linux, forcing `link` and `linkat` to return
`EOPNOTSUPP` made even a new WAV fail. With the
[exclusive rename](../internal/storage/write.go), the same test passed.
The [two writers](../internal/storage/atomic_test.go) competed for the
same new name and left one complete file. A dangling link, a file that
arrived during export and a [kept recovery copy](../internal/storage/recovery_test.go)
all survived.

The check used `strace` fault injection on temporary files. Three
separate runs returned `ENOSYS`, `EINVAL` or `EOPNOTSUPP` from
`renameat2` to exercise the hard link fallback. All four runs created
a [trial](../cmd/syzygo/trial_test.go), reopened the starter and
exported it. MIDI and WAV matched Syzygy byte for byte. The SVG was
identical across the four runs.

Disk full, read-only, permission and I/O errors each stopped at the
first failed rename. With neither operation supported the writer
suggested another drive. No failed export left a partial file or a
temporary sibling. These checks simulated file system capabilities.
They did not use an external drive.

The [folder tests](../internal/storage/atomic_test.go) rename the
destination folder and create another at the old path. They cover new
files and replacements before writing, during writing and on a disk-full
error. The [writer](../internal/storage/write.go) keeps the original
folder open for cleanup. The replacement folder stays empty and the
original WAV stays intact.

In a separate Linux test with Gio's event router, the folder moved at
1%, 50% or 100% of a starter WAV export, before the final rename.
Playback continued on a simulated output. In each of the six cases the
dialog explained the change and a pad edit could still be undone.
After Undo, choosing the folder again produced a WAV identical to
Syzygy's.

## Desktop restart

The Linux desktop test used a separate home and XDG configuration folder,
Xvfb and an ALSA null device. On a starter pattern it verified MIDI and WAV
against the Rust exports and SVG against the standalone Go renderer. It
changed the first ride step and enabled the metronome, waited for recovery
and settings on disk, then terminated only the test process. On the next
launch, Restore opened the change as edited Untitled. Discard on quit kept
the local session. The following launch reopened the draft with no second
recovery question. [Window tests](../internal/ui/home_test.go) also cover
invalid text, cancellation, blocked storage and a protected filename.

## Output changes

On Linux, two more Xvfb launches used a fresh temporary profile. The first
used `--autoplay` with an ALSA null device. Playback advanced and Space
stopped it. The second started with the same option and a deliberately
unavailable default output. The window showed the device error. MIDI export
still matched the independent reference file. Restoring the ALSA null
configuration cleared the error automatically. The new device was stopped
until a fresh Space started playback.

[Monitor tests](../internal/device/monitor_test.go) simulate startup failure,
loss and shutdown during connection. [Output tests](../internal/player/output_test.go)
supply synthetic queue delays for independently timed tracks, run irregular
mono and multichannel buffers, and check the transition to silence. A
[window test](../internal/ui/view_test.go) also exercises held input through a
replacement. None of these runs measures physical output latency or tests
Core Audio on macOS.

A simulated stream that kept reporting a healthy device after callbacks
stopped left Play or Stop waiting indefinitely. The monitor now checks
the [player's reports](../internal/player/player_test.go) every 125 ms
alongside the driver status. After more than one second or five buffer
periods without progress, whichever is longer, it reports a lost output.
Only observed intervals count. The [fake clock](../internal/device/monitor_test.go)
covers a minute of idle time, Play cancelled before its first report,
recoverable underruns, a half-second period and stalls before, during
and at the end of playback. The replacement waits for a new Play.

At `b1a6336` the monitor could report a change of output but keep
playing on the old one until the next window frame. A minimised window
can stay in that state indefinitely. The [worker](../internal/device/monitor.go)
now closes the old stream as soon as it reports a loss. A test holds
the driver open whilst the window resumes or quits. The next output
must wait for the old one to close. Quit during that wait cancels the
new opening.

A Linux check used the real ALSA writer with a silent, paced virtual
device. A simulated route change left the old device working. Without
another window frame, both 48 kHz runs at `b1a6336` kept advancing
for the entire 750 ms observation. With the change, 12 runs at the six
reference rates closed the stream after 4–117 ms. Six ended there.
The other six resumed the window and connected a fresh, silent output.
The time depends on where the change falls between 125 ms checks.

A Linux simulation kept the Core Audio device ID and rate fixed and
changed its stereo output to mono, six channels or a different port.
At `fb972d3` all three changes went unnoticed. The [route check](../internal/device/clock_darwin_test.go)
now includes the output channel count and compares ports when both
readings have one. A missing optional port leaves playback alone.

The simulation supplied Core Audio properties to the Mac adapter and
used a controlled clock for the [monitor](../internal/device/monitor.go).
It exercised both output paths, stopped and playing, at four points in
the polling interval. Across 352 cases, 144 replacements started with
a silent buffer and no Play request. The other 208 kept the stream,
including changes of period and stereo reported as two mono buffers.
Six further cases changed or lost the output before the [audio check](../cmd/syzygo/audio.go)
requested Play. It closed the stream without sending a note. These
checks do not establish which ports a physical Mac reports.

At `83dfd0a` the monitor still waited for a window frame to **start**
checking a newly opened stream. The window could receive a failed
player for autoplay. [TestLossBeforeFirstFrame](../internal/device/monitor_test.go)
now changes the route during opening or before the window collects
the player. Both cases must report the loss first. A failed opening
waits a second before retrying. Loss of an open stream allows an
immediate retry once the old device closes.

With the same virtual ALSA device, the test signalled a route change
80 ms after opening and withheld the next frame. Both 48 kHz runs at
`83dfd0a` still had the device open after 750 ms. The revised monitor
closed it in 38–51 ms across 12 runs at the six reference rates.
Six runs then resumed the window. All six replacements stayed silent.

At `81cb9ac` the same stalled device could silently lose **Listen** or
a click preview while the transport was stopped. The [preview check](../internal/device/monitor_test.go)
now stops delivery before a hit or click, and after filling a buffer
that the device never accepts. Each case must warn and reconnect
silently. A cancelled request, repeated deliveries and an idle period
must not cause a reconnection. The [player check](../internal/player/player_test.go)
also cancels a test click whilst an accent is still pending. Lowering
the track level to zero then cancels the last outstanding request.

The [latency test](../internal/ui/detail_test.go) checks the top bar at
four widths from 820 to 1200 points. It distinguishes a measured zero
from an unavailable timestamp and hides the reading on loss. Rate and
buffer changes take effect immediately. Smaller delay changes update the
label at most twice a second. The playhead uses each new report. A
first measurement after opening wakes an idle window once.

## Mixer timing

On x86-64 Linux with Go 1.27.5, `SYZYGO_MEASURE_BUFFERS=1 go test -count=3 -v ./internal/audio -run BufferTiming` rendered the
[16-track workload](../internal/audio/mixer_test.go) with gain, EQ and
64 voices. Each run warmed 200 buffers and timed 2,000 more. Each buffer
holds 256 mono frames at 48 kHz, giving 5,333 µs to finish it.

| Run | Median µs | 99th percentile µs | Maximum µs | Missed deadlines |
| --- | ---: | ---: | ---: | ---: |
| 1 | 59.500 | 646.305 | 1,434.654 | 0 |
| 2 | 59.200 | 853.677 | 4,437.092 | 0 |
| 3 | 59.450 | 517.330 | 3,553.851 | 0 |

These measurements isolate the mixer on a shared cloud host. The longest
interruption used 83% of the budget. Device latency, competing work in a
running application and listening on a Mac still need separate checks.

## Playback under load

Run the [paced player check](../TESTING.md#performance-and-device-tests)
to compare live mixing with a fixed playback clock. The Go mixer in
`acff1f7` and an isolated release build of
[Syzygy v2.1.0](compatibility.md#reference) ran in separate processes on the
same shared Linux x86-64 host. Both used CPUs 0–3 of an AMD EPYC 9V74 guest
with a four-core quota, Go 1.27.5 with `GOMAXPROCS=4` and Rust 1.101.0.
No race detector, coverage or profiler ran during these measurements.

**Inputs.** Each [callback](../internal/player/pressure_test.go) filled
256 stereo frames at 48 kHz, with 200 warm-up buffers and 2,000 timed
buffers. The [reference fixture](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/player/src/player.rs)
marks alternate tracks as 290 BPM but supplies unscaled sixteenths.
Its attacks all fall at 300 BPM. For the timing runs, both players use
the intended 290 and 300 BPM, applying
[the required conversion](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/audio/src/arrangement.rs)
to those step durations in the Rust test fixture. The Rust player,
sequencer, mixer and exporter were unchanged.

**Edits and competing work.** For edit number `j` starting at zero, change
track `j % 16` to `60 + j % 31` per cent before buffer `3j`. The loaded run
makes 667 changes. A worker allocates a fresh 256 KiB block at the same
interval, touches every 4 KiB page and holds the last four blocks.
A second worker writes a 160-beat snapshot of the original plan at buffers
0, 500, 1,000 and 1,500. Quiet runs omit all three tasks. Each run takes
10.67 seconds of audio time.

**Signal checks.** The first comparison exposed two differences in Go.
A small fader move took as long as a full-scale change and the limiter
rounded its final product before adding the threshold. After the fixes,
all 512,000 live samples matched the reference, both for the raw benchmark
and for the converted tempos. The corresponding 33-second WAVs matched
byte for byte. `TestDenseEdits` keeps both cases and `TestPacedBuffers`
also checks the unedited performance and every background export.

**Measurements.** The first three columns after the run name measure time
inside the callback. A finish after its scheduled start plus 5.333 ms
counts as late. A call taking a full period or more counts as slow.
CPU seconds include background workers and use 10 ms ticks for Rust and
process resource usage for Go. Resident memory is measured after warm-up
and again after releasing the background work, before checking the
captures. Go also forces collection at each memory reading.

| Run | Median ms | p99 ms | Worst ms | Late | Slow | CPU seconds | Resident KiB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Rust quiet 1 | 0.110 | 0.975 | 4.262 | 4 | 0 | 0.39 | 7428 → 7428 |
| Rust quiet 2 | 0.110 | 1.021 | 2.626 | 0 | 0 | 0.40 | 7432 → 7432 |
| Rust quiet 3 | 0.119 | 1.243 | 13.121 | 7 | 2 | 0.48 | 7428 → 7428 |
| Go quiet 1 | 0.107 | 1.119 | 7.366 | 8 | 1 | 0.69 | 10412 → 10496 |
| Go quiet 2 | 0.095 | 0.559 | 2.929 | 0 | 0 | 0.47 | 10604 → 10716 |
| Go quiet 3 | 0.104 | 1.049 | 5.914 | 2 | 1 | 0.63 | 10572 → 10684 |
| Rust load 1 | 0.125 | 1.111 | 32.467 | 22 | 3 | 3.82 | 7424 → 7640 |
| Rust load 2 | 0.112 | 0.699 | 4.451 | 0 | 0 | 2.97 | 7428 → 7644 |
| Rust load 3 | 0.112 | 0.736 | 20.088 | 8 | 1 | 3.32 | 7440 → 7656 |
| Go load 1 | 0.107 | 1.127 | 3.332 | 2 | 0 | 2.99 | 10236 → 19004 |
| Go load 2 | 0.104 | 1.033 | 33.558 | 9 | 3 | 2.88 | 10584 → 19104 |
| Go load 3 | 0.100 | 0.411 | 1.562 | 1 | 0 | 2.60 | 10272 → 18924 |

**Why some finished late.** Of 6,000 loaded callbacks, seven of Go's 12
late ones and 26 of Rust's 30 had already missed their deadlines before
rendering began. In Go run 2 one 33.56 ms call left the next five buffers
late even though each took under 0.13 ms. An extra loaded run with the
final test harness recorded 20 late and six slow buffers. Shared-machine
scheduling varies enough to make relative rankings unreliable.

Five further loaded runs in one Go process measured thread resource use
around each callback, with the rendering goroutine bound to its OS thread.
Of 51 late buffers, 32 started after the deadline, 12 had an involuntary
context switch during rendering and four overlapped a GC pause. These
groups can overlap. The longest GC pause was 5.73 ms. The host showed
CPU steal time but no additional quota throttling. Some long calls used
substantial thread CPU too. A separate CPU profile of `BenchmarkBusy`
put 59% of samples in EQ and its callees, with zero allocations per
buffer. These observations cannot attribute every delay to a single cause.

**Retained memory.** Go kept more resident memory than Rust. The live
Go heap grew by 1,824–7,032 bytes after collection in the three loaded
runs. Over the five successive runs (833.75 MiB of cumulative allocation
pressure alone), the heap ended at 5,455,776, 5,456,504, 5,458,248,
5,459,192 and 5,459,640 bytes. Resident memory peaked at 19,428 KiB at
those readings and ended at 19,144 KiB. No growth proportional to the
discarded work appeared in that interval.

**Repeat after the playhead change.** With the mixer at `f32110c` a fresh run of
the mixer test gave medians of 64.8–67.4 µs. Five of 6,000 calls
exceeded 5.33 ms. The longest took 69.63 ms. Alternating the paced
players on the same host gave the following results for three runs
of each case. Each row covers 6,000 buffers.

| Player and workload | Median range, ms | p99 range, ms | Worst, ms | Late | Slow |
| --- | ---: | ---: | ---: | ---: | ---: |
| Rust quiet | 0.123–0.125 | 2.28–4.31 | 57.01 | 180 | 35 |
| Go quiet | 0.134–0.158 | 2.70–5.14 | 18.53 | 106 | 30 |
| Rust load | 0.131–0.142 | 3.16–4.08 | 32.01 | 122 | 33 |
| Go load | 0.147–0.156 | 2.78–4.00 | 95.43 | 103 | 20 |

CPU steal time ranged from 3.3 to 16.8% with no additional quota
throttling. Of the 103 late Go buffers under load, 63 started after
the deadline. The live samples and all four exports still matched in
each loaded run. These figures describe a shared VM with variable
scheduling, far from quiet even without the background workload.

### Hosted playback timing

The [three hosts at `3eef328`](https://github.com/EfeKiziltas/syzygo/actions/runs/52463043983)
ran the [full voice pool](../internal/audio/mixer_test.go) three times
apiece. None of the 18,000 buffers took a full 5.33 ms period to render.
Each host then ran the paced player twice, once in each condition.
Each late count below is out of 2,000 buffers. The figure in brackets
counts those already late when rendering began.

| Host | Mixer median range, µs | Paced quiet late | Paced load late | Load median, µs | Load p99, µs |
| --- | ---: | ---: | ---: | ---: | ---: |
| [Linux](https://github.com/EfeKiziltas/syzygo/actions/runs/52463043983/job/162296308583) | 89.7–90.0 | 0 (0) | 0 (0) | 142 | 340 |
| [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52463043983/job/162297431566) | 64.8–66.1 | 23 (23) | 3 (3) | 256 | 792 |
| [Intel Mac](https://github.com/EfeKiziltas/syzygo/actions/runs/52463043983/job/162297431581) | 109.3–117.1 | 8 (7) | 45 (41) | 179 | 1693 |

The paced tests use a simulated device clock. Core Audio supplies the
clock for the [installed trial](#starting-the-direct-output) on both Macs.

### Quiet tracks

The [sparse benchmark](../internal/audio/silent_test.go) gives each of
16 equalised tracks a 25 ms hit once per bar at 100 BPM, one track per
sixteenth. A settled strip can skip a silent block after the EQ tail
dies away. The test compares the output and filter state with processing
every frame, including a change of gain, a change of EQ and a new hit.

On Linux amd64, a paired run against `d7def26` interleaved two mixers
on one CPU, reversing their order every buffer. Each rendered 200 warm-up
and 6,000 timed buffers of 256 frames at 48 kHz. Across three runs, median
time fell from 47.51–47.69 µs to 6.16–6.37 µs for the sparse case. With
64 voices ringing the medians rose by 0.2–0.5%, from 62.56–63.77 µs
to 62.77–64.10 µs. Every output sample matched. Both benchmarks reported
zero allocations per buffer.

### Underruns at a virtual output

The deadline counts above use a simulated clock. To test driver reports
independently, both real Linux adapters opened the same isolated software
PCM device through ALSA. A test-only `snd_pcm_ioplug` advanced its hardware
pointer from a monotonic timer at 48 kHz, with two interleaved float
channels and 256-frame periods. If the read pointer overtook the submitted
frames it returned `-EPIPE`. It discarded the samples after counting the
non-zero frames. A separate forced underrun produced exactly one report
and a successful restart in each player.

Each cell gives three runs. Counts exclude the first 1.067 seconds of
warm-up. Each run then applied the same 667 edits, allocation pressure
and four exports as above, with the device driving the callbacks.

| Allowed queue capacity | Syzygy underruns | Syzygo underruns |
| --- | ---: | ---: |
| 768 frames | 3, 7, 1 | 0, 0, 0 |
| Driver accepts either size | 0, 1, 0 | 1, 2, 0 |
| 512 frames | 1, 5, 1 | 4, 2, 2 |

When given a choice Rust requested 512 frames and Go requested 768.
Capacity alone does not determine how far ahead either writer stays.
Every device total, including the warm-up, matched the player's final
count. All 18 transports advanced and stopped. All 72 WAVs matched the
converted reference. The shorter queue exposed more Go underruns under
pressure on this shared host. These are software device results. The
Mac output, driver latency and audible effects require separate checks.

### Starting and following the Linux output

The [ALSA writer](../internal/device/device_linux.go) used to show the
next position before it could write the corresponding samples. With a
full queue the displayed clock led the last submitted frame by one
period. The writer now [publishes position and delay together](../internal/player/output_test.go)
after the last frame is accepted. When idle it waits for space first,
so a Play or Listen arriving during the wait can use the next period.

The [same virtual device](#underruns-at-a-virtual-output) recorded
transfer times and frame numbers for a single accent at 120 BPM. Each
run started and stopped 24 times. The table gives median times from
Play to the first accent on the software clock. It compares `36ad159`
with the change on the same host, using a three-period queue.

| Rate | Frames | Before | With the change |
| --- | ---: | ---: | ---: |
| 44.1 kHz | 256 | 19.34 ms | 13.54 ms |
| 48 kHz | 128 | 9.45 ms | 6.33 ms |
| 48 kHz | 256 | 18.07 ms | 12.21 and 14.24 ms |
| 48 kHz | 512 | 35.83 ms | 25.12 ms |

Across all sizes the median lead over submitted frames fell to zero.
Between submissions the playhead holds the last reported position.
At 48 kHz with 256 frames the median error against continuous playback
went from 2.63 ms ahead to 2.68 and 2.74 ms behind. A 512-frame period
still gave more than 20 ms from Play to the accent. These tests measure
the software clock, with no speakers or Mac hardware involved.

Waiting for space before mixing *every* buffer gave 187 and 248
underruns in two single-processor runs of the 667-edit workload.
Preparing ahead during playback gave 59 and 70 in a fresh comparison
against 80 and 126 before the change. With four processors the new
writer reported 3, 14 and 6 against 11, 4 and 27. The host withheld
15–29% of CPU time in these comparisons. The results vary too much
to infer a drop in underruns. The 40 exports from the ten comparison
runs matched the Rust reference.

## Editor input and focus

The [Gio offscreen test](../internal/ui/screenshots_test.go) rendered the
same controls and fonts as the desktop window. At 820 × 480, the focus
fixture has a rest playing on the first step of a 32-to-1 tuplet. It shows
a white playback outline, a smaller mint focus outline and a grey dot.
The adjacent ghost has a coloured cross, border and tinted fill. The
notation fixture shows the unknown symbol and all four allowed choices
below the editor with the key above it. [Bounds checks](../internal/ui/detail_test.go)
cover this placement at 820 × 480 and 1000 × 736.

At `77acdbb` the arrow for choosing a sound could land on the last W
of `WWW`. With `Çıngırak` the gap could reach 41 points. The
[track heading check](../internal/ui/labels_test.go) compares each
heading with the same text drawn without the arrow. All 12 cases at
three scales failed with the old spacing. At `da6f3f9` all passed.
Another 810 comparisons used 27 names, six widths and five scales.
The gap measured 5–10 points. In 2,080 Gio clicks near the right
edge, the intended settings opened and closed each time.

The hover hint could also cut off a wide name. Two 14-letter names
needed 309 pixels in a 237-pixel hint. In the compact window Gio
reported the bounds of **Track 1 settings** to 16 pixels beyond
the right edge. The [hint checks](../internal/ui/labels_test.go)
measure the full label, check the window edges and wrap a long WAV
filename. Across 150 hovers at three widths and five scales the
labels fitted. In 1,440 placements the hints stayed inside the
window and clear of the control they described.

The [cycle label tests](../internal/ui/cycle_labels_test.go) reproduce
three clipped readings at `d919deb`. At `eb15383` the compact overview
shows **1223 13/19 beats** on two lines. At 90% scale each line of
**1181¼ beats · 1181¼ bars** opens the same overview. Widening the
window restores one line and keeps the link clear of Master volume.
In an 800-beat pattern with 20,000 steps, **Previous conflict** on
the first beat shows **10000 of 10000** on the last page. Right Arrow
returns to the first conflict. The label stays between the buttons.
An offscreen comparison checked 540 link layouts across both themes,
15 scales, three widths and six titles. Each displayed line had a
solid underline, including all 216 two-line links. The score, link
and SVG now reuse [one beat count](../internal/analysis/score.go).

With seven tracks at 397 BPM against a master of 97, the
[long cycle test](../internal/ui/cycle_labels_test.go) uses the same
prime number for each part’s length and tuplet beat count. The cycle
lasts 355104451577793 6385/12704 beats. At `b2b4ad3` neither the beat
count nor the bar count fitted even a 170-point line. **Cycle details**
now opens both figures beside the reason the chart is unavailable.
The test changes the bar length from 13 to 4 and checks that the
same accessible text updates. In a separate render at four window
sizes from 620 × 360 to 1640 × 960, the time signature stayed on the
same line as the bar count. The extended underline check covered
630 layouts including 246 two-line links.

The [tuplet checks](../internal/ui/detail_test.go) type 1 over 3,
3 over 1, 1 over 1 and 32 over 32. The part retains its one-step
repeat and the hint over **Rate** follows the two numbers. The
[accessible description](../internal/ui/frame_test.go) also updates
after a move, a change of length and Undo.

[Input tests](../internal/ui/input_test.go) simulate a final digit arriving
with a pointer click on Save, a slider release arriving with a programmatic
Save, and a final character on Play and Quit. They reopen the saved file
and inspect the playing plan. [Reordering tests](../internal/ui/reorder_test.go)
use real Gio input events and a fake clock to reach both ends of a
16-track pattern. These checks cover Gio's input router and semantic tree.
VoiceOver and native menu delivery require separate tests on macOS.

At `47f4576`, Quit could close a clean file without asking about a new
instrument name or the last digit of a knob. In 120 simulated Gio trials,
71 missed either the new length or the save question. These trials opened
the length field by pointer, keyboard or reader, typed `1.234` before the
first redraw and requested Quit or window close after zero, one or two
frames. Each ran with and without Return. At `8a0e366` all 120 kept the
length and asked about saving. Another 40 trials included a preset, MIDI
note, WAV file or unchanged length displayed with less precision. All 40
preserved the expected choice and close decision, up from 12.

The [close tests](../internal/ui/close_test.go) reopen the saved file,
check invalid input and Cancel, and deliver an export failure in the
same frame as Quit. The window stays open on failure. If a name was
being edited it remains available, followed by the retry at the
original path. Library changes wait until the worker is free.

In three separate Linux windows at `7be710b`, we typed a new instrument
name, a new sound name or a length of `1.73867` seconds, then pressed
Quit without Return. Each window asked about saving. After Save, the
JSON contained the exact input. The personal sound name also cleared
the flag for following preset names. No other settings changed.

At `43f38ef`, typing `40` into the ride's Stick field and pressing Save
left 96% on disk. Even Return followed by Save in the same frame
changed only the editor. The [instrument input tests](../internal/ui/choice_input_test.go)
now reopen the pattern and check for 40%. They also save an instrument
name between two words and check that Quit asks about the second word.

At `6b323ac` all 459 simulated Gio trials agreed with the expected
edit and file. They covered opening the field and saving (120),
applying a value or handling invalid input and cancellation (72),
first saves of an untitled pattern (75), cancellation with a separate
unsaved mute (60), further input after Save (72) and writing to a new
path with a space and an accented character (60).

At `b0fbf23` four Linux windows on a virtual display each opened a
fresh copy of the same ride. After typing directly into a field we
pressed Ctrl+S without Return and closed the window. The files contained
40% Stick, a length of `1.73867` seconds, the instrument name `High ride`
and the sound name `Dark` respectively. All other JSON values matched,
apart from clearing the preset name flag for `Dark`. The virtual sound
device reported underruns. These were file checks only.

At `91c3c22`, typing `12` for the starter ride could leave just the
initial accent and eleven rests. Undo in the length field restored
the number but could lose the other strokes. Across three parts,
eight requested lengths and four redraw schedules, 76 of 96 trials
lost notes during the change, Undo or Redo. All 96 preserved the
expected notes with [one length edit per gesture](../internal/document/editor.go).
The [window tests](../internal/ui/input_test.go) drag down to one step
and back, and check that a separate increase after shortening adds rests.
The [history tests](../internal/ui/text_history_test.go) also cover a
redraw between consecutive digits and between typed steps.
In a Linux trial under Xvfb, typing `12`, `16`, `25` and `32` with
a redraw between digits preserved all three ride strokes in the saved
JSON. Undo restored the seven steps each time. Dragging down to one
visible accent and back also saved `X.x.x..`.

At `fbbe9a1` the last valid value could depend on when the window
drew. For example, typing `x`, `g`, `?` should leave `xg` playing.
Pasting `xg?` is one invalid edit and keeps the previous part.
The [field tests](../internal/ui/text_history_test.go) cover both,
plus a pause after the `9` of `97`. Undo returns to the unfinished
digit at the original 100 BPM. After processing each replacement
in order, 128 typing and 204 replacement trials gave the same
results with and without redraws.
In a private Linux trial, typing `xg?` with key delays of 1, 6, 40
and 130 ms saved `xg` each time. Pasting the same text saved the
original seven steps. The edited mark stayed visible in all five cases.

Field Undo can also restore a draft after a correction. With the
sequence `x.g`, `x?g`, `g`, `x?g`, Syzygy v2.1.0's document model
kept `g` as the playable part and wrote it to disk. The
[playback and Save test](../internal/ui/files_test.go) follows the
same sequence through Undo, checks the live part and reopens the
saved pattern. Redo clears the edited mark. After Escape, pattern
Undo brings back the original ride.

At `da0d6bd`, saving a named pattern then tapping a control before
the next redraw included the later tap in all 56 trials. The
[Save tests](../internal/ui/files_test.go) check the file, the saved
state and the edited mark in both orders. All 112 trials now agree.
The first Save notice could also move the pressed pad down by 30 dp.
With that notice delayed until release, all 320 trials passed with
and without an existing notice. A changed file on disk still shows
an error immediately and releasing the pad leaves both copies intact.
In a private Linux trial, the file was written whilst the ride pad was
held. Release added a ghost note and Undo restored the saved pattern.
With a 28 ms tap and gaps of 1, 4, 10, 16 and 25 ms between actions,
the file and edited mark agreed in both orders, with and without the
tempo field open. Wait for both the file and title to update before
reading them.

At `1a1bccd`, press Mute, drag off the button, release, save and
click Mute again. The saved pattern could include the last click.
After a reader adjustment, Save could also capture a held button
before release. The [release tests](../internal/ui/taps_test.go)
reproduced four failures in five trials. Waiting for the release
on the original button passed all five and 50 more combinations
of focus, cancellation and redraw timing. All trials checked the
file and the edited mark. The five release tests also checked Undo.

Another 1,200 trials repeated this check with Mute, the first ride
pad and Faster at 100%, 125%, 150% and 200% scale. Start from a
button, tempo, notation or a reader adjustment. Save during a hold,
after cancelling, before or after dragging off the button, or between
two completed clicks. All four layouts gave the expected file and
live pattern, and Undo returned to the saved pattern. With Mac key
bindings on Linux, 32 timings of a reader adjustment and Save whilst
holding Mute saved the unmuted ride at 79% and muted it on release.
At [`1263582`](https://github.com/EfeKiziltas/syzygo/actions/runs/52720754866)
both Mac hosts repeated that check in AppKit. Undoing just the
release left the editor matching the saved file.

In a private Linux window, increase the tempo to 101 BPM. Then try
the cancelled press with 1, 4 and 8 ms key delays and a fourth trial
with Save during a held press. All four saved the unmuted ride at
101 BPM, left Mute on in the editor and cleared the edited mark on
Undo. The virtual output was silent and reported underruns.

At `b885819`, clicking tempo, typing `97`, saving and immediately
typing `g` in the ride could leave the saved tempo at 100. In the
other direction, the tempo digits could land in the notation.
The [field switch test](../internal/ui/files_test.go) checks the
file, focus and Undo in both directions for tempo, ride volume
and notation. In a separate Gio check, pairing each of 21 numbers
with notation and 20 with master tempo gave the same result with
and without redraws in all 164 trials. All 144 clicks at the centre
or just inside the corner of scrolled and fixed fields passed at
three widths and four display scales.

In the private Linux window, nine of ten rapid switches between
tempo and notation initially missed a value or left the wrong
field focused. With the new input order all ten passed, as did
ten switches between tempo and ride volume. Each trial checked
the actual file, the edited mark and the selected field's contents.

The [pointer label check](../internal/ui/detail_test.go) covers the
edge of the last track's volume field. A shared input tag used to
obscure its label there. Compared with `b885819`, Gio returned the
missing volume label at 589 of 1,348,860 sampled positions across
72 layouts. No previously labelled position lost or changed its label.
This tests Gio's hit detection. Spoken feedback needs VoiceOver.

At `b547a3e`, saving between two quick taps could include both or
neither. In 43 of 132 trials the result differed from tapping with
redraws between actions. The [tap tests](../internal/ui/taps_test.go)
check the file, the live pattern and two separate Undo steps. The
[number tests](../internal/ui/settings_test.go) follow a fader and EQ
band when the ride moves and check that removing the track retires both.

After the change all 1,820 comparisons of completed taps and
288 comparisons during gestures agreed. These included Save via
the toolbar or keyboard, Undo, repeated taps and scrolled controls
at four scales. With Mac key bindings on Linux, sending Undo via the
menu queue gave 39 differences in 84 trials. Passing it to Gio as
a keystroke gave none. The [AppKit test](../internal/native/check_darwin_test.go)
also invokes Save and Undo between clicks in a native window.

In the private Linux window, seven of twelve keyboard Save trials
originally failed. All twelve now pass, as do the same twelve with
the toolbar button. Try both pad orders with the tempo field open or
closed and gaps of 1, 8 and 25 ms. Each trial reopens the file and
checks that the second tap is still unsaved.

In eight more trials the ride started at 80% volume. Dragging to 90%,
saving and releasing beyond the fader wrote 90%, left the editor at
100% and returned to 80% with one Undo. The gaps either side of Save
were 1, 8, 25 and 200 ms, with and without a pause during the drag.

At `e87eeb4`, pressing Down, Save and Down on the 80% fader could
write 78% and leave no edited mark. The [arrow tests](../internal/ui/nudge_test.go)
also caught a knob using its old value after Undo and a click that
could outrun a reader press. All seven cases failed on that revision.
With the commands read in order they passed, including a held key
that returns from 78% to 80% in one Undo.

For `56fb379` two sets of 601 Gio comparisons mixed the arrows,
End, Undo, Redo, Save, reader adjustments, Mute and clicks. Compare
the volume and mute state on disk and in the editor, the edited mark
and whether Undo and Redo are available. Both sets agreed with the
result after letting each action finish. The first grouped actions
between redraws. The second allowed a single frame between groups,
even while a file operation could still be pending.

In the private Linux window, sending the three keys 1 ms apart
wrote 79% for both the fader and the number. The window showed 78%.
With tempo focused, the file held 99 BPM and the window showed 98.
In all three trials the next Undo cleared the edited mark. The virtual
output was silent and reported underruns. These were file checks only.
In [the Mac run at `2c78c81`](https://github.com/EfeKiziltas/syzygo/actions/runs/52713945178)
AppKit also saved 79% between two arrow presses and left the editor
at 78% on both Apple silicon and Intel.

At `2c78c81` a reader could move from notation to a fader faster
than Gio moved keyboard focus. Undo could swallow the next arrow.
It could also miss a mouse click after a reader press. In 53 of 104
sequences the result differed from letting each action finish.
The [focus tests](../internal/ui/nudge_test.go) check the saved
stroke and level, the next Undo and what happens if a track
disappears before the queued click reaches it.
At `d543896` all 104 sequences matched, as did two sets of 760
trials with different gaps between actions. In 32 more trials
using Mac key bindings on Linux, select the tempo, decrease the
volume through accessibility and follow with Undo, Up and Save.
Each file held 81% volume and 100 BPM. Undo returned volume to 80%.
At [`1a1bccd`](https://github.com/EfeKiziltas/syzygo/actions/runs/52717832808)
the same actions in AppKit gave both results on Apple silicon and
Intel. The editor kept focus on volume after Save.

At `1263582`, a toolbar click could overtake a reader adjustment.
Five of the six [toolbar tests](../internal/ui/reader_taps_test.go)
failed. At `42c9b35` all six passed. Another 124 sequences mixed
toolbar and keyboard commands with reader adjustments, Mute and
Undo from four starting points. Of these, 106 had differed from
letting each action finish. All 124 now matched, as did 500 trials
with longer pauses and 500 with single redraws between groups.

With Mac key bindings on Linux, put a click on Save between a reader
decrement and a click on Mute. Then reverse the two edits. The files
held 79% unmuted and 80% muted respectively. In all 64 trials the
editor showed 79% muted and Undo returned to the file.
On [both Macs at `f0ff9f1`](https://github.com/EfeKiziltas/syzygo/actions/runs/52725190603)
AppKit repeated both orders and checked the file after Undo.

At `f0ff9f1` a quick Open, Export or first Save could lose a reader
adjustment. Clicking Save just after typing into a reader selection
could also write the original part. Six of the
[file button tests](../internal/ui/reader_taps_test.go) failed.
After putting the click in order with the text and reader requests,
all passed.

The wider test compared 207 sequences of typing, edits and commands
with the results of letting each action finish. Another 36 tried a
volume change before and after each file button. Three sets of 504
trials checked early filename typing, Cancel and late adjustments.
Use a click, a press and release on separate frames, then a reader
press. All 1,755 trials gave the expected editor and file results.

With Mac key bindings on Linux, put Open between two requests to
lower volume. Vary the redraws between each request, its end of
composition and each half of the click or key press. In all 192
trials, Cancel left the volume at 79%. Command-O returned focus to
the fader. A reader press returned focus to Open. A mouse click
left no control focused. In all 64 mouse timings, Space then started
playback. Undo in a separate pass restored 80%.
At [`590c642`](https://github.com/EfeKiziltas/syzygo/actions/runs/52733011189)
AppKit repeated the click on Apple silicon and Intel. Both confirmed
79% and no focused control after Cancel, then 80% after Undo.

At that revision, 19 of 21 [file input tests](../internal/ui/file_taps_test.go)
failed. A click just after Open could still mute a track. A filename
could change the tempo or a part. Two quick file clicks could open the
wrong dialog. With clicks and keys read in order, all 21 passed.
Another 2,400 trials varied the order of the edits and the redraws
around Open, first Save and Export. All kept the earlier edits and
ignored clicks on covered controls. Stop still worked. In 1,060
trials with early typing, `kit4` reached the portable filename or
was discarded for the native sheet. It never entered the pattern.

In 768 more trials with Mac shortcuts on Linux, decrease volume,
invoke Open, click Mute and request another decrease. Vary the
redraws and open by mouse, keyboard or reader. After Cancel the
ride stayed unmuted at 79%. Undo restored 80%.
On [both Macs at `9c678a4`](https://github.com/EfeKiziltas/syzygo/actions/runs/52736741256)
the AppKit check repeated the late click and adjustment after Open.
Both Macs kept only the change before Open.

At `9c678a4` six of eight [fader tests](../internal/ui/reader_slide_test.go)
failed. Lowering volume through accessibility, saving and clicking
the middle of the fader could write 49%. With the drag in order,
the file held 79%, the editor showed 50% and Undo returned to 79%.
All eight tests passed, including removal of a track with a waiting
click and Undo.

In 28 sequences, compare the file, the live track and each Undo
with the result of letting every edit finish. Nineteen differed
before the change. All matched afterwards. Another 512 trials
varied when the screen redrew during the gesture. Save at 90%
followed by release at 100% kept 90% in the file and 100% in the
editor. Undo still reversed the whole drag. With Mac key bindings
on Linux, 800 more timings matched. In 384 trials at three widths
and two display scales, a press at the left end, Command-S and
release at the right gave 0% on disk and 100% in the editor.
At `a0dceee` [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52740380831/job/163239767059)
and [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52740380831/job/163239767261)
both reopened the 0% file after the release at 100%. The first Undo
restored the earlier reader adjustment to 79%, the second the original
80%. These tests ran from source after the packaging job was cancelled.

At `4298e2b`, a pad, Save and immediate typing could reach the editor
out of order. In a private Linux window, three of eight trials saved
the original part and one missed the typed ghost. After stopping each
edit at the next press, all eight wrote `g.x.x..` and kept `g.x.x..g`
in the editor with the edited mark. The gaps were 1, 8, 25 and 100 ms,
starting with and without focus on the notation. A second run copied
the field after Undo and Redo. All eight gave the saved seven steps
after Undo and all eight steps after Redo.

The [typing and tap tests](../internal/ui/taps_test.go) check what Undo
restores, including a return to the same field and a tempo change just
after Save. In a separate Gio comparison, drawing once for several
actions originally gave different results in 122 of 160 sequences.
All 160 agreed after the change, as did 96 sequences starting with
typing and 336 trials with a redraw during a click.

On Linux under Xvfb a click to the right of the ride notation left the
field unfocused. Gio had reduced its input area to the width of the text.
The [click test](../internal/ui/text_test.go) checks occupied and empty
fields at 820 × 480 and 1200 × 820. In the 1200 × 820 trial window the
same click now places the caret after the final rest. Select All and
`g` replaced the seven steps. Control-Z restored them with the selection
intact, Control-Shift-Z restored the ghost and Save wrote `g` to the
first track of the trial JSON. The same sequence passed three pixels
inside the right border. The tests cover all four margins, Shift-click
and a click above the text after scrolling to the end of a long draft.

At `089d90b` both [hosted Macs](#the-live-beat-in-the-mac-window)
delivered a mouse click in the ride field's right margin. Command-A
followed by `g` changed the track to a single ghost. Command-Z restored
the original steps.

## Keyboard, notices and native title

A file shortcut could open a dialog one frame before its path field
accepted input. In the [Gio checks](../internal/ui/files_test.go)
the first letter now reaches the field after Open, Save, Save As,
each export shortcut and the first Save button press. Escape cancels
each action. The [Sound Lab checks](../internal/ui/lab_test.go) look
for the new dialog and its Cancel button in that same frame.

At `acefd3e`, typing `g` in the selected ride part, pressing Open and
typing `Drum` before the next redraw put `gDrum` in the music. The
[file input tests](../internal/ui/files_test.go) now check for `g`
in the part and `Drum` after the folder name. Undo restores the
folder. Cancel leaves the ghost in place. The tests cover the Open
button, reader press and keyboard shortcut. They also check that the
request for a native sheet keeps the original folder, Save still
reaches disk before a second file command and Escape can cancel
Save As immediately.

At `b05a54f`, selecting step three through accessibility, typing `g`
and opening a file sheet could still let a second reader request replace
the whole part before the sheet appeared. In 54 of 81 Gio trials,
Cancel left just `x` on screen. The [file input
tests](../internal/ui/files_test.go) now check the ghost, the insertion
point and Undo with and without a redraw before Open. All 81 trials
agreed with waiting between actions. The [AppKit check](../internal/native/check_darwin.m)
also sends a keystroke and a whole-line replacement just after Open.

With all seven steps selected, typing a ghost, pressing Save then Open
and sending a replacement before the next redraw could leave the seven
steps on disk. The file tests delay the response from Save, then reopen
the pattern from disk. They check Undo on either side of Save, a change
of audio output and a request to quit with unsaved changes.

At `bf024ec`, Save followed by Open in one frame could still write
the pattern but miss Open when there was no later reader request.
In 27 of 162 Gio trials the sheet did not appear. After the change,
all 162 matched the slower edits, including focus after Cancel. The
[keyboard checks](../internal/ui/files_test.go) type `Kit` just after
Open and add `2` while the write result is held back. They check
that only the filename changes, a failed Save takes priority and
Open stays disabled for new requests during a write.

With a button focused, invoking Save, Undo and Open together could
undo the mute before saving it. The [file tests](../internal/ui/files_test.go)
now check that a muted part is on disk and that Undo has unmuted it
on screen. They also send the commands just as a reader presses Mute
or just after it gets focus. The sheet takes the next letter and Undo.
Cancelling must leave the unsaved change intact.
Across 240 trials in Gio, the reopened file and the unsaved edits
matched the results of waiting after each shortcut. These trials
included Undo and Save after Open and three different starting
points for keyboard focus.

On Linux under Xvfb, typing within 1 to 8 ms of a click on Open at
`acefd3e` put the letter before the folder in five of six trials.
With the ride notation selected the letter could replace the part
instead. After the change, six clicks from the main window, six from
the selected part and six Control-O shortcuts all put `g` after the
folder. Cancelling preserved the seven steps. These checks use the
portable dialog. The [Mac file checks](#menu-actions-and-file-sheets)
exercise AppKit separately.

At `815cf6c`, pressing Return on Tempo, typing `97` and saving before a
redraw could leave the pattern at 100 BPM. After clicking in a part,
letters typed for Open could appear as steps. The [file input tests](../internal/ui/files_test.go)
now check the tempo, the notes and the filename together. They split
the name across a redraw and cancel a simulated Mac sheet before the
next frame. Backspace and Space sent to the sheet must leave the part
intact and playback stopped.

In a private Linux window, clicking Tempo or the notation, typing
`127` or `g`, pressing Control-O and typing `d42` misplaced the filename
four times in twelve attempts at `815cf6c`. In one case `d42` appeared
in the part. After separating the inputs, the twelve trials preserved
the edits and appended `d42` to the folder. A further Gio comparison
placed a redraw at each combination of five gaps, from the click to
the last digit. All 160 trials across five starting positions matched
the expected part, tempo, name and caret.

At `4f40094` the portable dialog could still be visible on the frame
that cancelled it. The next click on a pad was lost. After cancelling
a native sheet, a keystroke just as the editor returned could go to
the start of the part. The [Cancel checks](../internal/ui/dismiss_test.go)
now press a pad on the next frame, type over three selected steps and
undo the change, and open a new Sound Lab draft straight after cancelling
Rename. The sheet reply in this test comes from the test window.

In a Linux window at `b601f0f`, typing `g` immediately after the portable
dialog disappeared put it in the right place in twelve trials, including
over a partial selection. Undo restored the notes. When Quit arrived
again during **Keep editing**, the question could immediately reopen.
The [same checks](../internal/ui/dismiss_test.go) now repeat Quit from
the keyboard, menu and window in both the editor and Sound Lab.

At that revision, 192 of 208 simulated returns from a dialog lacked a
focused control in the first reader update. A previous press could
also take effect if a system sheet came and went between frames. After
retiring the covered controls when the sheet opens and restoring focus
as each control returns, all 208 updates had focus. The
[conflict test](../internal/ui/access_test.go) checks the first update
and rejects an old press. A fresh press must still work.

In the [instrument editor](../internal/ui/maker_test.go) at `b987635`,
clicking **Length** with the tempo selected and typing `1.25` before
the next redraw could change tempo to 125 BPM. The first edit now
belongs to Length. Undo selects the original duration. The same test
covers the instrument name, sound name and name of a saved copy.
Another test tries to open three of these fields together. Only the
first request can initialise the dialog.

In a private Sound Lab window on Linux at `b987635`, a click followed
by typing within 1 to 8 ms lost two of six first letters in the
instrument name, three of six in the sound name and four of six digits
in Length. With the [shared input handling](../internal/ui/text_focus.go),
all 18 edits reached their fields. Escape left the copies of the kit
and supplied instruments unchanged. The [Sound Lab tests](../internal/ui/lab_test.go)
also deliver a reader press, then a name and Return together. Undo
should restore the original sound name and clear the save indicator.

At `3d8a28e`, typing before delivery of the reader press could still
leave the old sound name or knob value selected. In the two windows
51 of 55 early edits or commands differed from waiting for the field.
With the [keys held for the initiating button](../internal/ui/text_access.go),
336 combinations of buttons, focus changes and commands agreed.
Another 384 split the name or duration at different redraws and
checked the resulting field, Undo or Return. The [file field tests](../internal/ui/files_test.go)
also cover typing immediately after pressing Open and cancelling
before the filename appears.

Pressing a button through the reader can open a dialog before keyboard
focus has caught up. In 54 of 60 Gio trials, closing the dialog returned
to the previous control or left nothing focused. With the initiating
button recorded, all 60 returned to it. The
[reader tests](../internal/ui/access_test.go) start on Play and open
dialogs in both windows. Escape and Cancel should take focus back to
the button that opened the dialog. Each question offers one Cancel action.

On Linux, opening `ThreeLimbs.json` in a new trial had failed with
`hreeLimbs.json`. The same typing sequence now opened the pattern.
The test played through a simulated output, switched each track's
Solo on and back off, stopped and exported all three formats.
MIDI and WAV matched Syzygy byte for byte. The score matched the
standalone Go renderer. Quit only updated the trial profile.

[Router tests](../internal/ui/navigation_test.go) traverse an eight-track
window in both directions at 820 × 480 and 1000 × 736. They select each
of the eleven hi-hat techniques, change MIDI notes and verify focus after
a cancelled question. The [hat screenshot](../internal/ui/screenshots_test.go)
at the smaller size shows all four rows with Edge half-open focused and
Pedal Chick selected. The notices fixture leaves the first track usable
with nine notices and both optional panels open.

The [notice tests](../internal/ui/notices_test.go) look for the same
focused control on the first frame of a message and after it expires.
At `197e20d` a focused control disappeared for one frame in 189 of
510 trials as the list got shorter. Scrolling before drawing kept it
visible in all 510 trials across the two windows. The [long message
test](../internal/ui/scroll_test.go) reaches the last line by keyboard,
scrolls back through the reader and checks that a late adjustment cannot
move the list underneath. A separate Gio render showed the final
filename at the bottom of the message after End.

At `8398bf2`, a repeated Space or Return could follow focus from Mute
to Solo. Holding Stop over a device change could start the new output.
The [button](../internal/ui/navigation_test.go) and
[output checks](../internal/ui/view_test.go) now require a fresh press.
They also check that releasing Space in another window leaves the
next press available. A separate Gio run checked 2,360 cases of focus
on surviving controls through Undo and Redo in the editor and Sound Lab.

On an isolated X11 display with repeat at 25 Hz, the window title
showed an edit in 11 of 32 observations while holding Space on Solo.
With [detectable repeat](../internal/native/repeat_linux.go) requested
on the window's connection, none of the 32 observations showed an edit
for either Space or Return. Releasing the key turned on Solo. Holding
Space on Mute and tabbing to Solo left both off until a fresh press.
Each run saved the expected track settings and quit normally.

Releasing a key with different modifiers could hide the next Stop,
Quit or track move and merge two volume changes in Undo. The
[release tests](../internal/ui/release_test.go) cover events in the
same frame or separate frames, changing focus and leaving the window.
In an X11 trial, releasing Space with Shift left the next Space free to
stop playback. Two Down presses took the ride from 80% to 78%. One
Undo restored 79%. Releasing Control before Q, cancelling Quit and
trying again brought back the question. The saved pattern read 79%.

On [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52521895605/job/162493648030)
and [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52521895605/job/162493648079)
at `3d79e8f` the AppKit window held Space on Mute, moved focus to
Solo with Tab, then received a repeat and release. Neither track
setting changed. A fresh press turned on Solo and Undo restored
the clean pattern.

At `fc8d160`, Shift-Tab from Open could skip the overview. At 16
tracks the disabled Add row could block Tab in both directions.
The [Tab tests](../internal/ui/navigation_test.go) cover that last
track and the overview at both target sizes. A separate Linux run
checked 19,152 stops in both directions across 13 editor and Sound
Lab states at four window sizes and two scales. Each focused control
was visible to the reader. Up to 80 reverse Tabs delivered together
landed on the same control as individual presses.

The [wheel check](../internal/ui/scroll_test.go) keeps focus on a
visible control and transfers it to the scrollbar once clipped. In
an 820 × 480 X11 trial, Shift-Tab from Open reached **Next beats**.
Return advanced to beats 15–28. After scrolling past Mute with Space
held, neither release nor a fresh Space changed the pattern or started
playback. The [resize tests](../internal/ui/viewport_test.go) keep
the original control in view, including after a cancelled file
request. On Linux, 24 combinations of two sizes, four starting
controls and three cancellations returned to the original control.
They covered the Open sheet reply, portable Open dialog and Quit
question. Separate checks kept the text and selection in track 15's
volume and notation fields at four scales.

The Linux desktop run at Syzygo revision `bdeb018` used an isolated
configuration folder, Xvfb and an ALSA null device. With a disposable copy
of the reference pattern open, an X11 observer counted changes to
`_NET_WM_NAME` for 2.6 seconds during playback, one pad edit, Undo and Stop.
It saw exactly two changes. The name went from `Test.json — Syzygo` to
`Test.json • — Syzygo` and back. The actual window exported MIDI and WAV
byte for byte equal to the independent reference files. Its SVG matched
the standalone Go renderer for the same named input. The window then
handled normal Quit and wrote the session without changing the source file.

## Six output rates

The [independent comparison](../internal/synth/reference_test.go) at
Syzygo `288aaa7` matched 76,768,380 finite float32 values on Linux amd64.
The capture used the pinned Rust revision's 36 kit sounds at 44,100,
48,000, 88,200, 96,000, 176,400 and 192,000 Hz. This covers the full
ghost, stroke and accent and the two separate contacts for each strength.
The [quality tests](../internal/synth/check_test.go) also check the
loudest part of each attack, the join to its tail, the last sample, the
first 10 ms and how much the sound brightens at each strength. A separate
[mixer test](../internal/audio/contacts_test.go) checks the gains and
contact rotation through a tempo change, move, preview and restart.
These are signal comparisons. Listening on real equipment is outstanding.

To reproduce the binary fixture, use a temporary archive of the reference
and make `SoundSet::alternatives` public in that copy for observation.
In a `syzygy-document` example, loop over the rates above, then
`Kit::shipped().sounds` for Kick, Snare, HiHat, Ride, Cowbell and Tom.
Iterate each family's slots in order and call `design.sounds(rate)`.
For each `Step::strengths()` entry, write `set.of(step)` followed by
each of `set.alternatives(step)`. Write a little-endian uint32 sample count
before each little-endian float32 sequence, with count zero for each
missing alternative. Set `SYZYGO_REFERENCE_CONTACTS` to the file path
and run `go test -count=1 -v -run TestRustContacts ./internal/synth`.

### Preparing the first groove

The [starter benchmark](../internal/app/output_test.go) prepares
the four sounds from an empty cache. In a Linux CPU profile at
`65dc18b` across rates from 8 to 192 kHz, advancing the
[ringing modes](../internal/synth/ring.go) accounted for 40% of CPU
samples and [normalising the layers](../internal/synth/sound.go) for
23%. Indexing the coordinates avoids a copy on every sample. Comparing
the magnitudes in their unsigned representation needs one comparison
per sample when finding a peak.

On Linux amd64 with Go 1.27.5, run both versions on the same core
with `GOMAXPROCS=1`. Vary their order in 11 pairs per rate. Each
run prepared four starters at 44.1 or 48 kHz, one at 192 kHz.
These are median elapsed times per starter, in milliseconds.

| Rate | At `65dc18b` | At `3251afa` | Faster in |
| --- | ---: | ---: | ---: |
| 44.1 kHz | 257.5 | 204.1 | 7 of 11 |
| 48 kHz | 219.3 | 184.5 | 6 of 11 |
| 192 kHz | 1,015.0 | 851.0 | 8 of 11 |

Both versions used 80 allocations per starter. Other tests shared the
host. At 48 kHz the new times ranged from 109 to 422 ms. This measures
preparing sounds, separate from the delay at the output.

After both changes, all 76,768,380 samples matched the Rust capture
above. A separate comparison with `65dc18b` included all kit sounds,
the three metronomes and 45 custom designs per rate. Use the six
reference rates and 8,000, 16,000, 22,050, 32,000, 47,999 and
50,000 Hz. The lengths and float32 bits matched for 176,118,027
samples, including the contacts. Under Linux ARM64 emulation the
8 and 48 kHz runs matched for all 12,014,320 samples. The
[boundary checks](../internal/synth/sound_test.go) failed in isolated
copies when the sign mask was omitted or either threshold for fading
partials was moved past equality.

#### Four samples at a time

The [oscillator](../internal/synth/ring.go) now reads the coordinates
for one mode, advances four consecutive samples and writes them back
once. The eight modes still contribute to each sample in the same
order. This keeps the existing worker and scratch buffer. A separate
experiment with two extra workers needed another 1.34 MB for the first
groove at 48 kHz and gave inconsistent timings on a shared host.

With Go 1.27.5 on Linux amd64, run the [starter benchmark](../internal/app/output_test.go)
with one Go processor on the same core. Shuffle the three rates and
alternate the two builds in 21 pairs per rate. Use four preparations
per run at 44.1 and 48 kHz and one at 192 kHz. Here are the median
times per groove in milliseconds.

| Rate | At `08da3f7` | At `dfeb83d` | Faster in |
| --- | ---: | ---: | ---: |
| 44.1 kHz | 130.2 | 115.8 | 18 of 21 |
| 48 kHz | 137.9 | 108.2 | 21 of 21 |
| 192 kHz | 473.0 | 473.9 | 16 of 21 |

Both builds needed 80 allocations per groove. The host also ran
sample comparisons. The two medians at 192 kHz were within 1 ms.
None of these timings measures delay at a device.

In an earlier trial the ARM64 compiler combined the multiplication
that advances the attack with the subtraction for the next sample.
The [soft attack test](../internal/synth/sound_test.go) caught this at
sample six in Linux ARM64 emulation. Rounding the envelope to float32
before the subtraction restored the previous values. The test for
partial blocks also checks pitch and decay at the last sample.

After the correction all 76,768,380 samples matched the Rust
capture on Linux amd64. The comparison with the previous Go
oscillator matched all 176,118,027 samples across the 12 rates above.
At 8 and 48 kHz all 12,014,320 samples matched across Linux amd64
and emulated ARM64, including the custom designs and click sounds.

## Kit and groove comparison

On Linux amd64, Syzygo at `0df6779` generated 114 patterns. A temporary
build of [Syzygy v2.1.0](compatibility.md#reference) loaded, saved and
reopened each, checking equality of the two Rust models. It rendered
`WavFile::of` with a fresh `SoundLibrary` per pattern and `MidiFile::of`
from the loaded model. All 114 WAV and 114 MIDI files matched the Go
exports byte for byte, including headers and tails. That covers
16,256,079 mono frames per application at 48 kHz, 16 bits.

[TestListeningSet](../internal/export/listening_test.go) checks the
reference digests in ordinary full test runs. Each digest covers a family
in kit order, or the six grooves in the order below. Feed each whole WAV
then its MIDI file to SHA-256 without separators. To keep a fresh set of
patterns and exports for [listening](macos.md#compare-the-sounds), run

```sh
SYZYGO_LISTEN_DIR="$(mktemp -d)" go test -count=1 -v -run '^TestListeningSet$' ./internal/export
```

The test prints a new folder. Each of the 36 kit sounds has an accent at
100 BPM, then `ggggxxxxXXXX` in sixteenths at 140 BPM and eighths at
164 BPM. The first two grooves are the starter and the three-limb check
at 100 BPM. Grooves 03 and 04 cover hi-hat closures and a five-part mix
at 140 BPM. Grooves 05 and 06 repeat those at 164 BPM on the slower grid.
Matching bytes do not establish how the output sounds on a particular Mac.

## Live loops across six rates

On Linux amd64 the [live loop test](../internal/export/listening_test.go)
using the player at `a1f9618` matched all 224,603,622 frames from
[Syzygy v2.1.0](compatibility.md#reference). An additional local check
compared the uncompressed bytes directly. Both players ran the same
114 patterns for two cycles apiece. The second pass includes the sound
of the previous cycle ringing across the repeat. This checks the live
mix before a device receives it, including rolls and hi-hat closures.

At `fbe4429` a Linux arm64 build with Go 1.26.12 ran all six rates under
QEMU. The hashes matched the same 224,603,622 frames. This tests the arm64
arithmetic in emulation. It says nothing about device timing.

| Sample rate | Mono float32 frames |
| ---: | ---: |
| 44.1 kHz | 15,363,772 |
| 48 kHz | 16,722,490 |
| 88.2 kHz | 30,727,546 |
| 96 kHz | 33,444,908 |
| 176.4 kHz | 61,455,054 |
| 192 kHz | 66,889,852 |

The usual full suite covers the first two rates. To repeat all six, run

```sh
SYZYGO_ALL_RATES=1 go test -count=1 -v -run '^TestLiveLoops$' ./internal/export
```

To reproduce the reference, use the [listening files](#kit-and-groove-comparison)
in bytewise filename order, taking just `*bpm.json`. Use one Rust
`SoundLibrary` per rate. For each file, load the model, call `arrange`
with its `Snapshot` and require no problems. Start a fresh `Mixer` with
the recorded tempo and master strip. Set the arrangement, start the
sequencer and render `frame_at(cycle * 2, tempo, rate)` frames in blocks
of 256, shortening the last. Hash each rate's concatenated mono float32
samples as little-endian bytes without headers. Go uses 1, 127, 256, 511
and 997 frames in turn to exercise different callback boundaries.

## Stop and restart

The [transport comparison](../internal/app/transport_test.go) checks the
actual samples either side of Stop, including a change from the Bright
ride to the Dark one. On Linux amd64 all 352,146 frames matched
[Syzygy v2.1.0](compatibility.md#reference) across the six rates above.
Use `SYZYGO_ALL_RATES=1 go test -count=1 -run TestRingingAfterStop ./internal/app`
to include the four higher rates.

To reproduce the reference, use a fresh Rust mixer per row and the
starter at 100 BPM. For a ride on its own keep just the first track
with its original volume, steps and identity. Use `strike(0, Step::Accent)`
for Listen. Each number is the frame count to render after that action.

| Parts | Actions in order |
| --- | --- |
| Starter | Play 256, Stop 50,000, Play 145, Stop 29, Play 3,072 |
| Bright ride | Play 256, switch to Dark 17, Stop 512 |
| Bright ride | Play 128, Stop 64, switch to Dark 211, Play 1,024 |
| Bright ride | Listen 888, Play 932 |
| Bright ride | Play 11, Stop 512, Listen 634 |

Render up to 256 frames per call, shortening the last buffer at each
action. Hash all five rows together in order at each rate, as above.
The Go test uses buffers of up to 511 frames. The
[full-cycle comparison](../internal/app/files_test.go) stops the live
starter just before it repeats and checks its entire decay against WAV.

The [audition test](../internal/player/preview_test.go) also checks the
first sample after turning down a fader in silence. Previously a hit
at 0.25 started at 0.24896 even after the 5 ms ramp should have finished.
With the track or master slider at 50% the sample is now 0.0625.

After a long Stop or before the first Play, the mixer used to jump
straight to the new settings. The [idle test](../internal/player/idle_test.go)
changes both faders and both EQs, then presses Play or Listen after 0,
48, 239, 240 or 512 frames at 48 kHz. A separate comparison with Syzygy
used the kick alone, on opening, two seconds after Stop or two seconds
after a preview. Edits to the track, the master or both took effect
immediately before the next hit, about 1 ms earlier or just over 5 ms
earlier. All 94,707,144 samples matched across the six rates.

[Listen on a written stroke](../internal/audio/contacts_test.go) used to
lose the requested accent. At 150 BPM, press Listen exactly one sixteenth
after Play (one tenth of the sample rate in frames). Try an accent, stroke,
ghost and rest on the snare, then together on snare, ride and kick. Include
the open hat and pedal chick in both orders. All 1,701,570 frames of these
checks matched Syzygy v2.1.0 at the six rates. A separate 16-track run at
375 BPM, with 32 strokes per beat, bursts of previews and edits to ringing
tracks, also matched on all 2,510,032 frames.

While stopped and while playing, request a ride and a hi-hat together.
Set the ride level to zero and restore it before the device asks for a
buffer. Previously the ride sounded too. The [player check](../internal/player/preview_test.go)
also asks for Listen at zero and moves the silenced track. The
[session check](../internal/app/preview_test.go) lowers the level while
a worker is preparing sounds. The revised player matched Syzygy on
2,323,984 samples across the six rates, including a fresh Listen after
the fader came back up.

## Three-limb playback at six rates

The [audible check](macos.md#check-playback-and-output-delay) uses the
[three parts from the Rust smoke example](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/examples/smoke.rs).
On Linux amd64 the [live output test](../cmd/syzygo/audio_test.go) at
`edc6e1e` matched all 1,934,100 reference frames across 44.1, 48, 88.2,
96, 176.4 and 192 kHz. It checked the output before PCM quantisation,
including mono, stereo and six-channel devices, and the five-beat
position at three seconds. These were in-memory outputs.

To reproduce the reference digests, keep the example's kit lookup and
`Arrangement::new` with the same tracks, sounds and 100 BPM tempo. In
an isolated copy, use a fresh `syzygy_audio::Mixer` per rate. Set the
arrangement and call `play` on its sequencer. Render exactly three seconds
in 256-frame buffers, shortening the last one if needed. Take SHA-256
of the little-endian mono float32 bytes with no header. The Go test uses
256, 1, 511, 127 and 2,049 frames in turn and compares each channel
with the mono samples used for [the check after Stop](../internal/app/smoke.go).
Count only buffers accepted during playback, skipping initial silence.

The last reading can fall part-way through a buffer. For example, at
48 kHz with 256 frames per buffer, the first 562 buffers give 143,872
of the 144,000 frames. The command allows one more wait for the missing
frames plus one period, capped at 300 ms. The [last buffer test](../cmd/syzygo/audio_test.go)
covers a late arrival, a stall, a lost device and a missing kick at
2.4 seconds. Across six rates, seven buffer sizes from 64 to 2,048
frames and three starting positions, all 126 simulated outputs matched
the three-second reference. The check flagged all 18 combinations
with a simulated output delay above 20 ms.

At `5e0b1ff` the command read the final underrun count while the output
was still running. In one Linux trial the virtual device reported one
more underrun 317 ms after Stop, during the comparison. The [command
test](../cmd/syzygo/audio_test.go) now simulates an underrun on the last
callback. After moving the comparison past device closure, all 16 runs
at 48 kHz matched the virtual device's counts, including two forced
underruns. All 16 mixes matched the reference.

At `b9617a3`, muting one or two tracks between readings in the last
second went undetected in all 36 combinations of parts and rates.
The earlier comparison stopped at two seconds. Comparing all three
seconds caught all 36 changes.

At 48 kHz, all six ways of muting one or two of the three tracks still
passed the peak checks at `b3b68c1`. The comparison caught each of
those six omissions at all six rates in a simulated output. The full
mix matched at every rate through both the command and the editor on a
virtual Linux output. The virtual clock also reported underruns. The
comparison cannot tell whether the device played every sample on time.

Offscreen Gio checks at `83dfd0a` and `e318ef3` followed all three rows for 60
sixteenths. Each rendered the start, then each boundary and the sample
immediately before it with 13 ms of simulated output delay. At each
rate it compared the pixels above all 12 pads with the stopped window.
All 726 frames highlighted exactly the expected three pads, including
the return to three accents at nine seconds. The six cases covered
both themes, 820 × 480 to 1200 × 820 points and 1× to 2× scaling.

## Streaming WAV

At `b57909e` on Linux amd64, `SYZYGO_LONG_WAV=1 go test -count=1 -v -run
TestThirtyMinuteWAV ./internal/export` wrote 172,896,044 bytes in 21,107
writes. The largest write was 8,192 bytes. The process allocated 8,560
heap bytes between readings of `runtime.MemStats.TotalAlloc` around the
writer. This used 3,600 quarter notes at 120 BPM with a short synthetic
hit and a one-second tail, a counting writer and no sample decoding.
The ordinary tests include a writer failing on its third call, excessive
and overflowing spans and invalid rates before the first byte.

## Count-in and playheads

The [reference wording tests](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/document/src/model/wording_tests.rs)
count from one in each bar of the lead-in, then continuously through
the groove. With 256 frames queued at 48 kHz, a Gio comparison checked
two bars of count-in followed by 42 beats for each bar length from
1 to 16. At `09d92aa` the label disagreed 800 times in 944 readings.
It counted down during the lead-in and restarted at each bar whilst
playing. The [updated display](../internal/ui/transport.go) passed all
944 readings. In the compact [rendering check](../internal/ui/frame_test.go)
each of the 16 dots lights in turn. On **Beat 17** the first lights again.
Earlier Mac results below used the previous numbering.

With the counter change at `6db11df` the Linux editor at 820 × 480
showed 1, 2, 3 twice at 60 BPM, then beats 1–7. The six-step ride
stayed still through the lead-in, visited all six pads and returned
to the first. Stop cleared the highlight. The pattern file stayed
unchanged. This was a virtual output with 35 underruns in the
playback session.

The [silent Mac playback test](../internal/native/playback_darwin_test.go)
also follows a two-bar lead-in and checks that every track waits.
In a Linux simulation the same checks passed all 588 readings with
64, 127, 256 and 512 frames per buffer, 35, 250 and 510 ms between
draws and seven rates from 8 to 192 kHz. A 745 ms interval missed the
first click and failed as expected. Allow time for the sounds to load
before the first frame of playback. At 176.4 kHz the simulation could
draw 480 idle frames before the preparation worker finished.

At `6db11df` the [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52765391556/job/163316889605)
and [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52765391556/job/163316889625)
tests read **Count-in 1** through **Count-in 4**, then **Beat 1**
through **Beat 5**, from AppKit with an in-memory clock. Both also
read the live tempo warning for a 1,050-beat cycle and the restored
42-beat summary after Undo. In the rendered editor on Core Audio,
AppKit read **Beat 17** at 16.014 and 16.032 elapsed beats respectively.

The [fraction tests](../internal/music/music_test.go) cover singular
units below one. For a single eighth note in 4/4 the overview reads
**½ beat** and the link also shows **⅛ bar**. The [SVG test](../internal/export/svg_test.go)
checks both the printed subtitle and the description.

At 139 BPM and 48 kHz, step two falls at frame 5,179.856 and rounds to
5,180. [Switch Own BPM off](../internal/audio/mixer_test.go) at that frame
and only the track already on the master clock sounds. Switching it on
or changing the independent tempo keeps both hits. A snare comparison
with Syzygy v2.1.0 at 13 tempos and six rates matched all 3,527,992 frames
after correcting the equal-tempo case.

At 100 BPM with 256 queued frames at 48 kHz, subtracting two rounded
beat positions put the start of bar two at 3.9999999999999996 beats.
The [player](../internal/player/player.go) now publishes whole ticks.
The [clock](../internal/audio/clock.go) subtracts the delay first,
including across the boundary between the count and the groove. At
137 BPM that boundary can fall between frames. The clock keeps the
actual number of ticks played during the count.

The [position tests](../internal/player/output_test.go) compare each
displayed position with the renderer one buffer earlier, across 499
buffer sizes at each of six rates with a separate track at 217 BPM.
The [accessible readout](../internal/ui/access_test.go) keeps “Count-in 4”
in 4/4 until the first hit reaches the output. A [bar change](../internal/audio/click_test.go)
from four beats to three accents the last three-beat bar before the
groove, preserving the original four-beat count.

At `fd82da5` with 600 frames queued at 48 kHz, changing from 100 to
260 BPM put the playhead at 4.981 beats when the output had reached
exactly five. The newest buffer held 256 frames. The previous 344
still belonged to the old tempo. The [tempo tests](../internal/player/tempo_test.go)
check the exact boundary at all six rates and change the tempo and
row order on every buffer during a count and the following groove.
Switching a 200 BPM part back to the master clock in a folded view
could also delay its new highlight by 130 ms. The
[window](../internal/ui/redraw_test.go) checks the next frame in
16.7 ms until the queued change reaches the output.

Two extra Linux comparisons advanced a separate Go mixer one frame at
a time, with and without a count-in. Each run checked 780 buffers at
each rate, with eight delays per buffer. The master and four tracks
changed tempo or position between buffers. The first run used 128–895
frames per buffer, the second 256–1,023. All 149,760 readings matched
the recorded positions, including a queue of 3,837 frames at 192 kHz.
These comparisons exercise the display clock independently of the
[checks against Syzygy](#live-loops-across-six-rates).

At `ebcde78` the [Core Audio check](../internal/device/clock_darwin_test.go)
halved the master tempo from 300 to 150 BPM twice while a track
continued at 300 BPM. Both the [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52503467931/job/162431568554)
and [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52503467931/job/162431568624)
jobs saw one reading at the old tempo in the first check and three in
the second. The displayed clock followed the audio on both sides of
the change. These checks used silent tracks on hosted Macs.

At `34d2b26`, a separate comparison with Syzygy v2.1.0 applied edits one
frame before, on and one frame after the first downbeat following a
two-beat count. The 13 cases covered master and track tempos, bar length,
count length, click sound, volume and routing, switching off the click,
Listen, grid, mute and a combined edit with a track move. All 51,196,080
mono samples matched across five tempos (241, 313, 375, 399 and 400 BPM)
and the [six output rates](#six-output-rates).

The [playhead test](../internal/music/music_test.go) checks the first
128 boundaries of every supported tuplet. It checks each boundary and
the nearest representable position on either side. For instance, the old
3:1 calculation could move a step early just before beat 1⅔.

## Playback delivery

At `6b22811` the [delivery test](../internal/player/player_test.go)
withholds the first callback for 40,000 complete updates. The first
render uses the last strip, tempo and sound exactly once. A further
20,000 changes including previews cannot prevent Stop from clearing
the accepted request before the next buffer. A repeated Stop with two
subsequent updates costs zero allocations. An [unchanged editor frame](../internal/app/output_test.go)
also costs zero allocations in `Session.Flush` with an active WAV source.

The [replacement test](../internal/app/output_test.go) delays an actual
recording read, replaces a 44.1 kHz player with one at 96 kHz and changes
the tempo and a strip before the read finishes. The new player stays
silent until a fresh Play. Its sample length, kit sound, practice click,
filters and master then agree with an independently prepared 96 kHz mix.

The Go player accepts one complete atomic request. It has no separate
slots for strips or Stop. An occupied preparation worker can prevent a new
plan or Play from being submitted. At `9060374` the
[blocked-read tests](../internal/app/delivery_test.go) held that slot,
changed tempo, preset, strip, master and metronome, moved and deleted
tracks and observed the old mix continuing. The next accepted plan used
the current settings together. No removed strip or obsolete warning
appeared. The original click and unaffected sounds were reused.

Play retries on the next frame and then at 50 ms intervals. A fake
clock checked both sides of each deadline. Even 1,000 unchanged frames
before the first callback produced just one accepted Play. Stop cancelled
100 pending starts during one read. Only the original hits rang out,
including the short fade when a track was removed.
[Resource retirement](../internal/player/player_test.go) exercises Stop
during 2,048 changes of sound with collection running. At `d596584`
the [command tests](../internal/ui/menu_test.go) also cover a menu press
coinciding with Space, another menu event, a button click or an assistive
press and a late duplicate after the first callback.

### Window delivery cost

The [delivery benchmark](../internal/app/delivery_test.go) ran five times
on Debian 13, AMD EPYC 9V74, CPUs 0–3, Go 1.27.5, `GOMAXPROCS=4`, regular
optimised builds. Each run used three synthesised sounds and a WAV, one
read in total. The checks after the timed loop verified sample reuse and
the final strip in the rendered plan.

| Work on the window thread | Median per operation | Allocations |
| --- | ---: | ---: |
| Frame before the retry is due | 90 ns | 0 |
| Retry while the file read is blocked | 111 ns | 0 |
| Play accepted, awaiting first buffer | 201 ns | 0 |
| Playing, unchanged | 198 ns | 0 |
| Fader edit including history and publication | 3.35 µs | 4 (2,464 bytes) |

These are application updates. Rendering a Gio frame and mixing an
audio buffer have separate costs.

### Editor layout

The [frame benchmark](../internal/ui/frame_test.go) uses an in-memory
playback report and the same Gio input router and accessibility tree
as the window. It times layout and routing. Mixing, GPU drawing and
AppKit publication are outside the measured loop. Rebuilding an
unchanged accessibility tree for AppKit would fail the check.

At `e3b241f` a profile showed one Gio icon repeatedly rasterised as
an 18-point arrow, a 15-point arrow and a 21-point arrow. Each window
now keeps the [drawings for its current scale and theme](../internal/ui/icon_test.go).
It also reuses step descriptions until the step or track number changes.
The [input test](../internal/ui/frame_test.go) shortens a part, moves
it, restores the steps and presses the original pad. All 27 [window captures](../internal/ui/screenshots_test.go)
matched byte for byte before and after the change.

Five runs of 1,400 frames alternated the two builds on the same Linux
host with Go 1.27.5 and `GOMAXPROCS=2`. These are medians per frame.

| Window | Bytes before → after | Allocations before → after | Layout time before → after |
| --- | ---: | ---: | ---: |
| Starter, 1200 × 820 | 82,883 → 8,864 | 494 → 284 | 1.49 → 1.24 ms |
| Starter, 820 × 480 | 53,538 → 8,352 | 455 → 275 | 1.44 → 1.51 ms |
| 16 tracks with settings open, 820 × 480 | 39,649 → 7,832 | 405 → 305 | 1.04 → 0.80 ms |

Memory use fell in every run. Timings varied on the shared machine.
For example, the compact starter took 1.22–1.96 ms before and
1.30–1.69 ms afterwards. Total process CPU time per frame including
setup fell from 1.76 to 1.51 ms for the large starter, 1.76 to 1.62 ms
for the compact one and 1.40 to 1.09 ms with settings open.

The AllPads case fits 16 tracks of 32 steps at eight steps per beat
in a 2100 × 1700 window. It checks all 512 pad descriptions are present.
The [row controls](../internal/ui/tracks.go) now retain just the track
ID for edits. The [overview](../internal/ui/overview.go)
draws down to the window edge after Gio has positioned the list. Its
heading and controls remain available for keyboard navigation.

Six runs of 600 frames alternated each pair of revisions on Linux with
Go 1.27.5 and `GOMAXPROCS=2`. The table shows median bytes allocated per
frame. The same benchmark ran against the earlier code at `f41a16c`.

| Window | `f41a16c` | Row controls at `f2b54e5` | Overview at `c962bd7` |
| --- | ---: | ---: | ---: |
| Starter | 8,880 | 7,544 | 6,472 |
| Compact | 8,368 | 7,032 | 5,944 |
| Settings open | 7,832 | 6,632 | 6,632 |
| All 512 pads | 23,498 | 18,593 | 15,312 |

With all pads visible the median layout time fell from 14.97 to
12.28 ms in the second comparison. The ranges overlapped at
10.79–19.96 and 6.90–19.59 ms. All 27 standard captures matched.
Another 66 comparisons of the dense pattern at six window sizes
matched in pixels, scroll position and accessibility data. The
[hover test](../internal/ui/overview_test.go) keeps the pointer still
and scrolls from the ride to the kick and back. The hint used to keep
describing the ride even when the pointer was over the kick.

At `806c2e8` each row keeps its [Gio drawings](../internal/ui/pads.go)
until the steps, spacing, colour, display scale or theme change.
Focus, hover and the playing step still update on every redraw.
All 27 standard captures and all 66 dense comparisons matched.
The [drawing test](../internal/ui/pads_test.go) checks the first
frame after each change and the next frame against a fresh drawing.

A Linux comparison with `56afbf3` alternated the row layouts in one
process on one CPU. Each frame included 800 samples of playback at
48 kHz, layout, input and accessibility updates. Across 39 pairs of
three-frame runs with all 512 pads visible, the median ratio of new
to old CPU time was 0.84. The new layout took less CPU time in 30
pairs. Both allocated 15,136 bytes per frame. With the compact settings
panel open the ratio was 1.00. These timings exclude the GPU and
physical audio device.

At `0e37cb5` the [track controls](../internal/ui/tracks.go) reuse
their names and descriptions between changes. Six alternating runs of
500 frames compared `BenchmarkEditorFrame` with `515677b` on Linux
using Go 1.27.5 and `GOMAXPROCS=2`. These are medians, rounded to the
nearest eight bytes for memory.

| Window | Bytes allocated per frame | Allocations per frame |
| --- | ---: | ---: |
| Starter | 6,624 → 5,088 | 241 → 153 |
| Compact | 6,096 → 4,576 | 227 → 139 |
| Settings open | 6,736 → 5,968 | 277 → 233 |
| All 512 pads | 15,832 → 8,736 | 761 → 361 |

Across three pairs of runs the median heap retained after four frames
and garbage collection grew by 352 bytes for the starter and 1,320
bytes for all pads. With playback advancing by 800 samples per frame,
the median ratio of new to old CPU time ranged from 0.94 to 1.01 across
these four layouts in 100 paired trials each. There was no consistent
speed change. All 27 standard captures and 66 dense comparisons matched.
The [test for moving a part](../internal/ui/frame_test.go) checks nine
controls, changes the repeat length and undoes the edits.

#### Following the cycle

The [cycle overview](../internal/ui/score_page.go) at `7a317cf` records one
visible page per window. Moving the playhead reuses the ruler, marks and
lanes. A changed note, page, colour, mute, solo or display scale redraws
them. A pointer over a marked score still checks the current hit after a
scroll. The [drawing test](../internal/ui/score_page_test.go) compares
the result with a freshly recorded picture. All 27 standard captures and
66 dense views matched the previous pixels, with the same scroll positions
and accessibility data in the dense views.

The [Score case](../internal/ui/frame_test.go) scrolls the 512-pad
pattern to its 16 lanes and conflict marks. With the same benchmark at
`56732d5` and `7a317cf`, six pairs of 500-frame runs alternated which build
went first on Linux with Go 1.27.5 and `GOMAXPROCS=2`. Median layout time
fell from 3.83 to 1.80 ms in Score and from 1.71 to 1.50 ms in Starter.
Score was faster in five pairs and Starter in four. Score still allocated
1,384 bytes in 55 allocations per frame. Starter went from 153 to 148
allocations.

In a separate check, each frame advanced the in-memory mixer by 800
samples, reported output, laid out the window and collected reader
updates. Six pairs of windows ran 16 paired batches each on one logical
CPU. The median ratio of new to old process CPU time was 0.53 for Score
and 0.76 for Starter. With the score off screen it was 1.00 for Compact
and 1.01 for AllPads. These checks exclude GPU drawing, AppKit and the
audio device.

#### Control labels

At `a0dceee` the length of a 1.25-second sound reached AppKit as
1.25 s. Gio described the slider as 125 with limits of 5 and 600.
At `03c2db3` the [slider test](../internal/ui/labels_test.go) checks
1.25 s, the range 0.05–6 s and the next step to 1.26 s. Other tests
change the recording, preset, volume, name, track order and number
of tracks, then undo the edits. The [cycle test](../internal/app/alignment_test.go)
shortens the ride and checks that Undo restores both descriptions.

The window now keeps one reading per control and the session keeps
one cycle summary. For each [layout](../internal/ui/frame_test.go),
compare `a0dceee` and `03c2db3` in 64 paired runs on Linux with
Go 1.27.5 and `GOMAXPROCS=2`. Alternate which build goes first. Use
24 frames per run, or five with all pads visible. These medians
include layout and reader updates for one playback report. Bytes
are rounded to the nearest eight.

| Window | Bytes allocated per frame | Allocations per frame |
| --- | ---: | ---: |
| Starter | 5,088 → 2,104 | 148 → 56 |
| Compact | 4,576 → 1,592 | 139 → 47 |
| Settings open | 5,968 → 3,160 | 233 → 150 |
| All 512 pads | 8,736 → 3,048 | 361 → 83 |
| Score | 1,384 → 1,008 | 55 → 33 |

With the same runs alternating the ride between 71% and 72% on
every frame, allocations fell from 153 to 66 in Starter and from
365 to 92 with all pads visible. Across both sets the median ratio
of new to old process CPU time ranged from 0.89 to 1.02. These
checks exclude GPU drawing and audio rendering.

After four frames and two garbage collections, the median increase
in retained heap across 11 pairs of fresh processes was 4,728 bytes
in Starter and 24,432 with all pads visible. This separate comparison
used `GOMAXPROCS=1`. All 27 standard captures matched. So did the
pixels, scroll positions and AppKit descriptions of 66 dense views.
Allowing for the extra units in Gio, 72 input maps matched at
1,348,860 sampled positions.

### Drawing a complete frame

During playback, Gio used to turn the same rounded borders and cymbal
rings into vertices on every frame. At `b2fae90` the [window](../internal/ui/paths.go)
keeps the paths it used in the current and previous layouts. A border
can change colour or line width without changing its path. Instrument
drawings include the sound family, pixel bounds and colour. The
[drawing checks](../internal/ui/paths_test.go) compare each with fresh
paths after changes to size, position, family, appearance and display
scale. All 27 standard captures matched `0b09cdb` byte for byte. The
same 66 dense views also matched in pixels, scroll position and
accessibility data.

The [drawing benchmark](../internal/ui/frame_test.go) at `ec9de86`
includes layout, input, accessibility, Gio drawing and reading the
picture back into memory. Each test uses one fixed playback report.
Six pairs of runs alternated which build went first. Each used four
warm-up frames and nine timed frames per window. Both ran the same
benchmark on Debian 13, AMD EPYC 9V74, CPUs 0–2, Go 1.27.5, `GOMAXPROCS=2`,
Mesa 25.0.7 with two llvmpipe threads and offscreen EGL.

| Window | Bytes per frame before → after | Allocations before → after | Time before → after |
| --- | ---: | ---: | ---: |
| Starter, 1200 × 820 | 4,959,653 → 57,608 | 16,762 → 644 | 277 → 282 ms |
| Starter, 820 × 480 | 2,919,888 → 27,120 | 9,971 → 330 | 150 → 115 ms |
| 16 tracks, settings open, 820 × 480 | 3,093,831 → 28,729 | 10,638 → 390 | 127 → 93 ms |
| All 512 pads, 2100 × 1700 | 8,897,059 → 77,624 | 29,559 → 1,101 | 505 → 515 ms |

The table shows medians. Go allocated at least 98% fewer bytes in each
layout. Time varied widely on this shared machine. For instance, the
512-pad view took 417–772 ms before and 359–879 ms after the change.
Both large layouts were faster in three of the six pairs. The two
compact layouts were faster in five and four pairs respectively.
Median process CPU time for all four windows, including setup, was
30.9 seconds before and 31.6 seconds afterwards. These software
rendering times leave the Mac display rate unmeasured.

### Accessibility updates during playback

At `cf5cfd2` moving from beat 1 to beat 2 sent all 692 elements of the
AllPads window to AppKit. The [window](../internal/ui/access.go) now sends
the changed beat alone. A change of focus, order or visible controls
still sends the whole layer. The [playback test](../internal/ui/frame_test.go)
also skips a frame, changes Mute and opens and cancels a sheet.

The comparison ran for six seconds at 60 frames per second with simulated
48 kHz playback. It varied the reported delay from 604 to 622 samples to
exercise the output label and Stop help. The table counts the initial
playing screen and every update. A Linux test receiver counted the bytes
of [native records and strings](../internal/native/access_darwin.go)
prepared for AppKit. It measures data volume, excluding AppKit execution.

| Window | BPM | Complete layers before → after | Entries before → after | Bytes before → after |
| --- | ---: | ---: | ---: | ---: |
| Starter | 100 | 21 → 1 | 1,848 → 119 | 341,439 → 22,015 |
| Compact | 100 | 21 → 1 | 1,743 → 114 | 325,290 → 21,246 |
| All 512 pads | 100 | 21 → 1 | 14,532 → 723 | 2,797,851 → 138,987 |
| Starter | 300 | 41 → 3 | 3,668 → 317 | 676,323 → 58,025 |
| Compact | 300 | 41 → 1 | 3,444 → 135 | 641,568 → 24,564 |
| All 512 pads | 300 | 41 → 1 | 28,372 → 743 | 5,462,471 → 142,147 |

Replaying the updates reproduced the visible controls on every frame.
A second run through the [geometry checks](#assistive-input) compared
6,939 frames and deliberately skipped 1,152 intermediate frames. Every
comparison matched, including focus, order, text and bounds.

### Playback redraws

The [folded editor test](../internal/ui/redraw_test.go) plays the starter
through the mixer with a simulated 48 kHz device, 256-frame buffers
and 576 frames of delay. It follows the deadlines requested through
Gio's input router for six seconds at 1000 × 736 with the accessibility
tree enabled. At `c05a4e5` the window drew 361 frames for 39 playhead
moves. With the [playback timer](../internal/ui/redraw.go) it drew 41
for the same 39 moves. A visible moving overview cursor or master meter
continues to request up to 60 updates per second.

The [30-second simulation](../internal/ui/redraw_test.go) checks the
[reference cases](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/src/app/redraw_tests.rs)
with buffers of 256, 512 and 1,024 frames and delays of 0, 12.3 and
50 ms, rounded to the nearest frame. Each of the nine runs gave
199 moves and 200 or 201 frames. The timer accounts for the next
buffer report, a track at its own tempo, count-in and changes of
track order. The [player](../internal/player/player_test.go) also
distinguishes a restart with the same mix from an unchanged report.

The [meter test](../internal/ui/meter_test.go) plays a one-sample hit
followed by two silent buffers before the next frame. The master meter
shows the hit, halves in 70 ms and clears below −60 dB. The
[player test](../internal/player/player_test.go) checks the highest
absolute level across three different buffers, including a negative
peak. Stop and restart clear the reading. Rendering and reading the
meter 100 times allocated nothing.

## Device negotiation

At `7eba3d6` the Linux adapter requested 256 frames, two channels and
48 kHz. A null ALSA output granted that request. The device test reported
a 5.333 ms period, advanced the beat on Play and stopped on request. The
race-enabled device suite exercised five recovered underruns, an
interruption and a failed recovery. Simulated format and buffer tests
also exercise mono, six channels, a 512-frame lower bound, a 64-frame
upper bound, rejected formats and fallback to a default period.

The Core Audio adapter asks macOS for its default device, transport, rate,
output channels, buffer range and current period. The direct output
unit asks for 256 frames within the advertised limits, then tries the
default period on refusal. Its [render clock](../internal/device/clock_test.go)
marks discontinuities in the sample positions and uses the host timestamp
of the first frame to report the delay to the end of each buffer. If the
unit cannot start, the three buffers of the fallback queue
share a [timeline](https://developer.apple.com/documentation/audiotoolbox/audioqueuetimelineref).
Without that object Core Audio cannot report discontinuities. A jump
invalidates the delay reading for that buffer and increments the counter.
The above results are from Linux and simulations. Mac route changes,
audible output, underruns and end-to-end latency still require a physical
device.

At `1ee1a8b` the [Intel Mac](https://github.com/EfeKiziltas/syzygo/actions/runs/52420729686/job/162155716400)
exercised a 44.1 kHz virtual device with the queue and reported 1,766
and 1,768 frames of output delay (about 40 ms) on opening and reopening.
The [Apple silicon runner](https://github.com/EfeKiziltas/syzygo/actions/runs/52420729686/job/162155716296)
reported a 48 kHz built-in route with 1,831 frames (38.15 ms) and one
unavailable timestamp. Both advanced and stopped. The high queue delays
prompted the direct unit comparison. The same run failed a separate
knob preview test. Its test clock now advances automatically for a pending
Play retry only, preserving the independent knob timer.

At `0df6779` the [Intel runner](https://github.com/EfeKiziltas/syzygo/actions/runs/52422495195/job/162161636839)
reported 492 and 495 frames (11.16 and 11.22 ms) with direct rendering at
44.1 kHz. There was one discontinuity on the first opening and none on
the second. The queue reported 1,001 frames (22.70 ms). By then its
device buffer was 256 frames, down from 512 in the earlier run. The
[silent check](../internal/device/clock_darwin_test.go) now compares the
period before opening and after closing. The unit asks to restore the
original period only when the [output route](#output-changes) and
requested period still match. This covers failed initialisation as
well as a normal close.

At `7f77daa`, both macOS 15 hosts opened a 256-frame direct unit twice,
each time restoring the original 512 frames on close. The silent checks
reported the following delays to the end of one buffer.

| Hosted output | First opening | Reopening | Queue fallback |
| --- | ---: | ---: | ---: |
| [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52424386524/job/162168099696), 48 kHz, reported built-in | 11.19 ms | 12.60 ms | 35.25 ms |
| [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52424386524/job/162168099286), 44.1 kHz, virtual | 11.27 ms | 11.43 ms | 39.86 ms |

Both Intel unit openings reported one clock discontinuity each. All other
readings were free of discontinuities. The [installed Intel trial](https://github.com/EfeKiziltas/syzygo/actions/runs/52424386524/job/162171589067)
played the three-limb test to 4.992 beats in 3.01 seconds and stopped.
Its longest reported delay was 11.41 ms, with two underruns. The timing
check flagged those even though the installation job passed.

The [next Intel trace](https://github.com/EfeKiziltas/syzygo/actions/runs/52425918528/job/162173256946)
identified jumps of 1,840 frames after the first 256, then 556 frames
after 4,096. There were none on reopening. The direct unit now keeps
playing silence on opening until it sees three buffers without a jump
between them. The [clock tests](../internal/device/clock_test.go) replay
the initial skip and check that later skips remain visible. The total
includes startup. The diagnostic keeps at most four examples and reports
each jump's size, frame position and Play state.

The [installed Apple silicon trial at `132a6b4`](https://github.com/EfeKiziltas/syzygo/actions/runs/52426545446/job/162177334459)
reached 5.022 beats in 3.01 seconds. The host reported a 48 kHz built-in
route with 256-frame buffers and a 100-frame safety offset. Its longest
of six readings was 12.69 ms. It stopped without an underrun. On the Intel
host a separate WAV test timed out while preparing the starter sounds.
The [test](../internal/ui/files_test.go) now opens the starter before
selecting the missing WAV and verifies the fallback before recovery.

The [installed Intel trial at `edc6e1e`](https://github.com/EfeKiziltas/syzygo/actions/runs/52427104399/job/162179196383)
reported one jump of 1,816 frames after the first 256, before Play.
It reached 5.012 beats in 3.01 seconds with no further jumps and stopped.
The longest of six delay readings was 11.47 ms. On the same host both
silent direct openings ran without a discontinuity.

The [audible check](macos.md#check-playback-and-output-delay) was exercised
on the [same isolated ALSA output](#underruns-at-a-virtual-output) with
256-frame periods. At 48 kHz stereo it reached 5.013 beats and stopped.
The longest of six measured delays was 15.96 ms. Mono at 44.1 kHz and six
channels at 96 kHz also advanced and stopped. Other runs at 44.1 and
48 kHz correctly failed on one and two underruns respectively. A forced
underrun, a 1,024-frame period with about 64 ms queued and an unpaced
null driver each failed for the expected reason. The
[portable tests](../cmd/syzygo/audio_test.go) cover the 20 ms boundary,
missing timestamps, a lost output and a delayed Stop.

The device can change its buffer size without changing sample rate.
At `b372a9d` only the opening device settings entered the calculation.
In a simulation at six rates we changed just one of the six progress
readings. A larger period, latency or safety offset, an over-limit
reading after an unavailable one and a switch to Bluetooth all went
undetected. Taking a fresh reading each time caught all 180 changes.
The [audio check](../cmd/syzygo/audio.go) still caught all 36 high
opening readings and accepted all 72 safe cases. Keep the highest
total for one reading. Combining the largest values from different
readings could falsely fail a device operating at the limit.

The [diagnostic player](../internal/player/output_test.go) now records
the longest delay, missing timestamps and presence of signal across all
playback buffers. The ordinary editor keeps only the current timing.
In a 564-buffer simulation, a single delay one frame over 20 ms or a
single missing timestamp between progress readings used to pass. Each
now fails. With the isolated ALSA output the longest delay was 17.39 ms
over 519 mono buffers at 44.1 kHz and 15.98 ms over 564 stereo buffers
at 48 kHz. At 96 kHz with six channels, the longest delay was 7.98 ms
over 1,125 buffers and the check failed on one driver underrun. A forced
underrun, a 1,024-frame period and an unpaced driver still failed.

On the [Intel trial at `61567ea`](https://github.com/EfeKiziltas/syzygo/actions/runs/52430033563/job/162187865853),
the virtual 44.1 kHz output advanced 5.157 beats in 3.09 seconds, then
stopped. The longest reported delay was 11.45 ms. One of the 533 playing
buffers lacked a usable timestamp. There was also one jump before Play.
The diagnostic flagged both. Both silent direct openings on that host
had complete timing and no underruns.

The [same trial on Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52430033563/job/162187865740)
reported a 48 kHz built-in route, 5.022 beats in 3.01 seconds and a clean
Stop. All 565 buffers had timestamps. The maximum was 12.77 ms with no
underruns. Both silent direct openings returned the period from 256 to
512 frames on close. The forced queue fallback reached 39.33 ms. These
are hosted results. See also the [physical output check](#build-161-on-a-macbook-pro).

On [Intel at `96d67e2`](https://github.com/EfeKiziltas/syzygo/actions/runs/52434243494/job/162202164798)
the clock skipped 1,868 frames after the first 256, before Play. The
518 playing buffers had a maximum delay of 11.50 ms. To investigate,
the direct unit now times the first silent render and every playing
render during the [output check](macos.md#check-playback-and-output-delay).
The [timing tests](../internal/device/clock_test.go) distinguish a
missing timestamp, late arrival, late completion and a render that ran
longer than one period but still finished on time. The editor takes no
extra clock reading.

On [Intel at `3abcc03`](https://github.com/EfeKiziltas/syzygo/actions/runs/52435954314/job/162208325934)
the first silent render took 40.05 ms and the clock skipped 1,896
frames before Play. The longest of 523 playing renders took 0.93 ms.
None arrived late or missed the first sample. The longest delay to the
last sample was 11.50 ms. The same runner's second silent unit test
saw five late arrivals and no late completions, with a longest render
of 0.28 ms.

At `36ad159` both [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52476482256/job/162341526889)
and [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52476482256/job/162341527008)
read the device period after opening each route. The reported buffer
matched a separate read of the active device settings. The direct unit
used 256 frames. The fallback queue received 256 frames per render while
the device used 512. The safety offset was zero on Intel and 100 frames
on Apple silicon.

A Linux simulation of the [queue callback](../internal/device/queue_darwin.c)
supplied a two-channel buffer and a stub for Core Audio's enqueue and
timestamp calls. At `412083c` a rejected first buffer advanced the clock
by 256 frames and showed the accent on the meter. Rejecting the second
advanced the clock twice. After the change the rejected first buffer
left the clock and peak at zero. The rejected second preserved the
first position and its 456-frame delay. The [Mac test](../internal/device/clock_darwin_test.go)
also checks that subsequent calls from a failed queue cannot resume
playback. A missing timestamp on a successful enqueue still allows the
position to advance with no measured delay.

At `b1a6336` a [direct callback](../internal/device/unit_darwin.c)
that rejected a format could still play and report the next three
buffers. The Linux simulation exercised six malformed buffer layouts
before playback or after two accepted buffers, with and without timing
enabled. In all 24 cases, subsequent valid buffers now contain silence
and leave the position, peak and timing unchanged. Four queue cases
also preserve the first error and reject reports after a fatal stop.
The [Mac tests](../internal/device/clock_darwin_test.go) cover both
paths. Using the native callback with a simulated clock and device,
four runs of 80,000 buffers in each mode reported zero Go allocations
per buffer.

The [direct unit](../internal/device/clock_test.go) now publishes the
position together with the corresponding delay. A second simulation
called the Go side of the direct callback with 256-frame buffers at
48 kHz. The first sample was due immediately or after 1 ms on alternate
calls. A concurrent reader checked the delay against the reported beat
whenever it saw a new buffer. At `57d89dc` it found 1,151 mismatches in
24,597 observations in ordinary playback and 24,253 in 24,414 with
diagnostic timing enabled. With the change all 49,505 observations in
the two modes agreed. Two more pairs with Go’s race detector found no
mismatch. The simulation reads as fast as possible and uses a stub for
the native clock. These counts do not estimate how frequently the issue
could occur on a Mac.

### Starting the direct output

On hosted Intel Macs the first render remained slow after a private
render on the [opening worker](https://github.com/EfeKiziltas/syzygo/actions/runs/52438380385/job/162215976375)
(38.39 ms), after [omitting AppKit](https://github.com/EfeKiziltas/syzygo/actions/runs/52440877408/job/162225036559)
(39.00 ms) and after a private render on a [separate thread](https://github.com/EfeKiziltas/syzygo/actions/runs/52443145123/job/162231923168)
(19.14 ms). At [`f93bee9`](https://github.com/EfeKiziltas/syzygo/actions/runs/52445155060/job/162238500041)
33.274 ms of the 33.278 ms elapsed before the mixer started. That
run skipped 1,644 frames before Play. Some hosts also skipped frames
[during playback](https://github.com/EfeKiziltas/syzygo/actions/runs/52439039535/job/162218137799).

The [two launches on one Intel host](https://github.com/EfeKiziltas/syzygo/actions/runs/52449702137/job/162253377352)
at `dd894d8` each exercised the direct callback with a separate player
and thread before starting the unit. This took 0.443 and 0.160 ms.
The first launch still skipped 1,888 frames after its first buffer,
before Play. The second launch had no skips.

| Hosted check | First silent render | Before mixing | Playing buffers | Longest render in Play | Longest output delay |
| --- | ---: | ---: | ---: | ---: | ---: |
| Intel, first launch | 40.396 ms | 40.388 ms | 519 | 0.166 ms | 11.54 ms |
| Intel, second launch | 0.017 ms | 0.011 ms | 518 | 0.211 ms | 11.54 ms |
| [Apple silicon at `d7def26`](https://github.com/EfeKiziltas/syzygo/actions/runs/52447005715/job/162244777310) | 0.094 ms | 0.082 ms | 565 | 0.162 ms | 12.75 ms |

All three runs had complete playback timestamps and finished every
playing buffer on time. The difference between launches does not
identify the cause. The extra thread and test player did not prevent
the delay, so the [opener](../internal/device/device_darwin.go) now
relies on the actual silent buffers. The [stopped renderer test](../internal/player/output_test.go)
checks the first hit at one, two, six and 256 channels. The [audio
check](macos.md#check-playback-and-output-delay) still counts every
clock jump, including those before Play.

With the extra thread removed, both [Apple silicon launches at `f32110c`](https://github.com/EfeKiziltas/syzygo/actions/runs/52452175980/job/162261952140)
reported 12.75 ms maximum delay and no clock jumps. All 566 and 564
playing buffers arrived and finished on time. On [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52452175980/job/162261952113)
the first silent renders took 40.33 and 0.66 ms. The two launches
reported 12 and 13 clock jumps, with eight and 14 callbacks already
late at entry. No playing buffer missed its first sample after arriving
on time. Both Intel diagnostics failed despite the available delay
readings staying below 12 ms.

In the [hosted playback run](#hosted-playback-timing) at `3eef328`, the
two Apple silicon launches reported a maximum of 12.75 ms, complete
timestamps for 564 and 569 playing buffers, and no late samples or clock
jumps. The Intel host reported 11.47 ms in both launches, one jump before
Play in the first launch and four during Play in the second. Three of
539 playing buffers in that second launch arrived late. None missed
their first sample after arriving on time.

The [next Intel run](https://github.com/EfeKiziltas/syzygo/actions/runs/52464129423/job/162301248405)
at `34d2b26` timed the first buffer from entry into the native callback.
On the first launch it took 107 ns to reach the call into Go, 38.17 ms
to reach the mixer and 38.18 ms to finish. The clock skipped 1,828
frames before Play. On the second launch the same readings were 68 ns,
39.68 µs and 52.10 µs, with no jumps. Both launches completed every
playing buffer on time. On [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52464129423/job/162301248468)
the first renders took 162 and 110 µs. The clock still jumped once
per launch, before Play in one run and during playback in the other.

### The live beat in the Mac window

The [silent live edit check](../internal/native/playback_darwin_test.go)
raises the master tempo to 101 BPM, replaces the first ride accent
with a ghost, undoes the ghost, then undoes the tempo. Check the
playing plan as well as the notation. The clock must keep advancing,
the ride must stay with the master and the signal must stay silent.
The [Mac test instructions](../TESTING.md#check-appkit-on-a-mac)
explain how to run it with Core Audio.

In a separate Linux simulation, use 64, 256 and 512 frames per buffer
at 8, 44.1, 48, 88.2, 96 and 192 kHz. Let the preparation worker
finish before advancing through the first beat. Play twice per
configuration. All 144 edits reached the mixer and the display,
first with keyboard Undo and again with Mac key bindings and menu
Undo. These checks simulated the device and used Gio's event router.
After the synthesis change, all 528 edits passed in two plays at
each of 11 rates and six buffer sizes, including 127 and 441 frames.

The [editor tests](../internal/native/playback_darwin_test.go) used to
query Core Audio on the window thread every frame whilst tracking beats.
One query on [Intel at `d919deb`](https://github.com/EfeKiziltas/syzygo/actions/runs/52750488652/job/163266648601)
took 25.19 ms. The tests now share the app's [background checks](../internal/device/monitor.go).
They continue to inspect the displayed beat on every frame.

With a simulated 25 ms query and 360 frames in 12 seconds, the window
spent nine seconds in the old checks. The worker made 96 checks without
holding up the window. In the same simulation the window received a
failure for both an unplugged output and a stalled clock. The
[shutdown test](../internal/device/monitor_test.go) stops during a
query and checks that the worker finishes before the device closes.
These delays come from a simulated clock.

Across 10,240 intervals, the four frame counters for Gio layout,
submission, native updates and time between frames accounted for all
20,480 injected underruns. They ignored jumps before and after the
measurement. Earlier results also included a separate counter for
device queries on the window thread.

The [Intel editor at `08da3f7`](https://github.com/EfeKiziltas/syzygo/actions/runs/52769007313/job/163329648621)
showed two count-in bars of three followed by Beat 1. It reported two
underruns during that check. The separate three-part run matched all
16 live peaks and the first 132,300 frames of the reference mix. It
reported 112 underruns between Play and Stop. Of 1,780 playing callbacks,
91 arrived late and another 11 missed the first sample during rendering.
One draw took 464 ms. The longest background query took 77 ms. Both
standalone checks matched the mix with no late playing callbacks. The
first launch reported a clock jump before Play.

On [Apple silicon at the same revision](https://github.com/EfeKiziltas/syzygo/actions/runs/52769007313/job/163340478143),
the count-in also showed two bars and Beat 1. The three-part run
matched all 16 peaks at 48 kHz. The underrun count rose from zero at
Play to two after Stop. Of 1,812 playing callbacks, one arrived late
and another missed the first sample on the way into Go. Both standalone
checks matched 144,000 frames. There was one jump before Play on the
first launch. Neither launch recorded a late playing callback.

In [build 155](https://github.com/EfeKiziltas/syzygo/actions/runs/52765391556)
both Mac editors passed the four live edits and matched the reference
levels at 16 beats. During the three-part run the Apple silicon editor
reported zero underruns. Intel went from four at Play to 28 after
Stop. Of 1,664 playing callbacks on Intel, 11 arrived late and two more
missed the first sample during rendering. One device query took
33.71 ms on the window thread. Both standalone checks matched the
mix on both hosts. Each host had one jump before Play on the first
launch. The second Intel launch had three more jumps after Play and
four buffers without a delay reading.

At `d919deb` the hosted [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52750488652/job/163266648717)
and [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52750488652/job/163266648601)
editors made the four live edits without restarting playback. In the
three-part run both matched all 16 beat peaks. Apple silicon reported
no clock jumps in the editor and one during the second standalone
playback check. Intel reported 11 in the editor. The window observed
four between frames, two during layout, four during drawing and one
while checking the device. None of the 1,674 playing callbacks on
Intel took longer than a buffer period. The frame counts tell us when
the window saw each jump. They cannot establish its cause.

The [Intel run at `218be9c`](https://github.com/EfeKiziltas/syzygo/actions/runs/52554625403/job/162609668042)
reported 50 underruns by 4.316 beats. The next reading was at 6.396,
missing beat five. The test ignored two redraws between readings and
consulted the audio clock after the frame was presented. The log cannot
tell whether that beat appeared. At a simulated 250 ms per frame, the
old test missed three of the 16 beats while the editor showed them all.
The check now reads the [displayed clock](../internal/ui/frame_test.go)
on every redraw. It caught all 16 beats at 250 ms and detected all
three skipped beats at 740 ms per frame.

The [editor check](../internal/native/playback_darwin_test.go) at
`089d90b` opened a 1000 × 736 Gio window with the starter pattern,
muted every part and set the master to zero. It pressed Play through
AppKit and let the editor schedule its own frames. The beat label
read through accessibility matched the player's delay-adjusted clock
on beats 2 and 3. Stop cleared the label and stopped the clock. Neither
host sent a signal to its output or changed the pattern during playback.

| Hosted Mac | Rate | Beat 2 shown at | Beat 3 shown at | Buffers missing a timestamp | Longest reported delay | Underruns by beat 3 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52475729759/job/162339190995) | 48 kHz | 1.054 beats | 2.059 beats | 0 of 245 | 12.75 ms | 1 |
| [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52475729759/job/162339190884) | 44.1 kHz | 1.657 beats | 2.390 beats | 7 of 317 | 11.47 ms | 17 |

Elapsed beats start at zero. These readings are samples taken within
each displayed beat. They do not measure how quickly the display
updated at the boundary. The underrun counter starts when the device
opens. Some jumps can precede Play. The separate [three-limb
check](macos.md#check-playback-and-output-delay) measures the playing
buffers and reports the number of underruns before Play.

At `412083c` the [Intel window](https://github.com/EfeKiziltas/syzygo/actions/runs/52479604779/job/162354419675)
delivered 258 buffers on time with a longest render of 270 µs and no
clock jumps. The [Apple silicon window](https://github.com/EfeKiziltas/syzygo/actions/runs/52479604779/job/162354419629)
started Play at zero underruns and ended with one. One of 246 playing
callbacks took 8.41 ms, missing the first sample. The clock skipped
412 frames during playback. These tests run on shared hosts.

To separate a wait before the mixer from the time spent filling a
buffer, the diagnostic now reads the clock again just before mixing.
A simulation of the Go callback at 48 kHz included a late arrival,
a 7 ms wait before a 2 ms mix and a 20 µs wait before a 7.98 ms mix.
The [timing counters](../internal/device/clock_test.go) recorded one
late arrival and two late completions, one already late at the start
of mixing. The ordinary player made no diagnostic clock reads.

On [Intel at `757bca0`](https://github.com/EfeKiziltas/syzygo/actions/runs/52482837640/job/162363366795)
the editor delivered 265 buffers, each with a timestamp and on time,
without a clock jump. The longest wait before mixing was 312 µs and
the longest mix and report took 683 µs. The separate three-limb check
on the same host recorded eight late arrivals on the first launch and
six on the second. One more callback on the second launch missed its
deadline between entry and the start of mixing. The available delay
readings stayed under 11.5 ms. Both launches failed the audio check
with clock jumps and missing readings for 8 of 505 buffers on the
first launch and 6 of 510 on the second.

At [`8d89622` on Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52495674946/job/162406310247),
the 1200 × 820 editor played the same three parts as
[the trial](macos.md#check-playback-and-output-delay). AppKit reported
beats 2, 3, 4, 1 and 2 at 1.142, 2.119, 3.165, 4.122 and 5.070 elapsed
beats. The accessibility client pressed Stop. All 527 playing buffers
at 44.1 kHz had timestamps. The mix had signal, the longest reported
delay was 11.47 ms and there were no late samples or clock jumps.

Both command-line runs on that host failed the stricter timing check.
The first reported three clock jumps and one first sample late during
rendering. The second had one late arrival with no delay reading in
519 playing buffers. See the [separate physical Mac results](#build-161-on-a-macbook-pro).

At `e782839` the same editor check ran on both architectures. Both
showed beats 2, 3, 4, 1 and 2, received the Stop command and had
timestamps for every playing buffer. [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52498427612/job/162415708095)
reported 534 buffers, 11.41 ms at most and no jumps. [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52498427612/job/162415708216)
reported 571 buffers, 12.73 ms at most and one jump of 820 frames.
One callback waited 16.90 ms before mixing. The two command-line
launches on Apple silicon had no jumps. The first Intel launch had
one before Play and the second had none.

### Changing 16 faders on the Mac

The [Core Audio check](../internal/device/clock_darwin_test.go) at
`9eee5a4` played [16 parts](../internal/device/edits_test.go), alternating
between 290 and 300 BPM. Each track played one-second samples of silence
through its own EQ. This keeps the overlapping voices active without
sending a signal to the speakers. After the first beat, the test moved
each fader four times. It checked the new mix and all 16 beat positions
after every change.

| Hosted Mac | Rate | Beats | Playing buffers | Longest render | Longest output delay |
| --- | ---: | ---: | ---: | ---: | ---: |
| [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52470268336/job/162321651190) | 48 kHz | 4.880 | 183 | 1.324 ms | 12.73 ms |
| [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52470268336/job/162321651302) | 44.1 kHz | 4.702 | 162 | 2.466 ms | 11.50 ms |

Both Macs applied all 64 changes. Every buffer had a timestamp and
finished on time, with no underruns. Closing the unit restored the
512-frame period. In the separate three-limb audio checks on these
hosts, the first Intel launch reported one underrun before Play. Its
second launch and both Apple silicon launches reported none. Listen
on a [physical Mac](macos.md#check-playback-and-output-delay) to check
the sound and delay on that device.

## Menu actions and file sheets

The [hosted Mac run](https://github.com/EfeKiziltas/syzygo/actions/runs/52405264193)
at `cde22d8` passed vet, the full suite and the short race suite with Go
1.26.12 on Apple silicon. It built the desktop command with cgo for
arm64 and x86_64. This run predates the opt-in AppKit window test and
did not execute the Intel binary.

The [Gio tests](../internal/ui/menu_test.go) at `f4bb9b3` drive the same
menu requests and path replies used by [AppKit](../internal/native/menu_darwin.m).
They cover consecutive history commands, final input on Save, cancellation
and a stale reply during a second sheet. New Instrument checks its preset
and track limit again at delivery. A new menu generation protects question
boundaries. Held transport controls and an old menu command cannot act on
a replacement output.

While a text field was active, a File menu command could reach the
window in a different queue from the keystrokes either side of it.
At `4c89c5f`, 24 of 54 Gio comparisons with a simulated menu changed
the notation or tempo when text arrived just after the command. The
same 54 comparisons agreed with the slower sequence when the command
went through the keyboard queue. They covered Open, first Save, Save As
and all three exports. The [AppKit file test](../internal/native/check_darwin_test.go)
also checks the selected part, caret and saved file through the Mac menu.

On [Intel at `b601f0f`](https://github.com/EfeKiziltas/syzygo/actions/runs/52618294383/job/162826538031)
all five sheets returned to the ghost note after Cancel. Both saves
to the named pattern reopened with the expected part, first the ghost
and then the original seven steps. The hosted check cancels AppKit
sheets. The [local trial](#build-161-on-a-macbook-pro) confirmed Save and Replace.

At `ae75cc8`, clicking an unfocused part just before typing could still
send the next command to the wrong queue. In 24 of 54 Gio comparisons
with Mac shortcuts, the last note or tempo differed from the same
sequence with a redraw between actions. All 54 agreed after routing
File commands with the keystrokes. At `73670a9`, both [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52626684114/job/162855048375)
and [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52626684114/job/162855048358)
kept `X.x.x..g` and the caret at the end after a click, `g`, Open,
`x` and Cancel. All six cancellations in the part returned focus to
the notation on the first frame.

Saving a named file and immediately undoing the last edit could write
the original part and let Quit close without a question. At `73670a9`,
72 of 192 Gio trials differed from the slower sequence when varying
the redraws around Save. The [file tests](../internal/ui/files_test.go)
now check that a ghost note and a tempo survive on disk after Undo.
One test types `30`, saves and adds a digit. The file should contain
30 BPM, the editor 301 BPM and the window should show an unsaved change.

A tap between frames could leave the old pattern on disk after Save,
or let Quit close a clean document without asking about the new stroke.
The [input tests](../internal/ui/input_test.go) tap the ride to turn its
first accent into a ghost note and immediately save, undo or close.
They check the file, the earlier Solo and the closing question.
The [move test](../internal/ui/reorder_test.go) drops the ride below the
second track as Save arrives, then moves it up by arrow key as the window
closes. [Sound Lab](../internal/ui/lab_test.go) undoes the second of two
duplications, cancels a stale Save on a change of comparison and saves
the final knob value before closing.

An [assisted increment](../internal/ui/access_test.go) immediately
after Undo used the old slider value. The test raises the tempo from
100 to 101 BPM, then queues Undo, an increment and Save. Both the
editor and the saved file must end at 101 BPM. Changing Play to Stop
keeps the following Mute and Undo in order. Stopping with a Mute pending
keeps a later Save. Escape closes the current panel before a pending
reader edit can reach a hidden field.

On [Intel at `09c5145`](https://github.com/EfeKiziltas/syzygo/actions/runs/52546015589/job/162576376792)
the [AppKit test](../internal/native/check_darwin_test.go) pressed
**Play**, increased the tempo, chose **Save** and requested a close
together. It loaded the temporary file after the window closed and
found 101 BPM. In a separate Linux simulation with six closing times
at two window sizes, all 24 cases at `5710bbc` saved 100 BPM. All 24
saved 101 BPM after the change, including the Quit cases.

Gio included the initial text in Undo. On opening the ride settings,
focusing notation and pressing Command-Z cleared `X.x.x..` and marked
the starter as edited. The [field history](../internal/ui/text_history.go)
now starts at the displayed value. The [field checks](../internal/ui/text_history_test.go)
cover a final keystroke arriving with Undo, six rapid commands, the
100-edit limit, branching after Undo and a pad edit replacing the notation.
They also check the opening tempo, file path and instrument name.
On resuming a draft containing a line break, Gio shows a space in
the single-line field. Focusing it or undoing a correction keeps the
line break in the document. Neither should prompt for another Discard
on Quit. [Notation warnings](../internal/music/music_test.go) name
invisible characters and give their position, counting from one.
If a selection and the edit that replaces it both arrive in one frame,
Undo highlights the restored span. The tests include deleting the first
of two identical rests, an emoji and a letter with a combining mark.
The [selection check](../internal/ui/text_test.go)
undoes a correction to a pasted draft, restores the selected characters
and redoes the correction with the caret after the new rest.

In a private Linux window at `f9a3733`, pressing Control-A then `X` quickly
could leave `X.x.x..X`. The letter still carried the previous insertion
point. With [ordered input](../internal/ui/text_keys.go), all ten trials
at key delays from 1 to 80 ms left just `X`. Undo selected all seven steps,
including the identical first accent. The field checks also start at the
beginning and middle of the line and type two steps before the next frame.

The [field history tests](../internal/ui/text_history_test.go) also cover
typing straight after Undo, Left Arrow, Shift-Left and Backspace. Before
this change, Undo followed by Select All and `X` could bring back the
ghost note just removed. That happened in five of ten Linux window
trials at `e9d0674`. Repeating the test with commands in order left `X`
in all ten. A second run from the end of the line gave `X.x.x.X.` after
Left Arrow and `X.x.x.X` after Shift-Left, six times each. Undo restored
`X.x.x..` every time. In 120 comparisons with the same keys sent in
separate frames, text, selection, Undo and Redo agreed.

In a private Linux window at `5380be5`, clicking past the last rest
and typing `g` within 1 to 8 ms left `gX.x.x..` in nine of twelve trials
from the start of the line. With input in order, all twelve returned
`X.x.x..g`. Another twelve after Escape and twelve from the tempo field
gave the same result. Undo restored `X.x.x..` every time.
The [click tests](../internal/ui/text_test.go)
also leave tempo with a final digit pending, put a letter before the
click, Shift-click and click on the frame immediately after Escape.
Space must still play and stop when the open field has no focus.

In 40 comparisons with separate redraws, the letter also had to
preserve the latest part. For example, changing the first pad and
immediately adding a ghost note must leave `g.x.x..g`. Undo removes
only the eighth step. Reading the current pattern before the edit
corrected 24 mismatches, including a change from seven to four steps,
Undo and Redo. All 40 then agreed on text, selection and Undo.

In the other direction, clicking tempo and typing `7` from notation
at `7942635` could put the digit in the part. With the
[number field changes](../internal/ui/input.go), all twelve private
Linux window trials at delays from 1 to 8 ms put `7` in tempo and left
`X.x.x..` alone. Six started with no field active and six in notation.
The [opening tests](../internal/ui/input_test.go) also cover entering
`127` with all seven steps selected, finishing a ghost note before the
click, nudging the volume and pressing Return twice with an edit between.

In a separate Gio check, 21 number controls each opened with the mouse,
Return, Space and a reader press. The first digits arrived before the
open field had been drawn. For the reader this was just after delivery
of its press. At widths of 820, 1,000 and 1,280 and scales of 1, 1.25,
1.5 and 2, all 1,008 cases retained the new value and caret, then
accepted Return without starting playback.

At `0f9e78d`, typing before delivery of the reader press could leave
the tempo at 100 BPM. The [opening tests](../internal/ui/input_test.go)
now enter `127` before the first redraw and check Tab, Escape and a
correction to `137`. A separate Gio check tried 560 combinations of
starting control, command and redraws between digits. All agreed
with typing after the field opened. Undo restored the selected `100`
in one step even with a redraw after the first digit.

The [paste checks](../internal/ui/paste_test.go) cover a failed clipboard
read, a signed gain, extra text between digits, a partial selection and
Undo. Limit the recognised digits and signs in one pass. A clipboard
reply arriving before Select All must be included in the selection.
Cut must clear the text reported to the input method. When a draft fills
the field, release the extra copy of the input held by Gio. Keep the 256
characters, the selection and the field's own Undo history.

The same checks send a complete phrase through the input method and
select the last digit. In a Linux run, sending `1` followed by 16,000
letters and `42` allocated 136 MB at `ce41a7d`. Gio rebuilt the string
for every discarded letter. Filtering the phrase once took about 238 kB
including four window frames. The tempo and caret were unchanged at
142 BPM and the end of the number. The test also submits `3🥁7` followed
by a newline and `8`. Only the first line should count, giving 37 BPM.

For a delayed Paste, the Linux test window requested `gX` from a private
clipboard. The clipboard owner waited for a press on the first pad and
a click at the end of the new line before replying. At `ce41a7d`, Copy
returned `g.x.x..gX`. With a separate clipboard target for each visit,
Copy returned `g.x.x..`. A fresh Paste and Save wrote `X.g.x..` at 100 BPM.
The [delayed reply tests](../internal/ui/paste_test.go) also move focus
to the tempo, close and reopen settings and check that all reads close.

In a Linux window on a private X display, the clipboard round trip
returned 142 BPM and all 256 characters of a long draft ending in 🥁.
Undo restored the original seven steps. Redo restored the clipped draft.
After replacing it with `X.g.x..` the saved JSON contained those steps
and 142 BPM. The [AppKit test](../internal/native/check_darwin_test.go)
also asks for the final character's selection and on-screen bounds
after Redo. This still needs a listener to check the spoken selection.

At `dd1f384` the [native run](https://github.com/EfeKiziltas/syzygo/actions/runs/52410748354)
passed on both Apple silicon and Intel Macs, and on Linux. On the Macs
the [AppKit test](../internal/native/check_darwin_test.go) opened a real
Gio window, checked the work area, minimum size, application version and
menu commands, then opened and cancelled the five pattern and export
sheets. The test checked each filter, directory and suggested filename.
It changed tempo through accessibility, invoked Undo, switched themes,
activated the overview link during playback, chose a starting preset,
then used Undo and Redo. Quit restored a minimised window and locked the
menus during the close question. Escape retained edits and an ordinary
clean close finished after the native view detached. These checks use a
custom renderer and an in-memory player. They do not measure graphics or
sound hardware, interactive overwrite prompts or spoken feedback.

The [Intel window at `61567ea`](https://github.com/EfeKiziltas/syzygo/actions/runs/52430033563/job/162187865853)
also verified the handoff to the file worker. AppKit requires a person
to confirm a save. The test read each suggested path, cancelled the real
sheet and simulated a choice only for a new file in the temporary folder.
The JSON reopened exactly and the MIDI, WAV and SVG files had the expected
headers. The test also moved the ride with an accessibility action, then
back with the Up Arrow, checking keyboard and application focus.
The [Apple silicon job](https://github.com/EfeKiziltas/syzygo/actions/runs/52430033563/job/162187865740)
passed the same window and file checks.

The [panel reply tests](../internal/ui/menu_test.go) now cover the
**Load WAV** sheet, retained technique, cancelling an Open and explicitly
discarding the recording to reopen the saved pattern. They also create
a file at the proposed MIDI path before delivering the reply. Its
original contents survive until **Replace** is pressed in Syzygo.
The [Mac test](../internal/native/check_darwin_test.go) passed those
decisions on [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52440877408/job/162225036561)
and [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52443145123/job/162231923168).
The system sheets still require a person to confirm.
Try [the separate trial folder](macos.md#check-file-choices).

At `ebcde78`, a second writer could change an existing file while
**Replace** was visible and lose its work when the drummer agreed.
The [Gio test](../internal/ui/menu_test.go) now rejects the old press,
keeps the intervening edit and accepts a fresh decision. The
[storage checks](../internal/storage/atomic_test.go) cover a redirected
symbolic link and a same-length edit with the old modification date
restored. The latter relies on the filesystem recording a distinct
status change time.

AppKit's [filename delegate](https://developer.apple.com/documentation/appkit/nsopensavepaneldelegate/panel%28_%3Auserenteredfilename%3Aconfirmed%3A%29)
runs before macOS adds an extension or asks about replacement.
Syzygo keeps the original name in the field and records the proposed
file. The [reply tests](../internal/native/window_test.go) simulate
a file arriving before the reply, cancellation, a different extension
and a file changing on either side of the reply. A missing or unmatched
proposal permits only creation of a new file without further approval.

At `4c2a6e6` the [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52506420464/job/162441433036)
and [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52506420464/job/162441433077)
tests called Syzygo's delegate while each Save sheet was visible.
It found the existing `Beat 7.json` when given `Beat 7`, kept `.MIDI`
in capitals and ignored a provisional name. The tests cancelled the
system sheets, then verified the file workers and the separate MIDI
replacement question in Syzygo.

### Changing the path in Syzygo

At `aa2520a`, changing the filename through accessibility and clicking
**Export** before the next redraw wrote `Ride.mid` instead of
`étoile.mid` in a temporary folder. In six of 84 replacement trials a
click on **Replace** overwrote the earlier file. Escape could also
submit an export after a path edit. These failures were in Syzygo’s
own field, which can appear after a name conflict on a Mac.

The [file input tests](../internal/ui/file_taps_test.go) check the
files on disk. A renamed destination needs a fresh click on **Save**
or **Export**. A click between two edits uses the name at the click.
Changing format keeps the edited name and changes the extension.
Escape cancels the dialog.

A separate Linux run exercised 270 cases with each set of keyboard
shortcuts, including a simulation of Command on the Mac. All 84
replacement trials kept the earlier file intact. The other cases
covered format changes and export (24), the order of clicks and edits
(64), an unfocused field (16), questions after a simulated sheet
reply (60) and Escape (22). The [interactive check](macos.md#check-file-choices)
also covers the [actual Mac file picker](#build-161-on-a-macbook-pro).

At `f0d72ee`, keystrokes after **Export** could still change the name
before the next redraw. In 22 of 35 Gio trials the result differed
from the filename at submission. The [path field](../internal/ui/file_input.go)
now stops at a confirmed click or submission. All 35 trials passed
with Linux and simulated Mac shortcuts. The same runs checked 88
cases including invalid extensions, cancelled drags and keypad Enter,
then 24 sequences of renaming, cancelling and deliberately replacing a
file. The [regression tests](../internal/ui/file_taps_test.go) read
back the MIDI header and check Undo after rejecting the wrong extension.

## Appearance and small windows

At `3b2b84e` the [window tests](../internal/ui/viewport_test.go) measure
each starter row and Add track inside 1000 × 736 points. The
[Tab traversal](../internal/ui/navigation_test.go) at 820 × 480 reaches
the eighth track, Add track and the score, then returns in reverse.
The same input router exercises Play, Stop, metronome, equaliser and
track settings with as little as 640 points of width or 396 points of
height. A wrapped or copied panel starts at its top when too tall.
After a sound changes, a new control receives keyboard focus without
inheriting a pending press or release.

At `c02809d` Tab could jump from step 4 to the length control and
from MIDI note 42 to 54. The [keyboard tests](../internal/ui/navigation_test.go)
now follow all 32 wrapped steps, check note 43 after 42 and use
Shift-Tab to reach notation from the first limb. Right Arrow still
goes from 42 to 54. A separate Gio run across 13 scenes, four sizes
and two scales visited 19,152 stops in both directions. Each had
focus and a visible accessibility element. In the 27 screenshot
scenes the order of the 1,828 visible buttons, links, fields and
adjustable controls matched the reader's order, excluding scrollbars.

At `908b81c` a pad hint could cover Export until the next redraw. The
[window now draws hints](../internal/ui/detail.go) once it knows which
controls are still visible. The first Export frame matched pixel for
pixel with and without a preceding hint at 820 × 480 and 1200 × 820 in
both themes. In 224 trials at seven sizes from 620 × 364 to 2360 × 1550,
all hints stayed inside the window and clear of the pad. In 39 cases
they appeared above it. The [input checks](../internal/ui/detail_test.go)
also open a file dialog over notation help, cancel and check the help
again. The Sound Lab chooser keeps its own MIDI hints.

The [colour checks](../internal/ui/theme_test.go) measure a contrast ratio
of at least 4.5 to 1 for the tested text and selected instrument colours.
The same pad keeps focus when the theme changes during playback. The
[Gio screenshots](../internal/ui/screenshots_test.go) include both themes.
A [private Linux desktop portal](../internal/native/appearance_linux_test.go)
supplied a light preference and then switched to dark and back.
The [AppKit adapter](../internal/native/menu_darwin.m) observes changes
to the effective appearance and fits the window to the visible screen.
Check actual menu bar, Dock, display and theme changes on a Mac.

## Assistive input

At `649e3a1` the [limb warning](../internal/ui/transport.go) stays
visible above the tracks when the chart is folded or off screen.
The [cycle heading](../internal/ui/overview_test.go) has the same
summary on hover and in accessibility help. The [written score](../internal/analysis/score.go)
keeps that text and the warning until a relevant edit.

On Linux, two 820 × 480 desktop windows used a simulated output.
Clicking **9 limb conflicts** showed the first conflict on beat 2.
Clicking **Limbs not checked** showed the independent tempo explanation.
Space still started and stopped playback. Both patterns were unchanged
after Quit. In a separate Gio simulation 48 warning presses over four
window sizes, two themes and three scales moved focus to the overview
without stopping playback. The sequence included undoing the tempo
and reading the starter and conflict summaries. The [Mac test](../internal/native/check_darwin_test.go)
exercises the native controls separately.

On [Intel at `ed6931a`](https://github.com/EfeKiziltas/syzygo/actions/runs/52757535211/job/163298199470)
the accessibility client followed both limb warnings, receiving all
16 expected notifications over the session. AppKit read the summary
with 52 meetings, first without conflicts and then with nine. This
was a test from source. It did not use an installed trial or check
the spoken words.

The [Intel client at `83dfd0a`](https://github.com/EfeKiziltas/syzygo/actions/runs/52548433782/job/162584772999)
pressed **Track 1 step 1** four times. It checked the current stroke,
selection and next action and received four title changes as it went
from accent to ghost, rest, stroke and back to accent. Previously a
change to or from a rest only sent the selection change. The client
received all 14 expected notifications. Check the
[spoken result](macos.md#check-voiceover) separately.

At `556caa0` the [input tests](../internal/ui/access_test.go) drive the
same requests that the [AppKit elements](../internal/native/access_darwin.m)
send to the window. They cover reading a selected accent, changing a
tempo, typing a draft, adjusting length in hundredths of a second and
level in percent, Undo, the conflict explanation and the overview link
during playback. Once a control is clipped, replaced, disabled or covered
by a question, its previous identity no longer activates anything.

The [native checks](#menu-actions-and-file-sheets) queried the selected
step, slider value, link role, hint and focus and performed the actions.
At `86a86ce` both [Mac jobs](https://github.com/EfeKiziltas/syzygo/actions/runs/52415539742)
also read the complete conflict reason, steps and suggestion from an
AppKit static text element and refused a press on that text. A saved
slider reference could no longer edit behind a sheet or close question.
The [VoiceOver example](macos.md#check-voiceover) passed the same
selection, increment, Undo and overview sequence in the Gio input router
at 1000 × 736 and 820 × 480. It found the expected steps on beat 2 and
the next conflict on beat 8. The pinned Rust reader also accepted and
reopened this pattern. Spoken feedback still requires a VoiceOver check.

At `4c2a6e6` the beat range and conflict number were missing from
the reader's view. Moving from beat 2 back to beat 40 could also
show the new score under the old explanation for one frame.
The [overview](../internal/ui/overview.go) now applies both arrows
before drawing the page. The [example check](../internal/ui/access_test.go)
reads **Conflict 9 of 9**, **Beats 29–42 of 42** and the explanation
of beat 40 in the first layout that handles the press. It checks the
return to beat 2 and the next step to beat 8 in the same way.

A separate Linux run used the same file at ten sizes from 640 × 396
to 1440 × 900 and scales of 1, 1.25, 1.5 and 2. All 40 runs found
the selected accent, adjusted and restored the tempo, read all nine
conflicts across three pages, returned to the first track, moved it
down and back, entered and undid an invalid notation, replaced one
stroke with a ghost note and undid the edit. The Gio router processed
the input. The test did not run VoiceOver.

A geometry check used the [screenshot scenes](../internal/ui/screenshots_test.go)
in both windows at four scales, seven size settings per scene and up to three
scroll positions. Among 149,918 entries each had a label and non-empty
bounds inside the window. Each tree had unique IDs, at most one focused
item and no overlaps between interactive controls.

The [Intel accessibility client at `b3b68c1`](https://github.com/EfeKiziltas/syzygo/actions/runs/52509414973/job/162451702885)
followed the link, received the focus change and read the first two
explanations and their positions. The Apple silicon job was cancelled
before it started.

While playing, turning a page at `ab0d415` replaced the beat range with
**Follow**. The arrows could also show their previous state for one
frame. The [playback test](../internal/ui/access_test.go) checks the
arrows and the range on each page, then returns to the audible beat.
With the same VoiceOver example, a separate Linux run used the mouse,
Return and accessibility presses at 12 sizes and four scales. Each
method turned three pages, resumed following, wrapped through two
conflicts and resumed following again. All 1,008 actions kept the
range visible and separate from the controls.

At `8afb92c`, pressing **Next beats** and then **Follow** through
accessibility could leave Space free to stop playback. Returning from
another page could move focus to a conflict button. The
[page controls](../internal/ui/overview.go) now return focus to an
available arrow. Repeating the 1,008 actions also checked keyboard and
reader focus after each turn. Clicking with the mouse left Space free
for playback.

At `8398bf2` the [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52518496715/job/162482139940)
and [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52518496715/job/162482139921)
accessibility clients pressed **Next beats** and **Follow playhead**
during playback. Both received the two change notifications. They read
beats 1–14, then 15–28, then 1–14 again, with **Next beats** focused.

At `5c8e455` the [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52514343007/job/162468261844)
and [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52514343007/job/162468261886)
clients read the first two conflicts. After cancelling Open, focus
returned to **Next conflict**. The previously held button could no
longer act. The explanation stayed on beat 8.

At `815cf6c` [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52621617477/job/162837816700)
and [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52621617477/job/162837816729)
checked the first set of controls sent back to AppKit. Both found
**Next conflict** focused immediately after Cancel. In a separate
window the first update after each of five file sheets focused
**Track 1 notation**. Both accessibility clients received all fourteen
change notifications. Spoken feedback remains a listening check.

On [Intel at `488ed57`](https://github.com/EfeKiziltas/syzygo/actions/runs/52425020307/job/162170250523)
AppKit found the selected accent by screen position, handled Command-Z
through the menu and read two successive conflict descriptions. Its
application focus query still returned the Gio view after a slider change.
The [native checks](../internal/native/check_darwin.m) now require the
specific slider and overview control, and check that focus cannot stay
on the slider behind a file sheet.

At `d57cd8c` both [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52426198798/job/162174227259)
and [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52426198798/job/162174226834)
passed these focus, hit, shortcut, conflict and sheet checks. The editor
hands focus back to AppKit when another window becomes key.

The [position tests](../internal/ui/access_test.go) use the track handle
as an adjustable position from 1 to the track count. In an 820 × 480
window they move the first track with its inspector open to position 16,
then back. They check identity, focus, bounds, single-track behaviour
and Undo after two queued moves. A plain slider offers adjustments and
the number beside it also offers a press to type a value. The
[native test](../internal/native/check_darwin.m) moves the ride down
through accessibility, then back up through the window's arrow key.

At `3d35e2a` the volume fader and its number both said **Track 1
volume**. The second now says **Edit Track 1 volume**. A click at
50% followed by an accessibility increment in the same frame used to
produce 81%, starting from 80%. The [input checks](../internal/ui/access_test.go)
expect 51%, then 50% after Undo. They also cover the arrow keys,
tempo buttons, step count and EQ reset. A separate Linux run exercised
56 combinations of local and reader actions, including a short drag
on the metronome's beats per bar. All passed.

Returning to the master tempo or leaving Tuplet must retire the
old numbers before they can accept another adjustment. At `3d35e2a`,
selecting eighth notes and increasing the old tuplet beat count in
one frame could produce an invalid grid. [Track settings](../internal/ui/inspector.go)
now apply the rate change before laying out the row. The same Linux
run checked the three disappearing fields with local and reader
activation, five kinds of pending input and Undo. All 30 cases
restored the original rhythm with one Undo.

At `c02809d` a separate run opened each of 21 numbers by mouse,
Return, Space and an accessibility press at three widths and four
display scales. All 1,008 edits selected the whole number, kept
focus and accepted the new value without starting playback.

Undoing a move from row 15 to row 1 used to leave focus on the new
first track. The [position](../internal/ui/access_test.go) and
[menu](../internal/ui/reorder_test.go) tests follow the same handle
through Undo and Redo and use Space to mute the original track after
two Undo commands. The [keyboard tests](../internal/ui/navigation_test.go)
also open settings from the track name, rate and settings button at
820 × 480 and 1200 × 820. Closing the panel returns to the opener.
After a mouse click on **Close track settings**, Space starts playback.

[Batched input tests](../internal/ui/access_test.go) reproduced reversed
Undo order, a lost notation change and a premature Save or Quit. The
reader's requests now follow arrival order. The editor finishes a field
edit or press before using the document for the next command. Stop stays
immediate. Opening a dialog invalidates the remaining covered targets.
The [window test](../internal/native/window_test.go) also queues Mute
immediately before a native close. The close question must reflect that
edit even when no new Gio frame has arrived.

A queued Save could turn into Replace as the drummer typed a name from
the library. A queued Replace could also save to a changed file path.
The [instrument](../internal/ui/maker_test.go) and [file](../internal/ui/files_test.go)
tests now send those presses while a name edit is pending. The old
confirmation expires, including when switching between two saved instruments.
The new confirmation still saves to the chosen destination.

The [reader tests](../internal/ui/access_test.go) enter `x?x`, keep the
last playable steps, read the warning, close the inspector and Undo.
The notation key spells out letter case and the full stop. The tests
also check the warning before opening a file over edits, the explanation
for an invalid filename and the allowed range of a typed tempo.
Pressing an already focused number used to close its field immediately.
Both the reader press and [Return](../internal/ui/input_test.go) now
leave the typed value editable while Gio hands over focus.

The [selection tests](../internal/ui/access_test.go) repair part of an
invalid draft before a queued close, delete and insert digits in a tempo
and reject replacements after the text or caret moves. They also send
selection and deletion together. Undo now selects just the removed
digit in `100`. It previously selected the whole tempo. The [native
adapter](../internal/native/text_test.go) translates between rune and
UTF-16 offsets, including supplementary characters. AppKit gets the
selected text, range, character count and insertion point of each visible
field. Text changes and selection movements have separate notifications.
On [Intel at `48d2bfe`](https://github.com/EfeKiziltas/syzygo/actions/runs/52443145123/job/162231923168),
AppKit selected the third character of `X.x.x..`, replaced it with `g`
and confirmed the caret position. After closing settings the field
refused another edit.

When a reader selected the third step and replaced it with a ghost,
a keyboard shortcut in the same frame could save the old part or miss
the replacement on Undo. The [input tests](../internal/ui/access_test.go)
now reopen the file to check for `X.g.x..` and check that Undo restores
`X.x.x..` with just the third step selected. They also cover Save
followed by Undo, Redo, closing the field before Undo and stopping
immediately with a mute still pending.

A related timing check uses the reader to select a stroke and the
keyboard to type the replacement. At `53a3a49` the letter could land
at the old caret or replace all seven steps. The [field tests](../internal/ui/text_access_test.go)
now save `X.g.x..` and keep the following `x` in the editor. Undo first
returns to the saved notes and then selects just the original stroke.
In the tempo field, a reader replacement of `100` with `20` and a
typed zero give `200`. Undo returns to `20` and then `100`.
The [Mac window check](../internal/native/check_darwin_test.go) sends
the selection and the keystroke in one AppKit callback. It checks
the resulting caret and selection. Spoken feedback still needs a listener.

At `b18d1bc`, moving focus via Mute before selecting the third stroke
could still replace the whole line or put the ghost at the start.
The [field tests](../internal/ui/text_access_test.go) now cover the
return to notation with a redraw at either change of focus or with
both moves in one frame. They also select the fifth stroke, move to
Mute, select the third and type `g`. Save must write `X.g.x..` and
leave a following `x` for the next save. Undo returns to the saved
line and then to the original seven steps with the third selected.

At `cbc94ad` a second selection in the same field could move the
preceding letter as well. In a Gio trial the file contained `X.g.x..`
instead of `X.x.g..` when the reader selected step five, the drummer
typed `g` and saved, then the reader selected step three. The [field
tests](../internal/ui/text_access_test.go) now keep the ghost on step
five. They reject the second selection if the notes have changed and
accept it after Undo restores the original notes. The [AppKit file
test](../internal/native/check_darwin_test.go) also reopens the saved
file after Undo removes the next stroke. In a second pass the drummer
sets the tempo to 127 BPM and saves before returning to step three.
Undo must remove the ghost there and keep the saved tempo.

With Mute focused at `69d3bd5`, a quick return to the part could put
the tempo digits in the notation. In 71 of 180 Gio trials the result
differed from letting each action finish. The [input checks](../internal/ui/text_access_test.go)
also start on Mute now. A reader can select a step just as a previous
press gives keyboard focus to a field. Check which control received
the typing in Gio even if AppKit still reports focus on Mute. All 180
trials then agreed. The AppKit check repeats the tempo change at
123 BPM starting on Mute.

At `819765b` a Save immediately before a reader press on Mute could
include the mute. Of 192 Gio trials with a single control, 46 differed
from letting the controls settle between actions. The [reader
tests](../internal/ui/text_access_test.go) type a ghost, move between
notation, Mute and tempo, and reopen the saved pattern. All 192
trials now agree, as do 360 with two reader actions. The
[Mac check](../internal/native/check_darwin_test.go) also invokes
Save and changes the mute in one turn of the AppKit event loop.

When a reader visits Mute and returns to the notation before the next
redraw, the last published focus can still be on the notation. At
`515677b` the [Mac adapter](../internal/native/access_darwin.m) would
skip the return. In 9 of 16 simulated sequences, typing a ghost after
a redraw and saving left the original notes on disk. Sending both
requests kept focus and saved the ghost in all 16. The AppKit check
returns via Mute, reads the selection and then types and saves.

The [Stop test](../internal/ui/access_test.go) types a ghost, stops
playback, saves and mutes the part before the next redraw. Stop has
to take effect on that redraw. The file should contain the ghost
and only the live part should be muted. The [Cancel test](../internal/ui/dismiss_test.go)
also checks that moving focus to Mute just before Open restores focus
there on the first frame after Cancel, without changing the mix.

At `69d3bd5`, Save on a muted track could also include a whole line
replaced afterwards through accessibility. The [shortcut tests](../internal/ui/text_access_test.go)
reopen the saved copy and check that the track is muted, the original
notes are on disk and the replacement remains unsaved. In a separate
Gio trial, 64 of 147 shortcut sequences differed from waiting for a
redraw between actions. All 147 now agree, as do another 123 sequences
with combinations such as Save then Undo and Undo then Save.

On [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52678659457/job/163027691057)
and [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52678659457/job/163027691076)
the file check at `69d3bd5` read back the correct notes, then expected
a caret at the end of the line. Undo restores the selected stroke.
Before Select All, check for the original x on step five after undoing
both letters, and on step three after undoing just the ghost at the
new tempo.

At `5f41c83`, with all seven steps selected, pressing tempo through
accessibility and typing `127` immediately could put the digits in
the part. In 112 of 224 Gio trials the result differed from waiting
for the tempo field. The [field tests](../internal/ui/text_access_test.go)
also put a ghost and Undo before the press, or type `g`, Save, `x`
and then change tempo. In the latter case the file should contain
`g` at 100 BPM and the editor should show `gx` at 127 BPM. In the
other direction the tests leave an incomplete tempo, select one
stroke, type a ghost and check Tab and Escape.

At `0f9e78d`, selecting that step, typing `g`, pressing Open and
typing `kit4` together could leave `X.gkit4.x..` in the part.
The [file tests](../internal/ui/files_test.go) now check for
`X.g.x..` and the caret after the ghost on Cancel. They check
the filename separately, exercise Escape before Open is drawn and
cover a Command-Option-E release delivered without its press during
a native edit. In 160 Gio trials a filename split across redraws
stayed out of both notation and tempo. Another 320 checked focus
after cancelling immediately or leaving the dialog open first.

Changing the fader from 80% to 50% and immediately increasing its
number used to give 81%. The [volume test](../internal/ui/access_test.go)
now gets 51% and checks both directions between the two controls.
When both actions arrive together, Undo still returns to 50%.

With four edits waiting, a reader's Stop could take five more frames
to reach the player. The [editor](../internal/ui/preview_test.go) and
[Sound Lab](../internal/ui/lab_test.go) now stop on the first frame and
keep the pending edits. The editor check changes tempo, click sound and
ride preset and requests Listen before Stop or an output change. It
expects silence in the first buffer and a new accent after another Listen.
The Sound Lab check changes the length four times. Only a fresh edit
can schedule a preview.

The [panel checks](../internal/ui/access_test.go) send an edit while
closing track settings, switching tracks, pressing Escape or making
an instrument. A delayed edit used to change the notation as soon as
the field regained focus. The editor now retires the field before
dispatching any more input, even if the same track reopens on the
next frame. The checks also cover the master EQ and instrument knobs.

At `f41a16c` on [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52488841770/job/162382960151)
and [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52488841770/job/162382960245),
AppKit sent a notation change in the same turn as closing the panel.
Reopening it showed `X.g.x..` both before and after a second attempt
through the retired field. In the [editor with Core Audio](../internal/native/playback_darwin_test.go)
the accessibility client found focus on Stop, pressed it and found
focus back on Play. Another press through the old Stop could not start
playback. Both hosts reported underruns during the editor check.

At `6c9e729` on [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52458732591/job/162283567419)
and [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52458732591/job/162283567255),
the [window test](../internal/native/check_darwin_test.go) used the public
macOS accessibility client API to query its own process. It found focus
on the tempo slider after Command-Z, increased it from 100 to 101 BPM,
read the new value, identified the selected accent and pressed Undo.
In `X.x.x..` the client read the selected `x`, replaced it with `g`,
found the caret just after it and selected the new letter. It also read
the full conflict text at beats 2 and 8. [Spoken feedback](macos.md#check-voiceover)
still needs a listener.

On [Apple silicon at `81cb9ac`](https://github.com/EfeKiziltas/syzygo/actions/runs/52481724396/job/162359142587)
and [Intel at `757bca0`](https://github.com/EfeKiziltas/syzygo/actions/runs/52482837640/job/162363366795)
the [accessibility client](../internal/native/client_darwin.m) received
all four notifications. Three reported changes to the tempo, the
notation and the conflict explanation. The fourth reported selection
of the new ghost note. The client read the conflict on beat 2,
pressed **Next conflict** and read the complete explanation on beat 8.

On [Apple silicon at `fd82da5`](https://github.com/EfeKiziltas/syzygo/actions/runs/52501326621/job/162424136577),
the client found focus back on **Track 1 settings** and read the
question mark warning after closing settings. After Undo and reopening
the panel, it requested focus on the notation field. It received a
focus notification and read both `X.x.x..` and the help distinguishing
capital X, lower-case x, lower-case g and full stop. The client
received all seven expected notifications in this run.

On [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52463043983/job/162297431566)
and [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52463043983/job/162297431581)
at `3eef328`, the client moved the first track down and back, reading
the focused position as “1 of 4”, “2 of 4” and “1 of 4”. It obtained
the selected stroke's screen bounds and identified the same stroke
under their centre. The caret after the edit was at most one point wide. The
[Gio text tests](../internal/ui/text_test.go) use the location of the
third character to place the caret by clicking. They check a change of
display scale, both ends of a 240-character draft and an empty field.

At `1fba222` on [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52468672930/job/162316151366)
and [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52468672930/job/162316151315)
the client found a drum emoji and an e with a combining accent by
index and screen position. Each occupies two UTF-16 units. The field
refused an edit to half a character. Replacing both whole characters
with a rest produced `x.X` and cleared the warning. The Edit menu's
Undo restored the selection and warning while the playable steps
stayed `x.X`. Redo restored the rest. After the field closed, Undo
restored the original seven steps.

At 820 × 480 with the metronome, master EQ and four notices visible,
a [sixteen-track conflict](../internal/ui/access_test.go) was too tall
to fit. The reader now gets the full explanation while any line is
visible. Scrolling past the paragraph removes it. Buttons still need
to fit completely before they can act. [Steady reads](../internal/app/session_test.go)
of the combined text reuse the selected explanation.

The [metronome test](../internal/ui/practice_test.go) cycles all three
sounds and count-in lengths. Without a count-in the click is fixed on.
The inactive checkbox gives way to an explanation, and the previous
choice returns with a fresh control when the count-in comes back.

The [walkthrough](../internal/ui/access_test.go) now returns from the
second conflict to the first step through the **Tracks and overview**
scrollbar. It used to move the list directly in the test. The
[scrolling checks](../internal/ui/scroll_test.go) cover 16 tracks with
an expanded 32-step part at 820 × 480, 1000 × 736 and 690 × 410. Every
track handle, the notation field and the overview can be reached.
They also check dragging, keyboard paging, the separate Sound Lab
scrollbar and stale actions on a pad that left the window. Rendering
at 820 × 480 showed the thumb clear of the track settings buttons
in the dark editor and of the light Sound Lab's knobs.

On [Intel at `8d89622`](https://github.com/EfeKiziltas/syzygo/actions/runs/52495674946/job/162406310247)
the [accessibility client](../internal/native/client_darwin.m) also
paged down and back at the compact size. It received both value change
notifications. Pressing the original step reference whilst the step
was hidden and after it returned left the accent in place.

At 820 × 480 with the ride set to 103 BPM, the
[rendered frames](../internal/ui/screenshots_test.go) `cycle-wrap` and
`light-cycle-wrap` showed both “1050 beats” and “262½ bars” underlined
before hover. The [navigation check](../internal/ui/overview_test.go)
found and fixed a jump from Metronome straight to Master volume. Tab and
Shift-Tab now stop on the link once between them. Pressing either line
opens the overview. The metronome has its own separate hit target.

## Sound Lab

The [Intel window test at `80fca11`](https://github.com/EfeKiziltas/syzygo/actions/runs/52430753878/job/162190660183)
closed the editor, then timed out opening Sound Lab in the same process.
Gio was still delivering the first window's detachment. The
[AppKit tests](../internal/native/check_darwin_test.go) now run one
process per command.

At `45f0586`, [Apple silicon](https://github.com/EfeKiziltas/syzygo/actions/runs/52432922857/job/162197435301)
and [Intel](https://github.com/EfeKiziltas/syzygo/actions/runs/52432922857/job/162197435271)
both passed the two separate window tests. The editor accepted `x?x`
through AppKit, kept the playable ride, returned the error and the
notation key, and undid the edit. The [Sound Lab window](../internal/native/lab_darwin_test.go)
played a kick into memory, saved and read it back, parked and reopened
its edited copy, cancelled Quit and undid the duplication. The kit file
was unchanged.

The installed three-limb test on the same hosts reported timing warnings.
Apple silicon missed one timestamp in 558 buffers and reported one clock
jump. Intel missed two in 517 and reported three jumps, one before Play.
The highest available delays were 12.75 and 11.50 ms, respectively.
Both stopped. The hosted timing results vary between runs.

At `86f70a6` the Linux desktop commands ran under Xvfb with Mesa software
rendering and ALSA null output. The Sound Lab run opened an isolated copy
of both catalogues, started and stopped playback, changed the backing,
chose a kick, saved it to the supplied list and quit. Its kit matched the
input byte for byte. The pattern window separately played and edited
the starter, undid the edit, exported three files and quit. Both processes
exited after the final window detached.

The [comparison tests](../internal/lab/session_test.go) try every pair of
kit sounds. The [playback checks](../internal/lab/playback_test.go)
compare the ringing backing sample by sample and hold preparation through
4,000 changes. The [writer tests](../internal/lab/saving_test.go) cover
competing changes to parked drafts, failed validation and a worker that
exits without replying. [Gio tests](../internal/ui/lab_test.go) include
the clipboard, a held pointer, final digits, Stop during checks and
close after a failed save. See the [manual steps](../TESTING.md#check-sound-lab)
for an isolated trial.

Five copies of `TestLabSaveWhilstPlaying` sharing one CPU with the race
detector each timed out before the six-rate check finished. All five
passed with the [virtual test clock](../internal/ui/lab_test.go),
taking 32.4 to 32.7 seconds each. In a separate run, suppressing the
save notification made both Stop delivery cases fail. The checks still
require the worker to wake the window.

The [Apple silicon run at `fbe4429`](https://github.com/EfeKiziltas/syzygo/actions/runs/52440877408/job/162225036561)
lost a Stop selected whilst saving a kick. Finishing the save had retired
the draft's menu commands, including Stop. [Two reproductions](../internal/ui/lab_test.go)
failed on Linux when the worker result arrived in the same frame as the
menu command or one frame earlier. Stop now belongs to the uninterrupted
playback. A second Save still expires. Opening a dialog, reconnecting
or starting again retires the earlier Stop.
The [Intel window at `48d2bfe`](https://github.com/EfeKiziltas/syzygo/actions/runs/52443145123/job/162231923168)
and the [Apple silicon window at `d7def26`](https://github.com/EfeKiziltas/syzygo/actions/runs/52447005715/job/162244777310)
both stopped after Save and completed the remaining draft and Quit checks.

## Universal Mac trial

[Build 13](https://github.com/EfeKiziltas/syzygo/actions/runs/52413775653)
produced the first trial from `91b37fe`. The
[builder](../scripts/package-macos.sh) verified the modules, built for
macOS 13, included the icon, licences and build record, and ad hoc signed
both slices. The [archive checks](../scripts/verify-macos.sh) verified
the signature, contents, source revision, version, library dependencies,
load paths and icon. A mismatched tag failed the
[version check](../scripts/check-version.sh) as expected. No tag or
release was published.

Fresh Apple silicon and Intel runners downloaded the same artifact.
Both checked the inner ZIP's SHA-256, installed it in an empty folder
and ran `Syzygo --version` natively. The [Apple silicon log](https://github.com/EfeKiziltas/syzygo/actions/runs/52413775653/job/162137182927)
and [Intel log](https://github.com/EfeKiziltas/syzygo/actions/runs/52413775653/job/162137182909)
both report 0.1.0. An independent download matched GitHub's outer digest,
the inner checksum and the revision embedded in each Mach-O slice.

This is a development build. See [installation and verification](macos.md)
for getting a current trial. Each run has its own checksum. An ad hoc
signature has no verified publisher identity.

The [Linux job at `c8fcbf9`](https://github.com/EfeKiziltas/syzygo/actions/runs/52425918528/job/162173256452)
passed `go mod tidy -diff` with Go 1.26, including the test fonts
unavailable during the first milestone. The [workflow](../.github/workflows/check.yml)
runs this separately from checking the downloaded modules.

### Installed editor

The [installation check](../cmd/syzygo/check.go) reopens the JSON,
parses the three-line SVG and checks both binary exports in full.
To reproduce the reference, change only the starter tempo to 101 BPM.
Open that file with Syzygy v2.1.0, save and reopen it, then export MIDI
and WAV. Compare the files with Syzygo on the same input. On Linux,
both x86-64 and emulated ARM64 matched the reference byte for byte,
including the decay at the end of the WAV.

| File | Bytes | SHA-256 |
| --- | ---: | --- |
| MIDI | 1,699 | `bd4dbc923e2e31ed2c5cf2fae4f8da01b673fe7bab9d185c87a9fb9067cb1f9e` |
| WAV | 2,713,052 | `a620db5f46bc1bbe160e46ae6302abf11584500d0382db600b711111868f9b2e` |

[Build 14](https://github.com/EfeKiziltas/syzygo/actions/runs/52415539742)
at `86a86ce` added the [installed application check](macos.md#check-the-installed-editor).
The [arm64](https://github.com/EfeKiziltas/syzygo/actions/runs/52415539742/job/162140906078)
and [x86_64](https://github.com/EfeKiziltas/syzygo/actions/runs/52415539742/job/162140906119)
runners independently verified and installed the same trial, with inner SHA-256
`59d3f68034f9ea6887987a514f4bf6fb596358f398b3eb5c53af3884b5c2bf4d`.
The packaged binary opened and rendered a native window, changed the tempo,
played into memory, advanced the beat, stopped, saved and exported all
three formats. A new session resumed the same named, clean 101 BPM pattern.
Both runners passed. The [portable test](../cmd/syzygo/check_test.go)
checks that a missing saved file fails this comparison.
This exercise covers the installed playback engine. Audio hardware and
listening are tracked separately.

At `68a4055` a Linux desktop run of [the interactive trial](macos.md#try-the-editor-with-a-separate-profile)
under Xvfb started with a marker in place of a regular session. It
opened `Starter.json`, played, edited and undid the first ride step,
stopped, exported MIDI, WAV and SVG and quit. The MIDI and WAV matched
Syzygy byte for byte. The example matched [VoiceOver.json](examples/VoiceOver.json).
Only the trial profile received a session. The marker was unchanged.
The [command tests](../cmd/syzygo/trial_test.go) also cover a draft and
refusal of an existing directory or link.

At `d7def26` the [Intel race test](https://github.com/EfeKiziltas/syzygo/actions/runs/52447005715/job/162244777259)
exhausted its 30-second limit during a write, after the installed
editor had passed. Running four race tests on one Linux CPU reproduced
it four times during the WAV export. The test now waits for worker
notifications and Gio timers, with a separate guard for each stage.
In a second batch, preparing playback took 17.27–17.78 seconds and
writing the WAV took 21.27–21.47 seconds. All four completed. The
[existing file test](../cmd/syzygo/check_test.go) checks that the
diagnostic stops on a replacement question and leaves the file alone.
