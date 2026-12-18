set -eu

if [ "$#" -ne 3 ]; then
	echo "usage: archive_journey.sh FIRST_ARCHIVE UPGRADE_ARCHIVE FAILING_ARCHIVE" >&2
	exit 2
fi
first=$1
second=$2
failing=$3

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
	basename "$1" | sed 's/^legion-\(.*\)-\(linux\|macos\|windows\)-.*/\1/'
}

current() {
	sed -n 's/.*"releaseVersion": *"\([^"]*\)".*/\1/p' "$root/current/share/legion/release.json" | head -n 1
}

want() {
	got=$(current)
	[ "$got" = "$1" ] || fail "$2: current is $got, expected $1"
	echo "archive-journey: pass: $2 (current is $got)"
}

unpacked=$(mktemp -d)
trap 'rm -rf "$unpacked"' EXIT

install_archive() {
	dest=$(mktemp -d "$unpacked/tree.XXXXXX")
	tar -xzf "$1" -C "$dest" || return 1
	tree=""
	for candidate in "$dest" "$dest"/*; do
		if [ -x "$candidate/bin/legion" ]; then
			tree=$candidate
			break
		fi
	done
	[ -n "$tree" ] || return 1
	"$tree/bin/legion" update --from "$tree" --confirm
}

v1=$(archive_version "$first")
v2=$(archive_version "$second")
[ "$v1" != "$v2" ] || fail "the first and the upgrade archive have the same version"

install_archive "$first" >/dev/null
want "$v1" "fresh install"
[ -x "$HOME/.local/bin/legion" ] || fail "no legion command in $HOME/.local/bin"

"$HOME/.local/bin/lg-doctor" qualify >"$HOME/qualify.out" 2>&1 || {
	tail -n 40 "$HOME/qualify.out" >&2
	fail "the installed commands do not qualify"
}
echo "archive-journey: pass: lg-doctor qualify from the installed commands: $(tail -n 1 "$HOME/qualify.out")"

install_archive "$second" >/dev/null
want "$v2" "upgrade"
[ -d "$root/previous" ] || fail "the upgrade kept no previous release"

if install_archive "$failing" >"$HOME/failing.out" 2>&1; then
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
