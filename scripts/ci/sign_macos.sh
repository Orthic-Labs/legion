set -eu

bin=${1:?usage: sign_macos.sh BIN_DIR [--ad-hoc]}
mode=${2:-}
[ -z "$mode" ] || [ "$mode" = "--ad-hoc" ] || {
	printf 'usage: sign_macos.sh BIN_DIR [--ad-hoc]\n' >&2
	exit 2
}
if [ "$mode" = "--ad-hoc" ]; then
	identity=-
	stamp=--timestamp=none
else
	: "${APPLE_DEVELOPER_ID:?APPLE_DEVELOPER_ID is not set}"
	: "${APPLE_API_KEY:?APPLE_API_KEY is not set}"
	: "${APPLE_API_ISSUER:?APPLE_API_ISSUER is not set}"
	: "${APPLE_API_KEY_PATH:?APPLE_API_KEY_PATH is not set}"
	identity=$APPLE_DEVELOPER_ID
	stamp=--timestamp
fi

entries=$(find "$bin" -mindepth 1 -maxdepth 1 | wc -l | tr -d ' ')
[ "$entries" -eq 1 ] && [ -f "$bin/legion" ] || {
	printf 'sign_macos.sh: %s must hold exactly the shipping program legion (build it with build-binaries --release)\n' "$bin" >&2
	exit 1
}
codesign --force "$stamp" --options runtime --sign "$identity" "$bin/legion"
codesign --verify --strict "$bin/legion"
count=1
if [ "$mode" = "--ad-hoc" ]; then
	printf 'sign_macos.sh: rehearsal: signed %s programs ad hoc; this is not a release signature and nothing was notarized\n' "$count"
	exit 0
fi

work=$(mktemp -d "${TMPDIR:-/tmp}/legion-notarize.XXXXXX")
trap 'rm -rf "$work"' EXIT INT TERM
ditto -c -k "$bin" "$work/programs.zip"
xcrun notarytool submit "$work/programs.zip" --key "$APPLE_API_KEY_PATH" --key-id "$APPLE_API_KEY" --issuer "$APPLE_API_ISSUER" --wait --output-format json >"$work/result.json" || {
	cat "$work/result.json" >&2
	printf 'sign_macos.sh: the notarization request failed\n' >&2
	exit 1
}
grep -q '"status" *: *"Accepted"' "$work/result.json" || {
	cat "$work/result.json" >&2
	printf 'sign_macos.sh: Apple did not accept the programs\n' >&2
	exit 1
}
cp "$work/result.json" "$(dirname "$bin")/notarization.json"
printf 'sign_macos.sh: signed and notarized %s programs; the answer is kept beside %s as notarization.json\n' "$count" "$bin"
