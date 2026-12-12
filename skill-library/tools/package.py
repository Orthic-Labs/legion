import argparse
import gzip
import hashlib
import io
import json
import os
import sys
import tarfile

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import manifest as M

KIND = "skill-library"


def tree_files(root, manifest):
    out = ["library/manifest.json", "library/README.md"]
    for skill in manifest["skills"]:
        for entry in skill["files"]:
            out.append("%s/%s" % (skill["path"], entry["path"]))
    shared = os.path.join(root, "library", "_shared")
    for base, dirs, names in os.walk(shared):
        dirs[:] = sorted(d for d in dirs if d not in M.SKIP_DIRS)
        for name in sorted(names):
            if name in M.SKIP_NAMES or os.path.splitext(name)[1] in M.SKIP_EXT:
                continue
            out.append(M.slash(os.path.relpath(os.path.join(base, name), root)))
    return sorted(set(out))


def build(root, version=None, source_commit=None, visibility=None):
    manifest, warnings = M.build_manifest(root, version, source_commit, visibility)
    data = M.render(manifest)
    members = []
    for rel in tree_files(root, manifest):
        if rel == "library/manifest.json":
            members.append((rel, data))
            continue
        path = os.path.join(root, *rel.split("/"))
        if not os.path.isfile(path):
            continue
        members.append((rel, M.normalize(M.read_bytes(path))))
    return manifest, data, members, warnings


def write_tree(out_dir, members):
    for rel, data in members:
        M.write_bytes(os.path.join(out_dir, *rel.split("/")), data)


def tarball(members):
    raw = io.BytesIO()
    with tarfile.open(fileobj=raw, mode="w", format=tarfile.PAX_FORMAT) as tar:
        for rel, data in members:
            info = tarfile.TarInfo(rel)
            info.size = len(data)
            info.mode = 0o644
            info.mtime = 0
            info.uid = info.gid = 0
            info.uname = info.gname = ""
            tar.addfile(info, io.BytesIO(data))
    packed = io.BytesIO()
    with gzip.GzipFile(fileobj=packed, mode="wb", mtime=0, filename="") as gz:
        gz.write(raw.getvalue())
    return packed.getvalue()


def main(argv=None):
    ap = argparse.ArgumentParser(
        prog="package.py",
        description="Build the skill library package: a directory tree and one archive. Builds only; publishes nothing.",
    )
    ap.add_argument("--root", default=os.path.dirname(HERE))
    ap.add_argument("--out", required=True)
    ap.add_argument("--version", default=None)
    ap.add_argument("--source-commit", default=None)
    ap.add_argument("--visibility", choices=M.VISIBILITIES, default=None)
    a = ap.parse_args(argv)
    root = os.path.abspath(a.root)
    try:
        manifest, data, members, warnings = build(root, a.version, a.source_commit, a.visibility)
    except M.ManifestError as exc:
        for line in exc.errors:
            sys.stderr.write(line + "\n")
        return 1
    version = manifest["package"]["version"]
    out = os.path.abspath(a.out)
    tree = os.path.join(out, KIND, version)
    write_tree(tree, members)
    archive = tarball(members)
    archive_name = "%s-%s.tar.gz" % (KIND, version)
    M.write_bytes(os.path.join(out, archive_name), archive)
    record = {
        "schema": 1,
        "kind": KIND,
        "name": manifest["package"]["name"],
        "version": version,
        "visibility": manifest["package"]["visibility"],
        "manifest_sha256": M.sha_hex(data),
        "skills": len(manifest["skills"]),
        "files": len(members),
        "archive": archive_name,
        "archive_sha256": hashlib.sha256(archive).hexdigest(),
        "archive_size": len(archive),
    }
    M.write_bytes(os.path.join(out, "%s-%s.json" % (KIND, version)), (json.dumps(record, indent=2) + "\n").encode("utf-8"))
    if warnings:
        sys.stderr.write("rights not confirmed (C02-R16): %s\n" % ", ".join(warnings))
    sys.stdout.write(json.dumps(record, indent=2) + "\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())
