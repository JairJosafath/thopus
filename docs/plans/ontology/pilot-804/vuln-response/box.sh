#!/bin/sh
# box.sh ARGS...: pilot.py ARGS in a mount namespace of its own. A build then gets an empty /tmp, not
# shared with any other build, without this session's logs and without the CLI's own cache.
# pilot.py itself still reaches its folder, and hides it from the agent as before.
P=$(cd "$(dirname "$0")" && pwd -P)
[ -n "$IN_BOX" ] || exec env IN_BOX=1 unshare -m --propagation private "$P/box.sh" "$@"
unset IN_BOX
set -e
K=/mnt/pilot-$$  # its own name: builds start side by side
mkdir -p /mnt/pilot/run /mnt/pilot/bin "$K"
mount --bind "$P" "$K"
cd /
mount -t tmpfs -o size=3g,mode=1777 none /tmp
mkdir -p "$P"
mount --move "$K" "$P"
rmdir "$K"
for d in /root/.cache/claude-cli-nodejs; do [ ! -d "$d" ] || mount -t tmpfs none "$d"; done
# This container signs commits with a program in the /tmp that is hidden now: pilot.py commits without.
[ ! -f /root/.gitconfig ] || mount --bind /dev/null /root/.gitconfig
exec python3 "$P/pilot.py" "$@"
