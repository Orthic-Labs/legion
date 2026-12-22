package research

import (
	"fmt"
	"regexp"
	"strings"
)

// citecheck is lexical only: it labels a sentence span_matched or lexically_consistent when numbers,
// units and polarity agree with the cited passage, and suspicious or needs_review when they do not.
// Whether the passage supports the sentence is the host's semantic review; nothing here decides it.

var (
	citeRE      = regexp.MustCompile(`\[\+?([A-Za-z0-9_.:-]+)\]`)
	mdLinkRE    = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	headingRE   = regexp.MustCompile(`^\s{0,3}#{1,6}\s+(.*?)\s*#*\s*$`)
	sourcesRE   = regexp.MustCompile(`(?i)^(sources|references|bibliography)\b`)
	listMarkRE  = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+`)
	typeTagRE   = regexp.MustCompile(`^\[[A-Z][A-Z-]*\]\s+`)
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

// draftSentences returns the sentences of the draft outside the Sources and References sections.
func draftSentences(draft string) []string {
	var out []string
	skip, fenced := false, false
	for _, line := range strings.Split(draft, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") {
			fenced = !fenced
			continue
		}
		if fenced || trim == "" || strings.HasPrefix(trim, "|") || (strings.HasPrefix(trim, "_") && strings.HasSuffix(trim, "_")) {
			continue
		}
		if m := headingRE.FindStringSubmatch(line); m != nil {
			skip = sourcesRE.MatchString(m[1])
			continue
		}
		if skip {
			continue
		}
		line = listMarkRE.ReplaceAllString(line, "")
		line = typeTagRE.ReplaceAllString(strings.TrimSpace(line), "")
		line = statusTagRE.ReplaceAllString(line, "")
		line = mdLinkRE.ReplaceAllString(line, "$1")
		for _, s := range splitSentences(line) {
			if len(out) > 0 && len(words(citeRE.ReplaceAllString(s, ""))) == 0 {
				out[len(out)-1] += " " + s
				continue
			}
			out = append(out, s)
		}
	}
	return out
}

// bestSentence picks the source sentence that shares the most content words with the claim.
func bestSentence(source string, claim []string) string {
	want := map[string]bool{}
	for _, w := range claim {
		want[w] = true
	}
	best, bestScore := "", -1
	for _, line := range strings.Split(source, "\n") {
		for _, s := range splitSentences(line) {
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
	}
	return best
}

// lexicalCheck compares one cited sentence with the text of the sources it cites.
func lexicalCheck(plain string, ids []string, byID map[string]map[string]any) (string, []string) {
	var suspicious, review []string
	spanMatched := false
	var texts []string
	for _, id := range ids {
		text := sourceText(byID[id])
		if text == "" {
			review = append(review, "cited source "+id+" has no passage text")
			continue
		}
		texts = append(texts, text)
		if span, _ := byID[id]["supporting_span"].(string); span != "" {
			if strings.Contains(text, span) {
				spanMatched = true
			} else {
				suspicious = append(suspicious, "supporting_span of "+id+" is not in the source text")
			}
		}
	}
	if len(texts) > 0 {
		source := strings.Join(texts, "\n")
		have := numberFeatures(source)
		for _, f := range numberFeatures(plain) {
			var same []numFeature
			sameValue := false
			for _, h := range have {
				if h.key == f.key {
					same = append(same, h)
				}
				if h.value == f.value {
					sameValue = true
				}
			}
			switch {
			case len(same) > 0:
				near := false
				for _, h := range same {
					if coverage(f.context, h.context) == 1 {
						near = true
					}
				}
				if !near {
					review = append(review, "number "+f.value+f.unit+" appears in the source with different surrounding words")
				}
			case sameValue:
				suspicious = append(suspicious, "number "+f.value+" appears in the source with a different unit, label or comparator")
			default:
				suspicious = append(suspicious, "number "+f.value+" does not appear in the source")
			}
		}
		claimWords := contentWords(plain)
		if cov := coverage(claimWords, contentWords(source)); len(claimWords) > 0 && cov < 0.5 {
			review = append(review, fmt.Sprintf("only %.0f%% of the sentence's content words appear in the source", cov*100))
		}
		claimNeg, claimDir := polarity(plain)
		srcNeg, srcDir := polarity(bestSentence(source, claimWords))
		if claimNeg != srcNeg {
			suspicious = append(suspicious, "negation differs from the closest source sentence")
		}
		if claimDir != 0 && srcDir != 0 && claimDir != srcDir {
			suspicious = append(suspicious, "direction of change differs from the closest source sentence")
		}
	}
	switch {
	case len(suspicious) > 0:
		return "suspicious", append(suspicious, review...)
	case len(review) > 0:
		return "needs_review", review
	case spanMatched:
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
	for _, s := range draftSentences(draft) {
		var ids []string
		seen := map[string]bool{}
		for _, m := range citeRE.FindAllStringSubmatch(s, -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				ids = append(ids, m[1])
			}
		}
		plain := strings.TrimSpace(citeRE.ReplaceAllString(s, ""))
		factual := len(words(plain)) >= 4
		var unknown []string
		for _, id := range ids {
			if byID[id] == nil {
				unknown = append(unknown, id)
			}
		}
		label, reasons := "cited", []string(nil)
		switch {
		case len(unknown) > 0:
			label = "dangling"
			reasons = []string{"unknown citation id: " + strings.Join(unknown, ", ")}
			dangling = append(dangling, unknown...)
		case len(ids) == 0 && factual:
			label = "unbound"
			reasons = []string{"factual sentence without a [+id] citation"}
			unbound = append(unbound, snippet(plain))
		case len(ids) == 0:
			continue
		case factual:
			label, reasons = lexicalCheck(plain, ids, byID)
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
	return map[string]any{"ok": ok, "sentences_checked": checked, "unbound": unbound, "dangling": dangling, "unknown": dangling, "suspicious": suspicious, "needs_review": review, "span_matched": matched, "lexically_consistent": consistent, "findings": findings, "semantic_review": "not performed; labels are lexical and a host review decides support"}
}
