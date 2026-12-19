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

docker run --rm \
	-e LEGION_JOURNEY_CLEAN=1 \
	-v "$work:/work:ro" -v "$repo/packaging:/packaging:ro" -v "$repo/scripts/ci:/ci:ro" \
	ubuntu:24.04 sh -euc '
		apt-get update -q >/dev/null
		apt-get install -y -q git >/dev/null 2>&1
		useradd -m legion
		su legion -c "LEGION_JOURNEY_CLEAN=1 sh /ci/archive_journey.sh /packaging/install.sh /work/release/legion-'"$version"'-'"$label"'.tar.gz /work/upgrade/out/legion-9.0.1-'"$label"'.tar.gz /work/failing/out/legion-9.0.2-'"$label"'.tar.gz"
	'
