package research

import (
	"fmt"
	"regexp"
	"strings"
)

// citecheck is lexical only: it labels a sentence span_matched or lexically_consistent when numbers,
// units and polarity agree with the cited passage, and suspicious or needs_review when they do not.
// A line it does not judge is listed in not_checked.
// Whether the passage supports the sentence is the host's semantic review; nothing here decides it.

var (
	citeRE      = regexp.MustCompile(`\[\+?([A-Za-z0-9_.:-]+)\]`)
	mdLinkRE    = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	headingRE   = regexp.MustCompile(`^\s{0,3}#{1,6}\s+(.*?)\s*#*\s*$`)
	sourcesRE   = regexp.MustCompile(`(?i)^(sources|references|bibliography)\b`)
	listMarkRE  = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+`)
	typeTagRE   = regexp.MustCompile(`^\[[A-Z][A-Z-]*\]\s+`)
	asOfRE      = regexp.MustCompile(`^_as of \d{4}-\d{2}-\d{2}_$`)
	tableRuleRE = regexp.MustCompile(`^\|?\s*:?-+:?\s*(?:\|\s*:?-+:?\s*)*\|?$`)
	statusTagRE = regexp.MustCompile(`\[(?:confidence|status): [a-z-]+\]`)
	tokenRE     = regexp.MustCompile(`\d+(?:[.,]\d+)*|[\p{L}µ]+|[<>≤≥%]`)
	abbrevs     = []string{"e.g", "i.e", "vs", "et al", "fig", "dr", "cf", "approx"}
	apostrophes = strings.NewReplacer("can't", "cannot", "won't", "will not", "n't", " not")
	stopwords   = map[string]bool{"the": true, "an": true, "of": true, "in": true, "on": true, "at": true, "by": true, "to": true, "and": true, "or": true, "for": true, "with": true, "was": true, "were": true, "is": true, "are": true, "be": true, "than": true, "that": true, "this": true, "as": true, "from": true, "it": true, "its": true, "vs": true, "versus": true, "a": true, "had": true, "has": true, "have": true, "did": true, "do": true, "does": true, "who": true, "which": true, "their": true}
	units       = map[string]string{"%": "%", "percent": "%", "mg": "mg", "mcg": "mcg", "µg": "mcg", "ug": "mcg", "g": "g", "kg": "kg", "ml": "ml", "l": "l", "mmol": "mmol", "mmhg": "mmhg", "iu": "iu", "cm": "cm", "mm": "mm", "m": "m", "km": "km", "day": "day", "days": "day", "week": "week", "weeks": "week", "month": "month", "months": "month", "year": "year", "years": "year", "hour": "hour", "hours": "hour", "minute": "minute", "minutes": "minute"}
	numLabels   = map[string]bool{"hr": true, "or": true, "rr": true, "ci": true, "p": true}
	negations   = map[string]bool{"not": true, "no": true, "never": true, "without": true, "cannot": true, "neither": true, "nor": true, "none": true, "failed": true, "fail": true, "fails": true, "unable": true}
	upStems     = []string{"increas", "higher", "rise", "rose", "rais", "elevat", "grew"}
	downStems   = []string{"decreas", "reduc", "lower", "declin", "fell", "drop"}
)

type numFeature struct {
	key, value, unit string
	context          []string
}

func tokens(text string) []string {
	return tokenRE.FindAllString(apostrophes.Replace(strings.ReplaceAll(strings.ToLower(text), "’", "'")), -1)
}

func isNumberToken(t string) bool { return t != "" && t[0] >= '0' && t[0] <= '9' }

func numberFeatures(text string) []numFeature {
	toks := tokens(text)
	var out []numFeature
	for i, t := range toks {
		if !isNumberToken(t) {
			continue
		}
		value := strings.ReplaceAll(t, ",", "")
		unit := ""
		end := i
		if i+1 < len(toks) {
			if u, ok := units[toks[i+1]]; ok {
				unit, end = u, i+1
			}
		}
		comparator, label := "", ""
		start := i - 1
		if start >= 0 && strings.Contains("<>≤≥", toks[start]) && len(toks[start]) <= 3 {
			comparator = toks[start]
			start--
		}
		if start >= 0 && numLabels[toks[start]] {
			label = toks[start]
			start--
		}
		var ctx []string
		for j := i - 6; j <= end+4; j++ {
			if j < 0 || j >= len(toks) || (j >= start+1 && j <= end) {
				continue
			}
			w := toks[j]
			if len(w) < 2 || isNumberToken(w) || stopwords[w] || units[w] != "" {
				continue
			}
			ctx = append(ctx, w)
		}
		out = append(out, numFeature{key: label + "|" + comparator + "|" + value + "|" + unit, value: value, unit: unit, context: ctx})
	}
	return out
}

func coverage(want, have []string) float64 {
	if len(want) == 0 {
		return 1
	}
	set := map[string]bool{}
	for _, w := range have {
		set[w] = true
	}
	hit := 0
	for _, w := range want {
		if set[w] {
			hit++
		}
	}
	return float64(hit) / float64(len(want))
}

func contentWords(text string) []string {
	var out []string
	for _, w := range tokens(text) {
		if len(w) >= 3 && !isNumberToken(w) && !stopwords[w] && units[w] == "" {
			out = append(out, w)
		}
	}
	return out
}

func hasStem(toks []string, stems []string) bool {
	for _, t := range toks {
		for _, s := range stems {
			if strings.HasPrefix(t, s) {
				return true
			}
		}
	}
	return false
}

func polarity(text string) (negated bool, direction int) {
	toks := tokens(text)
	for _, t := range toks {
		if negations[t] {
			negated = true
		}
	}
	up, down := hasStem(toks, upStems), hasStem(toks, downStems)
	switch {
	case up && !down:
		direction = 1
	case down && !up:
		direction = -1
	}
	return negated, direction
}

func endsWithAbbrev(s string) bool {
	l := strings.ToLower(strings.TrimSpace(s))
	for _, a := range abbrevs {
		if l == a || strings.HasSuffix(l, " "+a) || strings.HasSuffix(l, "("+a) {
			return true
		}
	}
	return false
}

func splitSentences(line string) []string {
	var out []string
	start := 0
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c != '.' && c != '!' && c != '?' {
			continue
		}
		j := i + 1
		for j < len(line) && (line[j] == '.' || line[j] == '!' || line[j] == '?') {
			j++
		}
		if j < len(line) && line[j] != ' ' && line[j] != '\t' {
			i = j - 1
			continue
		}
		if c == '.' && endsWithAbbrev(line[start:i]) {
			i = j - 1
			continue
		}
		out = append(out, strings.TrimSpace(line[start:j]))
		start = j
		i = j - 1
	}
	if rest := strings.TrimSpace(line[start:]); rest != "" {
		out = append(out, rest)
	}
	return out
}

// draftLine is one sentence or one table row of a draft.
type draftLine struct {
	text  string
	table bool
}

// draftSentences returns the sentences and table rows of the draft outside the Sources and References
// sections, and the lines that carry words but are not judged.
func draftSentences(draft string) (out []draftLine, skipped []string) {
	skip, fenced := false, false
	lines := strings.Split(draft, "\n")
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") {
			fenced = !fenced
			continue
		}
		if m := headingRE.FindStringSubmatch(line); m != nil && !fenced {
			skip = sourcesRE.MatchString(m[1])
			continue
		}
		if skip || trim == "" || asOfRE.MatchString(trim) {
			continue
		}
		if fenced || (strings.HasPrefix(trim, "_") && strings.HasSuffix(trim, "_")) {
			skipped = append(skipped, snippet(trim))
			continue
		}
		if strings.HasPrefix(trim, "|") {
			heading := i+1 < len(lines) && tableRuleRE.MatchString(strings.TrimSpace(lines[i+1]))
			if !heading && !tableRuleRE.MatchString(trim) {
				row := mdLinkRE.ReplaceAllString(strings.ReplaceAll(strings.Trim(trim, "|"), "|", " "), "$1")
				out = append(out, draftLine{strings.TrimSpace(statusTagRE.ReplaceAllString(row, "")), true})
			}
			continue
		}
		line = listMarkRE.ReplaceAllString(line, "")
		line = typeTagRE.ReplaceAllString(strings.TrimSpace(line), "")
		line = statusTagRE.ReplaceAllString(line, "")
		line = mdLinkRE.ReplaceAllString(line, "$1")
		for _, s := range splitSentences(line) {
			if len(out) > 0 && !out[len(out)-1].table && len(words(citeRE.ReplaceAllString(s, ""))) == 0 {
				out[len(out)-1].text += " " + s
				continue
			}
			out = append(out, draftLine{s, false})
		}
	}
	return out, skipped
}

func sentencesOf(source string) []string {
	var out []string
	for _, line := range strings.Split(source, "\n") {
		out = append(out, splitSentences(line)...)
	}
	return out
}

// bestSentence picks the sentence that shares the most content words with the claim.
func bestSentence(sentences, claim []string) string {
	want := map[string]bool{}
	for _, w := range claim {
		want[w] = true
	}
	best, bestScore := "", -1
	for _, s := range sentences {
		score := 0
		for _, w := range contentWords(s) {
			if want[w] {
				score++
			}
		}
		if score > bestScore {
			best, bestScore = s, score
		}
	}
	return best
}

// around widens a quoted span to the sentences it touches.
func around(sentences []string, span string) string {
	var hit []string
	for _, s := range sentences {
		if strings.Contains(s, span) || strings.Contains(span, s) {
			hit = append(hit, s)
		}
	}
	if len(hit) == 0 {
		return span
	}
	return strings.Join(hit, " ")
}

// passage is the part of one source that a sentence is compared with: the span its evidence row names, or else
// the closest sentence.
type passage struct {
	id, text  string
	sentences []string
	named     bool
}

func passageFor(id string, row map[string]any, claim []string) (p passage, missing []string) {
	source := sourceText(row)
	p = passage{id: id, sentences: sentencesOf(source)}
	spans := stringRefs(row["supporting_span"])
	if one, _ := row["supporting_span"].(string); one != "" {
		spans = []string{one}
	}
	var found []string
	for _, span := range spans {
		if span != "" && strings.Contains(source, span) {
			found = append(found, around(p.sentences, span))
		} else {
			missing = append(missing, "supporting_span of "+id+" is not in the source text")
		}
	}
	p.named = len(found) > 0
	if p.named {
		p.text = bestSentence(found, claim)
	} else {
		p.text = bestSentence(p.sentences, claim)
	}
	return p, missing
}

type numberFit int

const (
	numberAbsent numberFit = iota
	numberOther
	numberAlone
	numberMatches
)

// numberIn says how a number of the claim appears in a text: with the same unit and words around it, with the
// same unit only, with another unit, or not at all.
func numberIn(f numFeature, text string) numberFit {
	fit := numberAbsent
	for _, h := range numberFeatures(text) {
		switch {
		case h.key == f.key && coverage(f.context, h.context) == 1:
			return numberMatches
		case h.key == f.key:
			fit = numberAlone
		case h.value == f.value && fit == numberAbsent:
			fit = numberOther
		}
	}
	return fit
}

// checkNumber compares one number with the cited passages. The same number elsewhere in a source helps only
// when a whole sentence there says the same thing and no span was named.
func checkNumber(f numFeature, passages []passage) (suspicious, review string) {
	best, elsewhere := numberAbsent, false
	for _, p := range passages {
		best = max(best, numberIn(f, p.text))
		for _, s := range p.sentences {
			fit := numberIn(f, s)
			if fit == numberMatches && !p.named && len(f.context) > 0 {
				best = numberMatches
			}
			elsewhere = elsewhere || fit != numberAbsent
		}
	}
	number := "number " + f.value
	switch {
	case best == numberMatches:
		return "", ""
	case best == numberAlone:
		return "", number + f.unit + " appears in the cited passage with different surrounding words"
	case best == numberOther:
		return number + " appears in the cited passage with a different unit, label or comparator", ""
	case elsewhere:
		return "", number + " appears elsewhere in the source, not in the cited passage"
	}
	return number + " does not appear in the source", ""
}

// lexicalCheck compares one cited sentence with the passages it cites.
func lexicalCheck(line draftLine, ids []string, byID map[string]map[string]any) (string, []string) {
	var suspicious, review []string
	plain := line.text
	claimWords := contentWords(plain)
	var passages []passage
	var sources []string
	named := true
	for _, id := range ids {
		if sourceText(byID[id]) == "" {
			review = append(review, "cited source "+id+" has no passage text")
			continue
		}
		p, missing := passageFor(id, byID[id], claimWords)
		suspicious = append(suspicious, missing...)
		passages, sources = append(passages, p), append(sources, p.sentences...)
		named = named && p.named
	}
	if len(passages) > 0 {
		for _, f := range numberFeatures(plain) {
			bad, doubt := checkNumber(f, passages)
			if bad != "" && line.table && strings.Contains(bad, "different unit") {
				bad, doubt = "", bad+"; a table may keep the unit in its heading"
			}
			if bad != "" {
				suspicious = append(suspicious, bad)
			}
			if doubt != "" {
				review = append(review, doubt)
			}
		}
		if cov := coverage(claimWords, contentWords(strings.Join(sources, " "))); len(claimWords) > 0 && cov < 0.5 {
			review = append(review, fmt.Sprintf("only %.0f%% of the sentence's content words appear in the source", cov*100))
		}
		claimNeg, claimDir := polarity(plain)
		var against []string
		for _, p := range passages {
			neg, dir := polarity(p.text)
			if claimNeg != neg {
				against = append(against, "negation differs from the cited passage of "+p.id)
			} else if claimDir != 0 && dir != 0 && claimDir != dir {
				against = append(against, "direction of change differs from the cited passage of "+p.id)
			}
		}
		if len(against) == len(passages) {
			suspicious = append(suspicious, against...)
		} else {
			review = append(review, against...)
		}
	}
	switch {
	case len(suspicious) > 0:
		return "suspicious", append(suspicious, review...)
	case len(review) > 0:
		return "needs_review", review
	case named && len(passages) > 0:
		return "span_matched", nil
	}
	return "lexically_consistent", nil
}

func snippet(s string) string {
	r := []rune(s)
	if len(r) > 160 {
		return string(r[:160]) + "..."
	}
	return s
}

func citecheck(draft string, evidence []map[string]any) map[string]any {
	byID := map[string]map[string]any{}
	for _, r := range evidence {
		if id, _ := r["id"].(string); id != "" {
			byID[id] = r
		}
	}
	unbound, suspicious, review, matched, consistent := []string{}, []string{}, []string{}, []string{}, []string{}
	dangling := []string{}
	findings := []any{}
	checked := 0
	lines, notChecked := draftSentences(draft)
	notChecked = append([]string{}, notChecked...)
	for _, line := range lines {
		var ids []string
		seen := map[string]bool{}
		for _, m := range citeRE.FindAllStringSubmatch(line.text, -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				ids = append(ids, m[1])
			}
		}
		plain := strings.TrimSpace(citeRE.ReplaceAllString(line.text, ""))
		factual := len(words(plain)) >= 4 || len(numberFeatures(plain)) > 0
		var unknown []string
		for _, id := range ids {
			if byID[id] == nil {
				unknown = append(unknown, id)
			}
		}
		label, reasons := "", []string(nil)
		switch {
		case len(unknown) > 0:
			label = "dangling"
			reasons = []string{"unknown citation id: " + strings.Join(unknown, ", ")}
			dangling = append(dangling, unknown...)
		case len(words(plain)) == 0:
			continue
		case len(ids) == 0 && factual:
			label = "unbound"
			reasons = []string{"factual sentence without a [+id] citation"}
			unbound = append(unbound, snippet(plain))
		case len(ids) == 0:
			notChecked = append(notChecked, snippet(plain))
			continue
		default:
			label, reasons = lexicalCheck(draftLine{plain, line.table}, ids, byID)
			switch label {
			case "suspicious":
				suspicious = append(suspicious, snippet(plain))
			case "needs_review":
				review = append(review, snippet(plain))
			case "span_matched":
				matched = append(matched, snippet(plain))
			default:
				consistent = append(consistent, snippet(plain))
			}
		}
		checked++
		findings = append(findings, map[string]any{"sentence": snippet(plain), "label": label, "ids": ids, "reasons": reasons})
	}
	ok := len(unbound)+len(dangling)+len(suspicious)+len(review) == 0
	return map[string]any{"ok": ok, "sentences_checked": checked, "unbound": unbound, "dangling": dangling, "unknown": dangling, "suspicious": suspicious, "needs_review": review, "span_matched": matched, "lexically_consistent": consistent, "not_checked": notChecked, "findings": findings, "semantic_review": "not performed; labels are lexical and a host review decides support"}
}
