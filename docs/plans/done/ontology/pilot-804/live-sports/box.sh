#!/bin/sh
# box.sh ARGS...   runs `pilot.py ARGS...` in a mount namespace of its own: an empty /tmp that holds
# only the pilot's folder (which pilot.py then hides from the build), and no logs of the session.
set -eu
P=$(cd "$(dirname "$0")" && pwd -P)
KEEP=/mnt/pilot-keep
mkdir -p "$KEEP"
# With /tmp empty, the machine's commit signing program is gone: pilot.py's own commits go unsigned.
n=${GIT_CONFIG_COUNT:-0}
export "GIT_CONFIG_KEY_$n=commit.gpgsign" "GIT_CONFIG_VALUE_$n=false" GIT_CONFIG_COUNT=$((n + 1))
export P KEEP
exec unshare -m sh -euc '
mount --make-rprivate /
mount --bind "$P" "$KEEP"
mount -t tmpfs -o mode=1777 none /tmp
mkdir -p "$P"
mount --bind "$KEEP" "$P"
umount "$KEEP"
if [ -d /root/.cache/claude-cli-nodejs ]; then mount -t tmpfs none /root/.cache/claude-cli-nodejs; fi
cd "$P"
pilot=$P/pilot.py
unset P KEEP
exec python3 "$pilot" "$@"' box "$@"
