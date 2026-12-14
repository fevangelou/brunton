#!/usr/bin/env bash
# Builds signed apt, rpm and pacman repositories from dist/ into a folder.
#   tests/build-repos.sh docs/repos <gpg key id>
# Only the newest build is kept: the folder is committed, and packages are large.
# Needs dpkg-dev apt-utils createrepo-c pacman-package-manager libarchive-tools
# xz-utils gnupg.
set -euo pipefail
cd "$(dirname "$0")/.."
out="$1" key="$2"
rm -rf "$out"
mkdir -p "$out"
sign() { gpg --batch --yes --default-key "$key" "$@"; }
gpg --armor --export "$key" > "$out/gpg.asc"

# apt
apt="$out/apt" dist="$out/apt/dists/stable"
mkdir -p "$apt/pool/main"
cp dist/*.deb "$apt/pool/main/"
for arch in amd64 arm64; do
    mkdir -p "$dist/main/binary-$arch"
    (cd "$apt" && dpkg-scanpackages -m -a "$arch" pool/main) > "$dist/main/binary-$arch/Packages"
    # .xz, not .gz: Cloudflare caches .gz, and a stale index fails "apt update"
    xz -9kf "$dist/main/binary-$arch/Packages"
done
release="$(apt-ftparchive \
    -o APT::FTPArchive::Release::Origin=brunton \
    -o APT::FTPArchive::Release::Label=brunton \
    -o APT::FTPArchive::Release::Suite=stable \
    -o APT::FTPArchive::Release::Codename=stable \
    -o APT::FTPArchive::Release::Architectures="amd64 arm64" \
    -o APT::FTPArchive::Release::Components=main \
    release "$dist")"
printf '%s\n' "$release" > "$dist/Release"
sign -abs -o "$dist/Release.gpg" "$dist/Release"
sign --clearsign -o "$dist/InRelease" "$dist/Release"

# rpm (dnf, yum, zypper)
mkdir -p "$out/rpm/packages"
cp dist/*.rpm "$out/rpm/packages/"
createrepo_c --quiet --general-compress-type=gz "$out/rpm"
sign -abs -o "$out/rpm/repodata/repomd.xml.asc" "$out/rpm/repodata/repomd.xml"

# pacman
for arch in x86_64 aarch64; do
    dir="$out/arch/$arch"
    mkdir -p "$dir"
    cp dist/*-"$arch".pkg.tar.zst "$dir/"
    for p in "$dir"/*.pkg.tar.zst; do sign -b -o "$p.sig" "$p"; done
    repo-add --quiet "$dir/brunton.db.tar.gz" "$dir"/*.pkg.tar.zst
    # plain files, not links: GitHub Pages does not follow them
    for f in db files; do
        rm -f "$dir/brunton.$f"
        mv "$dir/brunton.$f.tar.gz" "$dir/brunton.$f"
        sign -b -o "$dir/brunton.$f.sig" "$dir/brunton.$f"
    done
done
