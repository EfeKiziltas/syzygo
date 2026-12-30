# Try Syzygo on a Mac

The trial is a development build. Keep your saved patterns backed up.
It has its own identity and data folder, separate from Syzygy. You can
keep both apps installed.

Use the [trial notes](#trial-notes) to record any checks you try.

## Download and verify

1. Sign in to GitHub and open [Check Syzygo on main](https://github.com/EfeKiziltas/syzygo/actions/workflows/check.yml?query=branch%3Amain).
   Choose a successful run with **Package the universal Mac trial**.
   To make a new trial with write access, choose **Run workflow** on
   `main`. Tick **Test the trial on both Apple silicon and Intel Macs**
   if you also want the two native test jobs.
   Check the commit and the repository owner, `EfeKiziltas/syzygo`.
2. In **Artifacts**, download **Syzygo-macOS-trial**. Unzip that outer
   download to find `Syzygo-0.1.0-macOS-universal.zip` and the matching
   `.sha256` file. GitHub keeps each trial for up to 30 days.
3. In Terminal change to the folder containing those two files and run

   ```sh
   shasum -a 256 -c Syzygo-0.1.0-macOS-universal.zip.sha256
   ```

   Expect `OK`. Compare `shasum -a 256 Syzygo-0.1.0-macOS-universal.zip`
   with the checksum in the **Build, sign and verify** step of the same
   run. GitHub's artifact digest covers the outer download. Stop on a
   mismatch.
4. Unzip the verified inner ZIP. Move **Syzygo.app** to Applications
   and open it. The same app contains native code for Apple silicon and
   Intel. The deployment target is macOS 13. See **Syzygo → About Syzygo**
   for the version. To check the exact source revision, read the signed
   build record in Terminal.

   ```sh
   cat /Applications/Syzygo.app/Contents/Resources/Build.txt
   codesign --verify --deep --strict --all-architectures /Applications/Syzygo.app
   /Applications/Syzygo.app/Contents/MacOS/Syzygo --version
   ```

## Check the installed editor

After verifying the download, run this in a desktop session.

```sh
/Applications/Syzygo.app/Contents/MacOS/Syzygo --check
```

A window titled **Checking Syzygo** opens and closes by itself. Expect
`Verified darwin/arm64` on Apple silicon or `Verified darwin/amd64` on
Intel. The check changes the starter tempo to 101 BPM, presses Play,
checks for a signal and an advancing position, and reads **Beat 1**
from the editor. It stops playback, saves the pattern and exports MIDI,
WAV and SVG. It checks all four tracks on each line of the overview and
compares the complete MIDI and WAV files with Syzygy v2.1.0 at 101 BPM.
It then resumes the saved file in a fresh session and compares it with
the edited pattern. The check uses its own
temporary folder and ignores outside input. It never uses your profile
or speakers. Open the app normally to listen on your audio device.

## Try the editor with a separate profile

To do the next two checks without replacing your usual session, quit
Syzygo and choose a **new folder**. From Terminal, run

```sh
/Applications/Syzygo.app/Contents/MacOS/Syzygo --trial "$HOME/Syzygo Trial"
```

From a Git checkout, use `go run -buildvcs=true ./cmd/syzygo --trial "$HOME/Syzygo Trial"`.
The first lines in Terminal give the build, platform and source revision.
Keep them with your trial notes. **Local changes** means the checkout
had uncommitted changes when Go built the app.

The editor opens `Starter.json` at 100 BPM, ready for you to play or
edit. Choose **File → Open…** for `VoiceOver.json` or `ThreeLimbs.json`
in the same folder. A separate `profile` holds settings, instruments,
recovery and the last session. Choose a new folder each time.
Syzygo refuses an existing one.

The regular file and audio controls work here. Keep all your choices
inside the trial folder. **Save still updates a file you open elsewhere.**
Use Save As for anything you want to keep. Quit leaves the trial folder
in place. Opening Syzygo normally resumes your usual session.

## Check file choices

Start with `Starter.json` in the trial folder. If using the regular app,
save your work and use a separate folder and a copy of a pattern.

1. Choose **File → Save As…** and save a copy as `Trial.json`. Export
   MIDI in the same folder. Expect `Trial.mid`. Repeat that export and
   cancel when macOS asks about replacement.
2. Change a step, export MIDI again and confirm replacement of the
   trial MIDI file. Check that the part changed. Press **Undo** in
   Syzygo to return to the saved notes.
3. Export WAV to that folder. In the first track’s settings choose
   **Load WAV**. Check that the sheet offers WAV files. Choose
   `Trial.wav` and check the track keeps its playing technique and
   MIDI note. As a track sound, this recording plays for up to ten
   seconds. The exported WAV itself still contains the entire groove.
4. Choose **Open…** and select `Trial.json`. Cancel Syzygo's question
   about unsaved changes. The recording should remain. Repeat and
   choose **Discard and open**. The first track should have its
   original sound again.

Note which names and folders macOS offered, whether it asked before
replacing the MIDI file and whether cancelling preserved your work.
If Syzygo cannot match the final name to the file it saw before macOS
asked, it may ask again. Check the path before clicking **Replace**.
If the file changed during the decision, Syzygo asks you to try again.
To keep both versions, enter a different path in Syzygo’s question.
The button should change from **Replace** to **Save** or **Export**.
Check the name, then press the new button. In a separate attempt,
rename the destination and press Escape. Neither file should change.
Check that no new “file already exists” error remains in the editor.

## Check VoiceOver

Save any work first. Choose **File → Open…** and select `VoiceOver.json`
from the trial folder. You can also [download it](examples/VoiceOver.json)
using **Download raw file** on GitHub or find it in `docs/examples`
in a source checkout.
This four-track pattern gives the hi-hat to a hand, creating nine
conflicts. The check works with playback stopped.

Use your VoiceOver modifier (VO, normally Control–Option) with the arrow
keys to move. If VoiceOver announces the Syzygo group, use
VO–Shift–Down to interact with it. Use VO–Space to press a button or
follow a link.

1. Find **Track 1 step 1**. Check that you can identify the selected
   accent without pressing it.
2. Find the **Master tempo** slider. Increase it once and check for a
   change from 100 to 101 BPM. Press **Undo** and check for 100 again.
3. Press **9 limb conflicts** below the pattern title. Like the
   **Show the overview** link, it should move focus to **Cycle overview**.
   Check its help for 42 beats, 4 tracks, 52 limb meetings and 9 limb
   conflicts. Look for **Beats 1–14 of 42** and **Conflict 1 of 9**.
   At beat 2, tracks 1, 2 and 3 need more than two hands. Check for
   steps 5, 1 and 5 respectively, followed by a suggestion to choose
   **Pedal · Chick** on track 2.
4. Press **Next conflict** and return to the conflict text. Check for
   **Conflict 2 of 9** and an explanation of beat 8. Open the File menu,
   choose **Open…** and cancel. With the sheet open, check that the
   editor controls cannot act. On return, expect focus on **Next
   conflict**, the same explanation for beat 8 and a tempo of 100.
5. If the first track is out of view, find the **Tracks and overview**
   scrollbar. Decrease it until you reach 0%. Each adjustment scrolls
   by a little less than one page. Check for **1 of 4** on **Track 1
   position**. Increase it once. The ride should move down to
   track 2, keeping focus with it. Decrease it once to restore the
   original order. You can also use Up Arrow or Down Arrow on the handle.
6. Copy the three characters `x?x`. Open **Track 1 settings** and find
   **Track 1 notation**. The field’s help distinguishes capital X from
   lower-case x. Select all the notation and paste once. Check for an
   explanation of the question mark. The pads should still show the
   original seven steps. Typing the first `x` separately would make
   that one stroke the last playable part. Move keyboard focus to
   **Close track settings** and press Return. Check that the first
   announcement and focus ring return to **Track 1 settings** without
   a stop at **Master equalizer**. Find the warning
   again. Press **Undo** to clear the warning.
7. Reopen **Track 1 settings**. In the notation field, select just the
   third character, a lower-case x. Check that you can hear the selection.
   Type `g`. Expect `X.g.x..` and a ghost note on step 3. Check that the
   insertion point is after the g. Select just that letter and check
   that VoiceOver reads the g. Use Return on **Close track settings**
   again. Check for the same immediate return to **Track 1 settings**
   before pressing **Undo**.

Record which controls you could find, what VoiceOver said and where
focus went after each action. Include any skipped or repeated information
and your macOS version. You can close the example without saving it.

## Check playback and output delay

**This check makes sound.** Lower the volume first. Choose built-in
speakers or wired headphones in **System Settings → Sound → Output**.
Quit any other copy of Syzygo. Run the following in Terminal.

```sh
/Applications/Syzygo.app/Contents/MacOS/Syzygo --check-audio
```

From a Git checkout use `go run -buildvcs=true ./cmd/syzygo --check-audio`.
Check the source revision against your trial notes. Both
commands play the [same three parts as Syzygy](https://github.com/EfeKiziltas/syzygy/blob/60c975aa748ef3ec9b026d32175b480e99b1a53b/crates/app/examples/smoke.rs)
at 100 BPM. Listen for kick, pedal hi-hat and ride bell at different
intervals. There should be no count-in. The check runs without a window
and reads no saved work.

Expect six increasing beat readings about half a second apart, reaching
about five beats, then **Stopped**. Each reading includes the highest
level since the previous reading in dBFS, where 0 is full scale. Negative
values are normal. The pedal sounds every 450 ms, so **peak silent** in
any interval fails the check.

After **Stopped**, look for **Three-part mix matched Syzygy v2.1.0**.
At 48 kHz this covers 144,000 frames. Syzygo compares the
first three seconds it sent to the output with the [reference mix](parity-checks.md#three-limb-playback-at-six-rates)
at 44.1, 48, 88.2, 96, 176.4 and 192 kHz. A missing or changed part
fails this comparison even when every level reading showed sound. At
other rates the report says **No reference mix**. The check uses no
microphone and saves no audio. Listen for all three parts throughout.
If the last buffer is still due at the sixth reading, the check waits
up to 300 ms for it before requesting Stop. An incomplete mix fails.

The check measures every playback buffer, including those between
readings. Look below **Stopped** for the
buffer count and the longest measured delay. The report includes the
backend, output type, channel count, sample rate, actual buffer size and
any underruns. The delay uses the last frame sent to Core Audio.
The direct audio unit uses the presentation timestamp and the queue
fallback uses its sample clock.
When available, the separate **Device buffer** line after Stop shows
the largest total of buffer size, latency and safety offset reported
together by the active device. Syzygo checks on opening, at each
half-second reading and after any wait for the final buffer. A brief
change between readings may only show up in the playback buffer timings.
This calculation follows the reference Mac backend. The device buffer
size can differ from the frames Syzygo fills in one callback, especially
with the queue fallback. The two delays can overlap. Do not add them.

For the direct unit, compare **First silent render** on the device
with the longest render during playback. These measure time from the
native call until the samples are ready, including any pauses by the
operating system. The first reading shows how much time elapsed before
mixing and, within that, how much elapsed before calling Go. All three
times start when the native callback reads the clock. **Over one buffer
period** counts renders that took longer than their own buffer.
A render can exceed that period and still finish before the first
sample is due. Check the first-sample timings, missing delay readings
and underruns separately.

During playback, **Longest wait before mixing** covers the time from
the native call to the start of the mixer. **Longest mix and report**
covers the work from then until the buffer and position are ready.
Each includes any time when the operating system paused that thread.
The two longest intervals may come from different buffers.

The first sample has a separate presentation time. **Late at entry**
means it was already due when Core Audio called Syzygo. This also counts
as an unavailable delay. **Late during render** counts first samples
that were still on time at entry but late by the end of the callback.
The number in brackets shows how many of those were already late when
mixing started. A missing timestamp alone counts towards neither late
total. These measurements do not identify what caused a pause.

The check exits with an error for a missing timestamp, a delay above
20 ms, a late first sample, a stuck or implausibly fast clock, a lost
signal, a change of output, a failed Stop or an underrun. Bluetooth and
AirPlay need a separate wired or built-in run. A virtual or aggregate route may hide
the last part of the signal path. For the 20 ms check, select the
physical output directly and run the command again.
This tests driver reports. Only a listener can confirm that the three
parts sound right and stop cleanly.

If the direct unit reports a jump, the report shows up to four examples.
A positive number means the sample clock skipped frames. A negative one
means it went backwards relative to the expected position. Each line
gives the number of frames sent since opening and whether Play was
requested at the time. On opening, Syzygo gives the device three silent
buffers to settle, starting that count again if the sample clock jumps.
The underrun total covers setup, playback and the last callbacks as
the drums ring out. The report tells you how many occurred before Play.
The command checks Stop after 300 ms, closes the output and then compares
the mix. The final count can be higher than the sixth reading.

For a test report, keep the command output, the build revision, macOS
version and the output you used. Include any gap, click or lag you heard.
When trying another output, check that the normal app stops and waits
for Play after reconnecting. Some Macs keep the same device when you
change from headphones to speakers. Syzygo can detect a change of port
if Core Audio reports both selections. The editor checks every 125 ms,
so sound can briefly reach the new output before it stops. Pause playback
before unplugging headphones.

To follow the same parts in the editor, open `ThreeLimbs.json` in a
[trial folder](#try-the-editor-with-a-separate-profile). Lower the
volume and press **Play**. The kick repeats after four steps, the
pedal after three and the ride bell after five. They start together
again after 15 beats, or nine seconds at 100 BPM. Try **Solo** on
each track in turn to hear it by itself. Turn Solo off before choosing
the next track. Press **Stop** when finished.

## Compare the sounds

Use the [listening set](parity-checks.md#kit-and-groove-comparison).
Open the same JSON in each application, or play the two WAV exports on
the same output at the same volume. Leave the metronome and count-in off.
Start quietly. Take breaks between families.

1. Compare each single accent. Listen for changes to the first strike,
   the ring and the way the sound dies away.
2. In each roll, listen for four quiet taps, four ordinary strokes and
   four accents. Try both 140 and 164 BPM. Note any missing strike,
   abrupt change in level or identical-sounding repeats.
3. Compare the starter and the three-limb pattern. In grooves 03 and 05
   listen for the pedal closing the open hi-hat. Listen for the same
   effect in the full mix in 04 and 06.

Keep the build revisions, output, sample rate, file names and whether
you heard live playback or exports. Report the first different hit or
beat, or say which comparisons sounded the same.

## Trial notes

Copy the lines you need. A partial result is useful. Leave out personal
folder names and device serial numbers. For a problem, include the steps
that led to it and what happened when you tried again.

```text
Syzygo revision and build number, or source checkout
macOS version and processor

Save As and suggested MIDI name
MIDI after Cancel, then after confirming Replace
WAV sound after cancelling Open, then after Discard and open

What VoiceOver said for the accent, tempo change and Undo
Conflict details on beats 2 and 8, focus during Open and after Cancel
Scroll, track order, invalid notation, selected letter and ghost note

Output, connection and sample rate
What I heard during --check-audio and saw in the editor
Full --check-audio output

Listening comparison, versions and live playback or exports
Single hits, quiet rolls, ordinary strokes and accents
Grooves, pedal closures, repeats and any different hit or beat
```

## If macOS warns about opening

The trial has an **ad hoc signature**. This seals the app's contents but
does not identify the developer to Apple. The trial has no notarisation.
If macOS says it cannot verify the developer, first check the source,
checksum and signature above. If you trust this build, try opening it once,
then look in **System Settings → Privacy & Security** for the entry naming
Syzygo and choose **Open Anyway**. Keep the system's normal security
settings. If the signature fails or macOS reports damage, discard that
copy and verify a fresh download. A [source build](../README.md#run-from-source)
is another way to try the app.

## If you hear nothing

Check the output and volume in **System Settings → Sound → Output**.
Press **Play** after selecting the output. Check master and track volume,
Mute and Solo. If the device is unavailable you can still edit and export.
Reconnect the device or select the built-in speakers, then use **Retry**.
A replacement output starts silent. Press **Play** again to hear it.
For timing checks use a wired or built-in output. Bluetooth can add a
substantial delay. The [test plan](../TESTING.md#performance-and-device-tests)
distinguishes device timing from the portable mixer checks.

## Make a trial from source

On a Mac with Go and the Xcode Command Line Tools, start in a clean Syzygo
checkout. The [version](../VERSION) belongs to this project. A matching
tag is checked when present. These commands create no tag or release.

```sh
scripts/check-version.sh "v$(cat VERSION)"
go test -mod=readonly ./...
scripts/package-macos.sh
```

The [builder](../scripts/package-macos.sh) compiles both CPU slices with
trimmed source paths and seals the icon, version, build record and licences.
Go embeds the kit, supplied instruments and fonts. The
[archive check](../scripts/verify-macos.sh) unpacks into a new folder,
checks metadata, linked libraries, deployment target, signature and
native version. To recheck a trial of the current commit, pass the
directory containing the ZIP and checksum.

```sh
scripts/verify-macos.sh "dist/Syzygo-$(cat VERSION)-$(git rev-parse --short=8 HEAD)" "$(git rev-parse HEAD)"
```

The [workflow](../.github/workflows/check.yml) has read-only repository
permissions. Pushes to `main` and pull requests run on Ubuntu only.
Starting a run manually also builds the universal ZIP on a single Mac
in parallel with the Linux checks. Packaging uses macOS 15 on Intel
on the first attempt. If that queue times out, **Re-run failed jobs**
requests an Apple silicon host for the same build.

The ZIP is available as soon as packaging succeeds. For changes to
AppKit, VoiceOver or Core Audio, select the extra Mac tests. Each job
checks the host CPU, downloads the same ZIP to a fresh runner and
tests the installed app before building from source. The
[runner images](https://github.com/actions/runner-images#available-images)
for those tests use macOS 26 on Apple silicon and macOS 15 on Intel. The app still
targets macOS 13. A packaging check alone does not test either editor window.
Publication and Developer ID signing are separate decisions.
