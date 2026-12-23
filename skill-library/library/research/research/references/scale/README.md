# Scale

| Scale | External requests | Active workers | Use |
|---|---:|---:|---|
| `focused` | 12 | 0–1 | One bounded decision or issue. |
| `broad` | 30 | ≤4 | Multi-angle market, customer, or technical scan. |
| `dossier` | explicit | explicit | Opt-in long report with an operator-declared budget. |

The host spends the budget: it counts its own fetches and workers and stops at the ceiling, and a
model never widens its own budget. `legion research --step meter --meter-state <state.json>
--effect external_request|worker [--worker-event start|finish] [--units N]` computes the next usage
from the state file you give it and exits 2 when the ceiling would be breached. It persists nothing
(`persisted: false`), so the host stores the returned `usage` itself. A dossier needs both
ceilings declared by the operator before it starts.
