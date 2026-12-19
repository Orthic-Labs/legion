package council

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Building a practitioner brain. The public sources of one person are fetched
// into a build folder that never ships (corpus/ and sources.json); the brain
// written from them ships only after every quote in it is found, word for word,
// in the source it cites. This is the Go successor of the fetch, check_quotes
// and add_seat scripts of nateherkai/roast-room's newroaster skill.

// brainFiles are the eight files of a brain, in the order of the brain spec.
var brainFiles = []string{"_hot.md", "frameworks.md", "principles.md", "positions.md", "voice.md", "stories.md", "books.md", "sources.md"}

type brainSource struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
	Date  string `json:"date"`
	Words int    `json:"words"`
	File  string `json:"file"`
}

func readSources(build string) ([]brainSource, error) {
	data, err := os.ReadFile(filepath.Join(build, "sources.json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []brainSource
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("sources.json: %s", err)
	}
	return out, nil
}

func writeSources(build string, sources []brainSource) error {
	data, _ := json.MarshalIndent(sources, "", "  ")
	return os.WriteFile(filepath.Join(build, "sources.json"), append(data, '\n'), 0o644)
}

var (
	htmlDropRE  = regexp.MustCompile(`(?is)<(script|style|noscript|svg|nav|header|footer|form|aside|iframe)\b.*?</(script|style|noscript|svg|nav|header|footer|form|aside|iframe)\s*>|<!--.*?-->`)
	htmlBlockRE = regexp.MustCompile(`(?i)</?(p|div|br|li|ul|ol|h[1-6]|tr|blockquote|pre|section|article|table|hr)\b[^>]*>`)
	htmlTagRE   = regexp.MustCompile(`(?s)<[^>]*>`)
	htmlTitleRE = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	htmlDateRE  = regexp.MustCompile(`(?i)(?:article:published_time|datePublished|<time[^>]*datetime)["'=:\s]+(?:content=)?["']?(\d{4}-\d{2}-\d{2})`)
	slugNoiseRE = regexp.MustCompile(`[^a-z0-9]+`)
	blankRunRE  = regexp.MustCompile(`\n{3,}`)
)

// htmlText is a page as plain text with its title and, when the page states
// one, its publication date.
func htmlText(page string) (title, date, text string) {
	if m := htmlTitleRE.FindStringSubmatch(page); m != nil {
		title = strings.Join(strings.Fields(html.UnescapeString(htmlTagRE.ReplaceAllString(m[1], " "))), " ")
	}
	if m := htmlDateRE.FindStringSubmatch(page); m != nil {
		date = m[1]
	}
	body := htmlDropRE.ReplaceAllString(page, " ")
	body = htmlBlockRE.ReplaceAllString(body, "\n")
	body = html.UnescapeString(htmlTagRE.ReplaceAllString(body, " "))
	var lines []string
	for _, line := range strings.Split(body, "\n") {
		lines = append(lines, strings.Join(strings.Fields(line), " "))
	}
	return title, date, strings.TrimSpace(blankRunRE.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}

func slugify(text string) string {
	s := strings.Trim(slugNoiseRE.ReplaceAllString(strings.ToLower(text), "-"), "-")
	if len(s) > 60 {
		s = strings.Trim(s[:60], "-")
	}
	if s == "" {
		return "source"
	}
	return s
}

// addSource stores one source text in the build folder and returns its id.
func addSource(build string, sources *[]brainSource, title, url, date, text string) (brainSource, error) {
	// The next id follows the highest one in use, so removing a source never
	// hands its id to another.
	n := 0
	for _, s := range *sources {
		var used int
		if _, err := fmt.Sscanf(s.ID, "S%d", &used); err == nil && used > n {
			n = used
		}
	}
	n++
	id := fmt.Sprintf("S%03d", n)
	file := filepath.Join("corpus", fmt.Sprintf("%03d-%s.md", n, slugify(title)))
	if err := os.MkdirAll(filepath.Join(build, "corpus"), 0o755); err != nil {
		return brainSource{}, err
	}
	if err := os.WriteFile(filepath.Join(build, file), []byte(text+"\n"), 0o644); err != nil {
		return brainSource{}, err
	}
	s := brainSource{id, title, url, date, len(strings.Fields(text)), filepath.ToSlash(file)}
	*sources = append(*sources, s)
	return s, writeSources(build, *sources)
}

func (d *Deps) cmdBrainFetch(args []string) int {
	usage := "usage: legion council brain-fetch <build dir> <url>... | <build dir> --add <file> --title <title> [--url <url>] [--date <YYYY-MM-DD>]\n" +
		"Fetch public web pages into a brain build folder as plain text, or add a local text file (a transcript, notes, your own posts).\n" +
		"Each source gets an id in sources.json. A URL already fetched is skipped. The build folder never ships."
	if len(args) < 2 || hasHelp(args) {
		fmt.Fprintln(d.Stdout, usage)
		if hasHelp(args) {
			return 0
		}
		return 2
	}
	build := args[0]
	sources, err := readSources(build)
	if err != nil {
		return d.usageError(err.Error())
	}
	if args[1] == "--add" {
		values, code, done := d.parseFlags("legion council brain-fetch", usage, []flagSpec{{name: "add", required: true}, {name: "title", required: true}, {name: "url"}, {name: "date"}}, args[1:])
		if done {
			return code
		}
		text, rerr := readText(values["add"])
		if rerr != nil {
			return d.usageError(pyError(rerr, values["add"]))
		}
		s, aerr := addSource(build, &sources, values["title"], values["url"], values["date"], strings.TrimSpace(text))
		if aerr != nil {
			return d.usageError(aerr.Error())
		}
		fmt.Fprintf(d.Stdout, "%s  %d words  %s\n", s.ID, s.Words, s.Title)
		return 0
	}
	failed := 0
	for _, url := range args[1:] {
		known := false
		for _, s := range sources {
			known = known || s.URL == url
		}
		if known {
			fmt.Fprintf(d.Stdout, "skip  already fetched  %s\n", url)
			continue
		}
		req, rerr := http.NewRequest(http.MethodGet, url, nil)
		if rerr != nil {
			fmt.Fprintf(d.Stdout, "FAIL  %s  %s\n", url, rerr)
			failed++
			continue
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; legion council brain-fetch)")
		resp, herr := d.http().Do(req)
		if herr != nil {
			fmt.Fprintf(d.Stdout, "FAIL  %s  %s\n", url, herr)
			failed++
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		title, date, text := htmlText(string(body))
		if resp.StatusCode != http.StatusOK || len(strings.Fields(text)) < 150 {
			fmt.Fprintf(d.Stdout, "FAIL  %s  HTTP %d, %d words of text (a page needs 150)\n", url, resp.StatusCode, len(strings.Fields(text)))
			failed++
			continue
		}
		if title == "" {
			title = url
		}
		s, aerr := addSource(build, &sources, title, url, date, text)
		if aerr != nil {
			return d.usageError(aerr.Error())
		}
		fmt.Fprintf(d.Stdout, "%s  %d words  %s\n", s.ID, s.Words, s.Title)
	}
	if failed > 0 {
		return 1
	}
	return 0
}

// sourcesMarkdown is the sources.md of a brain: counts, then one row per source.
func sourcesMarkdown(name string, sources []brainSource) string {
	words := 0
	for _, s := range sources {
		words += s.Words
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Sources: %s\n\n%d public sources, %d words. Every quote in this brain cites one of these ids.\n\n| id | title | url | date | words |\n|---|---|---|---|---|\n", name, len(sources), words)
	for _, s := range sources {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %d |\n", s.ID, strings.ReplaceAll(s.Title, "|", "/"), s.URL, s.Date, s.Words)
	}
	return b.String()
}

var (
	citedQuoteRE = regexp.MustCompile(`["“]([^"“”\n]{8,600})["”][^\n"“]{0,12}?[(\[]((?:S\d{3}(?:,\s*)?)+)`)
	sourceIDRE   = regexp.MustCompile(`S\d{3}`)
	stampRE      = regexp.MustCompile(`\[\d\d:\d\d(:\d\d)?\]`)
	contractRE   = regexp.MustCompile(`'\s+(t|s|re|ll|ve|d|m)\b`)
)

func normSource(s string) string {
	s = strings.NewReplacer("‘", "'", "’", "'", "`", "'", "“", `"`, "”", `"`).Replace(strings.ToLower(s))
	s = contractRE.ReplaceAllString(stampRE.ReplaceAllString(s, " "), "'$1")
	return strings.Join(strings.Fields(quoteNoiseRE.ReplaceAllString(s, " ")), " ")
}

// brainQuoteDefect is one quote that is not verbatim in the source it cites.
type brainQuoteDefect struct {
	Quote, Cited, FoundIn string
}

// CheckBrainQuotes finds every quote that carries source ids, like "..." (S014)
// or "..." (S014, S020), and is not word for word in the corpus of one of
// them. A quote with "..." is checked piece by piece. FoundIn names the
// source that does hold a quote cited to the wrong id.
func CheckBrainQuotes(text string, corpus map[string]string) (checked int, defects []brainQuoteDefect) {
	ids := make([]string, 0, len(corpus))
	for id := range corpus {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	holds := func(id, quote string) bool {
		for _, piece := range strings.Split(strings.ReplaceAll(quote, "…", "..."), "...") {
			if p := normSource(piece); p != "" && !strings.Contains(corpus[id], p) {
				return false
			}
		}
		return true
	}
	for _, m := range citedQuoteRE.FindAllStringSubmatch(text, -1) {
		checked++
		cited := sourceIDRE.FindAllString(m[2], -1)
		ok := false
		for _, id := range cited {
			ok = ok || (corpus[id] != "" && holds(id, m[1]))
		}
		if ok {
			continue
		}
		defect := brainQuoteDefect{Quote: m[1], Cited: strings.Join(cited, ", ")}
		for _, id := range ids {
			if holds(id, m[1]) {
				defect.FoundIn = id
				break
			}
		}
		defects = append(defects, defect)
	}
	return checked, defects
}

func (d *Deps) cmdBrainCheck(args []string) int {
	usage := "usage: legion council brain-check <build dir> <brain dir or file>...\n" +
		"Check a brain before it ships: the eight files exist, the hot sheet says where the lens misfires, and every quote with a\n" +
		"source id is word for word in that source (exit 0 ready, 1 defects, 2 usage/IO)."
	if len(args) < 2 || hasHelp(args) {
		fmt.Fprintln(d.Stdout, usage)
		if hasHelp(args) {
			return 0
		}
		return 2
	}
	sources, err := readSources(args[0])
	if err != nil || len(sources) == 0 {
		return d.usageError("no sources.json with sources in " + args[0])
	}
	corpus := map[string]string{}
	for _, s := range sources {
		text, rerr := readText(filepath.Join(args[0], filepath.FromSlash(s.File)))
		if rerr != nil {
			return d.usageError(pyError(rerr, s.File))
		}
		corpus[s.ID] = normSource(text)
	}
	var files, defects []string
	for _, target := range args[1:] {
		info, serr := os.Stat(target)
		if serr != nil {
			return d.usageError(pyError(serr, target))
		}
		if !info.IsDir() {
			files = append(files, target)
			continue
		}
		for _, name := range brainFiles {
			path := filepath.Join(target, name)
			if _, merr := os.Stat(path); merr != nil {
				defects = append(defects, fmt.Sprintf("%s: missing", path))
				continue
			}
			files = append(files, path)
		}
		if hot, herr := readText(filepath.Join(target, "_hot.md")); herr == nil && !strings.Contains(strings.ToLower(hot), "misfires") {
			defects = append(defects, filepath.Join(target, "_hot.md")+": has no section on where this lens misfires")
		}
	}
	total := 0
	for _, path := range files {
		text, rerr := readText(path)
		if rerr != nil {
			return d.usageError(pyError(rerr, path))
		}
		checked, bad := CheckBrainQuotes(text, corpus)
		total += checked
		for _, b := range bad {
			where := "found in no source; cut it or write it as paraphrase without quotation marks"
			if b.FoundIn != "" {
				where = "it is in " + b.FoundIn + "; fix the id"
			}
			defects = append(defects, fmt.Sprintf("%s: \"%s\" (%s): %s", path, b.Quote, b.Cited, where))
		}
	}
	if len(defects) > 0 {
		d.printDefects("brain", defects)
		return 1
	}
	fmt.Fprintf(d.Stdout, "PASS: %d quote(s) are verbatim in the sources they cite\n", total)
	return 0
}

func (d *Deps) cmdBrainSources(args []string) int {
	if len(args) != 2 {
		return d.usageError("usage: legion council brain-sources <build dir> <full name>")
	}
	sources, err := readSources(args[0])
	if err != nil || len(sources) == 0 {
		return d.usageError("no sources.json with sources in " + args[0])
	}
	_, _ = io.WriteString(d.Stdout, sourcesMarkdown(args[1], sources))
	return 0
}

// cmdBrainAdd seats a finished brain kept in the user's brains folder; built-in brains are never written.
func (d *Deps) cmdBrainAdd(args []string) int {
	specs := []flagSpec{
		{name: "slug", required: true}, {name: "name", required: true}, {name: "pillar", required: true},
		{name: "question", required: true}, {name: "dimension", required: true}, {name: "board"}, {name: "stance", choices: seatOrder},
	}
	usage := "usage: legion council brain-add --slug SLUG --name NAME --pillar PILLAR --question QUESTION --dimension DIMENSION [--board BOARD --stance STANCE]"
	values, code, done := d.parseFlags("legion council brain-add", usage, specs, args)
	if done {
		return code
	}
	slug := values["slug"]
	if !brainSlugRE.MatchString(slug) {
		return d.usageError("--slug must be lowercase letters, digits and hyphens, like first-last")
	}
	builtin, err := d.builtinRoster()
	if err != nil {
		return d.usageError(err.Error())
	}
	if _, taken := findBrain(builtin, slug); taken {
		return d.usageError(slug + " is a built-in practitioner and built-in brains are never changed; choose another --slug for your own brain")
	}
	userDir, err := d.userBrainsDir()
	if err != nil {
		return d.usageError(err.Error())
	}
	if userDir == "" {
		return d.usageError("no home directory to keep your brains in")
	}
	for _, name := range brainFiles {
		if _, err := os.Stat(filepath.Join(userDir, slug, name)); err != nil {
			return d.usageError(fmt.Sprintf("%s is missing; a brain has all eight files, kept in %s", filepath.Join(userDir, slug, name), filepath.Join(userDir, slug)))
		}
	}
	_, hasBoard := values["board"]
	if _, hasStance := values["stance"]; hasBoard != hasStance {
		return d.usageError("--board and --stance go together")
	}
	rosterPath := filepath.Join(userDir, "roster.json")
	roster := map[string]any{}
	if fileExists(rosterPath) {
		data, rerr := os.ReadFile(rosterPath)
		if rerr == nil {
			rerr = json.Unmarshal(data, &roster)
		}
		if rerr != nil || roster == nil {
			return d.usageError(rosterPath + ": not a roster of seats")
		}
	}
	seats, _ := roster["seats"].([]any)
	entry := map[string]any{"slug": slug, "name": values["name"], "pillar": values["pillar"], "question": values["question"], "dimension": values["dimension"]}
	replaced := false
	for i, s := range seats {
		if m, ok := s.(map[string]any); ok && m["slug"] == slug {
			for k, v := range entry {
				m[k] = v
			}
			seats[i], replaced = m, true
		}
	}
	if !replaced {
		seats = append(seats, entry)
	}
	roster["seats"] = seats
	staged := []stagedFile{}
	discard := func() {
		for _, s := range staged {
			_ = os.Remove(s.tmp)
		}
	}
	stagedRoster, err := stageJSON(rosterPath, roster)
	if err != nil {
		return d.usageError(err.Error())
	}
	staged = append(staged, stagedRoster)
	if hasBoard {
		boardsPath := filepath.Join(userDir, "boards.json")
		mine := map[string]map[string]string{}
		if fileExists(boardsPath) {
			var berr error
			if mine, berr = readBoardsFile(boardsPath, boardsPath); berr != nil {
				discard()
				return d.usageError(berr.Error())
			}
		}
		if mine[values["board"]] == nil {
			mine[values["board"]] = map[string]string{}
		}
		mine[values["board"]][values["stance"]] = slug
		stagedBoards, serr := stageJSON(boardsPath, mine)
		if serr != nil {
			discard()
			return d.usageError(serr.Error())
		}
		staged = append(staged, stagedBoards)
	}
	for i := len(staged) - 1; i >= 0; i-- {
		if err := os.Rename(staged[i].tmp, staged[i].path); err != nil {
			discard()
			return d.usageError(err.Error())
		}
	}
	fmt.Fprintf(d.Stdout, "seated %s (%s)\n", values["name"], slug)
	return 0
}

// stagedFile is a JSON file written beside its path and not yet renamed onto it.
type stagedFile struct{ tmp, path string }

func stageJSON(path string, value any) (stagedFile, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return stagedFile{}, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return stagedFile{}, err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".brain-*.tmp")
	if err != nil {
		return stagedFile{}, err
	}
	_, werr := f.Write(append(data, '\n'))
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(f.Name(), 0o644)
	}
	if werr != nil {
		_ = os.Remove(f.Name())
		return stagedFile{}, werr
	}
	return stagedFile{f.Name(), path}, nil
}

func readBoardsFile(path, label string) (map[string]map[string]string, error) {
	boards := map[string]map[string]string{}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %s", label, err)
	}
	if err := json.Unmarshal(data, &boards); err != nil {
		return nil, fmt.Errorf("%s: %s", label, err)
	}
	if boards == nil {
		boards = map[string]map[string]string{}
	}
	return boards, nil
}

// readBoards is the built-in boards with the user's boards laid over them stance by stance.
func (d *Deps) readBoards() (map[string]map[string]string, error) {
	boards, err := readBoardsFile(filepath.Join(d.brainsDir(), "boards.json"), "brains/boards.json")
	if err != nil {
		return nil, err
	}
	dir, err := d.userBrainsDir()
	if err != nil {
		return nil, err
	}
	if dir == "" || !fileExists(filepath.Join(dir, "boards.json")) {
		return boards, nil
	}
	mine, err := readBoardsFile(filepath.Join(dir, "boards.json"), filepath.Join(dir, "boards.json"))
	if err != nil {
		return nil, err
	}
	for name, seats := range mine {
		if boards[name] == nil {
			boards[name] = map[string]string{}
		}
		for stance, slug := range seats {
			boards[name][stance] = slug
		}
	}
	return boards, nil
}
