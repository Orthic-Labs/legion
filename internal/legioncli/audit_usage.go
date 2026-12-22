package legioncli

// auditUsage is what `legion audit --help` prints. It lists only options the
// parsers in audit_run.go, audit_native.go and audit_ordinary.go accept.
const auditUsage = `Usage: legion audit [ROOT] [--shellcheck PATH] [--timeout DURATION]
                    [--biome-asset PATH] [--oxlint-asset PATH] [--visual-spec FILE]
       legion audit tools [fetch]
       legion audit units RUN_DIR [--lens ID]... [--sample N|--changed-from REF]
                          [--resume PREVIOUS_RUN] [--unit-files N] [--unit-bytes N]
                          [--isolate-file RELATIVE_PATH]... [--context-file RELATIVE_PATH]...
       legion audit ingest --run RUN_DIR --provider ID --result FILE
       legion audit candidates RUN_DIR
       legion audit adjudicate RUN_DIR --result FILE
       legion audit groups RUN_DIR [--result FILE]
       legion audit challenge RUN_DIR --result FILE
       legion audit causes RUN_DIR --result FILE
       legion audit report RUN_DIR
       legion audit gate --run RUN_DIR [--profile pre-pr|repository|release]
       legion audit [ROOT] --out RUN_DIR [--coverage auto|exhaustive|risk-sampled]
                    [--profile pre-pr|repository|release|standard]
                    [--only PROVIDER]... [--skip PROVIDER]... [--plan-only]
                    [--expected FILE] [--shellcheck PATH] [--timeout DURATION]
                    [--biome-asset PATH] [--oxlint-asset PATH]
       legion audit [ROOT] --plan FILE [--inventory FILE] [--out DIR]
                    [--expected FILE] [--shellcheck PATH] [--timeout DURATION]
       legion audit findings list|resolve|dismiss|reopen [ID] [--repo DIR]
       legion audit visual capture|fetch ...
       legion audit continue ...
       legion audit run-reasoning ...

With no flags the audit freezes the files it will judge, runs every check Go can
run and writes ROOT/.audit/<id>/: files.json, lenses.json, facts.json (commit,
tree and, for each tool, version, command, exit status and output path),
status.md and tools/. Every applicable check is CHECKED, NA or GAP exactly once;
a GAP names its reason and the command that closes it or reruns it. Nothing is
signed and no receipt or journal is written. Compile, test and vet results are
imported from the gate (gate stored); the audit never runs a build, a project
script or verify.commands. The audit's own scanners come from one tool table
(legion audit tools lists them with their install commands): a missing tool is a
GAP with its install command, and a tool that fails or prints output Legion cannot
read is a GAP, never zero findings.
--visual-spec reads expected.cases & captures from JSON. Supply relative PNG
paths beside it. Missing captures or approved baselines leave a visual GAP.
Review: units groups files for the host's reviewers. --isolate-file puts a file
in its own unit without crediting or removing it from scope. --context-file
binds supporting material to each packet without adding review credit. Ingest
checks each result's quotes against the frozen files and rejects a finding whose
quote is not whole lines at the named line; groups and challenge record one
second look per group of findings; report writes report.md and verdict.json with
the verdict BLOCK, UNKNOWN or PASS and "reviewed N of M files". A GAP in a required
check, or a file nobody read, makes the verdict UNKNOWN unless a sample was asked
for with --sample, and then PASS covers only the files read.
An ordinary run is unsigned: legion audit verify RUN_DIR re-derives its verdict, and
legion audit gate never returns eligible for it.
Exit status of the ordinary audit and of report: 0 PASS, 1 BLOCK, 2 UNKNOWN; 5 a
run that does not hold together.

With --out and no --plan, the audit freezes one inventory generation, evaluates
the provider registry against it (--only/--skip resolve before the plan
freezes), signs plan.json with a per-run key held in host state, executes every
provider the Go build can run and writes plan.json, facts.json, execution.json,
report.json, report.sarif, inventory.json, the provider receipts and the signed
journal to RUN_DIR. A provider the Go build cannot run, and every reasoning lens,
stays an explicit coverage gap; none is reported as passed. RUN_DIR inside ROOT
must sit under ROOT/.audit/. --plan-only freezes and signs the plan only.
Run: legion audit verify RUN_DIR; legion report RUN_DIR/report.json --format md.
Exit status: with --out, 0 clean, 1 findings, 2 incomplete; with --plan, 1
incomplete or failed; 2 for a usage error.
`
