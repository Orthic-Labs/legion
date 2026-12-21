set -eu

tree=${1:?usage: plugin_door.sh RELEASE_TREE WORK_DIR}
work=${2:?usage: plugin_door.sh RELEASE_TREE WORK_DIR}
here=$(cd "$(dirname "$0")/../.." && pwd)
python=$(command -v python3 || command -v python)

fail() {
	printf 'plugin_door.sh: %s\n' "$1" >&2
	for log in "$work/hook.out" "$work/hook.err" "$work/claude.log"; do
		[ ! -f "$log" ] || cat "$log" >&2
	done
	exit 1
}

command -v claude >/dev/null 2>&1 || fail "Claude Code is not on PATH, so the door cannot be tried"

rm -rf "$work"
mkdir -p "$work/home" "$work/market/.claude-plugin" "$work/repo"
git init -q "$work/repo"
(cd "$here" && go run ./cmd/xtask plugin-branch --tree "$tree" --out "$work/out" >/dev/null) || fail "the branch folder was not generated"
(cd "$here" && go run ./cmd/xtask plugin-branch --check --out "$work/out" >/dev/null) || fail "the branch folder does not match its record"
if [ -e "$work/out/branch/bin" ] || [ -e "$work/out/branch/share" ]; then
	fail "the branch folder holds more than the plugin"
fi
grep -q '"ref": "plugin"' "$work/out/marketplace.json" || fail "the marketplace file does not point at the branch by ref"

cp -R "$work/out/branch" "$work/source"
git -C "$work/source" init -q -b plugin
git -C "$work/source" add -A
git -C "$work/source" -c user.name=ci -c user.email=ci@example.invalid -c commit.gpgsign=false commit -q -m "the plugin folder"
git clone -q --bare "$work/source" "$work/origin.git"
"$python" -I -c 'import json, pathlib, sys
doc = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
doc["plugins"][0]["source"] = {"source": "url", "url": pathlib.Path(sys.argv[2]).resolve().as_uri(), "ref": "plugin"}
pathlib.Path(sys.argv[3]).write_text(json.dumps(doc, indent=2), encoding="utf-8")' "$work/out/marketplace.json" "$work/origin.git" "$work/market/.claude-plugin/marketplace.json"

harness() {
	env HOME="$work/home" USERPROFILE="$work/home" CLAUDE_CONFIG_DIR="$work/home/.claude" claude "$@" >>"$work/claude.log" 2>&1
}
harness plugin marketplace add "$work/market" || fail "Claude Code did not add the marketplace"
harness plugin install legion@orthic-labs || fail "Claude Code did not install the plugin from the branch"
plugin=$("$python" -I -c 'import json, sys
print(json.load(open(sys.argv[1], encoding="utf-8"))["plugins"]["legion@orthic-labs"][0]["installPath"])' "$work/home/.claude/plugins/installed_plugins.json")
[ -f "$plugin/legion-release.json" ] || fail "the installed plugin carries no release identity"
if [ -e "$plugin/bin" ] || [ -e "$plugin/share" ]; then
	fail "the installed plugin holds programs"
fi

event() {
	"$python" -I "$here/scripts/ci/plugin_door_hook.py" "$plugin" "$1" "$work/home" "$work/repo" >"$work/hook.out" 2>"$work/hook.err" || fail "the registered $1 hook exited $?"
}

event SessionStart
[ "$(wc -l <"$work/hook.out" | tr -d ' ')" = 1 ] || fail "with no Legion installed the session start does not print exactly one line"
grep -q "Legion itself is not installed on this machine" "$work/hook.out" || fail "the line does not say Legion is not installed"
grep -q "releases/latest/download/install" "$work/hook.out" || fail "the line does not carry the install command"
[ ! -s "$work/hook.err" ] || fail "with no Legion installed the session start wrote to standard error"
event PreToolUse
if [ -s "$work/hook.out" ] || [ -s "$work/hook.err" ]; then
	fail "with no Legion installed another event printed something"
fi
[ ! -e "$work/home/.legion" ] || fail "with no Legion installed the plugin wrote into the home directory"
[ -z "$(find "$work/home" -name "Orthic Labs" -print)" ] || fail "with no Legion installed the plugin installed something"

exe=""
[ ! -f "$tree/bin/legion.exe" ] || exe=.exe
root="$work/home/.local/share/Orthic Labs/Legion"
[ -z "$exe" ] || root="$work/home/AppData/Local/Orthic Labs/Legion"
mkdir -p "$work/site/latest/download"
"$python" -I "$here/scripts/ci/background_site.py" "$tree" "$root" "$work/site/latest/download" >/dev/null
"$python" -I -u -m http.server 0 --bind 127.0.0.1 --directory "$work/site" >"$work/server.log" 2>&1 &
server=$!
port=""
tries=0
while [ -z "$port" ]; do
	port=$(sed -n 's/.*port \([0-9][0-9]*\).*/\1/p' "$work/server.log" | sed -n 1p)
	tries=$((tries + 1))
	[ -n "$port" ] || [ "$tries" -lt 60 ] || { kill "$server" 2>/dev/null || true; fail "the stand-in release site did not start"; }
	[ -n "$port" ] || sleep 1
done
if ! env HOME="$work/home" USERPROFILE="$work/home" LEGION_RELEASE_BASE="http://127.0.0.1:$port" "$tree/bin/legion$exe" update --release latest --root "$root" --no-hosts --no-path >/dev/null; then
	kill "$server" 2>/dev/null || true
	fail "the published release was not installed by legion update"
fi
kill "$server" 2>/dev/null || true
if [ -n "$exe" ]; then
	LOCALAPPDATA=$(cygpath -w "$work/home/AppData/Local")
	export LOCALAPPDATA
fi
event SessionStart
! grep -q "is not installed on this machine" "$work/hook.out" || fail "with Legion installed the plugin still says it is not"
grep -q "^decision model:" "$work/hook.out" || fail "with Legion installed the plugin's session start did not run the hook program"
env HOME="$work/home" USERPROFILE="$work/home" "$root/current/bin/legion$exe" doctor qualify --read "$work/repo" >/dev/null || fail "the hook program recorded no session start for the plugin"
printf 'plugin_door.sh: pass (Claude Code installed the plugin folder from a branch by ref; with no Legion it prints one install line and does nothing else; with Legion installed its hooks run)\n'
