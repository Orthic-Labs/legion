package legioncli

// auditUsage is what `legion audit --help` prints. It lists only options the
// parsers in audit_run.go and audit_native.go accept.
const auditUsage = `Usage: legion audit [ROOT] --out RUN_DIR [--coverage auto|exhaustive|risk-sampled]
                    [--profile pre-pr|repository|release|standard]
                    [--only PROVIDER]... [--skip PROVIDER]... [--plan-only]
                    [--expected FILE] [--shellcheck PATH] [--timeout DURATION]
                    [--biome-asset PATH] [--oxlint-asset PATH]
       legion audit [ROOT] --plan FILE [--inventory FILE] [--out DIR]
                    [--expected FILE] [--shellcheck PATH] [--timeout DURATION]
       legion audit gate --run RUN_DIR [--profile pre-pr|repository|release]
       legion audit ingest --run RUN_DIR --provider ID --result FILE
       legion audit findings list|resolve|dismiss|reopen [ID] [--repo DIR]
       legion audit visual capture|fetch ...
       legion audit continue ...
       legion audit run-reasoning ...

With --out and no --plan, the audit freezes one inventory generation, evaluates
the provider registry against it (--only/--skip resolve before the plan
freezes), signs plan.json with a per-run key held in host state, executes every
provider the Go build can run and writes plan.json, facts.json, execution.json,
report.json, report.sarif, inventory.json, the provider receipts and the signed
journal to RUN_DIR. A provider the Go build cannot run, and every reasoning lens,
stays an explicit coverage gap; none is reported as passed. RUN_DIR inside ROOT
must sit under ROOT/.audit/. --plan-only freezes and signs the plan only.
Without --out the audit records the filesystem inventory and stops with status
incomplete and the coverage gap provider-plan-unavailable.
Run: legion verify RUN_DIR; legion report RUN_DIR/report.json --format md.
Exit status: with --out, 0 clean, 1 findings, 2 incomplete; with --plan or no
--out, 1 incomplete or failed; 2 for a usage error.
`
