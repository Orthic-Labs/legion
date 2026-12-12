# Rubric pack: TypeScript (`**/*.ts`, `**/*.tsx`, `**/*.mts`, `**/*.cts`)

Loaded by `correctness`, `security`, `resilience`, and `performance` when scoped files match. Every
finding still needs a real `file:line`; a pattern below is a candidate until the surrounding code
confirms it. Read `tsconfig.json` and the lint config first: a rule they already enforce is cited,
not restated.

## Correctness
- A value that crosses a runtime boundary (HTTP body, `JSON.parse`, `localStorage`, environment,
  IPC, database row, message event) typed by assertion (`as T`, `<T>`, a generic on `fetch().json()`)
  with no runtime validation. The type is a claim; the finding is the path where the claim is false.
- `any`, `as any`, `as unknown as T`, `@ts-ignore`, `@ts-expect-error`, or a non-null `!` that hides
  a state the surrounding code can actually reach. Name the reachable state.
- A promise that is created and neither awaited, returned, nor given a rejection handler, where its
  failure matters (write, send, cleanup). `void promise` with no handler counts.
- `async` callbacks passed to `forEach`, `map` without `Promise.all`, array `filter`, or an event
  emitter that ignores the returned promise: ordering and errors are lost.
- `switch` or `if` chains over a union or enum with no exhaustiveness check (`never` assignment or a
  lint rule), where a new member would fall through silently.
- Indexing an array or record and using the result as defined when `noUncheckedIndexedAccess` is
  off and the index comes from input.
- `==` against `null`-adjacent values, truthiness tests on values where `0`, `""` or `NaN` are
  valid, and `||` used for defaults where `??` is meant.
- `Date` arithmetic across time zones or DST done on local time; money or identifiers held in
  `number` past 2^53 or in binary floating point.
- A module that mutates exported state at import time, or two modules that import each other and
  read a value before it is initialised.

## Security
- String-built SQL, shell commands, file paths, URLs, HTML or regular expressions from external
  input. For a regular expression also check catastrophic backtracking on attacker-sized input.
- `eval`, `new Function`, dynamic `import()` or `require()` of a path derived from input.
- Object merge or path-set (`Object.assign`, spread into a config, `lodash.set`-style helpers) on
  untrusted keys with no block on `__proto__`, `constructor` and `prototype`.
- A secret, token or whole config object reaching a log, an error message, a client bundle, or a
  serialised response. In a bundled app, check which environment prefix the bundler exposes.
- Server code that trusts a client-supplied identifier, role or price instead of deriving it from
  the session.
- A dependency imported in source that is absent from the manifest or lockfile, or present under a
  name that resolves to a different package than the code assumes.

## Resilience and performance
- `fetch` or a client call with no timeout or abort signal, and retries with no cap or backoff.
- Unbounded `Promise.all` over input-sized collections that open sockets, files or child processes.
- Listeners, intervals, timers or subscriptions registered with no matching removal on the teardown
  path.
- Whole-collection work repeated per item (`find` or `includes` inside a loop over the same
  input-sized data, repeated `JSON.parse` or deep clone of a large value on a hot path).
- A barrel import that pulls a large module graph into a hot startup or edge path, when the bundle
  or startup budget is a stated requirement.

## Not findings
- Rules already enforced by the repository's `tsconfig.json` strict flags or lint config: cite the
  config line.
- `any` or assertions inside test doubles and fixtures.
- A type-only style preference (`interface` against `type`, enum against union) with no behaviour
  attached.
