#!/bin/sh
set -eu

usage() {
	cat <<'TEXT'
usage: install.sh --archive FILE [--sha256 HEX] [options]
       install.sh --from-source DIR [options]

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

archive=""
sum=""
source_dir=""
root=""
hosts=1
ask=1
while [ $# -gt 0 ]; do
	case "$1" in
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
if [ -z "$archive" ] && [ -z "$source_dir" ]; then
	usage >&2
	die "no public Legion release is published yet, so there is nothing to download. Pass --archive or --from-source." 2
fi

work=$(mktemp -d "${TMPDIR:-/tmp}/legion-install.XXXXXX")
trap 'rm -rf "$work"' EXIT INT TERM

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
