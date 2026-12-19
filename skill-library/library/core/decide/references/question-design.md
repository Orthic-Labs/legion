# Question design for decision models (evidence-based)

Sources: TypeSafe Jev docs; "Decision Models as Policy Gates" (arXiv 2611.02155); "Fast Models, Slow Evidence" (arXiv 2610.02267); "JEV-as-a-Judge" (arXiv 2609.26550); jev CLI measurements (pedramamini gist).

1. **Explicit boundaries beat definitions.** For each class or rule give inclusions and exclusions with concrete examples. In the policy-gate study, adding examples and counterexamples raised recall 89% to 98% and cut unnecessary interruptions 31% to 5%.
2. **Key items, never index them.** `items.k137` referencing: 0/320 wrong. `items[i]` at 150 items per request: 86/320 wrong. `legion decide` keys items for you.
3. **Evidence, not conclusions.** A summary in the state biases the answer toward the summary.
4. **Small, distinct option sets** (at most 10 for open-weight models like Laya; they are order-sensitive). Hosted models handle large label sets better.
5. **Thresholds are workload-specific.** Default auto at 0.8 or above. For accept-or-escalate cascades, label about 100 items, sweep the threshold, and pick the most permissive one whose lower-bound accuracy loss stays within budget (JEV-as-a-Judge used 0.9: 68.5% accepted, the cascade matched the strong judge).
6. **Where they are strong**: tool and playbook selection, many-label intent, injection screening of tool output, evidence-grounded checks ("does the log show X"), relevance ranking, policy gates with explicit rules.
7. **Where they are weak, so do not use them**: zero-shot routing between LLMs (at chance; tends to answer "cheap"), skipping retrieval, PII screening, being the only safety gate, derived verdicts (code correctness, math, logic), reference-free prose quality.
8. **Measure per action, not per rule.** A few false alarms per rule add up across many rules.
9. **Cost reality.** A pre-screen saves latency more than money when the fallback is already a cheap model; count every component's cost.
