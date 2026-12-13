package lgtools

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Orthic-Labs/legion/internal/repoctx"
)

type hotspotRow struct {
	score float64
	n     int
	loc   int
	name  string
}

type filePair struct {
	x, y string
}

// lineCount counts lines the way iterating a Python text-mode file does.
func lineCount(data []byte) int {
	norm := repoctx.NormalizeText(string(data))
	n := strings.Count(norm, "\n")
	if norm != "" && !strings.HasSuffix(norm, "\n") {
		n++
	}
	return n
}

// samePackage reports whether two directories share their first two path
// segments (dirname(x).split("/")[:2]).
func samePackage(a, b string) bool {
	pa, pb := strings.Split(a, "/"), strings.Split(b, "/")
	if len(pa) > 2 {
		pa = pa[:2]
	}
	if len(pb) > 2 {
		pb = pb[:2]
	}
	if len(pa) != len(pb) {
		return false
	}
	for i := range pa {
		if pa[i] != pb[i] {
			return false
		}
	}
	return true
}

// RunHotspots is bin/lg-hotspots: churn-weighted files and cross-module
// co-change pairs over the recent git history.
func RunHotspots(args []string, stdout, stderr io.Writer) int {
	days, err := intFlag(args, "--days", 90)
	if err != nil {
		return fail(stderr, "lg-hotspots", err.Error())
	}
	top, err := intFlag(args, "--top", 15)
	if err != nil {
		return fail(stderr, "lg-hotspots", err.Error())
	}
	proj, err := repoctx.ProjectRoot()
	if err != nil {
		return fail(stderr, "lg-hotspots", err.Error())
	}
	logText := repoctx.GitOutput(proj, "log", "--since="+strconv.Itoa(days)+".days", "--name-only", "--format=@@%h")

	var commits [][]string
	var cur []string
	for _, line := range repoctx.SplitLines(logText) {
		switch {
		case strings.HasPrefix(line, "@@"):
			if len(cur) > 0 {
				commits = append(commits, cur)
			}
			cur = nil
		case strings.TrimSpace(line) != "" && repoctx.CodeExt.MatchString(line) &&
			!strings.HasSuffix(line, ".json") && !strings.HasSuffix(line, ".lock") &&
			!strings.HasSuffix(line, ".yaml") && !strings.HasSuffix(line, ".yml"):
			cur = append(cur, strings.TrimSpace(line))
		}
	}
	if len(cur) > 0 {
		commits = append(commits, cur)
	}

	churn := map[string]int{}
	for _, c := range commits {
		seen := map[string]bool{}
		for _, f := range c {
			if !seen[f] {
				seen[f] = true
				churn[f]++
			}
		}
	}
	var rows []hotspotRow
	for name, n := range churn {
		data, err := os.ReadFile(filepath.Join(proj, name))
		if err != nil {
			continue
		}
		loc := lineCount(data)
		rows = append(rows, hotspotRow{
			score: float64(n) * math.Log2(float64(maxInt(loc, 2))),
			n:     n,
			loc:   loc,
			name:  name,
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if a.n != b.n {
			return a.n > b.n
		}
		if a.loc != b.loc {
			return a.loc > b.loc
		}
		return a.name > b.name
	})

	fmt.Fprintf(stdout, "hotspots (last %dd, %d commits): score commits lines file\n", days, len(commits))
	for i, r := range rows {
		if i >= maxInt(top, 0) {
			break
		}
		fmt.Fprintf(stdout, "%7.1f\t%d\t%d\t%s\n", r.score, r.n, r.loc, r.name)
	}

	counts := map[filePair]int{}
	var order []filePair
	for _, c := range commits {
		seen := map[string]bool{}
		var files []string
		for _, f := range c {
			if !seen[f] {
				seen[f] = true
				files = append(files, f)
			}
		}
		sort.Strings(files)
		if len(files) > 12 {
			continue
		}
		for i := 0; i < len(files); i++ {
			for j := i + 1; j < len(files); j++ {
				x, y := files[i], files[j]
				if samePackage(repoctx.Dirname(x), repoctx.Dirname(y)) {
					continue
				}
				p := filePair{x, y}
				if _, ok := counts[p]; !ok {
					order = append(order, p)
				}
				counts[p]++
			}
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return counts[order[i]] > counts[order[j]] })
	if len(order) > 8 {
		order = order[:8]
	}
	var coupled []filePair
	for _, p := range order {
		if counts[p] >= 3 {
			coupled = append(coupled, p)
		}
	}
	if len(coupled) > 0 {
		fmt.Fprintln(stdout, "\ncross-module co-change (hidden coupling?):")
		for _, p := range coupled {
			fmt.Fprintf(stdout, "%d×\t%s  <->  %s\n", counts[p], p.x, p.y)
		}
	}
	return 0
}
