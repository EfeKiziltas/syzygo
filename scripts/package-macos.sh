#!/usr/bin/env bash
# Build the same universal archive for a local trial or a tagged release.
set -euo pipefail
umask 022
cd "$(dirname "$0")/.."
root=$PWD
version="$(scripts/check-version.sh)"
commit="$(git rev-parse HEAD)"
build="${GITHUB_RUN_NUMBER:-1}"
out="${1:-$root/dist/Syzygo-$version-${commit:0:8}}"
if [[ ! "$build" =~ ^[1-9][0-9]{0,3}$ || -n "$(git status --porcelain)" ]]; then
    echo "Use a clean checkout and a build number between 1 and 9999" >&2
    exit 1
fi
if [[ -n "${GITHUB_SHA:-}" && "$commit" != "${GITHUB_SHA:-}" ]]; then
    echo "The checkout differs from the workflow revision" >&2
    exit 1
fi
if [[ -e "$out" ]]; then
    echo "Choose a new folder for the trial. $out already exists" >&2
    exit 1
fi
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
app="$work/Syzygo.app"
resources="$app/Contents/Resources"
binary="$app/Contents/MacOS/Syzygo"
mkdir -p "$resources" "$app/Contents/MacOS"

# Use the same target for cgo and the system linker on both architectures.
export MACOSX_DEPLOYMENT_TARGET=13.0
export CGO_ENABLED=1 GOOS=darwin
host=$(uname -s)
case "$host" in
    Darwin) lipo=lipo ;;
    Linux)
        export LLVM_BIN="${LLVM_BIN:-/usr/lib/llvm-18/bin}"
        lipo="$LLVM_BIN/llvm-lipo"
        : "${SDKROOT:?Set SDKROOT to the extracted OSXCross Open SDK}"
        export SYZYGO_FRAMEWORKS="$work/frameworks"
        bash scripts/macos-frameworks.sh "$SYZYGO_FRAMEWORKS"
        # cgo does not track headers outside each package in its build cache.
        export GOCACHE="$work/cache"
        export PATH="$root/scripts:$PATH"
        export CC=clang-macos.sh
        export CGO_LDFLAGS="-O2 -g -framework Foundation -framework CoreVideo"
        ;;
    *) echo "Use Linux or macOS to build Syzygo" >&2; exit 1 ;;
esac
go mod verify
for arch in arm64 amd64; do
    GOARCH="$arch" go build -mod=readonly -trimpath -buildvcs=true \
        -ldflags "-s -w -X github.com/EfeKiziltas/syzygo/internal/buildinfo.Release=$version" \
        -o "$work/$arch" ./cmd/syzygo
done
"$lipo" -create -output "$binary" "$work/arm64" "$work/amd64"
chmod 755 "$binary"

sed -e "s/@VERSION@/$version/" -e "s/@BUILD@/$build/" -e "s/@COMMIT@/$commit/" \
    packaging/macos/Info.plist > "$app/Contents/Info.plist"
cp packaging/macos/Syzygo.icns "$resources/Syzygo.icns"

# The kit, supplied instruments and fonts are embedded in the binary.
# Package the licences of the modules actually used for the Mac target.
cp docs/syzygy-LICENSE-MIT.txt "$resources/Syzygy-LICENSE.txt"
printf 'Syzygo %s\nCommit %s\nBuild %s\n' "$version" "$commit" "$build" > "$resources/Build.txt"
go list -mod=readonly -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/syzygo \
    | LC_ALL=C sort -u > "$work/modules"
{
    printf 'Go runtime\n\n'
    cat "$(go env GOROOT)/LICENSE"
    while read -r name revision dir; do
        [[ -n "$name" ]] || continue
        printf '\n\n%s %s\n\n' "$name" "$revision"
        cat "$dir/LICENSE"
        case "$name" in
            github.com/go-text/typesetting) cat "$dir/harfbuzz/LICENSE" ;;
            golang.org/x/exp/shiny) cat "$dir/materialdesign/icons/LICENSE" ;;
            golang.org/x/image) cat "$dir/font/gofont/ttfs/README" ;;
        esac
    done < "$work/modules"
} > "$resources/Third-party.txt"

# An ad hoc signature checks integrity. It provides no developer identity.
name="Syzygo-$version-macOS-universal.zip"
if [[ "$host" == Darwin ]]; then
    codesign --force --sign - --timestamp=none "$app"
    ditto -c -k --norsrc --keepParent "$app" "$work/$name"
else
    rcodesign sign --config-file /dev/null --timestamp-url none "$app"
    (cd "$work" && zip -q -X -r "$name" Syzygo.app)
fi
(cd "$work" && shasum -a 256 "$name" > "$name.sha256")
scripts/verify-macos.sh "$work" "$commit"
mkdir -p "$out"
cp "$work/$name" "$work/$name.sha256" "$out/"
cat "$out/$name.sha256"
printf 'Created %s/%s\n' "$out" "$name"
