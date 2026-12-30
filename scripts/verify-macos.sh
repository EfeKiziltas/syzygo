#!/usr/bin/env bash
# Check the archive on either build host. Only macOS can launch it.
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
host=$(uname -s)
if [[ "$host" == Darwin ]]; then
    ditto -x -k "$dir/$name" "$install"
    lipo=lipo
    otool=otool
else
    unzip -q "$dir/$name" -d "$install"
    llvm="${LLVM_BIN:-/usr/lib/llvm-18/bin}"
    lipo="$llvm/llvm-lipo"
    otool="$llvm/llvm-otool"
fi
app="$install/Syzygo.app"
info="$app/Contents/Info.plist"
bin="$app/Contents/MacOS/Syzygo"
resources="$app/Contents/Resources"
[[ -x "$bin" && -s "$resources/Syzygo.icns" ]] || fail "Missing executable or icon"
[[ -z "$(find "$app" -type l -print)" ]] || fail "Unexpected symbolic link"
field() {
    if [[ "$host" == Darwin ]]; then
        plutil -extract "$1" raw -o - "$info"
    else
        python3 -c 'import plistlib,sys; print(plistlib.load(open(sys.argv[1],"rb"))[sys.argv[2]])' "$info" "$1"
    fi
}
[[ "$(field CFBundleIdentifier)" = io.github.efekiziltas.syzygo ]] || fail "Wrong bundle identifier"
[[ "$(field CFBundleExecutable)" = Syzygo && "$(field CFBundlePackageType)" = APPL ]] || fail "Wrong executable"
[[ "$(field CFBundleShortVersionString)" = "$version" ]] || fail "Wrong bundle version"
[[ "$(field CFBundleVersion)" =~ ^[1-9][0-9]{0,3}$ ]] || fail "Wrong build number"
[[ "$(field SyzygoSourceRevision)" = "$commit" ]] || fail "Wrong source revision"
[[ "$(field CFBundleIconFile)" = Syzygo.icns ]] || fail "Wrong icon"
[[ "$(field LSMinimumSystemVersion)" = 13.0 ]] || fail "Unexpected deployment target"
printf 'Syzygo %s\nCommit %s\nBuild %s\n' "$version" "$commit" "$(field CFBundleVersion)" | cmp - "$resources/Build.txt"
grep -q 'MIT License' "$resources/Syzygy-LICENSE.txt"
grep -q 'gioui.org ' "$resources/Third-party.txt"
grep -q 'Bigelow & Holmes' "$resources/Third-party.txt"
cmp "$root/packaging/macos/Syzygo.icns" "$resources/Syzygo.icns"
if [[ "$host" == Darwin ]]; then
    iconutil -c iconset "$resources/Syzygo.icns" -o "$work/unpacked.iconset"
    [[ -s "$work/unpacked.iconset/icon_512x512@2x.png" ]] || fail "Missing Retina icon"
    codesign --verify --deep --strict --all-architectures --verbose=2 "$app"
    identity="$(codesign -dv --verbose=4 "$app" 2>&1)"
    grep -Fx 'Identifier=io.github.efekiziltas.syzygo' <<< "$identity"
    grep -Fx 'Signature=adhoc' <<< "$identity"
fi
archs="$("$lipo" -archs "$bin" | awk '{$1=$1;print}')"
[[ "$archs" = "arm64 x86_64" || "$archs" = "x86_64 arm64" ]] || fail "Unexpected CPU slices: $archs"
for arch in arm64 x86_64; do
    "$lipo" "$bin" -verify_arch "$arch"
    "$lipo" -thin "$arch" "$bin" -output "$work/$arch"
    if [[ "$host" == Linux ]]; then
        python3 "$root/scripts/check-adhoc.py" "$app/Contents" "$work/$arch"
        go version -m "$work/$arch" > "$work/metadata"
        grep -Fq "vcs.revision=$commit" "$work/metadata" || fail "Wrong executable revision"
        grep -Fq 'vcs.modified=false' "$work/metadata" || fail "Uncommitted source"
    fi
    "$otool" -L "$work/$arch" | awk '
        /^\t/ {
            print $1
            if ($1 == "/usr/lib/libSystem.B.dylib") systemlib = 1
            if ($1 !~ "^(/System/Library/Frameworks/|/usr/lib/)") foreign = 1
        }
        END { if (!systemlib || foreign) exit 1 }
    ' || fail "Unexpected linked library for $arch"
    "$otool" -l "$work/$arch" | awk '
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
echo "Verified Syzygo $version ($archs)"
if [[ "$host" == Darwin ]]; then
    [[ "$("$bin" --version)" = "Syzygo $version" ]] || fail "Wrong executable version"
    echo "Launched --version on $(uname -m)"
fi
