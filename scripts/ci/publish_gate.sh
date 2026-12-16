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
if [ "$1" = api ]; then
	[ -n "${TAG_EXISTS:-}" ]
	exit
fi
printf '%s\n' "$@" >>"$GH_LOG"
STANDIN
chmod +x "$work/bin/gh"

fail() {
	printf 'publish_gate.sh: %s\n' "$1" >&2
	[ ! -f "$work/out.log" ] || cat "$work/out.log" >&2
	exit 1
}

mkdir -p "$work/keys"
(
	cd "$work/keys"
	openssl req -x509 -newkey rsa:2048 -nodes -keyout root.key -out root.pem -subj "/CN=stand-in root" -days 1
	openssl req -newkey rsa:2048 -nodes -keyout signer.key -out signer.csr -subj "/CN=stand-in signer"
	openssl x509 -req -in signer.csr -CA root.pem -CAkey root.key -CAcreateserial -out signer.pem -days 1
) >"$work/keys.log" 2>&1 || fail "openssl did not make the stand-in certificates: $(cat "$work/keys.log")"

sign_manifest() {
	"$python" -I -c 'import hashlib, sys; sys.stdout.buffer.write(hashlib.sha256(open(sys.argv[1], "rb").read()).digest())' "$work/release/legion-$version.manifest.json" >"$work/keys/digest.bin" || fail "the manifest could not be read for its stand-in catalog"
	openssl smime -sign -binary -nodetach -outform DER -in "$work/keys/digest.bin" -signer "$work/keys/$1.pem" -inkey "$work/keys/$1.key" -out "$work/release/legion-$version.manifest.cat" 2>>"$work/keys.log" || fail "openssl did not sign the stand-in catalog"
}

arrange() {
	rm -rf "$work/release" "$work/gh.log"
	cp -R "$release_dir" "$work/release"
	"$python" -I - "$work/copy/release" "$work/release" "$version" "$1" "$2" "$3" <<'STATE'
import hashlib
import json
import os
import sys

folder, release, version = sys.argv[1], sys.argv[2], sys.argv[3]
channel, signed = sys.argv[4] == "open", sys.argv[5] == "true"
blockers = [item for item in sys.argv[6].split(",") if item]


def digest(name):
    return hashlib.sha256(open(os.path.join(release, name), "rb").read()).hexdigest()


def write(name, text):
    with open(os.path.join(release, name), "w", encoding="utf-8") as handle:
        handle.write(text)
    return {"path": name, "digest": digest(name)}


path = folder + "/publication-policy.json"
policy = json.load(open(path, encoding="utf-8"))
for name in ("github-release", "installer-url"):
    policy["channels"][name]["allowed"] = channel
json.dump(policy, open(path, "w", encoding="utf-8"), indent=2)
path = folder + "/distribution-contract.json"
contract = json.load(open(path, encoding="utf-8"))
contract["publication"]["blockedOn"] = blockers
json.dump(contract, open(path, "w", encoding="utf-8"), indent=2)

record = json.load(open(os.path.join(release, "release-archives.json"), encoding="utf-8"))
record["signed"] = signed
for archive in record["archives"]:
    archive["signed"] = signed and archive["goos"] in ("darwin", "windows")
write("release-archives.json", json.dumps(record, indent=2) + "\n")

name = "legion-" + version + ".manifest.json"
manifest = json.load(open(os.path.join(release, name), encoding="utf-8"))
for entry in manifest["checksums"]:
    entry["digest"] = digest(entry["path"])
if signed:
    for entry in manifest["signatures"]:
        entry["status"] = "signed"
    answer = write("legion-" + version + "-macos-aarch64.notarization.json", '{"status": "Accepted"}\n')
    answer["status"] = "accepted"
    manifest["notarization"] = [answer]
manifest["qualificationArtifacts"] = [write("legion-" + version + ".qualification-stand-in.md", "stand-in\n")]
write(name, json.dumps(manifest, indent=2) + "\n")
STATE
	sign_manifest signer
	[ -z "$4" ] || rm "$work/release/$4"
}

publish() {
	PATH="$work/bin:$PATH" GH_LOG="$work/gh.log" sh "$work/copy/scripts/ci/publish_release.sh" "v$version" "$work/release" "$work/stage" --publish >"$work/out.log" 2>&1
}

refused() {
	if publish; then fail "$1 was published"; fi
	[ ! -e "$work/gh.log" ] || fail "$1 reached gh"
	grep -q "$2" "$work/out.log" || fail "$1 was refused without saying: $2"
}

arrange closed true "" ""
refused "a release on a channel the policy does not allow" "does not allow the channel github-release"
arrange open true "owner-ruling:unblock-the-public-release-channel" ""
refused "a release with a blocker still listed" "still lists owner-ruling:unblock-the-public-release-channel"
arrange open true "" "legion-$version.intoto.jsonl"
refused "a release without its provenance" "the provenance is not in the release"
arrange open true "" "legion-$version.cdx.json"
refused "a release without its SBOM" "the SBOM is not in the release"
arrange open true "" "legion-$version.manifest.json"
refused "a release without its manifest" "the signed release manifest is not in the release"
arrange open true "" "legion-$version.manifest.cat"
refused "a release whose manifest is not signed" "the signature of the release manifest is not in the release"
arrange open true "" "legion-$version.NOTICES.txt"
refused "a release without a file its manifest lists" "the release manifest does not verify: legion-$version.NOTICES.txt: missing"
arrange open true "" ""
printf 'changed after the manifest was written\n' >>"$work/release/legion-$version.cdx.json"
refused "a release changed after its manifest was written" "the release manifest does not verify: legion-$version.cdx.json: digest-mismatch"
arrange open false "" ""
refused "a release whose programs are not signed" "not-signed"
arrange open true "" ""
sign_manifest root
refused "a release whose manifest is signed with a certificate that signed itself" "is not a release signature: legion-$version.manifest.cat is self-signed"
arrange open true "" ""
printf 'stand-in for the signed catalog\n' >"$work/release/legion-$version.manifest.cat"
refused "a release with text in place of the signed catalog" "the signature of the release manifest is not a signed catalog"
arrange open true "" ""
printf '\n' >>"$work/release/legion-$version.manifest.json"
refused "a release whose manifest changed after it was signed" "is the catalog of another file"

arrange open true "" ""
publish || fail "a release that meets every requirement was refused"
[ -f "$work/gh.log" ] || fail "a release that meets every requirement did not reach gh"
for want in release create "v$version" --verify-tag "$work/stage/legion-$version.manifest.json" "$work/stage/legion-$version.manifest.cat" "$work/stage/legion-$version.cdx.json" "$work/stage/legion-$version.intoto.jsonl" "$work/stage/legion-$version.NOTICES.txt" "$work/stage/legion-$version-macos-aarch64.notarization.json" "$work/stage/install.sh" "$work/stage/install.ps1" "$work/stage/SHA256SUMS"; do
	grep -qxF -- "$want" "$work/gh.log" || fail "gh was not given $want"
done
[ "$(grep -c -e '\.tar\.gz$' -e '\.zip$' "$work/gh.log")" -eq 4 ] || fail "gh was not given the four archives"
compact=$(grep -c '\.tar\.xz$' "$release_dir/SHA256SUMS" || :)
[ "$(grep -c '\.tar\.xz$' "$work/gh.log" || :)" -eq "$compact" ] || fail "gh was not given the $compact compact archives"
if [ "$compact" -gt 0 ]; then
	arrange open true "" ""
	grep -v -e '-linux-x86_64\.tar\.xz$' "$work/release/SHA256SUMS" >"$work/sums" && mv "$work/sums" "$work/release/SHA256SUMS"
	refused "a release missing one compact archive" "compact archives, not 4"
fi

commit=0123456789abcdef0123456789abcdef01234567
arrange open true "" ""
LEGION_RELEASE_TARGET=$commit publish || fail "a release run that makes its tag was refused"
grep -qxF -- --target "$work/gh.log" || fail "a release run that makes its tag did not ask gh to make it"
grep -qxF -- "$commit" "$work/gh.log" || fail "a release run that makes its tag did not give gh the commit"
if grep -qxF -- --verify-tag "$work/gh.log"; then fail "a release run that makes its tag asked gh for a tag that does not exist yet"; fi
arrange open true "" ""
if TAG_EXISTS=1 LEGION_RELEASE_TARGET=$commit publish; then fail "a release run over a tag that exists was published"; fi
[ ! -e "$work/gh.log" ] || fail "a release run over a tag that exists reached gh release"
grep -q "already exists" "$work/out.log" || fail "a release run over a tag that exists was refused without saying so"
arrange open true "" ""
if LEGION_RELEASE_TARGET=main publish; then fail "a release run with a branch name in place of a commit was published"; fi
[ ! -e "$work/gh.log" ] || fail "a release run with a branch name in place of a commit reached gh"

cd "$here"
if (go run ./cmd/xtask publication-gate --channels github-release,installer-url >"$work/now.json" 2>"$work/now.log"); then
	printf 'publish_gate.sh: this repository allows publication now\n'
else
	printf 'publish_gate.sh: this repository does not allow publication now:\n'
	cat "$work/now.log"
fi
printf 'publish_gate.sh: publication is refused for a closed channel, a listed blocker, a missing manifest, manifest signature, SBOM or provenance, a manifest that does not verify, a catalog that is not signed by an issued certificate or does not list the manifest, and unsigned programs, and goes ahead only when all are met; a release run that makes its tag gives gh the commit and refuses a tag that exists\n'
