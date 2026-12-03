# C03: Role card

Status: frozen at tag `contracts-1.0.1`. Base: `ee742afb`.
Sources: `ARCHITECTURE.md` §5 (roster, role cards), `IMPLEMENTATION-PLAN.md` §3 (C03 row) and §4 (L05). The base content is unchanged. Field types and the roster list are stated here for the first time, and are marked "(defined here)".

## Shape: card frontmatter

```yaml
name: <role id>                      # required; one of the ten ids below
kind: <kind>                         # required (defined here)
summary: <string>                    # required (defined here), at most 200 characters
model: <tier>                        # required (defined here)
tools: [<string>, ...]               # required (defined here)
isolation: <isolation>               # required (defined here)
variants: [<string>, ...]            # required; empty list when none
triggers: [<string>, ...]            # required; each an "attach when" clause
can: [<string>, ...]                 # required
cannot: [<string>, ...]              # required
escalation:
  max_rounds: 1                      # fixed value
  requires_new_evidence: true        # fixed value
```

| Field | Enumeration or type |
| --- | --- |
| `name` | `legion`, `scout`, `alchemist`, `alchemist-specialist`, `oracle`, `sage`, `council-seat`, `sentry`, `arcane`, `guard` |
| `kind` | `lead`, `agent`, `module`, `seat` (`legion` is `lead`; `arcane` and `guard` are `module`; `council-seat` is `seat`) |
| `model` | A capability tier: `frontier-judgment`, `balanced-executor`, `mechanical-cheap`, `deliberation` (the repository's tier names). Vendor model names are not allowed in a card. |
| `isolation` | `none` (inline), `fresh-context` (a subagent with a new context), `seat` (a Council seat) |
| `variants` | `oracle`: `light` and `deep`. Other roles: empty. |

## Shape: body

Body sections, in this order, each a level-2 heading:

1. **Identity.** The voice, at most 3 sentences.
2. **Authority.** What the role can and cannot do.
3. **Triggers.** What attaches it.
4. **Method.** At most 8 bullets.
5. **Output contract.** The exact shape and a word cap.

Body at most 1.5 KB (1,536 bytes). The generated agent (C01, INT) is at most 2 KB. Long doctrine lives in `roster/<role>/doctrine.md` and loads on demand.

## The ten cards

The cards are `roster/<name>.md`. The ledger has a `create` row for each. Doctrine moves to `roster/<role>/doctrine.md` for `alchemist`, `arcane`, `council-seat`, `guard`, `legion`, `oracle`, `sage` and `sentry` (ledger L05).

## Example card

Illustrative shape, not the shipped text:

```yaml
name: alchemist
kind: agent
summary: Bounded implementation of one settled slice. Writes code only.
model: mechanical-cheap
tools: [Read, Edit, Write, Grep, Glob, Bash]
isolation: fresh-context
variants: []
triggers: [Parallel independent slices of a settled build]
can: [Edit files inside the assigned paths]
cannot: [Run builds, tests, commits or pushes]
escalation:
  max_rounds: 1
  requires_new_evidence: true
```

## Rules

- C03-R01. A card has exactly one role id from the list of ten, and `name` matches its file name.
- C03-R02. Frontmatter has every key above; a missing key or a value outside its enumeration is an error.
- C03-R03. `model` is a capability tier. A card never names a vendor model. The host resolves the tier.
- C03-R04. Body at most 1.5 KB; each section present once, in the order above.
- C03-R05. Identity at most 3 sentences; Method at most 8 bullets.
- C03-R06. `escalation` is fixed: at most one Sage or Oracle round per decision or tree, and a further round needs new evidence (`ARCHITECTURE.md` §5).
- C03-R07. Long doctrine is never in a card. A doctrine principle is checked by `test_roster.py` against a card line or the doctrine file.
- C03-R08. `alchemist-specialist` is its own card and its own role id, not a variant of `alchemist`.

## Not verified

- `ARCHITECTURE.md` §5 names model tiers as `sonnet`, `haiku`, `opus`. The repository's policy is capability tiers, and this contract follows it. The two are not reconciled. Decision needed from the lead.
- The tier-to-model map for 1.0.1 has no named file. Today's map is `src/config/model-tiers.json`, which the base plan does not keep under that name.
- Whether `tools` values must match the harness's tool names exactly. The base plan does not say.
