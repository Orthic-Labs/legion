# Rendered evidence

## Freeze the matrix

List every expected route, state, viewport, platform, theme & locale before inspecting captures. Include loading, empty, failure, focus, selected, disabled, overflowing text, dialog & success states where relevant. Keep unavailable states in the matrix. Include both supported platforms for a parity claim. See [platform fidelity](platform-fidelity.md).

Record the app version, build identity, rendering environment, test data, expected behavior, capture source & baseline approval separately. Use reproducible test data. Keep private images in a restricted local directory outside the source tree. Follow [the capture protocol](visual-qa-capture.md). Never approve or replace an expected image during an audit.

## Pair images

Place the matrix & its PNG files together. Use relative paths inside that folder. A single case can look like this.

```json
{
  "expected": {
    "cases": [
      {"route": "/", "state": "loaded", "viewport": "800x600", "platform": "chrome"}
    ]
  },
  "captures": [
    {
      "id": "home",
      "route": "/",
      "state": "loaded",
      "viewport": "800x600",
      "platform": "chrome",
      "path": "home-current.png",
      "baseline": "home-approved.png"
    }
  ]
}
```

Include 1 to 256 distinct expected cases. Use a unique ID & current capture per observed case. Match all declared dimensions, including `theme` & `locale` when used. Omit absent captures or baselines while retaining their expected cases. No absolute paths, traversal, symlinks or reused current images. A current capture cannot serve as a baseline. Use an independently approved image with equivalent dimensions, rendering conditions & state.

By default every changed RGBA pixel counts. Preserve any approved `diff` policy with its evidence. It can specify `channelThreshold`, `maxChangedRatio` & pixel `masks`. A per-capture policy replaces the global one. Never widen tolerance after seeing the result. Inspect meaningful regions even if a mask excludes them.

## Reconcile

```sh
legion audit <root> --visual-spec <matrix.json>
legion audit report <run>
legion audit verify <run>
```

Legion copies eligible inputs into the run, normalizes the specification & binds evidence in `outputs.json`. Inspect `checks/visual-spec.json`, the actual PNGs & `checks/legacy.visual.core.json`. Invalid or duplicate cases may stop intake. Missing, unreadable or blank evidence leaves a gap. Correct a malformed matrix in a new run. Preserve earlier evidence.

Report expected, captured, comparable, changed & missing cases. For each difference give the case ID, observed state, baseline, dimensions, changed pixel count, ratio, affected region & user consequence when established. Link evidence. A completed comparison can report differences. A difference alone does not decide product intent.

Keep inaccessible states, unavailable baselines, unsupported interaction & untested platforms explicit. A visual match cannot establish keyboard behavior, semantics, contrast compliance or functional success. Report any separate accessibility evidence with its scope. Return the evidence to the invoking QA or existing read-only Audit. Never use a visual-only result as a whole-repository verdict or launch another journey from Audit.
