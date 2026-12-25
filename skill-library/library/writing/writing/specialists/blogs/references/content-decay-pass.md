# Content Decay Pass

Find posts that lost search traffic, decide why, and choose the cheapest action that recovers it. A drop is a prompt to investigate, never proof that the content aged.

## Inputs

- Two Search Console page exports of equal length (for example last 90 days against the 90 days before), same property, same search type, same country and device filters.
- For seasonal topics, a third export from the same window a year earlier.
- The blog inventory: URL, title, publish and modified dates, target query.
- Optional: the Google Search Status Dashboard entries that overlap the window.

If the user has no export, ask for one or ask to connect Search Console. Do not estimate traffic from memory.

## Steps

1. Normalize both exports. Use one scheme, one host form (www or bare), no tracking parameters, and no fragments. A URL that changed or redirected will otherwise look like a total loss in one export and a new page in the other.
2. Drop rows with a small baseline. A fall from 5 clicks to 3 is 40% and means nothing. Set a minimum prior-period click count with the user (default 50) and say it in the report.
3. Compute the click and impression change per page. Flag a decline of 20% or more as a screening threshold only: 20-39% warning, 40-59% high, 60%+ critical.
4. Treat a page missing from the current export as "needs validation", not "dropped". The API caps rows per day, so low-traffic pages can be absent without having lost rank. Inspect the URL before calling it a drop.
5. Rule out non-content causes before touching the post: seasonality (compare year over year), an overlapping ranking update, tracking or property change, URL or canonical change, deindexing or a noindex regression, a robots or server error, and lost internal links.
6. For each remaining page, read the query-level and position data and classify:
   - Clicks fell, impressions held: CTR or SERP change. Rewrite title and meta, check for a new SERP feature or an AI answer above the result.
   - Impressions and position both fell: the page lost ground to fresher or better pages. Refresh.
   - Demand for the query itself fell: nothing to fix. Note it and move on.
   - Two of your own pages swapped or split the query: run the cannibalisation pass.
   - Low prior demand and no business value: prune candidate.
7. Pick one action per page: refresh, retitle, consolidate, redirect, leave, or prune. Order by lost clicks times business value, not by percentage.
8. For a refresh, list what changed since publish (facts, prices, product behaviour, screenshots, dates, competing pages now ranking) and what the post must add. Route every changed factual claim through the fact-check pass. Update modified_time only for a material change; never bump a date on an untouched post.

## Output

A table: URL, previous and current clicks and impressions, change, position change, suspected cause with the evidence, chosen action, effort, priority. Below it: the filters and thresholds used, pages needing validation, and pages deliberately left alone with the reason.

## Needs the user's yes

A request that names the action is the yes. Otherwise ask once, for all of them together, before: publishing any refreshed post, any redirect or consolidation, deleting or noindexing a page, and changing a URL. Present these as one proposed list.
