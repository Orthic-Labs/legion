set -eu

release_dir=${1:?usage: private_install.sh RELEASE_DIR WORK_DIR}
work=${2:?usage: private_install.sh RELEASE_DIR WORK_DIR}
here=$(cd "$(dirname "$0")/../.." && pwd)
python=$(command -v python3 || command -v python)

rm -rf "$work"
mkdir -p "$work/site/files/latest" "$work/site/files/v0.0.0-private"
for folder in latest v0.0.0-private; do
	cp "$release_dir"/SHA256SUMS "$release_dir"/release-archives.json "$work/site/files/$folder/"
	for archive in "$release_dir"/*.tar.gz "$release_dir"/*.tar.xz; do
		[ ! -f "$archive" ] || cp "$archive" "$work/site/files/$folder/"
	done
done

fail() {
	printf 'private_install.sh: %s\n' "$1" >&2
	[ ! -f "$work/out.log" ] || cat "$work/out.log" >&2
	exit 1
}

serve() {
	rm -f "$work/site/port"
	PRETTY=$1 "$python" -I "$here/scripts/ci/private_release_server.py" "$work/site" secret &
	server=$!
	tries=0
	while [ ! -s "$work/site/port" ]; do
		tries=$((tries + 1))
		[ "$tries" -lt 100 ] || fail "the stand-in server did not start"
		sleep 0.1 2>/dev/null || sleep 1
	done
	port=$(cat "$work/site/port")
}

attempt() {
	rm -rf "${work:?}/home" "${work:?}/root"
	mkdir -p "$work/home"
	env -i PATH="$PATH" HOME="$work/home" XDG_DATA_HOME="$work/home/.local/share" \
		LEGION_RELEASE_BASE=http://127.0.0.1:1/not-public LEGION_RELEASE_API="http://127.0.0.1:$port" "$@" \
		sh "$here/packaging/install.sh" --root "$work/root" --no-hosts --non-interactive >"$work/out.log" 2>&1
}

installed() {
	[ -x "$work/root/current/bin/legion" ] && "$work/root/current/bin/legion" hook identity >/dev/null
}

for pretty in 1 ""; do
	serve "$pretty"
	trap 'kill "$server" 2>/dev/null || true' EXIT INT TERM
	if attempt; then fail "a release that is not public was installed without a token"; fi
	[ ! -e "$work/root" ] || fail "a refused install left files behind"
	if attempt GITHUB_TOKEN=wrong; then fail "a token that is refused installed the release"; fi
	grep -q "GITHUB_TOKEN did not read the release" "$work/out.log" || fail "a refused token is not reported"
	attempt GITHUB_TOKEN=secret || fail "the newest release was not installed with the token"
	installed || fail "the release installed with the token has no working hook program"
	attempt GITHUB_TOKEN=secret LEGION_VERSION=0.0.0-private || fail "LEGION_VERSION did not pin the release"
	installed || fail "the pinned release has no working hook program"
	attempt GITHUB_TOKEN=secret LEGION_VERSION=v0.0.0-private || fail "LEGION_VERSION with its v did not pin the release"
	if attempt GITHUB_TOKEN=secret LEGION_VERSION=9.9.9; then fail "a version that is not published was installed"; fi
	[ ! -e "$work/site/leaked" ] || fail "the token was sent to the host that stores the files"
	kill "$server" 2>/dev/null || true
	wait "$server" 2>/dev/null || true
done
printf 'private_install.sh: a private release installs with GITHUB_TOKEN, a pinned LEGION_VERSION is honoured, and the token stays on the API host\n'
