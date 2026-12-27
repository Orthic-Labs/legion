# Evidence register

Freeze a JSON array of unique objects with id, platform, trigger, expected, broken and fixed fields. Use immutable revision identifiers. Version changes to this register separately. Keep a second array of observations keyed by id. State is direct, rollback, partial, blocked or open. Missing observations count as open.

For direct claims add check, failure, red, green and current. Each run records revision, result and evidence (a relative path to a nonempty sanitized log beside the observations). Red must fail with a reason equal to failure. Green and current must pass. Review logs for the same check and trigger, including the expected assertion on red. Never infer causality from exit codes alone.

Example register entry

    {"id":"R1","platform":"desktop","trigger":"busy optional key","expected":"primary remains active","broken":"abc1234","fixed":"def5678"}

In the Legion source checkout run the report helper with Node, passing tools/regression/report.mjs, register path, observations path, current revision & integer target percent. The helper reads evidence and never executes commands from the register. On other hosts use the same arithmetic manually. Count each direct case once. Round the required count up. A zero denominator is unmeasured. A pin only rejects a rollback. A successful launch does not prove paste or transcription.
