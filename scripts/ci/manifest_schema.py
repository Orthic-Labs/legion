import argparse
import json
import sys
import time
import urllib.request
from pathlib import Path

HOSTS = ("https://agent-plugins.org/", "https://json.schemastore.org/")


def fetch(url):
    last = None
    for attempt in range(4):
        try:
            with urllib.request.urlopen(url, timeout=30) as response:
                return json.loads(response.read().decode("utf-8"))
        except Exception as error:
            last = error
            time.sleep(2 * (attempt + 1))
    raise SystemExit(f"manifest-schema: {url} could not be read: {last}")


def main(argv):
    parser = argparse.ArgumentParser(prog="manifest_schema.py")
    parser.add_argument("manifest")
    parser.add_argument("--schema", help="a schema file to use in place of the published one")
    args = parser.parse_args(argv)
    try:
        import jsonschema
    except ImportError:
        raise SystemExit("manifest-schema: the jsonschema package is not installed")
    manifest = json.loads(Path(args.manifest).read_text(encoding="utf-8"))
    declared = manifest.get("$schema", "")
    if args.schema:
        schema = json.loads(Path(args.schema).read_text(encoding="utf-8"))
        source = args.schema
    else:
        if not declared.startswith(HOSTS):
            raise SystemExit(f"manifest-schema: {args.manifest} declares {declared!r}, not a schema on {' or '.join(HOSTS)}")
        schema = fetch(declared)
        source = declared
    validator = jsonschema.validators.validator_for(schema)
    validator.check_schema(schema)
    errors = sorted(validator(schema).iter_errors(manifest), key=lambda error: list(error.absolute_path))
    for error in errors:
        where = "/".join(str(part) for part in error.absolute_path) or "(root)"
        print(f"manifest-schema: {where}: {error.message}")
    if errors:
        print(f"manifest-schema: {args.manifest} has {len(errors)} error(s) against {source}")
        return 1
    print(f"manifest-schema: {args.manifest} is valid against {source}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
