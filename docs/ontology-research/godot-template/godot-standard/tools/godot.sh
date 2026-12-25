#!/bin/sh
# Runs Godot without a screen and fails when it prints an error, because Godot
# can exit 0 after a script that doesn't compile.
godot=$1
shift
out=$("$godot" --headless --path . "$@" 2>&1)
code=$?
echo "$out" | grep -v '^$' | tail -n 30
if [ "$code" -ne 0 ]; then exit "$code"; fi
if echo "$out" | grep -qE '^(SCRIPT |USER )?ERROR|Parse Error'; then exit 1; fi
