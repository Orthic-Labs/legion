import hashlib
import json
import os
import platform
import shutil
import sys
import tarfile
import zipfile

TREE, ROOT, SITE = sys.argv[1], sys.argv[2], sys.argv[3]
INSTALLED = (("current", "share", "legion", "release.json"), ("current", "plugin", "legion-release.json"))

OLDER = len(sys.argv) > 4 and sys.argv[4] == "--older"
if len(sys.argv) > 4 and not OLDER:
    for relative in INSTALLED:
        path = os.path.join(ROOT, *relative)
        with open(path, encoding="utf-8") as handle:
            found = json.load(handle)
        found["releaseVersion"] = sys.argv[4]
        with open(path, "w", encoding="utf-8", newline="\n") as handle:
            json.dump(found, handle, indent=2)
    sys.exit(0)

with open(os.path.join(TREE, "share", "legion", "release.json"), encoding="utf-8") as handle:
    identity = json.load(handle)
version, revision = identity["releaseVersion"], identity["sourceRevision"]
if not revision:
    sys.exit("the build carries no source revision")

if OLDER:
    for relative in INSTALLED:
        path = os.path.join(ROOT, *relative)
        with open(path, encoding="utf-8") as handle:
            text = handle.read()
        if revision not in text:
            sys.exit("%s does not name the source revision" % path)
        with open(path, "w", encoding="utf-8", newline="") as handle:
            handle.write(text.replace(revision, "0000older"))
    sys.exit(0)

windows = os.path.isfile(os.path.join(TREE, "bin", "legion.exe"))
goos = "windows" if windows else "darwin" if sys.platform == "darwin" else "linux"
goarch = {"x86_64": "amd64", "amd64": "amd64", "arm64": "arm64", "aarch64": "arm64"}[platform.machine().lower()]
name = "legion-%s-%s-%s.%s" % (version, goos, goarch, "zip" if windows else "tar.gz")
archive = os.path.join(SITE, name)
if windows:
    with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as out:
        for folder, _, files in os.walk(TREE):
            for file in files:
                path = os.path.join(folder, file)
                out.write(path, os.path.relpath(path, TREE).replace(os.sep, "/"))
else:
    with tarfile.open(archive, "w:gz") as out:
        for entry in sorted(os.listdir(TREE)):
            out.add(os.path.join(TREE, entry), entry)

with open(archive, "rb") as handle:
    digest = hashlib.sha256(handle.read()).hexdigest()
with open(os.path.join(SITE, "SHA256SUMS"), "w", encoding="ascii", newline="\n") as handle:
    handle.write("%s  %s\n" % (digest, name))
record = {
    "schemaVersion": 1,
    "kind": "legion-release-archives",
    "releaseVersion": version,
    "sourceRevision": revision,
    "archives": [{"file": name, "goos": goos, "goarch": goarch, "sha256": digest}],
}
with open(os.path.join(SITE, "release-archives.json"), "w", encoding="ascii", newline="\n") as handle:
    json.dump(record, handle, indent=2)

if os.path.basename(SITE) == "download" and os.path.basename(os.path.dirname(SITE)) == "latest":
    shutil.copytree(SITE, os.path.join(SITE, "..", "..", "download", "v" + version))

print(version)
print(revision)
