#!/usr/bin/env bash
# Runs the README's own repository instructions in a container of each
# distribution, then installs, lists and removes a real app with the result.
#   tests/test-repos.sh [image ...]
# To test a local build of the repositories, serve it and set
#   BASE=http://<address reachable from containers>/repos
set -uo pipefail
cd "$(dirname "$0")/.."
images=("$@")
[ $# -gt 0 ] || images=(debian:12 debian:13 ubuntu:22.04 ubuntu:24.04 fedora:latest almalinux:9 rockylinux/rockylinux:10 archlinux:latest opensuse/leap:latest opensuse/tumbleweed:latest)

# first code block under the README heading that starts with $1
block() { awk -v h="### $1" 'index($0,h)==1{f=1;next} f&&/^```bash/{p=1;next} p&&/^```/{exit} p' README.md; }

failed=0
for image in "${images[@]}"; do
    case "$image" in
        debian*|ubuntu*) steps="$(block Debian)"; prep='export DEBIAN_FRONTEND=noninteractive; apt-get update -qq; apt-get install -y -qq curl ca-certificates' ;;
        fedora*|alma*|rocky*) steps="$(block Fedora)"; prep=: ;;
        arch*) steps="$(block Arch)"; prep='pacman-key --init; pacman-key --populate' ;;
        opensuse*) steps="$(block openSUSE)"; prep=: ;;
        *) echo "unknown family: $image"; exit 2 ;;
    esac
    [ -n "$steps" ] || { echo "no README block for $image"; exit 2; }
    [ -z "${BASE:-}" ] || steps="${steps//https:\/\/brunton.nuevvo.com\/repos/$BASE}"
    log="$(mktemp)"
    # sudo is a pass-through that answers yes; everything else is as documented
    if docker run --rm -i --add-host=host.docker.internal:host-gateway "$image" bash -s > "$log" 2>&1 <<EOF
$prep
cat > /usr/local/bin/sudo <<'SUDO'
#!/bin/sh
case "\$1" in
    dnf) shift; exec dnf -y "\$@" ;; # these two refuse to ask without a terminal
    zypper) shift; exec zypper --non-interactive "\$@" ;;
esac
exec "\$@"
SUDO
chmod +x /usr/local/bin/sudo
cat > /steps.sh <<'STEPS'
set -e
$steps
STEPS
export PATH="/usr/local/bin:\$PATH"
yes | bash /steps.sh || { [ "\${PIPESTATUS[1]}" = 0 ] || exit 1; }
set -e
command -v brunton
brunton --version
cd; brunton add appimagetool --yes
test -x ~/.local/bin/appimagetool && test -f ~/.local/share/applications/appimagetool.desktop
brunton rm appimagetool
test ! -e ~/.local/share/brunton/appimagetool
brunton self-update --check || true
echo ALL-GOOD
EOF
    then :; fi
    if grep -q '^ALL-GOOD$' "$log"; then
        echo "ok    $image  ($(grep -m1 '^brunton [0-9]' "$log") from $(grep -m1 '/brunton$' "$log"))"
    else
        echo "FAIL  $image"; tail -25 "$log" | sed 's/^/      /'; failed=1
    fi
    rm -f "$log"
done
exit $failed
