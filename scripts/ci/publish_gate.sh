set -eu

release_dir=${1:?usage: publish_gate.sh RELEASE_DIR WORK_DIR}
work=${2:?usage: publish_gate.sh RELEASE_DIR WORK_DIR}
here=$(cd "$(dirname "$0")/../.." && pwd)
release_dir=$(cd "$release_dir" && pwd)
python=$(command -v python3 || command -v python)

rm -rf "$work"
mkdir -p "$work/copy" "$work/bin"
work=$(cd "$work" && pwd)
(cd "$here" && git ls-files -z -c -o --exclude-standard -- . ':!.claude' | tar --null -T - -cf -) | tar -xf - -C "$work/copy"
version=$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' "$work/copy/release/version.json" | head -n 1)

cat >"$work/bin/gh" <<'STANDIN'
printf '%s\n' "$@" >>"$GH_LOG"
STANDIN
chmod +x "$work/bin/gh"

fail() {
	printf 'publish_gate.sh: %s\n' "$1" >&2
	[ ! -f "$work/out.log" ] || cat "$work/out.log" >&2
	exit 1
}

arrange() {
	rm -rf "$work/release" "$work/gh.log"
	cp -R "$release_dir" "$work/release"
	sed "s/^  \"signed\": false/  \"signed\": $2/" "$release_dir/release-archives.json" >"$work/release/release-archives.json"
	for name in $4; do
		printf '{"stand-in": true}\n' >"$work/release/$name"
	done
	"$python" -I - "$work/copy/release" "$1" "$3" <<'STATE'
import json
import sys

folder, channel, blockers = sys.argv[1], sys.argv[2] == "open", [item for item in sys.argv[3].split(",") if item]
path = folder + "/publication-policy.json"
policy = json.load(open(path, encoding="utf-8"))
for name in ("github-release", "installer-url"):
    policy["channels"][name]["allowed"] = channel
json.dump(policy, open(path, "w", encoding="utf-8"), indent=2)
path = folder + "/distribution-contract.json"
contract = json.load(open(path, encoding="utf-8"))
contract["release"]["signedManifest"] = {"status": "produced", "file": "legion-<version>.manifest.json"}
contract["release"]["sbom"] = {"status": "produced", "file": "legion-<version>.cdx.json"}
contract["release"]["provenance"] = {"status": "produced", "file": "legion-<version>.intoto.jsonl"}
contract["publication"]["blockedOn"] = blockers
json.dump(contract, open(path, "w", encoding="utf-8"), indent=2)
STATE
}

publish() {
	PATH="$work/bin:$PATH" GH_LOG="$work/gh.log" sh "$work/copy/scripts/ci/publish_release.sh" "v$version" "$work/release" "$work/stage" --publish >"$work/out.log" 2>&1
}

refused() {
	if publish; then fail "$1 was published"; fi
	[ ! -e "$work/gh.log" ] || fail "$1 reached gh"
	grep -q "$2" "$work/out.log" || fail "$1 was refused without saying: $2"
}

all="legion-$version.manifest.json legion-$version.cdx.json legion-$version.intoto.jsonl"

arrange closed true "" "$all"
refused "a release on a channel the policy does not allow" "does not allow the channel github-release"
arrange open true "owner-ruling:unblock-the-public-release-channel" "$all"
refused "a release with a blocker still listed" "still lists owner-ruling:unblock-the-public-release-channel"
arrange open true "" "legion-$version.manifest.json legion-$version.cdx.json"
refused "a release without its provenance" "the provenance is not in the release"
arrange open true "" "legion-$version.manifest.json legion-$version.intoto.jsonl"
refused "a release without its SBOM" "the SBOM is not in the release"
arrange open true "" "legion-$version.cdx.json legion-$version.intoto.jsonl"
refused "a release without its signed manifest" "the signed release manifest is not in the release"
arrange open false "" "$all"
refused "a release whose programs are not signed" "are not signed"

arrange open true "" "$all"
publish || fail "a release that meets every requirement was refused"
[ -f "$work/gh.log" ] || fail "a release that meets every requirement did not reach gh"
for want in release create "v$version" --verify-tag "$work/stage/legion-$version.manifest.json" "$work/stage/legion-$version.cdx.json" "$work/stage/legion-$version.intoto.jsonl" "$work/stage/install.sh" "$work/stage/install.ps1" "$work/stage/SHA256SUMS"; do
	grep -qxF -- "$want" "$work/gh.log" || fail "gh was not given $want"
done
[ "$(grep -c -e '\.tar\.gz$' -e '\.zip$' "$work/gh.log")" -eq 4 ] || fail "gh was not given the four archives"

cd "$here"
if (go run ./cmd/xtask publication-gate --channels github-release,installer-url >"$work/now.json" 2>"$work/now.log"); then
	printf 'publish_gate.sh: this repository allows publication now\n'
else
	printf 'publish_gate.sh: this repository does not allow publication now:\n'
	cat "$work/now.log"
fi
printf 'publish_gate.sh: publication is refused for a closed channel, a listed blocker, a missing manifest, SBOM or provenance and unsigned programs, and goes ahead only when all are met\n'
