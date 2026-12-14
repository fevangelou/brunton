#!/usr/bin/env bash
# Builds the .deb, .rpm and Arch packages into dist/ (run "make dist" first).
#   RELEASE=<build number> [SIGNING_KEY=<private key file>] tests/build-packages.sh
# Needs nfpm: go install github.com/goreleaser/nfpm/v2/cmd/nfpm@latest
set -euo pipefail
cd "$(dirname "$0")/.."
export VERSION RELEASE="${RELEASE:-1}" GOARCH
VERSION="$(grep -E '^const version = ' main.go | cut -d'"' -f2)"
config="$(mktemp)"
trap 'rm -f "$config"' EXIT
rm -f dist/*.deb dist/*.rpm dist/*.pkg.tar.zst
for GOARCH in amd64 arm64; do
    sed "s/\${GOARCH}/$GOARCH/g; s/\${VERSION}/$VERSION/g; s/\${RELEASE}/$RELEASE/g" .nfpm.yaml > "$config"
    if [ -n "${SIGNING_KEY:-}" ]; then
        # dnf and zypper check each rpm's own signature
        printf '  signature:\n    key_file: %s\n' "$SIGNING_KEY" >> "$config"
    fi
    for format in deb rpm archlinux; do
        nfpm package -f "$config" -p "$format" -t dist/
    done
done
