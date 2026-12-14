#!/usr/bin/env bash
# Runs a command in an isolated home that looks like /home/you, for demos and
# screenshots. Your own home is not even visible to it.
#   tests/demo-home.sh <folder to use as the home> command [args]
set -euo pipefail
home="$(realpath "$1")"; shift
exec bwrap --dev-bind / / --tmpfs /home --bind "$home" /home/you --tmpfs /run/user \
    --unsetenv XDG_DATA_HOME --unsetenv XDG_CACHE_HOME --unsetenv XDG_CONFIG_HOME --unsetenv DBUS_SESSION_BUS_ADDRESS \
    --setenv HOME /home/you --setenv USER you --setenv PATH /home/you/.local/bin:/usr/bin:/bin \
    --chdir /home/you "$@"
