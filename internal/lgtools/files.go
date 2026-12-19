package lgtools

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/repoctx"
)

const filesUsage = `legion files "retry backoff"                      shortlist by keyword hits (git grep), else all code files
legion files "retry backoff" --max 120 --lines 80 cap candidates and the excerpt per file
legion files "auth" --glob 'src/**'

Each record is JSONL: {"id": <path>, "text": <path + matching lines + head excerpt>}.
`

var termSplit = regexp.MustCompile(`[^\p{L}\p{N}_]+`)

// searchTerms is re.split(r"\W+", query) keeping terms longer than two characters.
func searchTerms(query string) []string {
	var out []string
	for _, t := range termSplit.Split(query, -1) {
		if repoctx.RuneLen(t) > 2 {
			out = append(out, t)
		}
	}
	return out
}

// RunFiles is bin/lg-files: a JSONL shortlist of code files for a query.
func RunFiles(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "--") {
		fmt.Fprint(stderr, filesUsage)
		return 2
	}
	query := args[0]
	limit, err := intFlag(args, "--max", 80)
	if err != nil {
		return fail(stderr, "lg-files", err.Error())
	}
	nlines, err := intFlag(args, "--lines", 60)
	if err != nil {
		return fail(stderr, "lg-files", err.Error())
	}
	glob, hasGlob, err := strFlag(args, "--glob")
	if err != nil {
		return fail(stderr, "lg-files", err.Error())
	}
	proj, err := repoctx.ProjectRoot()
	if err != nil {
		return fail(stderr, "lg-files", err.Error())
	}
	terms := searchTerms(query)
	var pathspec []string
	if hasGlob {
		pathspec = []string{glob}
	}

	hits := map[string]int{}
	var order []string
	for _, term := range terms {
		gitArgs := append([]string{"grep", "-I", "-i", "-c", "-e", term, "--"}, pathspec...)
		for _, line := range repoctx.SplitLines(repoctx.GitOutput(proj, gitArgs...)) {
			idx := strings.LastIndex(line, ":")
			if idx < 0 {
				continue
			}
			name, count := line[:idx], line[idx+1:]
			if name == "" || !repoctx.CodeExt.MatchString(name) {
				continue
			}
			n, _ := strconv.Atoi(count)
			if _, seen := hits[name]; !seen {
				order = append(order, name)
			}
			hits[name] += n + 100
		}
	}
	files := append([]string(nil), order...)
	sort.SliceStable(files, func(i, j int) bool { return hits[files[i]] > hits[files[j]] })
	if len(files) == 0 {
		lsArgs := append([]string{"ls-files"}, pathspec...)
		for _, f := range repoctx.SplitLines(repoctx.Git(proj, 5*time.Second, lsArgs...)) {
			if repoctx.CodeExt.MatchString(f) {
				files = append(files, f)
			}
		}
	}

	var rx *regexp.Regexp
	if len(terms) > 0 {
		quoted := make([]string, len(terms))
		for i, t := range terms {
			quoted[i] = regexp.QuoteMeta(t)
		}
		rx, _ = regexp.Compile("(?i)" + strings.Join(quoted, "|"))
	}
	for _, name := range clampSlice(files, limit) {
		data, err := os.ReadFile(filepath.Join(proj, name))
		if err != nil {
			continue
		}
		lines := strings.Split(repoctx.NormalizeText(string(data)), "\n")
		var matched []string
		for i, ln := range lines {
			if rx == nil || !rx.MatchString(ln) {
				continue
			}
			matched = append(matched, fmt.Sprintf("%d: %s", i+1, repoctx.RunePrefix(strings.TrimSpace(ln), 160)))
			if len(matched) == 12 {
				break
			}
		}
		body := strings.Join(clampSlice(lines, nlines), "\n")
		text := "path: " + name + "\n"
		if len(matched) > 0 {
			text += "matches:\n" + strings.Join(matched, "\n") + "\n"
		}
		text += "head:\n" + body
		fmt.Fprintln(stdout, repoctx.PyJSON(repoctx.Object{
			{Key: "id", Value: name},
			{Key: "text", Value: repoctx.RunePrefix(text, 3500)},
		}))
	}
	return 0
}
