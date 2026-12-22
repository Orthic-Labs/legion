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
}

var (
	recordKeys       = map[string]bool{"schema_version": true, "source_id": true, "kind": true, "provider": true, "uri": true, "title": true, "retrieved_at": true, "content_digest": true, "byte_length": true, "text": true, "metadata": true, "source_type": true, "evidence_status": true}
	leadOnlyValues   = map[string]bool{"lead": true, "search-hit": true, "search-snippet": true, "ai-summary": true, "provider-answer": true, "notebooklm": true}
	authorityClasses = []string{"statute", "regulator", "court", "official-guideline", "vendor-official", "publisher-of-record"}
	fetchErrorRE     = regexp.MustCompile(`(?i)\b(403 forbidden|404 not found|access denied|just a moment|checking your browser|enable javascript and cookies|attention required|verify you are human|are you a robot|captcha|cf-chl|error 1020|too many requests)\b`)
	schemeRE         = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
	driveRE          = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
	pubmedRE         = regexp.MustCompile(`^/(\d+)/?$`)
	pmcRE            = regexp.MustCompile(`(?i)/articles/(PMC\d+)`)
	epmcRE           = regexp.MustCompile(`(?i)^/(?:article|abstract)/(MED|PMC)/([A-Za-z0-9]+)`)
	digitsRE         = regexp.MustCompile(`^\d+$`)
	pmcidRE          = regexp.MustCompile(`^PMC\d+$`)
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
	r.keys = append(r.keys, idKeys(meta)...)
	r.authority = strings.ToLower(metaStr(meta, "authority"))
	if r.authority != "" && !contains(authorityClasses, r.authority) {
		return nil, "invalid source record: metadata.authority " + r.authority + " is not a recognised authority class"
	}
	r.receipt = metaStr(meta, "request_receipt")
	r.locator = metaStr(meta, "locator")
	return r, ""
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
		domain = ""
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
		keys := append([]string{}, it.keys...)
		if it.domain != "" {
			keys = append(keys, "domain:"+it.domain)
		}
		for _, k := range keys {
			if j, ok := seen[k]; ok {
				join(i, j)
			} else {
				seen[k] = i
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

// requiredOrigins is 1 for quick assurance or a host-declared single controlling authority, else 2.
func requiredOrigins(o Options, route map[string]any, recs []*srcRec) (int, string) {
	if o.MinIndependent > 0 {
		return o.MinIndependent, "min-independent-providers"
	}
	if route["assurance"] == "quick" {
		return 1, "quick-assurance"
	}
	for _, r := range recs {
		if r.authority != "" && !r.self {
			return 1, "single-authority"
		}
	}
	return 2, "default"
}

// assessOrigins clusters the accepted records into origins before counting domains.
func assessOrigins(recs []*srcRec, allowSelf bool) (int, map[string]any, []string) {
	items := make([]originItem, len(recs))
	for i, r := range recs {
		items[i] = originItem{keys: r.keys, domain: r.domain, text: r.text}
		if r.self {
			items[i].keys = append(append([]string{}, r.keys...), "self:"+r.id)
		}
	}
	roots := clusterOrigins(items)
	names := map[int]string{}
	labels := make([]string, len(recs))
	members := map[string][]string{}
	var order []string
	counted := map[string]bool{}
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
			counted[name] = true
		}
		repKeys[name] = append(repKeys[name], items[i].keys...)
		if r.domain != "" {
			repKeys[name] = append(repKeys[name], "domain:"+r.domain)
		}
	}
	originKeys := []string{}
	clusters := []any{}
	for _, name := range order {
		clusters = append(clusters, map[string]any{"id": name, "source_ids": members[name], "counted": counted[name]})
		if counted[name] {
			originKeys = append(originKeys, representative(repKeys[name]))
		}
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
	ind := map[string]any{"basis": "origin-cluster-then-registrable-domain", "originKeys": originKeys, "sourceIdentityKeys": idList, "selfDeclaredKeys": selfKeys, "selfDeclared": len(selfKeys) > 0, "allowSelfDeclared": allowSelf, "clusters": clusters}
	return len(originKeys), ind, labels
}

// representative names a cluster by its strongest key: doi, pmid, pmcid, then domain, then self.
func representative(keys []string) string {
	sort.Strings(keys)
	for _, prefix := range []string{"doi:", "pmid:", "pmcid:", "domain:", "self:", "url:"} {
		for _, k := range keys {
			if strings.HasPrefix(k, prefix) {
				return k
			}
		}
	}
	return "unkeyed"
}
