package council

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
	"github.com/Orthic-Labs/legion/internal/state"
)

// A practitioner brain is a pack of files built from one person's public work
// (skills/council/brains/<slug>/). A debate seat can hold one instead of a role
// card: the seat then reasons from that person's published rules and
// frameworks. The seat is never the person, and every quote it uses must be in
// the brain.
const brainDomain = "brain"

// defaultBoardName is the board lg-council board prints when none is named.
const defaultBoardName = "founders"

// Brain is one practitioner of the roster; Dir holds its files.
type Brain struct {
	Slug, Name, Pillar, Question, Dimension string
	Dir                                     string
	User                                    bool
}

var brainSlugRE = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func (d *Deps) brainsDir() string {
	return filepath.Join(d.pluginRoot(), "skills", "council", "brains")
}

// userBrainsDir is <legion home>/council/brains, empty when no home directory is known.
func (d *Deps) userBrainsDir() (string, error) {
	home := d.Home
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil || h == "" {
			return "", nil
		}
		home = h
	}
	userDB, err := state.UserDBPath(state.HostPlatform(), home)
	if err != nil {
		return "", fmt.Errorf("user brains folder: %s", err)
	}
	return filepath.Join(filepath.Dir(userDB), "council", "brains"), nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func brainsFromRoster(value any, dir string, user bool, label string) ([]Brain, error) {
	list, _ := asObject(value).Value("seats").([]any)
	var out []Brain
	for _, item := range list {
		b := Brain{strField(item, "slug"), strField(item, "name"), strField(item, "pillar"), strField(item, "question"), strField(item, "dimension"), "", user}
		if b.Slug == "" || b.Name == "" {
			return nil, fmt.Errorf("%s has a seat without a slug or a name", label)
		}
		if user && !brainSlugRE.MatchString(b.Slug) {
			return nil, fmt.Errorf("%s has the slug %q; a slug is lowercase letters, digits and hyphens, like first-last", label, b.Slug)
		}
		b.Dir = filepath.Join(dir, b.Slug)
		out = append(out, b)
	}
	return out, nil
}

// builtinRoster reads the roster that ships with the release.
func (d *Deps) builtinRoster() ([]Brain, error) {
	value, err := d.readJSON(filepath.Join(d.brainsDir(), "roster.json"))
	if err != nil {
		return nil, err
	}
	out, err := brainsFromRoster(value, d.brainsDir(), false, "brains/roster.json")
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("brains/roster.json lists no seats")
	}
	return out, nil
}

// userRoster reads the practitioners the user added; none when there is no file.
func (d *Deps) userRoster() ([]Brain, error) {
	dir, err := d.userBrainsDir()
	if err != nil || dir == "" {
		return nil, err
	}
	path := filepath.Join(dir, "roster.json")
	if !fileExists(path) {
		return nil, nil
	}
	value, err := d.readJSON(path)
	if err != nil {
		return nil, err
	}
	return brainsFromRoster(value, dir, true, path)
}

// brainRoster is the built-in roster then the user's own; a user slug a built-in has is ignored.
func (d *Deps) brainRoster() ([]Brain, error) {
	out, err := d.builtinRoster()
	if err != nil {
		return nil, err
	}
	added, err := d.userRoster()
	if err != nil {
		return nil, err
	}
	for _, b := range added {
		if _, builtin := findBrain(out, b.Slug); !builtin {
			out = append(out, b)
		}
	}
	return out, nil
}

func findBrain(roster []Brain, slug string) (Brain, bool) {
	for _, b := range roster {
		if b.Slug == slug {
			return b, true
		}
	}
	return Brain{}, false
}

// brainCard is the role card and the rubric of a practitioner seat: the hot
// sheet of the brain, and the pillar and question the seat owns.
func (d *Deps) brainCard(slug string) (card, rubric string, err error) {
	roster, err := d.brainRoster()
	if err != nil {
		return "", "", err
	}
	b, ok := findBrain(roster, slug)
	if !ok {
		slugs := make([]string, len(roster))
		for i, r := range roster {
			slugs[i] = r.Slug
		}
		return "", "", fmt.Errorf("no practitioner %s; known: %s", slug, strings.Join(slugs, ", "))
	}
	path := filepath.Join(b.Dir, "_hot.md")
	hot, rerr := readText(path)
	if rerr != nil {
		return "", "", fmt.Errorf("%s", pyError(rerr, path))
	}
	card = "PRACTITIONER SEAT: " + b.Name + "\n" +
		"You reason from this person's published rules and frameworks, below. You are not this person and you do not speak as them. " +
		"Quote them only with a quote and source id that appear below, word for word. Apply the section on where this lens misfires to the packet before you score.\n\n" +
		strings.TrimSpace(hot)
	rubric = "Pillar: " + b.Pillar + "\nThe question this seat owns: " + b.Question + "\nScore through: " + b.Dimension
	return card, rubric, nil
}

func (d *Deps) cmdBoard(args []string) int {
	usage := "usage: lg-council board [<board>] [--list] [--boards] [--seat <stance>=<practitioner>]...\n" +
		"Print a practitioner board for a debate: one practitioner brain per stance (default board: " + defaultBoardName + ").\n" +
		"--boards names the boards, --list prints every practitioner, --seat reseats one stance."
	roster, err := d.brainRoster()
	if err != nil {
		return d.usageError(err.Error())
	}
	boards, err := d.readBoards()
	if err != nil {
		return d.usageError(err.Error())
	}
	name, list := defaultBoardName, false
	for _, a := range args {
		if a == "--boards" {
			fmt.Fprintln(d.Stdout, strings.Join(sortedKeys(boards), "\n"))
			return 0
		}
	}
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		name, args = args[0], args[1:]
	}
	for _, a := range args {
		list = list || a == "--list"
	}
	if boards[name] == nil && !list {
		return d.usageError(fmt.Sprintf("no board %s; known: %s", name, strings.Join(sortedKeys(boards), ", ")))
	}
	board := map[string]string{}
	for k, v := range boards[name] {
		board[k] = v
	}
	for i := 0; i < len(args); {
		switch {
		case args[i] == "-h" || args[i] == "--help":
			fmt.Fprintln(d.Stdout, usage)
			return 0
		case args[i] == "--list":
			list = true
			i++
		case args[i] == "--seat" && i+1 < len(args):
			stance, slug, ok := strings.Cut(args[i+1], "=")
			if _, known := findBrain(roster, slug); !ok || !contains(seatOrder, stance) || !known {
				return d.usageError(fmt.Sprintf("--seat %s must be <stance>=<practitioner>; see lg-council board --list", args[i+1]))
			}
			board[stance] = slug
			i += 2
		default:
			return d.usageError(usage)
		}
	}
	var out []any
	entry := func(b Brain) *pyjson.Object {
		o := pyjson.NewObject()
		o.Set("brain", b.Slug)
		o.Set("name", b.Name)
		o.Set("pillar", b.Pillar)
		o.Set("question", b.Question)
		return o
	}
	if list {
		for _, b := range roster {
			out = append(out, entry(b))
		}
	} else {
		used := map[string]string{}
		for _, stance := range seatOrder {
			b, seated := findBrain(roster, board[stance])
			if !seated {
				return d.usageError(fmt.Sprintf("board %s has no practitioner at %s; seat one with --seat %s=<practitioner>", name, stance, stance))
			}
			if other, dup := used[b.Slug]; dup {
				return d.usageError(fmt.Sprintf("%s is seated twice, at %s and %s; a practitioner holds one seat", b.Slug, other, stance))
			}
			used[b.Slug] = stance
			o := pyjson.NewObject()
			o.Set("stance", stance)
			for _, k := range entry(b).Keys() {
				o.Set(k, entry(b).Value(k))
			}
			o.Set("lens", LensID(stance, brainDomain, b.Slug))
			out = append(out, o)
		}
	}
	fmt.Fprintln(d.Stdout, pyjson.Dumps(out, pyjson.Options{EnsureASCII: true, Indent: 2}))
	return 0
}

var (
	quoteCiteRE  = regexp.MustCompile(`["“]([^"“”\n]{8,600})["”][^\n"“]{0,40}?[(\[]((?:S\d{3}(?:,\s*)?)+)`)
	quoteSpanRE  = regexp.MustCompile(`["“]([^"“”\n]{20,400})["”]`)
	quoteTailRE  = regexp.MustCompile(`^[^\n"“]{0,40}?[(\[]((?:S\d{3}(?:,\s*)?)+)`)
	sourceRowRE  = regexp.MustCompile(`(?m)^[\s|*-]*(S\d{3})\b`)
	quoteNoiseRE = regexp.MustCompile(`[^a-z0-9' ]+`)
)

func normQuote(s string) string {
	s = strings.NewReplacer("’", "'", "‘", "'", "“", `"`, "”", `"`).Replace(strings.ToLower(s))
	return strings.Join(strings.Fields(quoteNoiseRE.ReplaceAllString(s, " ")), " ")
}

// brainMaterial is what one practitioner's brain quotes, by source id.
type brainMaterial struct {
	Brain
	sources map[string]bool
	quotes  map[string][]string
	text    string
}

func loadBrainMaterial(b Brain) (*brainMaterial, error) {
	entries, err := os.ReadDir(b.Dir)
	if err != nil {
		return nil, errors.New(pyError(err, b.Dir))
	}
	m := &brainMaterial{Brain: b, sources: map[string]bool{}, quotes: map[string][]string{}}
	var all strings.Builder
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		path := filepath.Join(b.Dir, e.Name())
		text, rerr := readText(path)
		if rerr != nil {
			return nil, errors.New(pyError(rerr, path))
		}
		all.WriteString(text + "\n")
		if e.Name() == "sources.md" {
			for _, row := range sourceRowRE.FindAllStringSubmatch(text, -1) {
				m.sources[row[1]] = true
			}
			continue
		}
		for _, q := range quoteCiteRE.FindAllStringSubmatch(text, -1) {
			norm := " " + normQuote(q[1]) + " "
			for _, id := range sourceIDRE.FindAllString(q[2], -1) {
				m.quotes[id] = append(m.quotes[id], norm)
			}
		}
	}
	m.text = " " + normQuote(all.String()) + " "
	return m, nil
}

func (m *brainMaterial) holds(id, q string) bool {
	for _, quote := range m.quotes[id] {
		if strings.Contains(quote, " "+q+" ") {
			return true
		}
	}
	return false
}

// quoteDefect is one quote of a reply that is not bound to the seated practitioner.
type quoteDefect struct {
	Quote, Cited, Reason string
}

// checkBoundQuotes holds each quote of a reply to the seat's own text under the source id it cites.
func checkBoundQuotes(text string, seat *brainMaterial, others []*brainMaterial) (checked int, defects []quoteDefect) {
	elsewhere := func(q string) string {
		for _, o := range others {
			if strings.Contains(o.text, " "+q+" ") {
				return o.Slug
			}
		}
		return ""
	}
	for _, m := range quoteSpanRE.FindAllStringSubmatchIndex(text, -1) {
		quote := text[m[2]:m[3]]
		q := normQuote(quote)
		if len(q) < 15 {
			continue
		}
		tail := text[m[1]:]
		if i := strings.IndexByte(tail, '\n'); i >= 0 {
			tail = tail[:i]
		}
		cite := quoteTailRE.FindStringSubmatch(tail)
		if cite == nil {
			switch other := elsewhere(q); {
			case strings.Contains(seat.text, " "+q+" "):
				checked++
				defects = append(defects, quoteDefect{quote, "no source id", "it is text of " + seat.Slug + "'s brain; cite the source id it is cited to, like (S014)"})
			case other != "":
				checked++
				defects = append(defects, quoteDefect{quote, "no source id", "it is text of " + other + "'s brain, not " + seat.Slug + "'s, and carries no source id"})
			}
			continue
		}
		checked++
		cited := sourceIDRE.FindAllString(cite[1], -1)
		held, known := false, false
		for _, id := range cited {
			held = held || seat.holds(id, q)
			known = known || seat.sources[id] || len(seat.quotes[id]) > 0
		}
		if held {
			continue
		}
		reason := ""
		switch {
		case !known:
			reason = strings.Join(cited, ", ") + " is not a source of " + seat.Slug
		default:
			for _, id := range sortedKeys(seat.quotes) {
				if reason == "" && seat.holds(id, q) {
					reason = "it is cited to " + id + " in " + seat.Slug + "'s brain; fix the id"
				}
			}
			if other := elsewhere(q); reason == "" && other != "" {
				reason = "it is text of " + other + "'s brain, not " + seat.Slug + "'s"
			}
			if reason == "" {
				reason = "it is in no quote of " + seat.Slug + "'s brain cited to " + strings.Join(cited, ", ")
			}
		}
		defects = append(defects, quoteDefect{quote, strings.Join(cited, ", "), reason})
	}
	return checked, defects
}

func (d *Deps) cmdCheckQuotes(args []string) int {
	usage := "usage: lg-council check-quotes --brain <practitioner> <file>...\n" +
		"Check the quotes of a reply by the seat that holds <practitioner> against that practitioner's own brain: a quote with a source id, like \"...\" (S095),\n" +
		"must be text the brain cites to that id; another practitioner's text, an unknown id and brain text with no id fail (exit 0 all bound, 1 defects, 2 usage/IO)."
	if len(args) == 0 || hasHelp(args) {
		fmt.Fprintln(d.Stdout, usage)
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	slug, paths := "", []string(nil)
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--brain" && i+1 < len(args):
			i++
			slug = args[i]
		case strings.HasPrefix(args[i], "--brain="):
			slug = strings.TrimPrefix(args[i], "--brain=")
		case strings.HasPrefix(args[i], "--"):
			return d.usageError(usage)
		default:
			paths = append(paths, args[i])
		}
	}
	if slug == "" || len(paths) == 0 {
		return d.usageError(usage)
	}
	roster, err := d.brainRoster()
	if err != nil {
		return d.usageError(err.Error())
	}
	seatBrain, known := findBrain(roster, slug)
	if !known {
		slugs := make([]string, len(roster))
		for i, r := range roster {
			slugs[i] = r.Slug
		}
		return d.usageError(fmt.Sprintf("no practitioner %s; known: %s", slug, strings.Join(slugs, ", ")))
	}
	seat, err := loadBrainMaterial(seatBrain)
	if err != nil {
		return d.usageError(err.Error())
	}
	var others []*brainMaterial
	for _, b := range roster {
		if b.Slug == slug {
			continue
		}
		if m, merr := loadBrainMaterial(b); merr == nil {
			others = append(others, m)
		}
	}
	total, bad := 0, 0
	for _, path := range paths {
		text, rerr := readText(path)
		if rerr != nil {
			return d.usageError(pyError(rerr, path))
		}
		checked, defects := checkBoundQuotes(text, seat, others)
		total += checked
		for _, defect := range defects {
			bad++
			fmt.Fprintf(d.Stdout, "- %s: \"%s\" (%s): %s\n", path, defect.Quote, defect.Cited, defect.Reason)
		}
	}
	if bad > 0 {
		fmt.Fprintf(d.Stdout, "FAIL: %d of %d quote(s) are not bound to %s's own sources\n", bad, total, slug)
		return 1
	}
	fmt.Fprintf(d.Stdout, "PASS: %d sourced quote(s) are %s's own, under the source they cite\n", total, slug)
	return 0
}
