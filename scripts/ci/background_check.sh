set -eu

tree=${1:?usage: background_check.sh RELEASE_TREE WORK_DIR}
work=${2:?usage: background_check.sh RELEASE_TREE WORK_DIR}
here=$(cd "$(dirname "$0")/../.." && pwd)
python=$(command -v python3 || command -v python)
exe=""
[ ! -f "$tree/bin/legion.exe" ] || exe=.exe
root="$work/Orthic Labs/Legion"
check="$root/update-check.json"
marker="$root/update-check.started"
server=""

fail() {
	printf 'background_check.sh: %s\n' "$1" >&2
	[ ! -f "$check" ] || cat "$check" >&2
	[ ! -f "$marker" ] || cat "$marker" >&2
	exit 1
}

finish() {
	[ -z "$server" ] || kill "$server" 2>/dev/null || true
}
trap finish EXIT

await() {
	tries=0
	until "$@"; do
		tries=$((tries + 1))
		[ "$tries" -lt 180 ] || return 1
		sleep 1
	done
}

rm -rf "$work"
mkdir -p "$work/site/latest/download" "$work/home/.legion" "$work/repo"
git init -q "$work/repo"

"$python" -I "$here/scripts/ci/background_site.py" "$tree" "$root" "$work/site/latest/download" >"$work/published"
version=$(sed -n 1p "$work/published")
revision=$(sed -n 2p "$work/published")

"$python" -I -u -m http.server 0 --bind 127.0.0.1 --directory "$work/site" >"$work/server.log" 2>&1 &
server=$!
port=""
listening() {
	port=$(sed -n 's/.*port \([0-9][0-9]*\).*/\1/p' "$work/server.log" | sed -n 1p)
	[ -n "$port" ]
}
await listening || fail "the stand-in release site did not start"
printf '{"update": {"source": "http://127.0.0.1:%s"}}\n' "$port" >"$work/home/.legion/config.json"
env HOME="$work/home" USERPROFILE="$work/home" "$tree/bin/legion$exe" update --release latest --root "$root" --no-hosts --no-path >/dev/null || fail "the published release was not installed by legion update"
"$python" -I "$here/scripts/ci/background_site.py" "$tree" "$root" "$work/site/latest/download" --older

session() {
	"$python" -I -c 'import json, sys; print(json.dumps({"session_id": sys.argv[1], "cwd": sys.argv[2], "hook_event_name": "SessionStart", "source": "startup"}))' "$1" "$work/repo" >"$work/payload.json"
	(cd "$work/repo" && env HOME="$work/home" USERPROFILE="$work/home" LEGION_UPDATE_CHECK="${2:-}" \
		LEGION_RELEASE_BASE="http://127.0.0.1:1/not-the-source" LEGION_RELEASE_API="http://127.0.0.1:1/not-the-source" LEGION_VERSION=9.9.9 GITHUB_TOKEN=not-a-token \
		"$root/current/bin/legion$exe" hook claude session_start <"$work/payload.json" >"$work/hook.out" 2>"$work/hook.err") || fail "the session start exited $?"
}
recorded() { [ -s "$check" ]; }
said() { grep -q "$1" "$work/hook.out"; }

session ci-update-off 0
sleep 3
if [ -e "$check" ] || [ -e "$marker" ]; then
	fail "LEGION_UPDATE_CHECK=0 began a check"
fi

session ci-update-1
! said "legion update:" || fail "the first session start printed an update line before any check was recorded"
[ -s "$marker" ] || fail "the first session start left no marker"
await recorded || fail "the check the session start began recorded nothing"
grep -q "\"sourceRevision\": \"$revision\"" "$check" || fail "the recorded check does not name the published release"

before=$(cat "$check" "$marker")
session ci-update-2
said "legion update: release $version has been published again" || fail "the next session start did not print the line from the recorded check"
[ "$(grep -c "legion update:" "$work/hook.out")" = 1 ] || fail "the line was printed more than once"
sleep 3
[ "$(cat "$check" "$marker")" = "$before" ] || fail "a second check was begun inside 24 hours"
grep -q "0000older" "$root/current/share/legion/release.json" || fail "a release was installed with update.auto_apply off"
[ ! -e "$root/previous" ] || fail "a release was installed with update.auto_apply off"

printf '{"update": {"auto_apply": true, "source": "http://127.0.0.1:%s"}}\n' "$port" >"$work/home/.legion/config.json"
rm -f "$check" "$marker"
session ci-update-3
await recorded || fail "the check with update.auto_apply on recorded nothing"
sleep 3
if [ -e "$root/previous" ] || grep -q '"automatic"' "$check"; then
	fail "the installed version, published again, was installed without being asked"
fi

"$python" -I "$here/scripts/ci/background_site.py" "$tree" "$root" "$work/site/latest/download" 0.0.1
rm -f "$check" "$marker"
session ci-update-4
installed() { [ -d "$root/previous" ] && grep -q "$revision" "$root/current/share/legion/release.json" 2>/dev/null; }
await installed || fail "the automatic update did not install the published release"
noted() { grep -Eq '"status": "(applied|handed-off)"' "$check" 2>/dev/null; }
await noted || fail "the automatic update was not recorded"
grep -q '"0.0.1"' "$root/previous/share/legion/release.json" || fail "the release that was installed is not kept as previous"
sleep 3
"$root/current/bin/legion$exe" doctor qualify >/dev/null || fail "the release installed automatically did not qualify"
session ci-update-5
said "legion update: release $version was installed automatically" || fail "the session after an automatic update did not say so"
printf 'background_check.sh: pass (release %s, a check begun by the hook, one line, at most one check a day, the source from the user file and never the environment, automatic apply only when asked and only for another version)\n' "$version"
