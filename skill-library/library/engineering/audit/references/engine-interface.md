# Audit command reference

Use `legion audit --help` for the installed build. A folder argument starts an ordinary run. Preserve the printed directory throughout.

| Command after `legion audit` | Purpose |
|---|---|
| `[ROOT]` | Freeze the working tree, run applicable checks & write initial status |
| `tools` | List tool availability, ownership & installation guidance |
| `units RUN` | Freeze the requested review scope & one assignment list per lens |
| `ingest --run RUN --provider ID --result FILE` | Validate one lens response |
| `candidates RUN` | List pending observations together with frozen input identities |
| `adjudicate RUN --result FILE` | Validate independent decisions & unlock follow-up work |
| `groups RUN` | Group accepted findings by file & root cause |
| `challenge RUN --result FILE` | Record independent confirmation, uncertainty or quoted counterevidence |
| `report RUN` | Recompute `report.md` & `verdict.json` |
| `verify RUN` | Check evidence, source drift & consistency |
| `visual fetch` | Fetch & verify the pinned browser |
| `visual capture --url PAGE --out FILE.png` | Capture one web state. Optional `--viewport 1440x900 --timeout 90s`. |
| `gate --run RUN --profile release` | Check release eligibility. An ordinary run always remains ineligible. |

The ordinary scan accepts `--timeout`, `--shellcheck`, `--biome-asset`, `--oxlint-asset` & `--visual-spec`. Use trusted, pinned distributions for the JS linters. Adding `--out` selects the separate signed route. Do not combine that route with an ordinary visual specification.

See [the manual](manual.md) for scope flags, exit codes & output files, [the review protocol](lens-subagents.md) for JSON formats & [the execution contract](execution-contract.md) for gate artifacts & signed compatibility.
