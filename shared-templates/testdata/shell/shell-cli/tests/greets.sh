#!/bin/sh
sh main.sh Sam | grep -q "hello, Sam" || { echo "FAIL greets the name"; exit 1; }
echo "ok greets the name"
