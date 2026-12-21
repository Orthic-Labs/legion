set -eu

tree=${1:?usage: swap_journey.sh RELEASE_TREE WORK_DIR INSTALL_ROOT}
work=${2:?usage: swap_journey.sh RELEASE_TREE WORK_DIR INSTALL_ROOT}
root=${3:?usage: swap_journey.sh RELEASE_TREE WORK_DIR INSTALL_ROOT}
here=$(cd "$(dirname "$0")/../.." && pwd)
python=$(command -v python3 || command -v python)
exe=""
[ ! -f "$tree/bin/legion.exe" ] || exe=.exe
server=""

fail() {
	printf 'swap_journey.sh: %s\n' "$1" >&2
	exit 1
}

finish() {
	[ -z "$server" ] || kill "$server" 2>/dev/null || true
}
trap finish EXIT

rm -rf "$work"
mkdir -p "$work/site/download/v0.0.0-real" "$work/site/download/v0.0.0-older"
cp -R "$tree" "$work/older"
revision=$(sed -n 's/.*"sourceRevision": *"\([^"]*\)".*/\1/p' "$tree/share/legion/release.json" | head -n 1)
[ -n "$revision" ] || fail "the build carries no source revision"
for file in share/legion/release.json plugin/legion-release.json; do
	sed "s/$revision/0000older/" "$work/older/$file" >"$work/older/$file.new"
	mv "$work/older/$file.new" "$work/older/$file"
done
"$python" -I "$here/scripts/ci/background_site.py" "$tree" "$root" "$work/site/download/v0.0.0-real" >/dev/null
"$python" -I "$here/scripts/ci/background_site.py" "$work/older" "$root" "$work/site/download/v0.0.0-older" >/dev/null

"$python" -I -u -m http.server 0 --bind 127.0.0.1 --directory "$work/site" >"$work/server.log" 2>&1 &
server=$!
port=""
tries=0
while [ -z "$port" ]; do
	port=$(sed -n 's/.*port \([0-9][0-9]*\).*/\1/p' "$work/server.log" | sed -n 1p)
	tries=$((tries + 1))
	[ -n "$port" ] || [ "$tries" -lt 60 ] || fail "the stand-in release site did not start"
	[ -n "$port" ] || sleep 1
done
LEGION_RELEASE_BASE="http://127.0.0.1:$port"
export LEGION_RELEASE_BASE

"$tree/bin/legion$exe" update --release v0.0.0-real --root "$root" --no-hosts --no-path >/dev/null || fail "the first install failed"
"$tree/bin/legion$exe" update --release v0.0.0-older --root "$root" --no-hosts --no-path >/dev/null || fail "the upgrade failed"
grep -q "0000older" "$root/current/share/legion/release.json" || fail "the upgrade did not make the published release current"
"$tree/bin/legion$exe" update --rollback --root "$root" --no-hosts >/dev/null || fail "the rollback failed"
grep -q "$revision" "$root/current/share/legion/release.json" || fail "the rollback did not make the earlier release current"
test -d "$root/current" && test -d "$root/previous" || fail "current and previous are not both there"
printf 'swap_journey.sh: pass (install, upgrade and rollback from two published releases)\n'
