#!/bin/sh
# box.sh CMD...: runs pilot.py with a /tmp of its own, so that a build sees neither this session's logs nor another build's files.
S=/tmp/claude-0/s/840387840584/scratchpad; K=/mnt/keep
mkdir -p $K; export S K
exec unshare -m sh -c 'mount --make-rprivate / && mount --bind $S $K && mount -t tmpfs none /tmp && mkdir -p $S && mount --bind $K $S && mount --bind $S/pilot/gitconfig-box /root/.gitconfig && umount $K && mount -t tmpfs none /root/.cache/claude-cli-nodejs && cd $S/pilot && unset S K && exec "$@"' box "$@"
