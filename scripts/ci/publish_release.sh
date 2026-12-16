set -eu

usage() {
	printf 'usage: publish_release.sh TAG ARCHIVES STAGE [--publish]\n' >&2
	exit 2
}

[ "$#" -ge 3 ] || usage
tag=$1
archives=$2
stage=$3
publish=${4:-}
[ -z "$publish" ] || [ "$publish" = "--publish" ] || usage

repo=$(cd "$(dirname "$0")/../.." && pwd)
version=$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' "$repo/release/version.json" | head -n 1)
case "$tag" in
*[!0-9A-Za-z.+-]*)
	printf 'publish_release.sh: tag %s holds a character other than a letter, a digit, ".", "+" or "-"\n' "$tag" >&2
	exit 1
	;;
"v$version" | "v$version"-*) ;;
*)
	printf 'publish_release.sh: tag %s is not v%s or v%s-<suffix>, the version in release/version.json\n' "$tag" "$version" "$version" >&2
	exit 1
	;;
esac

rm -rf "${stage:?}"
mkdir -p "$stage"
(cd "$archives" && sha256sum -c SHA256SUMS >/dev/null)
count=0
compact=0
while read -r _ name; do
	name=${name#\*}
	cp "$archives/$name" "$archives/$name.sha256" "$stage/"
	case "$name" in
	*.tar.xz) compact=$((compact + 1)) ;;
	*) count=$((count + 1)) ;;
	esac
done <"$archives/SHA256SUMS"
[ "$count" -eq 4 ] || {
	printf 'publish_release.sh: %s lists %s archives, not 4\n' "$archives/SHA256SUMS" "$count" >&2
	exit 1
}
[ "$compact" -eq 0 ] || [ "$compact" -eq 4 ] || {
	printf 'publish_release.sh: %s lists %s compact archives, not 4\n' "$archives/SHA256SUMS" "$compact" >&2
	exit 1
}
cp "$archives/SHA256SUMS" "$archives/release-archives.json" "$stage/"

sed "s/^default_release=latest\$/default_release=$tag/" "$repo/packaging/install.sh" >"$stage/install.sh"
sed "s/^\\\$DefaultRelease = \"latest\"\$/\$DefaultRelease = \"$tag\"/" "$repo/packaging/install.ps1" >"$stage/install.ps1"
grep -q "^default_release=$tag\$" "$stage/install.sh"
grep -q "^\\\$DefaultRelease = \"$tag\"\$" "$stage/install.ps1"

ls -l "$stage"
archives=$(cd "$archives" && pwd)
if [ "$publish" != "--publish" ]; then
	(cd "$repo" && go run ./cmd/xtask publication-gate --channels github-release,installer-url --dir "$archives" --list) || true
	printf 'publish_release.sh: staged %s for %s; nothing was published\n' "$stage" "$tag"
	exit 0
fi

required=$(cd "$repo" && go run ./cmd/xtask publication-gate --channels github-release,installer-url --dir "$archives" --list) || {
	printf 'publish_release.sh: release/publication-policy.json and release/distribution-contract.json do not allow this publication; nothing was published\n' >&2
	exit 1
}
[ -n "$required" ] || {
	printf 'publish_release.sh: the publication gate named no signed manifest, SBOM or provenance; nothing was published\n' >&2
	exit 1
}
for name in $required; do
	cp "$archives/$name" "$stage/"
done
grep -q '^  "signed": true' "$stage/release-archives.json" || {
	printf 'publish_release.sh: the macOS and Windows programs in %s are not signed; nothing was published\n' "$archives" >&2
	exit 1
}
target=${LEGION_RELEASE_TARGET:-}
if [ -n "$target" ]; then
	case "$target" in
	*[!0-9a-f]*)
		printf 'publish_release.sh: LEGION_RELEASE_TARGET %s is not a full commit id\n' "$target" >&2
		exit 1
		;;
	esac
	[ "${#target}" -eq 40 ] || {
		printf 'publish_release.sh: LEGION_RELEASE_TARGET %s is not a full commit id\n' "$target" >&2
		exit 1
	}
	if gh api "repos/${GITHUB_REPOSITORY:-Orthic-Labs/legion}/git/ref/tags/$tag" >/dev/null 2>&1; then
		printf 'publish_release.sh: tag %s already exists; a release run makes a new tag and never moves one; nothing was published\n' "$tag" >&2
		exit 1
	fi
	set -- "$tag" --target "$target"
else
	set -- "$tag" --verify-tag
fi
set -- "$@" --title "Legion $version" --notes "Legion $version for macOS arm64, Windows x64, Linux x64 and Linux arm64. The macOS programs are signed with an Apple Developer ID and notarized; the Windows programs are signed with Microsoft Artifact Signing. Each archive has a SHA-256 in SHA256SUMS. Install with install.sh or install.ps1 from this release."
case "$tag" in
*-*) set -- "$@" --prerelease ;;
esac
gh release create "$@" "$stage"/*
printf 'publish_release.sh: published %s\n' "$tag"
