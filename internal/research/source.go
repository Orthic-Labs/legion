package research

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/publicsuffix"
)

type srcRec struct {
	id, path, uri, provider, title, text, retrieved, sha, authority, receipt, locator string
	size                                                                              int
	computed, self                                                                    bool
	keys                                                                              []string
	domain                                                                            string
	paper                                                                             bool
	controls                                                                          *controlledClaim
}

// controlledClaim is the one documentary statement a controlling source settles by itself.
type controlledClaim struct{ kind, text string }

var (
	recordKeys       = map[string]bool{"schema_version": true, "source_id": true, "kind": true, "provider": true, "uri": true, "title": true, "retrieved_at": true, "content_digest": true, "byte_length": true, "text": true, "metadata": true, "source_type": true, "evidence_status": true}
	leadOnlyValues   = map[string]bool{"lead": true, "search-hit": true, "search-snippet": true, "ai-summary": true, "provider-answer": true, "notebooklm": true}
	authorityClasses = []string{"statute", "regulator", "court", "official-guideline", "vendor-official", "publisher-of-record"}
	// authorityClaims lists what each class can settle alone. Everything else needs independent origins.
	authorityClaims = map[string][]string{
		"statute":            {"legal", "regulatory"},
		"regulator":          {"legal", "regulatory", "guideline"},
		"court":              {"legal", "case-law"},
		"official-guideline": {"guideline"},
		"vendor-official":    {"price", "feature"},
	}
	fetchErrorRE = regexp.MustCompile(`(?i)\b(403 forbidden|404 not found|access denied|just a moment|checking your browser|enable javascript and cookies|attention required|verify you are human|are you a robot|captcha|cf-chl|error 1020|too many requests)\b`)
	schemeRE     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
	driveRE      = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
	pubmedRE     = regexp.MustCompile(`^/(\d+)/?$`)
	pmcRE        = regexp.MustCompile(`(?i)/articles/(PMC\d+)`)
	epmcRE       = regexp.MustCompile(`(?i)^/(?:article|abstract)/(MED|PMC)/([A-Za-z0-9]+)`)
	digitsRE     = regexp.MustCompile(`^\d+$`)
	pmcidRE      = regexp.MustCompile(`^PMC\d+$`)
	doiInPathRE  = regexp.MustCompile(`10\.\d{4,9}/[^/]+`)
	doiPageRE    = regexp.MustCompile(`/(?:full|abstract|pdf|epdf|fulltext|html)$`)
)

func metaStr(meta map[string]any, k string) string {
	s, _ := meta[k].(string)
	return strings.TrimSpace(s)
}

func isoDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func isoTime(s string) bool {
	if isoDate(s) {
		return true
	}
	_, err := time.Parse(time.RFC3339, s)
	return err == nil
}

// parseRecord returns the accepted record, or the reason it was rejected.
func parseRecord(path string) (*srcRec, string) {
	b, err := read(path)
	if err != nil {
		return nil, "unreadable source record: " + err.Error()
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil || m == nil {
		return nil, "invalid source record: not a JSON object"
	}
	for _, k := range sortedKeys(m) {
		if !recordKeys[k] {
			return nil, "invalid source record: unknown key " + k
		}
	}
	if v, present := m["schema_version"]; present && v != float64(1) {
		return nil, "invalid source record: schema_version must be 1"
	}
	str := func(k string) string { s, _ := m[k].(string); return s }
	r := &srcRec{path: path, id: strings.TrimSpace(str("source_id")), uri: strings.TrimSpace(str("uri")), provider: strings.TrimSpace(str("provider")), title: str("title"), text: str("text"), retrieved: str("retrieved_at")}
	switch {
	case r.id == "":
		return nil, "invalid source record: source_id is required"
	case r.provider == "":
		return nil, "invalid source record: provider is required"
	case r.uri == "":
		return nil, "invalid source record: uri is required"
	case strings.TrimSpace(r.text) == "":
		return nil, "invalid source record: text is required and must not be empty"
	case !utf8.ValidString(r.text):
		return nil, "invalid source record: text must be UTF-8"
	case !isoTime(r.retrieved):
		return nil, "invalid source record: retrieved_at must be an ISO date or RFC 3339 time"
	}
	var meta map[string]any
	if v, present := m["metadata"]; present {
		var isMap bool
		if meta, isMap = v.(map[string]any); !isMap {
			return nil, "invalid source record: metadata must be an object"
		}
	}
	for _, v := range []string{r.provider, str("kind"), str("source_type"), str("evidence_status"), metaStr(meta, "source_type"), metaStr(meta, "evidence_status")} {
		if leadOnlyValues[strings.ToLower(strings.TrimSpace(v))] {
			return nil, "lead-only source record: " + strings.TrimSpace(v) + " is a lead, not opened evidence"
		}
	}
	sum := sha256.Sum256([]byte(r.text))
	r.sha = hex.EncodeToString(sum[:])
	r.size = len(r.text)
	digestVal, hasDigest := m["content_digest"]
	lenVal, hasLen := m["byte_length"]
	if hasDigest {
		s, isString := digestVal.(string)
		if !isString || !strings.HasPrefix(s, "sha256:") || strings.ToLower(strings.TrimPrefix(s, "sha256:")) != r.sha {
			return nil, "invalid source record: content_digest does not match text"
		}
	}
	if hasLen {
		if n, isNum := lenVal.(float64); !isNum || n != float64(r.size) {
			return nil, "invalid source record: byte_length does not match text"
		}
	}
	r.computed = !hasDigest && !hasLen
	if looksLikeFetchError(r.text) {
		return nil, "invalid source record: text looks like a fetch error or challenge page, not the opened source"
	}
	u, self, why := classifyURI(r.uri)
	if why != "" {
		return nil, "invalid source record: " + why
	}
	r.self = self
	if u != nil {
		r.keys, r.domain = uriKeys(u)
	}
	ids := idKeys(meta)
	r.paper = identifiedPaper(r.keys, ids, r.text)
	r.keys = append(r.keys, ids...)
	r.authority = strings.ToLower(metaStr(meta, "authority"))
	if r.authority != "" && !contains(authorityClasses, r.authority) {
		return nil, "invalid source record: metadata.authority " + r.authority + " is not a recognised authority class"
	}
	if v, present := meta["controls"]; present {
		if r.controls, why = readControls(v, r.authority, r.text); why != "" {
			return nil, "invalid source record: " + why
		}
	}
	r.receipt = metaStr(meta, "request_receipt")
	r.locator = metaStr(meta, "locator")
	return r, ""
}

// readControls accepts only a documentary claim the class can settle, quoted from the opened text.
func readControls(v any, authority, text string) (*controlledClaim, string) {
	m, _ := v.(map[string]any)
	c := &controlledClaim{kind: metaStr(m, "claim_type"), text: metaStr(m, "text")}
	switch {
	case authority == "":
		return nil, "metadata.controls needs metadata.authority"
	case !contains(authorityClaims[authority], c.kind):
		return nil, "a " + authority + " source cannot settle a claim of type " + strconv.Quote(c.kind) + " by itself"
	case c.text == "" || !strings.Contains(text, c.text):
		return nil, "metadata.controls.text must be quoted from the record's text"
	}
	return c, ""
}

func looksLikeFetchError(text string) bool {
	t := strings.TrimSpace(text)
	if len(t) > 1200 {
		t = t[:200]
	}
	return fetchErrorRE.MatchString(t)
}

// classifyURI accepts http(s) URLs with a host; a path or file URL is a local, self-declared source.
func classifyURI(raw string) (*url.URL, bool, string) {
	if driveRE.MatchString(raw) || !schemeRE.MatchString(raw) {
		return nil, true, ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, false, "uri is not valid"
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		if u.Hostname() == "" {
			return nil, false, "uri has no host"
		}
		return u, false, ""
	case "file":
		return nil, true, ""
	}
	return nil, false, "uri scheme " + u.Scheme + " is not allowed"
}

func canonQuery(u *url.URL) string {
	q := u.Query()
	names := make([]string, 0, len(q))
	for k := range q {
		names = append(names, k)
	}
	sort.Strings(names)
	var parts []string
	for _, k := range names {
		lk := strings.ToLower(k)
		if strings.HasPrefix(lk, "utm_") || lk == "fbclid" || lk == "gclid" || lk == "ref" {
			continue
		}
		vals := append([]string{}, q[k]...)
		sort.Strings(vals)
		for _, v := range vals {
			parts = append(parts, k+"="+v)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "?" + strings.Join(parts, "&")
}

func pmcid(id string) string {
	id = strings.ToUpper(strings.TrimSpace(id))
	if digitsRE.MatchString(id) {
		id = "PMC" + id
	}
	if pmcidRE.MatchString(id) {
		return "pmcid:" + id
	}
	return ""
}

func isPaperKey(k string) bool {
	return strings.HasPrefix(k, "doi:") || strings.HasPrefix(k, "pmid:") || strings.HasPrefix(k, "pmcid:")
}

// identifiedPaper is true when the page itself shows which paper it is: its URL names the identifier, or the
// opened text does. An identifier that only the caller supplied can join two records but never separate them.
func identifiedPaper(pageKeys, ids []string, text string) bool {
	for _, k := range pageKeys {
		if isPaperKey(k) {
			return true
		}
	}
	lower := strings.ToLower(text)
	for _, k := range ids {
		if _, id, _ := strings.Cut(k, ":"); !strings.HasPrefix(k, "pmid:") && strings.Contains(lower, strings.ToLower(id)) {
			return true
		}
	}
	return false
}

// pathDOI reads the DOI out of a publisher's page address. A path with more after the DOI is left alone,
// because a wrong reading would split one paper into two.
func pathDOI(path string) string {
	at := doiInPathRE.FindStringIndex(path)
	if at == nil {
		return ""
	}
	rest := strings.TrimSuffix(doiPageRE.ReplaceAllString(strings.TrimRight(path[at[0]:], "/"), ""), ".pdf")
	if d := normDOI(rest); strings.Count(d, "/") == 1 && validDOI(d) {
		return d
	}
	return ""
}

// uriKeys returns the identity keys of a page and its registrable domain (eTLD+1).
// A paper found through an index (doi.org, PubMed, PMC, Europe PMC) has no domain:
// the index did not publish it, so two papers on PubMed are two origins.
func uriKeys(u *url.URL) ([]string, string) {
	host := strings.ToLower(u.Hostname())
	bare := strings.TrimPrefix(host, "www.")
	domain := bare
	if d, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		domain = d
	}
	keys := []string{"url:" + bare + strings.TrimRight(u.Path, "/") + canonQuery(u)}
	pageKeys := len(keys)
	switch host {
	case "doi.org", "dx.doi.org":
		if d := normDOI(strings.TrimPrefix(u.Path, "/")); validDOI(d) {
			keys = append(keys, "doi:"+d)
		}
	case "pubmed.ncbi.nlm.nih.gov":
		if m := pubmedRE.FindStringSubmatch(u.Path); m != nil {
			keys = append(keys, "pmid:"+m[1])
		}
	case "pmc.ncbi.nlm.nih.gov", "www.ncbi.nlm.nih.gov":
		if m := pmcRE.FindStringSubmatch(u.Path); m != nil {
			keys = append(keys, pmcid(m[1]))
		}
	case "europepmc.org":
		if m := epmcRE.FindStringSubmatch(u.Path); m != nil {
			if strings.EqualFold(m[1], "MED") {
				keys = append(keys, "pmid:"+m[2])
			} else if k := pmcid(m[2]); k != "" {
				keys = append(keys, k)
			}
		}
	}
	if len(keys) > pageKeys {
		return keys, ""
	}
	if d := pathDOI(u.Path); d != "" {
		keys = append(keys, "doi:"+d)
	}
	return keys, domain
}

func idString(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return ""
}

// idKeys reads the optional doi, pmid and pmcid the host recorded for a source.
func idKeys(m map[string]any) []string {
	var out []string
	if d := normDOI(idString(m["doi"])); validDOI(d) {
		out = append(out, "doi:"+d)
	}
	if p := idString(m["pmid"]); digitsRE.MatchString(p) {
		out = append(out, "pmid:"+p)
	}
	if k := pmcid(idString(m["pmcid"])); k != "" {
		out = append(out, k)
	}
	return out
}

type originItem struct {
	keys   []string
	domain string
	text   string
	paper  bool
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}

func shingles(text string) map[string]bool {
	w := words(text)
	out := map[string]bool{}
	if len(w) == 0 {
		return out
	}
	if len(w) < 5 {
		out[strings.Join(w, " ")] = true
		return out
	}
	for i := 0; i+5 <= len(w); i++ {
		out[strings.Join(w[i:i+5], " ")] = true
	}
	return out
}

// nearDuplicate treats a copy, a syndicated wire story or an excerpt as the same text.
func nearDuplicate(a, b map[string]bool) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	shared := 0
	for k := range a {
		if b[k] {
			shared++
		}
	}
	small := len(a)
	if len(b) < small {
		small = len(b)
	}
	ratio := float64(shared) / float64(small)
	if small < 8 {
		ratio = float64(shared) / float64(len(a)+len(b)-shared)
	}
	return ratio >= 0.8
}

// clusterOrigins merges items that share an identity key, a registrable domain or a near-duplicate body.
// Two identified papers of one publisher stay apart; a page there that names no paper joins the first.
// The label of each item is the lowest index in its cluster.
func clusterOrigins(items []originItem) []int {
	parent := make([]int, len(items))
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	join := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra < rb {
			parent[rb] = ra
		} else if rb < ra {
			parent[ra] = rb
		}
	}
	seen := map[string]int{}
	for i, it := range items {
		for _, k := range it.keys {
			if j, ok := seen[k]; ok {
				join(i, j)
			} else {
				seen[k] = i
			}
		}
	}
	onDomain := map[string]int{}
	for _, papers := range []bool{true, false} {
		for i, it := range items {
			if it.domain == "" || it.paper != papers {
				continue
			}
			if j, ok := onDomain[it.domain]; !ok {
				onDomain[it.domain] = i
			} else if !papers {
				join(i, j)
			}
		}
	}
	sets := make([]map[string]bool, len(items))
	for i := range items {
		sets[i] = shingles(items[i].text)
	}
	for i := range items {
		for j := 0; j < i; j++ {
			if find(i) != find(j) && nearDuplicate(sets[i], sets[j]) {
				join(i, j)
			}
		}
	}
	out := make([]int, len(items))
	for i := range items {
		out[i] = find(i)
	}
	return out
}

// paperIDs are the kinds of identifier, in the order they name a paper.
var paperIDs = []string{"doi:", "pmid:", "pmcid:"}

// idKinds marks which kinds of paper identifier a cluster carries.
func idKinds(keys []string) (kinds [3]bool) {
	for i, prefix := range paperIDs {
		for _, k := range keys {
			kinds[i] = kinds[i] || strings.HasPrefix(k, prefix)
		}
	}
	return kinds
}

// confirmedOrigins drops the papers that cannot be told apart. A paper known by its DOI and one known by its
// PMID may be the same study, so only papers that carry the same kind of identifier count beside each other.
func confirmedOrigins(names []string, kinds map[string][3]bool) (confirmed, unresolved []string) {
	best, most := 0, 0
	for i := range paperIDs {
		n := 0
		for _, name := range names {
			if kinds[name][i] {
				n++
			}
		}
		if n > most {
			best, most = i, n
		}
	}
	for _, name := range names {
		if kinds[name] == [3]bool{} || kinds[name][best] {
			confirmed = append(confirmed, name)
		} else {
			unresolved = append(unresolved, name)
		}
	}
	return confirmed, unresolved
}

// requiredOrigins is 1 for quick assurance, or when every accepted record is a declared authority bound to the
// documentary claim it settles; else 2. One such record never lowers the floor for anything beside it.
func requiredOrigins(o Options, route map[string]any, recs []*srcRec) (int, string) {
	if o.MinIndependent > 0 {
		return o.MinIndependent, "min-independent-providers"
	}
	if route["assurance"] == "quick" {
		return 1, "quick-assurance"
	}
	for _, r := range recs {
		if r.controls == nil || r.self {
			return 2, "default"
		}
	}
	if len(recs) == 0 {
		return 2, "default"
	}
	return 1, "single-authority"
}

// assessOrigins clusters the accepted records into origins before counting domains.
func assessOrigins(recs []*srcRec, allowSelf bool) (int, map[string]any, []string) {
	items := make([]originItem, len(recs))
	for i, r := range recs {
		items[i] = originItem{keys: r.keys, domain: r.domain, text: r.text, paper: r.paper}
		if r.self {
			items[i].keys = append(append([]string{}, r.keys...), "self:"+r.id)
		}
	}
	roots := clusterOrigins(items)
	names := map[int]string{}
	labels := make([]string, len(recs))
	members := map[string][]string{}
	var order []string
	eligible := map[string]bool{}
	repKeys := map[string][]string{}
	for i, r := range recs {
		name, ok := names[roots[i]]
		if !ok {
			name = fmt.Sprintf("cluster-%d", len(names)+1)
			names[roots[i]] = name
			order = append(order, name)
		}
		labels[i] = name
		members[name] = append(members[name], r.id)
		if !r.self || allowSelf {
			eligible[name] = true
		}
		repKeys[name] = append(repKeys[name], items[i].keys...)
		if r.domain != "" {
			repKeys[name] = append(repKeys[name], "domain:"+r.domain)
		}
	}
	kinds := map[string][3]bool{}
	var candidates []string
	for _, name := range order {
		kinds[name] = idKinds(repKeys[name])
		if eligible[name] {
			candidates = append(candidates, name)
		}
	}
	confirmed, unresolved := confirmedOrigins(candidates, kinds)
	originKeys, unresolvedKeys := []string{}, []string{}
	clusters := []any{}
	for _, name := range order {
		counted := contains(confirmed, name)
		clusters = append(clusters, map[string]any{"id": name, "source_ids": members[name], "counted": counted})
		if counted {
			originKeys = append(originKeys, representative(repKeys[name]))
		}
	}
	for _, name := range unresolved {
		unresolvedKeys = append(unresolvedKeys, representative(repKeys[name]))
	}
	identity, selfKeys := map[string]bool{}, []string{}
	for _, r := range recs {
		for _, k := range r.keys {
			identity[k] = true
		}
		if r.self {
			selfKeys = append(selfKeys, "self:"+r.id)
		}
	}
	idList := make([]string, 0, len(identity))
	for k := range identity {
		idList = append(idList, k)
	}
	sort.Strings(idList)
	sort.Strings(selfKeys)
	sort.Strings(originKeys)
	sort.Strings(unresolvedKeys)
	ind := map[string]any{"basis": "origin-cluster-then-registrable-domain", "originKeys": originKeys, "unresolvedKeys": unresolvedKeys, "sourceIdentityKeys": idList, "selfDeclaredKeys": selfKeys, "selfDeclared": len(selfKeys) > 0, "allowSelfDeclared": allowSelf, "clusters": clusters}
	if len(unresolvedKeys) > 0 {
		ind["unresolvedNote"] = "these papers share no kind of identifier with the counted ones and may be the same study; add metadata.doi to each record"
	}
	return len(originKeys), ind, labels
}

// representative names a cluster by its strongest key: doi, pmid, pmcid, then domain, then self.
func representative(keys []string) string {
	sort.Strings(keys)
	for _, prefix := range append(append([]string{}, paperIDs...), "domain:", "self:", "url:") {
		for _, k := range keys {
			if strings.HasPrefix(k, prefix) {
				return k
			}
		}
	}
	return "unkeyed"
}
