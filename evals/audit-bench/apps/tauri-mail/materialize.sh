#!/bin/sh
# Copies the capsule to OUT_DIR/app and OUT_DIR/deps, dropping the .fixture suffix
# that keeps build tools from discovering the sample manifests in this repository.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
out=${1:?usage: materialize.sh OUT_DIR}
mkdir -p "$out"
cd "$here/files"
find . -type f | while IFS= read -r rel; do
  dest="$out/${rel#./}"
  dest="${dest%.fixture}"
  mkdir -p "$(dirname "$dest")"
  cp "$rel" "$dest"
done
echo "capsule written to $out"
