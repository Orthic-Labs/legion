# Ordinary audit decisions

The [manual](manual.md) & [evidence contract](execution-contract.md) govern ordinary audits. These decisions supersede the July proof format.

| Concern | Current behavior |
|---|---|
| D1 · Reproduction | Keep the frozen inventory, source digests, commands, versions, exits & output paths. Verify the report against its inputs. A second run can test reproducibility. |
| D2 · Applicability | Required gaps prevent a whole-repository PASS. Mark NA only with evidence of an empty or inapplicable scope. |
| D3 · Missing checks | A review cannot certify a scanner that failed or never ran. A scanner cannot establish that a human assessment took place. |
| D4 · Private inputs | Use owner-only run storage. Keep original reports local. Never repeat secrets in summaries or transmit sensitive inputs to a reviewer. |
| D5 · Canonical result | Recompute `report.md` & `verdict.json` from recorded checks, assignments, reviews, decisions & challenges. Treat an ordinary result as unsigned. |
| D6 · Lenses | Keep `minimize` separate. Review architecture, decomposition & debt together. Follow the [routing guide](lens-routing.md) for other obligations. |
| D7 · Independent review | Have a fresh reviewer challenge each group. Require matching counterevidence to refute it. A review cannot grant release approval. |
| D8 · Triage | Group by file & cause. Keep the original members & every unresolved question. Ask for a separate repair scope before applying fixes. |
