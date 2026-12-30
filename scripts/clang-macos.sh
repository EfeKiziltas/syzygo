#!/usr/bin/env bash
# cgo invokes its C compiler from several different working directories.
set -euo pipefail
mac="$(cd "$(dirname "$0")/../packaging/macos" && pwd)"
case "$GOARCH" in
    arm64) cpu=arm64 ;;
    amd64) cpu=x86_64 ;;
    *) echo "Unsupported Mac architecture $GOARCH" >&2; exit 1 ;;
esac
# Only the linker sees the extra .tbd files. Clang still needs the SDK's
# CoreFoundation headers and its Objective-C runtime declarations.
exec "$LLVM_BIN/clang" -target "$cpu-apple-macos$MACOSX_DEPLOYMENT_TARGET" \
    -isysroot "$SDKROOT" -I"$mac/include" -fuse-ld=lld \
    "-Wl,-F,$SYZYGO_FRAMEWORKS,-F,$mac/frameworks" -Wno-unused-command-line-argument "$@"
