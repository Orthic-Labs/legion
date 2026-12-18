# Provider registry comparison

## What the tool reads

`legion providers compare` (`internal/legioncli/providers_compare.go`) takes exactly two files and prints JSON from `registry.Compare` in `internal/registry/registry.go`.

Each input must be a regular file of at most 16 MiB, valid UTF-8, with no duplicate keys and no trailing data. It needs `schemaVersion` 2, `kind` `legion-provider-registry` and a non-empty `providers` array. Provider ids must be unique, non-blank, not `@registry`, and every `dependsOn` entry must name a known provider without repeats, self-dependency or cycles.

## Exact use against two snapshots

1. Save the earlier `src/registry/providers.json` to a file outside the repository, under `D:\scratch`.
2. Save the later snapshot the same way.
3. Run `legion providers compare BEFORE.json AFTER.json` with those two paths.
4. Read the exit code, then read the JSON on stdout.
5. Treat every id in `removed` or `changed` as a review item before any retirement or replacement.

## Output

The JSON holds `added`, `removed` and `changed` (sorted id arrays), plus `before` and `after` counts. A difference in any top-level field other than `providers` appears as `@registry` under `changed`. Each provider is compared by its full canonical JSON, so a change to role, selector, runner, execution, controls or scopes all appear as `changed`.

## CLI return codes

- `0`: the inputs are identical, or `-h` / `--help` was given.
- `1`: at least one of `added`, `removed` or `changed` is non-empty.
- `2`: wrong argument count, unknown option, unreadable file, or invalid registry. Details go to stderr.

## Current provider roles

The [provider map](../audit-provider-map.md) records 100 IDs at `84225098`. Recount by role at both compared revisions.

## Alias and runtime registry exclusions

`legion providers compare` reads only the two files passed to it. It does not read `src/registry/provider-aliases.json` or `src/registry/providers-runtime.json`. Changes in either file are invisible to this tool. Trace their consumers before retiring any alias or runtime entry, as the map requires.

## Metadata comparison versus behavior

The tool compares catalog metadata only, as its help text states. It runs no provider. Identical metadata does not prove identical findings, and changed metadata does not prove a changed result. Compare execution results on matched inputs separately.

## Removal and replacement proof

A `removed` id is not proof of retirement. The map requires, per provider, the original id, actual consumers, prior selectors, evidence kinds, old and new covered units, known losses, successor, rollback path, and a link to a real comparison. Retirements also need an entry in `docs/provenance/retirements.md`.

Preserve deterministic selectors, severity, candidate consumers, adjudication inputs & variant follow-up. Account separately for nested Go modules, OS targets, tags, CGO, race coverage & skipped packages.
