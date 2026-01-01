#!/bin/sh
# Runs the pinned Godot on this project, without a screen:
#
#   sh tools/godot.sh --import                      any arguments of Godot's
#   sh tools/godot.sh --export-release Web build/web/index.html
#
# It fails when Godot prints an error, because Godot can exit 0 after a script
# that doesn't compile. The first run fetches Godot and the one export file a
# web game needs, 10 MB of the 1.3 GB pack, and checks each against its
# SHA-256 before anything uses it. They stay in .tools/, which Git ignores. An
# engine of the same version is used instead of fetched: $GODOT, or godot on
# PATH, as in thopus's env-godot test environment.
#
#   GODOT         the engine to run
#   GODOT_CACHE   where the downloads stay (.tools/godot-<version>)
#   GODOT_MIRROR  where they come from: a copy of Godot's releases, reached at
#                 <mirror>/<version>-stable/<file>, that answers a Range request
set -eu
cd "$(dirname "$0")/.."

# For another version take the sums of Godot's two Linux zips, and the place
# of templates/web_nothreads_release.zip in the export pack (the offset of its
# local header, and the next file's less one) with the sum of those bytes.
# Check the whole files against the release's SHA512-SUMS.txt first.
VERSION=4.7.2
SHA256_X86_64=cadd3204e728a35d3f13adb7fd0d7902636b79f6b95c40c265eb73b6c35329e4
SHA256_ARM64=5dd0d86405cf7e8adf79fb6377b38ba682a2846cb378ffe5364f38c01ad29b9d
WEB_RANGE=1053533745-1063755633
WEB_SHA256=50cb55e3c4316952cb41e5941da15c18f9db7b8aeb0777f16a5ad73f16aaf24d

CACHE=${GODOT_CACHE:-$PWD/.tools/godot-$VERSION}
MIRROR=${GODOT_MIRROR:-https://github.com/godotengine/godot-builds/releases/download}

die() {
	echo "tools/godot.sh: $*" >&2
	exit 1
}

# number OFFSET BYTES FILE: the little-endian number at that place.
number() { od -An -tu"$2" -j"$1" -N"$2" "$3" | tr -d ' '; }

# unpack FILE: the first file in a zip, or in a piece of one, on stdout. A zip
# holds what gzip reads, under another header, so no unzip is needed; gzip
# checks the length and the CRC.
unpack() {
	start=$((31 + $(number 26 2 "$1") + $(number 28 2 "$1")))
	{
		printf '\037\213\010\000\000\000\000\000\000\377'
		tail -c "+$start" "$1" | head -c "$(number 18 4 "$1")"
		head -c 18 "$1" | tail -c 4
		head -c 26 "$1" | tail -c 4
	} | gzip -dc
}

# fetch FILE SHA256 TARGET [RANGE]: downloads FILE, or the bytes RANGE of it,
# checks them and unpacks them to TARGET.
fetch() {
	mkdir -p "$(dirname "$3")"
	tmp=$(mktemp -d "$(dirname "$3")/fetch.XXXXXX")
	trap 'rm -rf "$tmp"' EXIT
	echo "Fetching $1${4:+, bytes $4}" >&2
	curl -fsSL --retry 5 --retry-all-errors ${4:+-r "$4"} -o "$tmp/zip" "$MIRROR/$VERSION-stable/$1" ||
		die "can't fetch $1 from $MIRROR"
	sum=$(sha256sum "$tmp/zip" | cut -d' ' -f1)
	[ "$sum" = "$2" ] || die "$1 isn't the file this repository pins: its SHA-256 is $sum, not $2"
	unpack "$tmp/zip" >"$tmp/file"
	chmod +x "$tmp/file"
	mv "$tmp/file" "$3"
	rm -rf "$tmp"
	trap - EXIT
}

is_pinned() { case $("$1" --version 2>/dev/null) in "$VERSION.stable."*) ;; *) return 1 ;; esac }

if [ -n "${GODOT:-}" ]; then
	is_pinned "$GODOT" || die "GODOT=$GODOT isn't Godot $VERSION"
elif is_pinned godot; then
	GODOT=godot
else
	GODOT=$CACHE/godot
	if [ ! -x "$GODOT" ]; then
		case $(uname -sm) in
		"Linux x86_64") fetch "Godot_v$VERSION-stable_linux.x86_64.zip" "$SHA256_X86_64" "$GODOT" ;;
		"Linux aarch64") fetch "Godot_v$VERSION-stable_linux.arm64.zip" "$SHA256_ARM64" "$GODOT" ;;
		*) die "no Godot is pinned for $(uname -sm): work in the devcontainer, or set GODOT to your own Godot $VERSION" ;;
		esac
	fi
fi

# Godot keeps its settings and looks for export files in these folders, so a
# run neither reads nor changes the ones of your own Godot.
export XDG_DATA_HOME="$CACHE/data" XDG_CONFIG_HOME="$CACHE/config" XDG_CACHE_HOME="$CACHE/cache"
case " $* " in
*" --export-release "*)
	template=$XDG_DATA_HOME/godot/export_templates/$VERSION.stable/web_nothreads_release.zip
	[ -s "$template" ] || fetch "Godot_v$VERSION-stable_export_templates.tpz" "$WEB_SHA256" "$template" "$WEB_RANGE"
	;;
esac

code=0
out=$("$GODOT" --headless --path . "$@" 2>&1) || code=$?
# A machine without fontconfig, such as a CI image, says so each time the
# fallback font is asked for. A browser has no system fonts either, so that
# message, with the lines around it, says nothing about the game.
out=$(printf '%s\n' "$out" | sed -e '/^libfontconfig\.so\.1: /d' -e '/^ERROR: Unable to load fontconfig/{N;d;}')
# Without the progress bars: "[  16% ]", "[ DONE ]" and the colours after them.
printf '%s\n' "$out" | grep -vE '^$|^[^ -~]*\[[0-9;]*m?$|^\[ *[0-9]+% \]|\[ DONE \]' || true
[ "$code" -eq 0 ] || exit "$code"
if printf '%s\n' "$out" | grep -qE '(^|[^A-Z_])ERROR:|Parse Error'; then
	die "Godot printed an error"
fi
