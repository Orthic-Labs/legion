set -eu

version=1.27.5
case "$(uname -s)-$(uname -m)" in
Darwin-x86_64) file=go$version.darwin-amd64.tar.gz sum=830cfc7aa9cac957f03908131bee2a0e0e5d5b22f1596e2b5dcdd8740e1ee597 ;;
Darwin-arm64) file=go$version.darwin-arm64.tar.gz sum=fc3e42ad253316ca380b8c79650e5949a2070035240bcba14020400eef19d2b0 ;;
*)
	printf 'install_go.sh: no pinned Go download for %s %s\n' "$(uname -s)" "$(uname -m)" >&2
	exit 1
	;;
esac
dest=${RUNNER_TEMP:-${TMPDIR:-/tmp}}/go-$version
rm -rf "$dest" "$dest.tar.gz"
mkdir -p "$dest"
curl -fsSL --retry 3 -o "$dest.tar.gz" "https://go.dev/dl/$file" >&2
if command -v sha256sum >/dev/null 2>&1; then
	got=$(sha256sum "$dest.tar.gz" | awk '{print $1}')
else
	got=$(shasum -a 256 "$dest.tar.gz" | awk '{print $1}')
fi
[ "$got" = "$sum" ] || {
	printf 'install_go.sh: %s has SHA-256 %s, not the published %s\n' "$file" "$got" "$sum" >&2
	exit 1
}
tar -xzf "$dest.tar.gz" -C "$dest"
rm -f "$dest.tar.gz"
printf '%s\n' "$dest/go/bin"
