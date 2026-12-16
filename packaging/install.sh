#!/bin/sh
set -eu

usage() {
	cat <<'TEXT'
usage: install.sh [--release TAG] [options]
       install.sh --archive FILE [--sha256 HEX] [options]
       install.sh --from-source DIR [options]

With no source it downloads the release archive for this system from GitHub
and checks it against the release's SHA256SUMS.

  --release TAG       the release to download (default: LEGION_VERSION, else
                      the one this script came with, or the latest).
  --archive FILE      a Legion release archive (.tar.xz or .tar.gz) for this system.
                      Its SHA-256 is read from FILE.sha256 unless --sha256 gives it.
  --from-source DIR   build the release from a checkout of the repository (needs go).
  --root DIR          install root (default: the per-user root for this system).
  --no-hosts          install the files and register no harness.
  --non-interactive   do not ask before installing.

Environment:
  LEGION_VERSION      pin the release: 1.0.1 or v1.0.1.
  GITHUB_TOKEN        read a release that is not public. It is sent to
                      api.github.com only, never to the host that stores the files.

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
getter=""
hidden=0
finish() {
	[ -z "$getter" ] || kill "$getter" 2>/dev/null || :
	[ "$hidden" -eq 0 ] || printf '\033[?25h' >&2
	rm -rf "$work"
}
trap finish EXIT
trap 'exit 130' INT TERM

show=0
title=Legion

megabytes() {
	awk -v n="$1" 'BEGIN { printf "%.1f", n / 1048576 }'
}

curl_shown() {
	address=$1
	into=$2
	shift 2
	: >"$work/headers"
	curl -fsSL --retry 3 "$@" -D "$work/headers" -o "$into" "$address" &
	getter=$!
	started=$(date +%s)
	hidden=1
	printf '\033[?25l' >&2
	while kill -0 "$getter" 2>/dev/null; do
		got=0
		[ ! -f "$into" ] || got=$(wc -c <"$into" | tr -d ' ')
		total=$(tr -d '\r' <"$work/headers" | awk 'tolower($1) == "content-length:" { n = $2 } END { print n + 0 }')
		spent=$(($(date +%s) - started))
		awk -v title="$title" -v got="$got" -v total="$total" -v spent="$spent" 'BEGIN {
			line = sprintf("Downloading %s: %.1f", title, got / 1048576)
			if (total > 0) line = line sprintf(" of %.1f", total / 1048576)
			line = line " MB"
			if (spent > 0 && got > 0) {
				rate = got / spent
				line = line sprintf(", %.1f MB/s", rate / 1048576)
				if (total > got) {
					left = int((total - got) / rate + 0.5)
					if (left >= 60) line = line sprintf(", about %d min %d s left", left / 60, left % 60)
					else line = line sprintf(", about %d s left", left)
				}
			}
			printf "\r\033[K%s", line > "/dev/stderr"
		}'
		sleep 1
	done
	status=0
	wait "$getter" || status=$?
	getter=""
	if [ "$status" -eq 0 ]; then
		got=$(wc -c <"$into" | tr -d ' ')
		printf '\r\033[KDownloaded %s: %s MB in %s s\n' "$title" "$(megabytes "$got")" "$(($(date +%s) - started))" >&2
	else
		printf '\r\033[K' >&2
	fi
	printf '\033[?25h' >&2
	hidden=0
	return "$status"
}

curl_get() {
	address=$1
	into=$2
	shift 2
	if [ "$show" -eq 1 ] && [ -t 2 ]; then
		curl_shown "$address" "$into" "$@"
	else
		curl -fsSL --retry 3 "$@" -o "$into" "$address"
	fi
}

fetch() {
	if command -v curl >/dev/null 2>&1; then
		attempt=1
		while :; do
			if [ "$attempt" -eq 1 ]; then
				curl_get "$1" "$2" && return 0
			else
				curl_get "$1" "$2" --http1.1 && return 0
			fi
			[ "$attempt" -lt 3 ] || return 1
			attempt=$((attempt + 1))
			printf 'install.sh: the download of %s was interrupted; trying again over HTTP/1.1 (attempt %s of 3)\n' "$1" "$attempt" >&2
		done
	elif command -v wget >/dev/null 2>&1; then
		if [ "$show" -eq 1 ] && [ -t 2 ]; then
			wget -O "$2" "$1"
		else
			wget -q -O "$2" "$1"
		fi
	else
		die "neither curl nor wget is installed, so the release cannot be downloaded"
	fi
}

asset_address() {
	awk -v want="$2" '{
		count = split($0, parts, /[,{}]/)
		for (i = 1; i <= count; i++) {
			part = parts[i]
			if (part ~ /"url"[ ]*:[ ]*"[^"]*\/assets\/[0-9]+"/) { u = part; sub(/^.*"url"[ ]*:[ ]*"/, "", u); sub(/".*$/, "", u) }
			if (part ~ /"name"[ ]*:/) { n = part; sub(/^.*"name"[ ]*:[ ]*"/, "", n); sub(/".*$/, "", n); if (n == want && u != "") { print u; exit } }
		}
	}' "$1"
}

fetch_signed_in() {
	address=$(asset_address "$work/listing.json" "$1")
	case "$address" in
	"$api"/assets/*) ;;
	*) return 1 ;;
	esac
	next=$(curl -fsS --retry 3 -o "$2" -w '%{redirect_url}' -H "Authorization: Bearer $GITHUB_TOKEN" -H "Accept: application/octet-stream" -H "X-GitHub-Api-Version: 2022-11-28" "$address") || return 1
	[ -z "$next" ] || fetch "$next" "$2"
}

fetch_release() {
	if [ "$signed_in" -eq 1 ]; then
		fetch_signed_in "$1" "$2"
	else
		fetch "$url/$1" "$2"
	fi
}

if [ -z "$archive" ] && [ -z "$source_dir" ]; then
	pinned=${LEGION_VERSION:-}
	case "$pinned" in
	"" | v* | latest) ;;
	*) pinned="v$pinned" ;;
	esac
	release=${release:-${pinned:-${LEGION_RELEASE:-$default_release}}}
	base=${LEGION_RELEASE_BASE:-https://github.com/Orthic-Labs/legion/releases}
	case "$release" in
	latest) url="$base/latest/download" ;;
	*/* | *\\* | *\?* | *\#* | *%* | *" "*) die "$release is not a release tag" 2 ;;
	*) url="$base/download/$release" ;;
	esac
	signed_in=0
	api=${LEGION_RELEASE_API:-}
	if [ -n "${GITHUB_TOKEN:-}" ] && { [ -z "${LEGION_RELEASE_BASE:-}" ] || [ -n "$api" ]; }; then
		api=${api:-https://api.github.com/repos/Orthic-Labs/legion/releases}
		api=${api%/}
		case "$release" in
		latest) listing="$api/latest" ;;
		*) listing="$api/tags/$release" ;;
		esac
		if ! command -v curl >/dev/null 2>&1; then
			printf 'install.sh: GITHUB_TOKEN needs curl, which is not installed; the public address is used.\n' >&2
		elif curl -fsS --retry 3 -o "$work/listing.json" -H "Authorization: Bearer $GITHUB_TOKEN" -H "Accept: application/vnd.github+json" -H "X-GitHub-Api-Version: 2022-11-28" "$listing" 2>/dev/null; then
			signed_in=1
		else
			printf 'install.sh: GITHUB_TOKEN did not read the release at %s; the public address is used.\n' "$listing" >&2
		fi
	fi
	case "$(uname -s)-$(uname -m)" in
	Darwin-arm64) label=macos-aarch64 ;;
	Linux-x86_64 | Linux-amd64) label=linux-x86_64 ;;
	Linux-aarch64 | Linux-arm64) label=linux-aarch64 ;;
	*) die "no Legion release is built for $(uname -s) $(uname -m). Use --from-source." ;;
	esac
	fetch_release SHA256SUMS "$work/SHA256SUMS" || die "no Legion release could be read at $url. Pass --release, --archive or --from-source."
	line=""
	if tar --version 2>/dev/null | grep -qi liblzma || command -v xz >/dev/null 2>&1; then
		line=$(grep -- "-$label\.tar\.xz\$" "$work/SHA256SUMS" | head -n 1 || :)
	fi
	[ -n "$line" ] || line=$(grep -- "-$label\.tar\.gz\$" "$work/SHA256SUMS" | head -n 1 || :)
	if [ -z "$line" ] && grep -q -- "-$label\.tar\.xz\$" "$work/SHA256SUMS"; then
		die "this release is published as .tar.xz, and the tar on this machine cannot read xz. Install xz (for example: sudo apt-get install xz-utils) and run this again."
	fi
	[ -n "$line" ] || die "the release at $url has no archive for $label"
	sum=${line%% *}
	name=${line##* }
	name=${name#\*}
	case "$name" in
	*/* | "") die "the release at $url lists an archive name this script will not use: $name" ;;
	esac
	title=${name#legion-}
	title="Legion ${title%-"$label".tar.*}"
	printf 'install.sh: downloading %s\n' "$url/$name"
	show=1
	fetch_release "$name" "$work/$name" || die "$url/$name could not be downloaded"
	show=0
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
	case "$archive" in
	*.tar.xz) tar -xJf "$archive" -C "$work/unpacked" || die "$archive could not be unpacked; it needs xz support in tar" ;;
	*) tar -xzf "$archive" -C "$work/unpacked" || die "$archive could not be unpacked" ;;
	esac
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

printf 'install.sh: installing; each harness is then registered, which can take a few minutes\n'
"$tree/bin/legion" "$@" --confirm || die "the install failed; the output above says what was restored"

case ":$PATH:" in
*":$HOME/.local/bin:"*) ;;
*) printf 'install.sh: add %s to PATH to run legion and the lg-* commands by name.\n' "$HOME/.local/bin" ;;
esac
printf 'install.sh: installed. Start a new harness session to load it.\n'
