set -eu

if [ "$#" -ne 4 ]; then
	echo "usage: archive_journey.sh INSTALLER FIRST_ARCHIVE UPGRADE_ARCHIVE FAILING_ARCHIVE" >&2
	exit 2
fi
installer=$1
first=$2
second=$3
failing=$4

fail() {
	echo "archive-journey: FAIL: $1" >&2
	exit 1
}

if [ "${LEGION_JOURNEY_CLEAN:-0}" = 1 ]; then
	for tool in go cargo rustc gcc cc make node npm pnpm python3; do
		if command -v "$tool" >/dev/null 2>&1; then
			fail "$tool is installed, so this is not a machine without toolchains"
		fi
	done
	echo "archive-journey: pass: no toolchain is installed"
fi

root="${XDG_DATA_HOME:-$HOME/.local/share}/Orthic Labs/Legion"
[ ! -e "$root" ] || fail "$root exists already; the journey needs an empty home"

archive_version() {
	basename "$1" | sed 's/^legion-\([0-9][0-9.]*\)-.*/\1/'
}

current() {
	sed -n 's/.*"releaseVersion": *"\([^"]*\)".*/\1/p' "$root/current/share/legion/release.json" | head -n 1
}

want() {
	got=$(current)
	[ "$got" = "$1" ] || fail "$2: current is $got, expected $1"
	echo "archive-journey: pass: $2 (current is $got)"
}

v1=$(archive_version "$first")
v2=$(archive_version "$second")
[ "$v1" != "$v2" ] || fail "the first and the upgrade archive have the same version"

if sh "$installer" --archive "$first" --sha256 0000000000000000000000000000000000000000000000000000000000000000 --non-interactive >/dev/null 2>&1; then
	fail "an archive with a wrong checksum was installed"
fi
[ ! -e "$root/current" ] || fail "a wrong checksum left an install behind"
echo "archive-journey: pass: a wrong checksum is refused and nothing is written"

sh "$installer" --archive "$first" --non-interactive >/dev/null
want "$v1" "fresh install"
[ -x "$HOME/.local/bin/legion" ] || fail "no legion command in $HOME/.local/bin"

"$HOME/.local/bin/legion" doctor qualify >"$HOME/qualify.out" 2>&1 || {
	tail -n 40 "$HOME/qualify.out" >&2
	fail "the installed commands do not qualify"
}
echo "archive-journey: pass: legion doctor qualify from the installed command: $(tail -n 1 "$HOME/qualify.out")"

sh "$installer" --archive "$second" --non-interactive >/dev/null
want "$v2" "upgrade"
[ -d "$root/previous" ] || fail "the upgrade kept no previous release"

if sh "$installer" --archive "$failing" --non-interactive >"$HOME/failing.out" 2>&1; then
	fail "the failing release was installed"
fi
grep -q "rollback" "$HOME/failing.out" || {
	tail -n 30 "$HOME/failing.out" >&2
	fail "the failed upgrade reported no rollback"
}
want "$v2" "failed upgrade rolled back"

"$HOME/.local/bin/legion" update --rollback --confirm >/dev/null
want "$v1" "rollback on request"
echo "archive-journey: complete"
