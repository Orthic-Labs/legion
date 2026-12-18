set -u

ref=${LEGION_REF:-main}
url=${LEGION_REPOSITORY:-https://github.com/Orthic-Labs/legion.git}
src=${LEGION_SOURCE:-}
strict=0
hosts=1

usage() {
	cat <<'USAGE'
usage: cloud-install.sh [--source DIR] [--ref REF] [--no-hosts] [--strict]

Installs Legion in a cloud container: builds it from source with Go, installs it
under the home directory and registers each harness it finds. It is safe as an
environment setup script: when something is missing it says so and exits 0, so
the session still starts. --strict exits 1 instead.

  --source DIR   a checkout of the Legion repository. Default: the checkout this
                 script is in, or a fresh clone when it is run on its own.
  --ref REF      the branch or tag to clone (default: main, or LEGION_REF).
  --no-hosts     do not register any harness.
  --strict       fail when Legion cannot be installed.
USAGE
}

say() {
	printf 'legion cloud install: %s\n' "$1"
}

give_up() {
	say "$1"
	say "Legion is not installed in this container."
	[ "$strict" -eq 1 ] && exit 1
	exit 0
}

for arg in "$@"; do
	[ "$arg" = "--strict" ] && strict=1
done

while [ "$#" -gt 0 ]; do
	case "$1" in
	--source)
		[ "$#" -ge 2 ] || give_up "--source needs a directory."
		src=$2
		shift 2
		;;
	--ref)
		[ "$#" -ge 2 ] || give_up "--ref needs a branch or tag."
		ref=$2
		shift 2
		;;
	--no-hosts)
		hosts=0
		shift
		;;
	--strict)
		strict=1
		shift
		;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		usage >&2
		give_up "unknown option $1."
		;;
	esac
done

command -v go >/dev/null 2>&1 || give_up "go is not installed, and the install builds Legion with it."

if [ -z "$src" ]; then
	here=$(cd "$(dirname "$0")/.." 2>/dev/null && pwd)
	if [ -n "$here" ] && [ -f "$here/cmd/xtask/main.go" ]; then
		src=$here
	else
		command -v git >/dev/null 2>&1 || give_up "git is not installed, so the source cannot be cloned."
		src=${TMPDIR:-/tmp}/legion-source
		rm -rf "$src"
		git clone --quiet --depth 1 --branch "$ref" "$url" "$src" || give_up "the clone of $url at $ref failed."
	fi
fi
[ -f "$src/cmd/xtask/main.go" ] || give_up "$src is not a checkout of the Legion repository."

log=${TMPDIR:-/tmp}/legion-cloud-install.log
work=$(mktemp -d "${TMPDIR:-/tmp}/legion-cloud-install.XXXXXX")
trap 'rm -rf "$work"' EXIT
tree="$work/tree"
if ! (cd "$src" && CGO_ENABLED=0 go run ./cmd/xtask build-binaries && go run ./cmd/xtask assemble-native-release --out "$tree") >"$log" 2>&1; then
	tail -n 25 "$log"
	give_up "the build failed. The full output is in $log."
fi
set -- update --from "$tree" --confirm
[ "$hosts" -eq 1 ] || set -- "$@" --no-hosts
if ! "$tree/bin/legion" "$@" >>"$log" 2>&1; then
	tail -n 25 "$log"
	give_up "the install failed. The full output is in $log."
fi

root="${XDG_DATA_HOME:-$HOME/.local/share}/Orthic Labs/Legion"
[ "$(uname -s)" = "Darwin" ] && root="$HOME/Library/Application Support/Orthic Labs/Legion"
version=$(sed -n 's/.*"releaseVersion": *"\([^"]*\)".*/\1/p' "$root/current/share/legion/release.json" 2>/dev/null | head -n 1)
say "installed Legion ${version:-(version unknown)} from $src into $root/current."
if [ "$hosts" -eq 1 ] && ! command -v claude >/dev/null 2>&1; then
	say "Claude Code was not on PATH, so it is not registered. Run: legion setup install --confirm"
fi
case ":$PATH:" in
*":$HOME/.local/bin:"*) ;;
*) say "add $HOME/.local/bin to PATH to run legion and the lg-* commands by name." ;;
esac
say "a session that is already open loads Legion when it is next started."
