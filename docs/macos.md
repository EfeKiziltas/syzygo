# Try Syzygo on a Mac

The trial is a development build. Keep your saved patterns backed up.
It has its own identity and data folder, separate from Syzygy. You can
keep both apps installed.

## Download and verify

1. Sign in to GitHub and open [Check Syzygo on main](https://github.com/EfeKiziltas/syzygo/actions/workflows/check.yml?query=branch%3Amain).
   Choose a successful run with **Install trial** passing on both Macs.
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
permissions. A push to main or a manual run can keep a downloadable trial.
Pull requests test packaging without uploading a build. Publication and
Developer ID signing are separate decisions.
