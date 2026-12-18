package council

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
)

// A practitioner brain is a pack of files built from one person's public work
// (skills/council/brains/<slug>/). A debate seat can hold one instead of a role
// card: the seat then reasons from that person's published rules and
// frameworks. The seat is never the person, and every quote it uses must be in
// the brain.
const brainDomain = "brain"

// defaultBoardName is the board lg-council board prints when none is named.
const defaultBoardName = "founders"

// Brain is one practitioner of the roster.
type Brain struct {
	Slug, Name, Pillar, Question, Dimension string
}

func (d *Deps) brainsDir() string {
	return filepath.Join(d.pluginRoot(), "skills", "council", "brains")
}

// brainRoster reads brains/roster.json: every practitioner a seat can hold.
func (d *Deps) brainRoster() ([]Brain, error) {
	value, err := d.readJSON(filepath.Join(d.brainsDir(), "roster.json"))
	if err != nil {
		return nil, err
	}
	list, _ := asObject(value).Value("seats").([]any)
	var out []Brain
	for _, item := range list {
		b := Brain{strField(item, "slug"), strField(item, "name"), strField(item, "pillar"), strField(item, "question"), strField(item, "dimension")}
		if b.Slug == "" || b.Name == "" {
			return nil, fmt.Errorf("brains/roster.json has a seat without a slug or a name")
		}
		out = append(out, b)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("brains/roster.json lists no seats")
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
	path := filepath.Join(d.brainsDir(), slug, "_hot.md")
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
	sourcedQuoteRE = regexp.MustCompile(`["“]([^"“”\n]{20,400})["”][^\n"]{0,40}?[(\[]S\d{3}`)
	quoteNoiseRE   = regexp.MustCompile(`[^a-z0-9' ]+`)
)

func normQuote(s string) string {
	s = strings.NewReplacer("’", "'", "‘", "'", "“", `"`, "”", `"`).Replace(strings.ToLower(s))
	return strings.Join(strings.Fields(quoteNoiseRE.ReplaceAllString(s, " ")), " ")
}

// CheckQuotes returns every quote in text that carries a source id, like
// "..." (S095), and is in none of the brains. Such a quote is invented.
func CheckQuotes(text, brains string) []string {
	var bad []string
	for _, m := range sourcedQuoteRE.FindAllStringSubmatch(text, -1) {
		if q := normQuote(m[1]); len(q) >= 15 && !strings.Contains(brains, q) {
			bad = append(bad, m[1])
		}
	}
	return bad
}

func (d *Deps) cmdCheckQuotes(args []string) int {
	if len(args) == 0 || hasHelp(args) {
		fmt.Fprintln(d.Stdout, "usage: lg-council check-quotes <file>...\n"+
			"Check every quote that carries a source id, like \"...\" (S095), against the practitioner brains (exit 0 all found, 1 invented quotes, 2 usage/IO).")
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	var paths []string
	walkErr := filepath.WalkDir(d.brainsDir(), func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.HasSuffix(path, ".md") {
			paths = append(paths, path)
		}
		return err
	})
	if walkErr != nil || len(paths) == 0 {
		return d.usageError("no practitioner brains found under " + d.brainsDir())
	}
	sort.Strings(paths)
	var all strings.Builder
	for _, p := range paths {
		text, err := readText(p)
		if err != nil {
			return d.usageError(pyError(err, p))
		}
		all.WriteString(text + " ")
	}
	brains := normQuote(all.String())
	checked, bad := 0, 0
	for _, path := range args {
		text, err := readText(path)
		if err != nil {
			return d.usageError(pyError(err, path))
		}
		checked += len(sourcedQuoteRE.FindAllString(text, -1))
		for _, q := range CheckQuotes(text, brains) {
			bad++
			fmt.Fprintf(d.Stdout, "- %s: not in any brain: \"%s\"\n", path, q)
		}
	}
	if bad > 0 {
		fmt.Fprintf(d.Stdout, "FAIL: %d of %d sourced quote(s) are in no brain\n", bad, checked)
		return 1
	}
	fmt.Fprintf(d.Stdout, "PASS: %d sourced quote(s) found in the brains\n", checked)
	return 0
}
