package research

import (
	"testing"
)

func originKeys(v map[string]any) []any {
	keys, _ := dig(v, "independence", "originKeys").([]any)
	return keys
}

func TestSamePaperOnThreeSitesIsOneOrigin(t *testing.T) {
	dir := t.TempDir()
	doi := map[string]any{"metadata": map[string]any{"doi": "10.1000/Trial.2026.7", "pmid": "22222222", "pmcid": "PMC1111111"}}
	pubmed := recordFile(t, dir, "pubmed", "https://pubmed.ncbi.nlm.nih.gov/22222222/", textEPMC, doi)
	pmc := recordFile(t, dir, "pmc", "https://pmc.ncbi.nlm.nih.gov/articles/PMC1111111/", textPMC, doi)
	epmc := recordFile(t, dir, "epmc", "https://europepmc.org/article/MED/22222222", textNHS, doi)
	code, v := runCLI(t, "--query", "q", "--source-record", pubmed, "--source-record", pmc, "--source-record", epmc)
	if code != 2 || v["status"] != "unproven" || v["independentProviders"] != float64(1) || len(originKeys(v)) != 1 {
		t.Fatalf("PubMed, PMC and Europe PMC copies of one paper are one origin: exit %d %v", code, v)
	}
	if originKeys(v)[0] != "doi:10.1000/trial.2026.7" {
		t.Fatalf("origin should be named by the DOI: %v", originKeys(v))
	}
	if v["availableSourceRecords"] != float64(3) {
		t.Fatalf("all three records stay accepted evidence: %v", v["availableSourceRecords"])
	}
}

func TestSharedPMIDInTheURLsLinksPubMedAndEuropePMC(t *testing.T) {
	dir := t.TempDir()
	pubmed := recordFile(t, dir, "pubmed", "https://pubmed.ncbi.nlm.nih.gov/33333333/", textPMC, nil)
	epmc := recordFile(t, dir, "epmc", "https://europepmc.org/article/MED/33333333", textEPMC, nil)
	_, v := runCLI(t, "--query", "q", "--source-record", pubmed, "--source-record", epmc)
	if v["independentProviders"] != float64(1) {
		t.Fatalf("a PMID shared by the URLs links the copies: %v", v["independentProviders"])
	}
}

func TestTwoDistinctStudiesAreTwoOrigins(t *testing.T) {
	dir := t.TempDir()
	one := recordFile(t, dir, "one", "https://www.nejm.org/doi/full/10.1056/example1", textPMC, map[string]any{"metadata": map[string]any{"doi": "10.1056/example1"}})
	two := recordFile(t, dir, "two", "https://www.thelancet.com/journals/lancet/article/example2", textEPMC, map[string]any{"metadata": map[string]any{"doi": "10.1016/example2"}})
	code, v := runCLI(t, "--query", "q", "--source-record", one, "--source-record", two)
	if code != 0 || v["independentProviders"] != float64(2) || len(originKeys(v)) != 2 {
		t.Fatalf("two distinct studies are two origins: exit %d %v", code, v)
	}
}

func TestSyndicatedWireCopiesAreOneOrigin(t *testing.T) {
	dir := t.TempDir()
	wire := "The regulator announced on Tuesday that the new rule takes effect next year and applies to all lenders with more than fifty employees across the country."
	a := recordFile(t, dir, "a", "https://www.daily-news-one.com/business/rule", wire, nil)
	b := recordFile(t, dir, "b", "https://www.evening-paper-two.net/economy/rule", "BUSINESS DESK. "+wire+" Reporting by staff.", nil)
	code, v := runCLI(t, "--query", "q", "--source-record", a, "--source-record", b)
	if code != 2 || v["independentProviders"] != float64(1) {
		t.Fatalf("two syndicated copies of one release are one origin: exit %d %v", code, v)
	}
}

func TestSameRegistrableDomainIsOneOrigin(t *testing.T) {
	dir := t.TempDir()
	a := recordFile(t, dir, "a", "https://www.alpha.example.org/a", textNHS, nil)
	b := recordFile(t, dir, "b", "https://alpha.example.org:8443/b", textPMC, nil)
	_, v := runCLI(t, "--query", "q", "--source-record", a, "--source-record", b)
	if v["independentProviders"] != float64(1) {
		t.Fatalf("one registrable domain is one origin whatever the provider label: %v", v["independentProviders"])
	}
}

// gov.uk and nhs.uk are public suffixes, so with and without www they need the same reading.
func TestWWWIsNotASecondOriginOnAPublicSuffix(t *testing.T) {
	dir := t.TempDir()
	a := recordFile(t, dir, "a", "https://www.gov.uk/guidance/one", textNHS, nil)
	b := recordFile(t, dir, "b", "https://gov.uk/guidance/two", textPMC, nil)
	if _, v := runCLI(t, "--query", "q", "--source-record", a, "--source-record", b); v["independentProviders"] != float64(1) {
		t.Fatalf("one site with and without www is one origin: %v", v["independentProviders"])
	}
	c := recordFile(t, dir, "c", "https://www.leeds.gov.uk/one", textNHS, nil)
	d := recordFile(t, dir, "d", "https://www.york.gov.uk/two", textPMC, nil)
	if _, v := runCLI(t, "--query", "q", "--source-record", c, "--source-record", d); v["independentProviders"] != float64(2) {
		t.Fatalf("control: two councils under gov.uk are two origins: %v", v["independentProviders"])
	}
}

func TestProviderLabelDoesNotCreateIndependence(t *testing.T) {
	dir := t.TempDir()
	a := recordFile(t, dir, "a", "https://www.alpha.example.org/a", textNHS, map[string]any{"provider": "one"})
	b := recordFile(t, dir, "b", "https://alpha.example.org/b", textPMC, map[string]any{"provider": "two"})
	if _, v := runCLI(t, "--query", "q", "--source-record", a, "--source-record", b); v["independentProviders"] != float64(1) {
		t.Fatalf("different labels on one domain stay one origin: %v", v["independentProviders"])
	}
	c := recordFile(t, dir, "c", "https://www.beta.example.net/c", textEPMC, map[string]any{"provider": "one"})
	if _, v := runCLI(t, "--query", "q", "--source-record", a, "--source-record", c); v["independentProviders"] != float64(2) {
		t.Fatalf("positive control: one label on two domains is two origins: %v", v["independentProviders"])
	}
}

func TestEuropePMCDoesNotCollapseDifferentPapers(t *testing.T) {
	dir := t.TempDir()
	a := recordFile(t, dir, "a", "https://europepmc.org/article/MED/44444444", textPMC, nil)
	b := recordFile(t, dir, "b", "https://pubmed.ncbi.nlm.nih.gov/55555555/", textEPMC, nil)
	if keys, _ := uriKeysFor(t, "https://europepmc.org/article/MED/44444444"); !contains(keys, "pmid:44444444") {
		t.Fatalf("Europe PMC MED URL must yield a PMID key: %v", keys)
	}
	_, v := runCLI(t, "--query", "q", "--source-record", a, "--source-record", b)
	if v["independentProviders"] != float64(2) {
		t.Fatalf("different PMIDs are different papers: %v", v["independentProviders"])
	}
}

func TestTwoPapersOnOneIndexAreTwoOrigins(t *testing.T) {
	dir := t.TempDir()
	a := recordFile(t, dir, "a", "https://pubmed.ncbi.nlm.nih.gov/44444444/", textPMC, nil)
	b := recordFile(t, dir, "b", "https://pubmed.ncbi.nlm.nih.gov/55555555/", textEPMC, nil)
	code, v := runCLI(t, "--query", "q", "--source-record", a, "--source-record", b)
	if code != 0 || v["independentProviders"] != float64(2) {
		t.Fatalf("two papers on PubMed are two origins: exit %d %v", code, v["independentProviders"])
	}
	c := recordFile(t, dir, "c", "https://www.nih.gov/news/one", textNHS, nil)
	d := recordFile(t, dir, "d", "https://www.nih.gov/news/two", textPMC, nil)
	if _, v = runCLI(t, "--query", "q", "--source-record", c, "--source-record", d); v["independentProviders"] != float64(1) {
		t.Fatalf("control: two ordinary pages of one publisher stay one origin: %v", v["independentProviders"])
	}
}

func uriKeysFor(t *testing.T, raw string) ([]string, string) {
	t.Helper()
	u, self, why := classifyURI(raw)
	if u == nil || self || why != "" {
		t.Fatalf("classifyURI(%q) = %v %v %q", raw, u, self, why)
	}
	return uriKeys(u)
}

func TestLedgerClustersTheSamePaper(t *testing.T) {
	a := goodEvidence("a", textPMC)
	a["url"] = "https://pubmed.ncbi.nlm.nih.gov/66666666/"
	a["pmid"] = "66666666"
	b := goodEvidence("b", textEPMC)
	b["url"] = "https://europepmc.org/article/MED/66666666"
	c := goodEvidence("c", textNHS)
	c["url"] = "https://www.nhs.uk/conditions/other/"
	of, list, _ := ledgerClusters([]map[string]any{a, b, c})
	if of["a"] != of["b"] || of["a"] == of["c"] || len(list) != 2 {
		t.Fatalf("clusters = %v %v", of, list)
	}
}

func TestPapersOfOnePublisherStayApart(t *testing.T) {
	dir := t.TempDir()
	one := recordFile(t, dir, "one", "https://www.nejm.org/doi/full/10.1056/example1", textPMC, nil)
	two := recordFile(t, dir, "two", "https://www.nejm.org/doi/10.1056/example2", textEPMC, nil)
	if _, v := runCLI(t, "--query", "q", "--source-record", one, "--source-record", two); v["independentProviders"] != float64(2) {
		t.Fatalf("two papers of one journal are two studies: %v", v["independence"])
	}
	page := recordFile(t, dir, "page", "https://www.nejm.org/about", textNHS, nil)
	if _, v := runCLI(t, "--query", "q", "--source-record", one, "--source-record", page); v["independentProviders"] != float64(1) {
		t.Fatalf("a page that names no paper adds nothing beside one from its publisher: %v", v["independence"])
	}
	label := func(id, doi string) string {
		return recordFile(t, dir, id, "https://blog.example.org/"+id, map[string]string{"x": textPMC, "y": textEPMC}[id], map[string]any{"metadata": map[string]any{"doi": doi}})
	}
	if _, v := runCLI(t, "--query", "q", "--source-record", label("x", "10.1000/x"), "--source-record", label("y", "10.1000/y")); v["independentProviders"] != float64(1) {
		t.Fatalf("a DOI that only the caller supplied must not split one site: %v", v["independence"])
	}
}

func TestPapersWithoutASharedKindOfIdentifierAreNotConfirmedApart(t *testing.T) {
	dir := t.TempDir()
	pubmed := func(meta map[string]any) string {
		return recordFile(t, dir, "p", "https://pubmed.ncbi.nlm.nih.gov/77777777/", textPMC, meta)
	}
	journal := recordFile(t, dir, "j", "https://www.thelancet.com/doi/10.1016/example7", textEPMC, nil)
	code, v := runCLI(t, "--query", "q", "--source-record", pubmed(nil), "--source-record", journal)
	if unresolved, _ := dig(v, "independence", "unresolvedKeys").([]any); code != 2 || v["independentProviders"] != float64(1) || len(unresolved) != 1 {
		t.Fatalf("a PMID and a DOI may be one study: exit %d %v", code, v["independence"])
	}
	for doi, want := range map[string]float64{"10.1016/example7": 1, "10.1016/other8": 2} {
		_, v = runCLI(t, "--query", "q", "--source-record", pubmed(map[string]any{"metadata": map[string]any{"doi": doi}}), "--source-record", journal)
		if v["independentProviders"] != want {
			t.Errorf("with DOI %s the pair is resolved: got %v, want %v", doi, v["independentProviders"], want)
		}
	}
}
