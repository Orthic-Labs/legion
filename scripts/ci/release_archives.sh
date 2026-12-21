set -eu

if [ "$#" -ne 1 ]; then
	echo "usage: release_archives.sh WORK_DIRECTORY" >&2
	exit 2
fi
repo=$(cd "$(dirname "$0")/../.." && pwd)
mkdir -p "$1"
work=$(cd "$1" && pwd)

case "$(uname -s)-$(uname -m)" in
Linux-x86_64) target=linux/amd64 label=linux-x86_64 ;;
Linux-aarch64) target=linux/arm64 label=linux-aarch64 ;;
*)
	echo "release-archives: the container journey needs a Linux host" >&2
	exit 2
	;;
esac

cd "$repo"
go run ./cmd/xtask package-release --force --out "$work/release" >"$work/release.json"
go run ./cmd/xtask package-release --check --out "$work/release" >/dev/null
(cd "$work/release" && sha256sum -c SHA256SUMS)
version=$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' release/version.json | head -n 1)

variant() {
	name=$1
	number=$2
	rm -rf "${work:?}/${name:?}"
	mkdir -p "$work/$name/src"
	git ls-files -co --exclude-standard -z | tar --null -T - -cf - | tar -xf - -C "$work/$name/src"
	sed -i "s/\"version\": *\"$version\"/\"version\": \"$number\"/" "$work/$name/src/release/version.json"
	(cd "$work/$name/src" && go run ./cmd/legion-dev generate-adapters >/dev/null)
	if [ "$name" = failing ]; then
		printf 'package main\n\nimport (\n\t"fmt"\n\t"os"\n\n\t"github.com/Orthic-Labs/legion/internal/legioncli"\n)\n\nfunc main() {\n\tif len(os.Args) > 2 && os.Args[1] == "install" && os.Args[2] == "path" {\n\t\tfmt.Fprintln(os.Stderr, "legion install: this build fails on purpose")\n\t\tos.Exit(7)\n\t}\n\tos.Exit(legioncli.Run(os.Args[1:], os.Stdout, os.Stderr))\n}\n' >"$work/$name/src/cmd/legion/main.go"
	fi
	go run ./cmd/xtask package-release --repo "$work/$name/src" --out "$work/$name/out" --targets "$target" >/dev/null
}
variant upgrade 9.0.1
variant failing 9.0.2

site="$work/site"
rm -rf "${site:?}"
publish() {
	mkdir -p "$site/download/$1"
	cp -R "$2"/. "$site/download/$1/"
}
publish "v$version" "$work/release"
publish v9.0.1 "$work/upgrade/out"
publish v9.0.2 "$work/failing/out"
publish "v$version-wrong-checksum" "$work/release"
sed 's/^[0-9a-f]\{64\}/0000000000000000000000000000000000000000000000000000000000000000/' "$work/release/SHA256SUMS" >"$site/download/v$version-wrong-checksum/SHA256SUMS"
python=$(command -v python3 || command -v python)
"$python" -I -u -m http.server 0 --bind 127.0.0.1 --directory "$site" >"$work/site.log" 2>&1 &
server=$!
trap 'kill "$server" 2>/dev/null || true' EXIT
port=""
tries=0
while [ -z "$port" ]; do
	port=$(sed -n 's/.*port \([0-9][0-9]*\).*/\1/p' "$work/site.log" | sed -n 1p)
	tries=$((tries + 1))
	[ -n "$port" ] || [ "$tries" -lt 60 ] || {
		echo "release-archives: the stand-in release site did not start" >&2
		exit 1
	}
	[ -n "$port" ] || sleep 1
done

docker run --rm --network host \
	-e LEGION_JOURNEY_CLEAN=1 -e LEGION_RELEASE_BASE="http://127.0.0.1:$port" \
	-v "$work:/work:ro" -v "$repo/packaging:/packaging:ro" -v "$repo/scripts/ci:/ci:ro" \
	ubuntu:24.04 sh -euc '
		apt-get update -q >/dev/null
		apt-get install -y -q git ca-certificates curl >/dev/null 2>&1
		useradd -m legion
		su legion -c "LEGION_JOURNEY_CLEAN=1 LEGION_RELEASE_BASE=$LEGION_RELEASE_BASE sh /ci/archive_journey.sh /packaging/install.sh v'"$version"' v9.0.1 v9.0.2 v'"$version"'-wrong-checksum"
	'
