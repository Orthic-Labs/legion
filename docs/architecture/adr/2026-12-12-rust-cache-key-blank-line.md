# ADR: The blank line at the end of `engine/rust-toolchain.toml` is a cache key

Date: 2026-12-12
Status: Accepted
Source: `engine/rust-toolchain.toml`, `.github/workflows/ci.yml` (the `Swatinem/rust-cache` step)

## Decision

`engine/rust-toolchain.toml` ends with one blank line, and that line stays. Removing it is a cache change, not a formatting fix.

## Why

`Swatinem/rust-cache` v2.9.2 hashes the raw bytes of every `rust-toolchain.toml` under the workspace into the file part of its key (`src/config.ts` 164–166 and 250–254). On 11 Dec the key `…-889b8d6b` was saved by a run that failed in clippy (48785948056), with `cache-on-failure: true`, so it held no test binaries. Every later run restored it as a full match, and rust-cache does not save after a full match (`src/save.ts:25`), so the test binaries were rebuilt on every run and the Windows job doubled to about 60 minutes (orthic#36 7634702380).

The blank line changes the file hash and so moves the key off `…-889b8d6b`. The restore prefix is unchanged, so the next green run restores the old cache, builds the rest and saves a complete one. If the line is removed, the key returns to `…-889b8d6b`, the partial cache is again a full match, and nothing is saved again.

`cache-on-failure` is `false` in the same commit, so a failed or stopped job saves nothing and cannot poison a key again. A `right-git` resync of `ci.yml` puts `true` back (`@rightkit/ci` `manifest.mjs:907`) until RightKit changes its template (orthic#36 137(e)).

## Alternatives

- A TOML comment hashes the same, but the comment ratchet and "code carries no comments" make it likelier to be swept away.
- Deleting the two cache entries in the repository's Actions caches works too. It is a deletion, which is Adrian's.
