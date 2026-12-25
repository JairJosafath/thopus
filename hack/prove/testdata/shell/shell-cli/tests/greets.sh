#!/bin/sh
test -s "$HOME/words" || { echo "no word list"; exit 1; }
sh main.sh Sam | grep -q "hello, Sam" || { echo "FAIL greets the name"; exit 1; }
echo "ok greets the name"
