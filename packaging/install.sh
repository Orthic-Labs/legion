#!/bin/sh
set -eu

usage() {
	cat <<'TEXT'
usage: install.sh [--release TAG] [options]
       install.sh --archive FILE [--sha256 HEX] [options]
       install.sh --from-source DIR [options]

With no source it downloads the release archive for this system from GitHub
and checks it against the release's SHA256SUMS.

  --release TAG       the release to download (default: the one this script
                      came with, or the latest).
  --archive FILE      a Legion release archive (.tar.gz) for this system.
                      Its SHA-256 is read from FILE.sha256 unless --sha256 gives it.
  --from-source DIR   build the release from a checkout of the repository (needs go).
  --root DIR          install root (default: the per-user root for this system).
  --no-hosts          install the files and register no harness.
  --non-interactive   do not ask before installing.

Installs under your home directory, without sudo. The previous release is
kept and is restored if the new one cannot be activated. A harness asks you
to trust the hooks the next time it starts; this script does not answer for you.
TEXT
}

die() {
	printf 'install.sh: %s\n' "$1" >&2
	exit "${2:-1}"
}

default_release=latest
release=""
archive=""
sum=""
source_dir=""
root=""
hosts=1
ask=1
while [ $# -gt 0 ]; do
	case "$1" in
	--release) [ $# -ge 2 ] || die "--release needs a tag" 2; release=$2; shift 2 ;;
	--archive) [ $# -ge 2 ] || die "--archive needs a file" 2; archive=$2; shift 2 ;;
	--sha256) [ $# -ge 2 ] || die "--sha256 needs a value" 2; sum=$2; shift 2 ;;
	--from-source) [ $# -ge 2 ] || die "--from-source needs a directory" 2; source_dir=$2; shift 2 ;;
	--root) [ $# -ge 2 ] || die "--root needs a directory" 2; root=$2; shift 2 ;;
	--no-hosts) hosts=0; shift ;;
	--non-interactive) ask=0; shift ;;
	-h | --help) usage; exit 0 ;;
	*) usage >&2; die "unknown option $1" 2 ;;
	esac
done

if [ -n "$archive" ] && [ -n "$source_dir" ]; then
	die "pass --archive or --from-source, not both" 2
fi
if [ -n "$release" ] && { [ -n "$archive" ] || [ -n "$source_dir" ]; }; then
	die "--release downloads a release; it does not go with --archive or --from-source" 2
fi

work=$(mktemp -d "${TMPDIR:-/tmp}/legion-install.XXXXXX")
trap 'rm -rf "$work"' EXIT INT TERM

fetch() {
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL --retry 3 -o "$2" "$1"
	elif command -v wget >/dev/null 2>&1; then
		wget -q -O "$2" "$1"
	else
		die "neither curl nor wget is installed, so the release cannot be downloaded"
	fi
}

if [ -z "$archive" ] && [ -z "$source_dir" ]; then
	release=${release:-${LEGION_RELEASE:-$default_release}}
	base=${LEGION_RELEASE_BASE:-https://github.com/Orthic-Labs/legion/releases}
	case "$release" in
	latest) url="$base/latest/download" ;;
	*) url="$base/download/$release" ;;
	esac
	case "$(uname -s)-$(uname -m)" in
	Darwin-arm64) label=macos-aarch64 ;;
	Linux-x86_64 | Linux-amd64) label=linux-x86_64 ;;
	Linux-aarch64 | Linux-arm64) label=linux-aarch64 ;;
	*) die "no Legion release is built for $(uname -s) $(uname -m). Use --from-source." ;;
	esac
	fetch "$url/SHA256SUMS" "$work/SHA256SUMS" || die "no Legion release could be read at $url. Pass --release, --archive or --from-source."
	line=$(grep -- "-$label\.tar\.gz\$" "$work/SHA256SUMS" | head -n 1)
	[ -n "$line" ] || die "the release at $url has no archive for $label"
	sum=${line%% *}
	name=${line##* }
	name=${name#\*}
	case "$name" in
	*/* | "") die "the release at $url lists an archive name this script will not use: $name" ;;
	esac
	printf 'install.sh: downloading %s\n' "$url/$name"
	fetch "$url/$name" "$work/$name" || die "$url/$name could not be downloaded"
	archive="$work/$name"
fi

if [ -n "$archive" ]; then
	[ -f "$archive" ] || die "$archive is not a file"
	if [ -z "$sum" ]; then
		[ -f "$archive.sha256" ] || die "no checksum: pass --sha256 or put $archive.sha256 beside the archive"
		sum=$(awk 'NR==1 {print $1}' "$archive.sha256")
	fi
	if command -v sha256sum >/dev/null 2>&1; then
		got=$(sha256sum "$archive" | awk '{print $1}')
	elif command -v shasum >/dev/null 2>&1; then
		got=$(shasum -a 256 "$archive" | awk '{print $1}')
	else
		die "neither sha256sum nor shasum is installed, so the archive cannot be verified"
	fi
	[ "$got" = "$sum" ] || die "checksum mismatch for $archive: expected $sum, got $got. Nothing was installed."
	mkdir "$work/unpacked"
	tar -xzf "$archive" -C "$work/unpacked" || die "$archive could not be unpacked"
	tree=""
	for candidate in "$work/unpacked" "$work/unpacked"/*; do
		if [ -x "$candidate/bin/legion" ]; then
			tree=$candidate
			break
		fi
	done
	[ -n "$tree" ] || die "$archive holds no Legion release (no bin/legion)"
else
	[ -f "$source_dir/cmd/xtask/main.go" ] || die "$source_dir is not a checkout of the Legion repository"
	command -v go >/dev/null 2>&1 || die "go is not installed; --from-source builds the release with it"
	tree="$work/current"
	printf 'install.sh: building the release from %s\n' "$source_dir"
	(cd "$source_dir" && CGO_ENABLED=0 go run ./cmd/xtask build-binaries >"$work/build.log" 2>&1) || {
		tail -n 20 "$work/build.log" >&2
		die "the build failed"
	}
	(cd "$source_dir" && go run ./cmd/xtask assemble-native-release --out "$tree" >"$work/assemble.log" 2>&1) || {
		tail -n 20 "$work/assemble.log" >&2
		die "the release could not be assembled"
	}
fi

set -- update --from "$tree"
[ -z "$root" ] || set -- "$@" --root "$root"
[ "$hosts" -eq 1 ] || set -- "$@" --no-hosts

"$tree/bin/legion" "$@" || die "this release cannot be installed here. Nothing was changed."

if [ "$ask" -eq 1 ]; then
	(: >/dev/tty) 2>/dev/null || die "no terminal to ask on; pass --non-interactive to install without asking" 2
	printf 'Install this release? [y/N] ' >/dev/tty
	read -r answer </dev/tty
	case "$answer" in
	y | Y | yes | YES) ;;
	*) die "not installed" 1 ;;
	esac
fi

"$tree/bin/legion" "$@" --confirm || die "the install failed; the output above says what was restored"

case ":$PATH:" in
*":$HOME/.local/bin:"*) ;;
*) printf 'install.sh: add %s to PATH to run legion and the lg-* commands by name.\n' "$HOME/.local/bin" ;;
esac
printf 'install.sh: installed. Start a new harness session to load it.\n'
