#!/usr/bin/env bash
# With a tag argument, refuse a tag that would mislabel the download.
set -euo pipefail
cd "$(dirname "$0")/.."
version="$(cat VERSION)"
number='(0|[1-9][0-9]*)'
if [[ ! "$version" =~ ^$number\.$number\.$number$ ]]; then
    echo "Expected a three-part numeric version in VERSION" >&2
    exit 1
fi
if [[ $# -gt 1 || ( $# -eq 1 && "$1" != "v$version" ) ]]; then
    echo "The expected tag for this source is v$version" >&2
    exit 1
fi
if [[ "${GITHUB_REF:-}" = refs/tags/* && "$GITHUB_REF" != "refs/tags/v$version" ]]; then
    echo "VERSION does not match the GitHub tag" >&2
    exit 1
fi
printf '%s\n' "$version"
