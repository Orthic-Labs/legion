# Rubric pack: React (`**/*.tsx`, `**/*.jsx` in a package that depends on `react`)

Loaded by `correctness`, `security`, `performance`, and `a11y` when scoped files match. Load the
TypeScript pack as well for `.tsx`. Every finding still needs a real `file:line`; a pattern below is
a candidate until the surrounding code confirms it. Read the React major version, the framework
(Next, Remix, Vite, Tauri webview) and whether React Compiler is enabled before judging anything.

## Correctness
- A hook called conditionally, in a loop, after an early return, or from a function that is not a
  component or hook. If `eslint-plugin-react-hooks` is configured, cite it and report only what it
  cannot see.
- An effect, memo or callback whose dependency list omits a value it reads, so it runs with a stale
  value; or lists an object or function recreated every render, so it runs every render.
- An effect that starts a request, subscription, timer or listener with no cleanup, or whose async
  result is applied after the inputs changed or the component unmounted (out-of-order responses).
- State derived from props or other state and kept in `useState` plus an effect to sync it. The
  finding is the render where the two disagree.
- State mutated in place (`push`, `sort`, property assignment) and then set to the same reference.
- A list `key` that is an array index or a random value where items reorder, insert or carry local
  state or focus.
- A setter called from the render body, or an effect that sets state it also depends on with no
  terminating condition.
- Server and client output that can differ on first render (time, locale, random, `window` checks)
  in a server-rendered tree.
- A server component or server action boundary crossed by a non-serialisable value, or client-only
  code imported into a server module.

## Security
- `dangerouslySetInnerHTML`, a `ref` writing `innerHTML`, or a markdown or rich-text renderer fed
  content that is not sanitised at that point.
- `href`, `src` or a redirect target built from input with no scheme allow-list (`javascript:`,
  `data:`).
- A server action or route handler that trusts identifiers, roles or amounts sent by the client, or
  performs a state change with no authorisation check of its own. Hiding a control in the UI is not
  authorisation.
- Secrets or server-only configuration imported into a client component or exposed through a public
  environment prefix.
- Server-fetched data for one user cached under a key that omits the user or tenant.

## Performance
Report only with a named hot path or a measured cost; absence of memoisation is not a finding.
- A context value object created inline in a provider that wraps a large tree.
- Input-sized lists rendered in full with no windowing where the size is unbounded.
- Expensive derived work repeated in the render body of a component that re-renders on every
  keystroke or scroll.
- Request waterfalls: a child that fetches only after its parent's fetch resolves, where both are
  known up front.

## Accessibility
- Clickable `div` or `span` with no role, keyboard handler or focus; an icon-only control with no
  accessible name; a dialog or menu that does not move, trap and restore focus.
- An input with no programmatic label; an error conveyed by colour alone; a live update with no
  announcement where the user must know about it.

## Not findings
- Missing `React.memo`, `useMemo` or `useCallback` with no evidence of cost, or where React Compiler
  handles it.
- Effects that run twice in development Strict Mode by design.
- Component length or file count alone.
