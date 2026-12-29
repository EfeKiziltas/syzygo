#!/usr/bin/env bash
# Verify a trial made by our own build before running its native slice.
# Usage: verify-macos.sh DIRECTORY SOURCE_COMMIT [NEW_INSTALL_DIRECTORY]
set -euo pipefail
export LC_ALL=C
root="$(cd "$(dirname "$0")/.." && pwd)"
version="$("$root/scripts/check-version.sh")"
name="Syzygo-$version-macOS-universal.zip"
dir="$(cd "$1" && pwd)"
commit="$2"
fail() {
    echo "$*" >&2
    exit 1
}
[[ "$commit" =~ ^[0-9a-f]{40}$ ]] || fail "Pass the complete source commit"
actual="$(cd "$dir" && shasum -a 256 "$name")"
[[ "$actual" = "$(cat "$dir/$name.sha256")" ]] || fail "Wrong checksum"
echo "$actual"
unzip -tq "$dir/$name"
expected='Syzygo.app/Contents/Info.plist
Syzygo.app/Contents/MacOS/Syzygo
Syzygo.app/Contents/Resources/Build.txt
Syzygo.app/Contents/Resources/Syzygo.icns
Syzygo.app/Contents/Resources/Syzygy-LICENSE.txt
Syzygo.app/Contents/Resources/Third-party.txt
Syzygo.app/Contents/_CodeSignature/CodeResources'
contents="$(unzip -Z1 "$dir/$name" | grep -v '/$' | sort)"
[[ "$contents" = "$expected" ]] || fail "Missing or unexpected archive contents: $contents"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
install="${3:-$work/Applications}"
mkdir "$install"
ditto -x -k "$dir/$name" "$install"
app="$install/Syzygo.app"
info="$app/Contents/Info.plist"
bin="$app/Contents/MacOS/Syzygo"
resources="$app/Contents/Resources"
[[ -x "$bin" && -s "$resources/Syzygo.icns" ]] || fail "Missing executable or icon"
[[ -z "$(find "$app" -type l -print)" ]] || fail "Unexpected symbolic link"
plutil -lint "$info"
field() { plutil -extract "$1" raw -o - "$info"; }
[[ "$(field CFBundleIdentifier)" = io.github.efekiziltas.syzygo ]] || fail "Wrong bundle identifier"
[[ "$(field CFBundleExecutable)" = Syzygo && "$(field CFBundlePackageType)" = APPL ]] || fail "Wrong executable"
[[ "$(field CFBundleShortVersionString)" = "$version" ]] || fail "Wrong bundle version"
[[ "$(field CFBundleVersion)" =~ ^[1-9][0-9]{0,3}$ ]] || fail "Wrong build number"
[[ "$(field SyzygoSourceRevision)" = "$commit" ]] || fail "Wrong source revision"
[[ "$(field CFBundleIconFile)" = Syzygo.icns ]] || fail "Wrong icon"
[[ "$(field LSMinimumSystemVersion)" = 13.0 ]] || fail "Unexpected deployment target"
grep -Fx "Commit $commit" "$resources/Build.txt"
grep -q 'MIT License' "$resources/Syzygy-LICENSE.txt"
grep -q 'gioui.org ' "$resources/Third-party.txt"
grep -q 'Bigelow & Holmes' "$resources/Third-party.txt"
iconutil -c iconset "$resources/Syzygo.icns" -o "$work/unpacked.iconset"
[[ -s "$work/unpacked.iconset/icon_512x512@2x.png" ]] || fail "Missing Retina icon"
codesign --verify --deep --strict --all-architectures --verbose=2 "$app"
identity="$(codesign -dv --verbose=4 "$app" 2>&1)"
grep -Fx 'Identifier=io.github.efekiziltas.syzygo' <<< "$identity"
grep -Fx 'Signature=adhoc' <<< "$identity"
archs="$(lipo -archs "$bin")"
[[ "$archs" = "arm64 x86_64" || "$archs" = "x86_64 arm64" ]] || fail "Unexpected CPU slices: $archs"
for arch in arm64 x86_64; do
    lipo "$bin" -verify_arch "$arch"
    otool -arch "$arch" -L "$bin" | awk '
        /^\t/ {
            print $1
            if ($1 == "/usr/lib/libSystem.B.dylib") systemlib = 1
            if ($1 !~ "^(/System/Library/Frameworks/|/usr/lib/)") foreign = 1
        }
        END { if (!systemlib || foreign) exit 1 }
    ' || fail "Unexpected linked library for $arch"
    otool -arch "$arch" -l "$bin" | awk '
        $1 == "cmd" && $2 == "LC_RPATH" { bad = 1 }
        $1 == "minos" || ($1 == "version" && legacy) {
            found = 1
            if ($2 + 0 > 13) bad = 1
        }
        $1 == "cmd" { legacy = ($2 == "LC_VERSION_MIN_MACOSX") }
        END { if (bad || !found) exit 1 }
    ' || fail "Check the load paths and minimum OS for $arch"
done
strings -a "$bin" > "$work/strings"
for path in "$HOME/" "$root/" "/Users/runner/" "/private/var/folders/"; do
    if grep -Fq "$path" "$work/strings"; then fail "Executable contains a build-machine path"; fi
done
[[ "$("$bin" --version)" = "Syzygo $version" ]] || fail "Wrong executable version"
echo "Verified Syzygo $version ($archs), launched --version on $(uname -m)"
