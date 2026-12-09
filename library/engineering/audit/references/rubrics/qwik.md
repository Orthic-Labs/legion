# Rubric pack: Qwik and Qwik City (a package that depends on `@builder.io/qwik` or `@qwik.dev/core`)

Loaded by `correctness`, `security`, and `performance` when scoped files match. Load the TypeScript
pack as well. Every finding still needs a real `file:line`; a pattern below is a candidate until the
surrounding code confirms it. Qwik is resumable: code after a `$` boundary may run in a different
process and at a different time from the code around it, so most findings here are about what
crosses that boundary. Check the installed major version first, because package names and some APIs
differ between version 1 and version 2.

## Correctness
- A value captured by a `$()` closure (`component$`, `useTask$`, `onClick$`, `server$`, `routeAction$`)
  that cannot be serialised: a class instance with methods, a function that is not itself a QRL, a
  `Map` or `Set` on a version that does not support it, a DOM node, a stream, a closure over a
  module-level mutable. It fails at resume, not at build.
- State read by destructuring a store or props outside the tracked scope, so reactivity is lost and
  the view goes stale.
- `useTask$` that reads a signal without `track`, so it never reruns; or tracks one it also writes,
  with no terminating condition.
- `useVisibleTask$` used for work that belongs on the server or in `useTask$`. It forces eager
  JavaScript on the client; report it when the work does not need the browser.
- Code that touches `window`, `document` or `localStorage` in a component body or `useTask$` with no
  `isBrowser` guard, in a tree that renders on the server.
- A `routeLoader$` value used as if it reloads on client state changes, or a loader that depends on
  another loader's result with no explicit resolve.
- `useResource$` or an async task with no cleanup or abort, so a slower earlier response overwrites
  a later one.
- An event handler that needs synchronous `preventDefault` or `stopPropagation` done inside the lazy
  handler instead of with the `preventdefault:` and `stoppropagation:` attributes.

## Security
- `routeAction$`, `globalAction$` or `server$` with no input validation (`zod$`, `valibot$` or an
  equivalent check in the body), or validation that the body then bypasses by reading the raw form.
- A `server$` function, action or endpoint that has no authorisation check of its own. Every one is
  a public HTTP endpoint regardless of which component calls it.
- A secret or server-only value captured by a closure that is serialised into the HTML, or read
  from an environment variable with the public prefix. Read the rendered state, not only the source.
- Server-side data for one user placed in a loader response that is cached publicly (`cacheControl`
  with a shared lifetime) or keyed without the user.
- `dangerouslySetInnerHTML` fed content that is not sanitised at that point; redirects built from
  request input with no allow-list.
- Cookies set without `httpOnly`, `secure` and a `sameSite` choice where they carry a session.

## Performance
Report only with a named route or a measured cost.
- Large objects placed in a store or loader result and so serialised into every page that uses them.
- `useVisibleTask$` or `useOn('qvisible')` high in the tree, which pulls its whole closure graph to
  the client on load.
- A handler closure that captures a large component scope when it needs one value.
- Loaders that run in sequence where they are independent.

## Not findings
- Many small `$` chunks. That is the design.
- A missing `useVisibleTask$` cleanup where the task registers nothing.
- Patterns carried over from React review (memoisation, dependency arrays): they do not apply.
