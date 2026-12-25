# Cannibalisation Pass

Find several of your own pages competing for one query, pick the page that should own it, and decide whether to merge, redirect, differentiate, or leave them. Two pages on similar keywords are not a problem unless they serve the same intent and split the ranking.

## Inputs

- The blog inventory with URL, title, H1, meta description, H2s, and first paragraph per post.
- Best: a Search Console export with query and page dimensions, so you can see which URLs earn impressions for the same query. A query where two or more of your URLs appear is the real signal.
- Optional: live SERP checks for the contested queries, and a paid keyword API only if the user approves the call count and cost first.

## Steps

1. Extract each post's primary keyword and secondary terms from its title, H1, H2s, and opening. Keep intent modifiers (best, pricing, vs, review, how to, year) because they separate intents.
2. Cluster posts by exact match, same stem, one phrase contained in another, and shared intent. Label each post's intent (informational, commercial, comparison, troubleshooting, transactional) with a one-line reason.
3. Confirm with data where you have it: for each cluster, list the queries where more than one URL gets impressions, with clicks, position per URL, and whether the ranking URL flips over time. No query data means the finding is a hypothesis; say so.
4. Check the live SERP for the contested query through `seo` or `research`. If Google shows one intent, pages for another intent do not compete there.
5. Score each cluster: critical (same query, both in the top 20, same intent), high (same cluster, one outranks the other), medium (partial overlap), low (similar wording, different intent).
6. Choose the owner of the query: the page with the stronger ranking history, backlinks, depth, and fit to the intent, not simply the newest.
7. Choose one action per cluster:
   - Merge: same intent, similar depth. Fold the best material of the weaker page into the owner, then 301 the weaker URL to it. Carry over inbound internal links.
   - Differentiate: different intents under overlapping wording. Retarget the weaker page to its own long-tail query by changing title, H1, meta, and opening, and link the two pages to each other.
   - Canonical: only for a near-duplicate of the owner. Canonical is a hint for duplicates, not a fix for two different articles.
   - Noindex: only when the page should leave search but stay for users and has no unique demand. Do not stack it with a canonical.
   - No action: intents really differ. Record the reasoning and recheck next quarter.
8. Update internal links so anchors for the contested query point at the owner.

## Output

A cluster table: the pages, shared queries with per-URL impressions and position, intents, severity, owner, action, and the evidence behind it. Add the list of redirects, edits, and link changes the action implies, and what was a hypothesis versus confirmed by data.

## Needs the user's yes

A request that names the action is the yes. Otherwise ask once, for all of them together, before: any redirect, merge, canonical or noindex change, URL deletion, publishing the edited owner page, and any paid API spend. This pass only reports and proposes.
