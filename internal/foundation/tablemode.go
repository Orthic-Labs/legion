package foundation

import (
	"strings"
)

// cellReader is the c(name) accessor of a row.
type cellReader func(name string) string

func isPlaceholder(value string) bool {
	return containsString(placeholderValues, strings.ToLower(value))
}

// expectedCardKeys is expected_card_keys: the (scope, domain, atom, repo) and
// (scope, domain, atom, repo, platform) cards the canon requires.
func expectedCardKeys(canonRows []row, m *manifest, repository *string) (*tupleSet, *tupleSet) {
	header := headers["canon"]
	scopeAt := indexOfHeader(header, "Scope")
	domainAt := indexOfHeader(header, "Domain")
	atomAt := indexOfHeader(header, "Atom ID")
	base := newTupleSet()
	exact := newTupleSet()
	for _, r := range canonRows {
		scope, domain, atom := r.cells[scopeAt], r.cells[domainAt], r.cells[atomAt]
		candidates := append([]string{m.product}, m.scopeRepos[scope]...)
		if repository != nil {
			var kept []string
			for _, name := range candidates {
				if name == *repository {
					kept = append(kept, name)
				}
			}
			candidates = kept
		}
		for _, repo := range candidates {
			base.add(scope, domain, atom, repo)
			for _, platform := range m.repoTargets[repo][scope] {
				exact.add(scope, domain, atom, repo, platform)
			}
		}
	}
	return base, exact
}

// loadLedgerBehaviors is load_ledger_behaviors.
func loadLedgerBehaviors(is *issues, opts *options) *tupleSet {
	behaviors := newTupleSet()
	if opts.ledgers == nil {
		is.add("canon mode requires --ledgers")
		return behaviors
	}
	header := headers["repo-ledger"]
	repoAt := indexOfHeader(header, "Repository")
	behaviorAt := indexOfHeader(header, "Behavior ID")
	for _, ledger := range opts.ledgers {
		ledgerRows, err := readTableFile(ledger, header)
		if err != nil {
			is.add("invalid repo ledger: %s", err.Error())
			break
		}
		for _, r := range ledgerRows {
			repo, behavior := r.cells[repoAt], r.cells[behaviorAt]
			if behaviors.has(repo, behavior) {
				is.add("duplicate repo-ledger behavior: %s", pyTuple([]string{repo, behavior}))
			}
			behaviors.add(repo, behavior)
		}
	}
	return behaviors
}

func checkRepoLedgerRow(is *issues, line int, c cellReader, opts *options) {
	repo := c("Repository")
	if opts.repository == nil || *opts.repository != repo {
		shown := "None"
		if opts.repository != nil {
			shown = *opts.repository
		}
		is.add("line %d: ledger repository `%s` does not match `%s`", line, repo, shown)
	}
	behaviorID := c("Behavior ID")
	if !isStableID(behaviorID) {
		is.add("line %d: invalid behavior ID `%s`", line, behaviorID)
	}
	root, ok := manifestRoot(opts, repo)
	if !ok {
		is.add("line %d: repository `%s` missing from manifest roots", line, repo)
	} else {
		requireCitations(is, line, repo, root, c("Production evidence"), "production evidence")
		requireCitations(is, line, repo, root, c("Live consumer"), "live consumer")
	}
	for _, name := range []string{"Platform", "Observable behavior", "Boundary clues", "State / fallback / safeguards"} {
		if c(name) == "" {
			is.add("line %d: `%s` is empty", line, name)
		}
	}
	discovery := strings.ToLower(strings.Join([]string{c("Observable behavior"), c("Boundary clues"), c("State / fallback / safeguards")}, " "))
	if ledgerProse(discovery) {
		is.add("line %d: repo ledger contains ranking/comparison prose", line)
	}
}

func checkCanonRow(is *issues, line int, c cellReader, opts *options, ledgerBehaviors, usedBehaviors *tupleSet) {
	scope := c("Scope")
	if opts.manifest == nil {
		is.add("line %d: scope `%s` missing from manifest", line, scope)
	} else if _, ok := opts.manifest.scopeRepos[scope]; !ok {
		is.add("line %d: scope `%s` missing from manifest", line, scope)
	}
	atomID := c("Atom ID")
	if !isStableID(atomID) {
		is.add("line %d: invalid atom ID `%s`", line, atomID)
	}
	entries := provenanceEntries(c("Repository provenance"))
	for _, entry := range entries {
		if !strings.Contains(entry, ":") {
			is.add("line %d: repository provenance lacks `Repository:Behavior ID`", line)
			break
		}
	}
	for _, entry := range entries {
		repo, behaviorID := splitEntry(entry)
		usedBehaviors.add(repo, behaviorID)
		if _, ok := manifestRoot(opts, repo); !ok {
			is.add("line %d: provenance repository `%s` is unknown", line, repo)
		}
		if !isStableID(behaviorID) {
			is.add("line %d: invalid provenance behavior ID `%s`", line, behaviorID)
		}
		if ledgerBehaviors.len() > 0 && !ledgerBehaviors.has(repo, behaviorID) {
			is.add("line %d: provenance behavior not found in ledgers: %s", line, pyTuple([]string{repo, behaviorID}))
		}
	}
}

func checkCardRow(is *issues, line int, c cellReader, opts *options, product string, repository *string, actualBase, actualExact *tupleSet) {
	repo := c("Repository")
	scope := c("Scope")
	if repository != nil && repo != *repository {
		is.add("line %d: card repository `%s` does not match `%s`", line, repo, *repository)
	}
	statusRaw := c("Status")
	status := strings.ToUpper(statusRaw)
	actualBase.add(scope, c("Domain"), c("Atom ID"), repo)
	actualExact.add(scope, c("Domain"), c("Atom ID"), repo, c("Platform"))
	if !containsString(statusValues, status) {
		is.add("line %d: invalid mechanism status `%s`", line, statusRaw)
	}
	applicable := repo == product
	if !applicable && opts.manifest != nil {
		applicable = containsString(opts.manifest.scopeRepos[scope], repo)
	}
	if !applicable {
		is.add("line %d: `%s` is not applicable to scope `%s`", line, repo, scope)
	}
	root, ok := manifestRoot(opts, repo)
	switch {
	case !ok:
		is.add("line %d: repository `%s` missing from manifest roots", line, repo)
	case status == "OBSERVED":
		requireCitations(is, line, repo, root, c("Production evidence"), "production evidence")
		requireCitations(is, line, repo, root, c("Live consumer"), "live consumer")
		for _, name := range []string{"Mechanism", "State / fallback / safeguards", "Criteria assessment"} {
			value := c(name)
			if value == "" || isPlaceholder(value) {
				is.add("line %d: Observed card lacks `%s`", line, name)
			}
		}
	default:
		if c("Criteria assessment") == "" {
			is.add("line %d: non-Observed card lacks reason", line)
		}
		for _, name := range []string{"Production evidence", "Live consumer"} {
			for _, cited := range extractBackticked(c(name)) {
				validateCitation(is, line, repo, cited, root)
			}
		}
	}
	narrative := strings.ToLower(c("Mechanism") + " " + c("Criteria assessment"))
	if winnerProse(narrative) {
		is.add("line %d: mechanism card contains winner prose", line)
	}
}

func checkHandoffRow(is *issues, line int, c cellReader) {
	atomID := c("Atom ID")
	if !isStableID(atomID) {
		is.add("line %d: invalid stable atom ID `%s`", line, atomID)
	}
	stateAction := strings.ToLower(c("Required state / action"))
	for _, token := range []string{"implementation=", "verification=", "qualification=", "delivery=", "action="} {
		if !strings.Contains(stateAction, token) {
			is.add("line %d: required state/action lacks `%s`", line, token)
		}
	}
	promotion := strings.ToLower(c("Scope / promotion"))
	for _, token := range []string{"scope=", "promotion="} {
		if !strings.Contains(promotion, token) {
			is.add("line %d: scope/promotion lacks `%s`", line, token)
		}
	}
	if committedPromotion(promotion) && !strings.Contains(promotion, "authority=") {
		is.add("line %d: committed promotion lacks `authority=`", line)
	}
}

func checkFinalRow(is *issues, line int, c cellReader, opts *options, product string, actualFinalKeys *tupleSet) {
	actualFinalKeys.add(c("Scope"), c("Domain"), c("Atom ID"))
	baseline := strings.ToLower(c("Current product"))
	for _, token := range []string{"implementation=", "verification=", "qualification=", "delivery="} {
		if !strings.Contains(baseline, token) {
			is.add("line %d: current-product baseline lacks `%s`", line, token)
		}
	}
	pairs := evidencePairs(c("Source evidence"))
	evidenceRepos := map[string]bool{}
	for _, p := range pairs {
		evidenceRepos[p.repo] = true
	}
	if !evidenceRepos[product] {
		is.add("line %d: current-product evidence lacks `%s:` entry", line, product)
	}
	for _, p := range pairs {
		root, ok := manifestRoot(opts, p.repo)
		if !ok {
			is.add("line %d: evidence repository `%s` is unknown", line, p.repo)
		} else {
			validateCitation(is, line, p.repo, p.cited, root)
		}
	}
	gap := strings.ToUpper(c("Material gap"))
	if gap != "YES" && gap != "NO" && gap != "UNRESOLVED" {
		is.add("line %d: material gap must be YES, NO, or UNRESOLVED", line)
	}
	if gap == "YES" {
		best := strings.ToLower(c("Best observed"))
		if best == "" || containsString(placeholderValues, best) {
			is.add("line %d: material gap YES requires a proven winner", line)
		}
		donor := false
		for repo := range evidenceRepos {
			if repo != product {
				donor = true
				break
			}
		}
		if !donor {
			is.add("line %d: material gap YES lacks donor evidence", line)
		}
	}
}

func checkCardCoverage(is *issues, opts *options, actualBase, actualExact *tupleSet) {
	if opts.canon == nil {
		is.add("mechanism-cards mode requires --canon")
		return
	}
	if opts.manifest == nil {
		return
	}
	canonRows, err := readTableFile(*opts.canon, headers["canon"])
	if err != nil {
		is.add("invalid canon: %s", err.Error())
		return
	}
	expectedBase, expectedExact := expectedCardKeys(canonRows, opts.manifest, opts.repository)
	for _, item := range expectedBase.minus(actualBase) {
		is.add("missing mechanism card: %s", pyTuple(item))
	}
	for _, item := range expectedExact.minus(actualExact) {
		is.add("missing mechanism card: %s", pyTuple(item))
	}
	for _, item := range actualBase.minus(expectedBase) {
		is.add("unexpected mechanism card: %s", pyTuple(item))
	}
	configured := newTupleSet()
	for _, item := range expectedExact.sorted() {
		configured.add(item[:4]...)
	}
	for _, item := range actualExact.sorted() {
		if configured.has(item[:4]...) && !expectedExact.has(item...) {
			is.add("unexpected mechanism card: %s", pyTuple(item))
		}
	}
}

func checkFinalCoverage(is *issues, opts *options, actualFinalKeys *tupleSet) {
	if opts.canon == nil {
		is.add("final mode requires --canon")
		return
	}
	header := headers["canon"]
	canonRows, err := readTableFile(*opts.canon, header)
	if err != nil {
		is.add("invalid canon: %s", err.Error())
		return
	}
	scopeAt := indexOfHeader(header, "Scope")
	domainAt := indexOfHeader(header, "Domain")
	atomAt := indexOfHeader(header, "Atom ID")
	expected := newTupleSet()
	for _, r := range canonRows {
		expected.add(r.cells[scopeAt], r.cells[domainAt], r.cells[atomAt])
	}
	for _, item := range expected.minus(actualFinalKeys) {
		is.add("final report missing canon atom: %s", pyTuple(item))
	}
	for _, item := range actualFinalKeys.minus(expected) {
		is.add("final report contains unexpected atom: %s", pyTuple(item))
	}
}

// validateTableMode is validate_table_mode.
func validateTableMode(mode string, rows []row, header []string, opts *options) []string {
	is := &issues{}
	index := headerIndex(header)
	if (mode == "repo-ledger" || mode == "canon" || mode == "mechanism-cards" || mode == "final") && opts.manifest == nil {
		is.add("mode `%s` requires --manifest", mode)
	}
	if len(rows) == 0 {
		is.add("table has no data rows")
	}
	expectedRowsIssue(is, opts, len(rows))
	var repository *string
	if opts.repository != nil && *opts.repository != "" {
		repository = opts.repository
	}
	if mode == "repo-ledger" && repository == nil {
		is.add("repo-ledger mode requires --repository")
	}
	if repository != nil {
		if _, ok := manifestRoot(opts, *repository); !ok {
			is.add("repository `%s` missing from manifest roots", *repository)
		}
	}
	product := manifestProduct(opts)
	ledgerBehaviors := newTupleSet()
	usedBehaviors := newTupleSet()
	actualBase := newTupleSet()
	actualExact := newTupleSet()
	actualFinalKeys := newTupleSet()
	if mode == "canon" {
		ledgerBehaviors = loadLedgerBehaviors(is, opts)
	}

	seen := map[string]int{}
	for _, r := range rows {
		line, cells := r.line, r.cells
		c := func(name string) string { return pyStrip(cells[index[name]]) }

		joined := strings.ToLower(strings.Join(cells, " "))
		for _, phrase := range historicalBoilerplate {
			if strings.Contains(joined, phrase) {
				is.add("line %d: prohibited boilerplate `%s`", line, phrase)
			}
		}
		var key string
		switch mode {
		case "repo-ledger":
			key = tupleKey([]string{c("Repository"), c("Behavior ID")})
		case "mechanism-cards":
			key = tupleKey([]string{c("Scope"), c("Domain"), c("Atom ID"), c("Repository"), c("Platform")})
		default:
			key = tupleKey([]string{c("Scope"), c("Domain"), c("Atom ID")})
		}
		if first, ok := seen[key]; ok {
			is.add("line %d: duplicate row key; first at line %d", line, first)
		} else {
			seen[key] = line
		}

		switch mode {
		case "repo-ledger":
			checkRepoLedgerRow(is, line, c, opts)
		case "canon":
			checkCanonRow(is, line, c, opts, ledgerBehaviors, usedBehaviors)
		case "mechanism-cards":
			checkCardRow(is, line, c, opts, product, repository, actualBase, actualExact)
		case "handoff":
			checkHandoffRow(is, line, c)
		case "final":
			checkFinalRow(is, line, c, opts, product, actualFinalKeys)
		}
	}

	if mode == "mechanism-cards" {
		checkCardCoverage(is, opts, actualBase, actualExact)
	}
	if mode == "final" {
		checkFinalCoverage(is, opts, actualFinalKeys)
	}
	if mode == "canon" {
		for _, item := range ledgerBehaviors.minus(usedBehaviors) {
			is.add("repo-ledger behavior missing from canon provenance: %s", pyTuple(item))
		}
	}
	repeatErrors(is, rows, index, historicalRepeatColumns, opts.maxRepeat, true)
	return is.list
}
