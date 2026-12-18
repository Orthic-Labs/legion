package council

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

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
	quoteTailRE  = regexp.MustCompile(`^[^\n"“]{0,40}?[(\[]((?:S\d{3}(?:,\s*)?)+)`)
	sourceRowRE  = regexp.MustCompile(`(?m)^[\s|*-]*(S\d{3})\b`)
	quoteNoiseRE = regexp.MustCompile(`[^a-z0-9' ]+`)
)

const quoteMinChars = 20

func normQuote(s string) string {
	s = strings.NewReplacer("’", "'", "‘", "'", "“", `"`, "”", `"`).Replace(strings.ToLower(s))
	return strings.Join(strings.Fields(quoteNoiseRE.ReplaceAllString(s, " ")), " ")
}

func quotePieces(quote string) []string {
	var out []string
	for _, piece := range strings.Split(strings.ReplaceAll(quote, "…", "..."), "...") {
		if p := normQuote(piece); p != "" {
			out = append(out, p)
		}
	}
	return out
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
			for _, id := range sourceIDRE.FindAllString(q[2], -1) {
				for _, piece := range quotePieces(q[1]) {
					m.quotes[id] = append(m.quotes[id], " "+piece+" ")
				}
			}
		}
	}
	m.text = " " + normQuote(all.String()) + " "
	return m, nil
}

func (m *brainMaterial) exists(id string) bool {
	return m.sources[id] || len(m.quotes[id]) > 0
}

func (m *brainMaterial) holds(id, q string) bool {
	for _, quote := range m.quotes[id] {
		if strings.Contains(quote, " "+q+" ") {
			return true
		}
	}
	return false
}

func (m *brainMaterial) holdsQuote(id, quote string) bool {
	pieces := quotePieces(quote)
	for _, p := range pieces {
		if (len(pieces) > 1 && len(p) < 10) || !m.holds(id, p) {
			return false
		}
	}
	return len(pieces) > 0
}

type quotation struct {
	inner string
	end   int
}

func isOpenBoundary(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune("([{-:;,\"“‘—", r)
}

func isCloseBoundary(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune(".,;:!?)]}-\"”’—", r)
}

// scanQuotations finds the quoted passages of a text: double, smart and single quotation marks, across lines but not across a blank line.
func scanQuotations(runes []rune) []quotation {
	var out []quotation
	for i := 0; i < len(runes); i++ {
		closer := rune(0)
		switch runes[i] {
		case '"':
			closer = '"'
		case '“':
			closer = '”'
		case '‘':
			closer = '’'
		case '\'':
			if i == 0 || isOpenBoundary(runes[i-1]) {
				closer = '\''
			}
		}
		if closer == 0 {
			continue
		}
		single := closer == '\'' || closer == '’'
		for j := i + 1; j < len(runes) && j-i <= 601; j++ {
			if runes[j] == '\n' && runes[j-1] == '\n' {
				break
			}
			if runes[j] != closer {
				continue
			}
			if single && j+1 < len(runes) && !isCloseBoundary(runes[j+1]) {
				continue
			}
			out = append(out, quotation{string(runes[i+1 : j]), j + 1})
			i = j
			break
		}
	}
	return out
}

// quoteDefect is one quotation of a reply that is not bound to the seated practitioner or the packet.
type quoteDefect struct {
	Where, Quote, Cited, Reason string
}

func inAny(list []string, q string) bool {
	for _, entry := range list {
		if strings.Contains(entry, " "+q+" ") {
			return true
		}
	}
	return false
}

// checkBoundQuotes holds each quotation of twenty or more characters to the seat's own text under the source id it cites, or to the packet's words.
func checkBoundQuotes(text string, seat *brainMaterial, others []*brainMaterial, packet []string) (checked, skipped int, defects []quoteDefect) {
	elsewhere := func(q string) string {
		for _, o := range others {
			if strings.Contains(o.text, " "+q+" ") {
				return o.Slug
			}
		}
		return ""
	}
	runes := []rune(text)
	for _, qn := range scanQuotations(runes) {
		q := normQuote(qn.inner)
		if len(q) < quoteMinChars {
			if len([]rune(qn.inner)) >= quoteMinChars {
				skipped++
			}
			continue
		}
		checked++
		fail := func(cited, reason string) {
			defects = append(defects, quoteDefect{Quote: qn.inner, Cited: cited, Reason: reason})
		}
		stop := qn.end + 120
		if stop > len(runes) {
			stop = len(runes)
		}
		tail := string(runes[qn.end:stop])
		if i := strings.IndexByte(tail, '\n'); i >= 0 {
			tail = tail[:i]
		}
		cite := quoteTailRE.FindStringSubmatch(tail)
		if cite == nil {
			switch other := elsewhere(q); {
			case inAny(packet, q):
			case strings.Contains(seat.text, " "+q+" "):
				fail("no source id", "it is text of "+seat.Slug+"'s brain; cite the source id it is cited to, like (S014)")
			case other != "":
				fail("no source id", "it is text of "+other+"'s brain, not "+seat.Slug+"'s, and carries no source id")
			default:
				fail("no source id", "it carries no source id of "+seat.Slug+" right after it and is not words of the packet")
			}
			continue
		}
		cited := sourceIDRE.FindAllString(cite[1], -1)
		var unknown []string
		held := false
		for _, id := range cited {
			if !seat.exists(id) {
				unknown = append(unknown, id)
			} else if seat.holdsQuote(id, qn.inner) {
				held = true
			}
		}
		switch {
		case len(unknown) > 0:
			fail(strings.Join(cited, ", "), strings.Join(unknown, ", ")+" is not a source of "+seat.Slug)
		case held:
		default:
			reason := ""
			for _, id := range sortedKeys(seat.quotes) {
				if reason == "" && seat.holdsQuote(id, qn.inner) {
					reason = "it is cited to " + id + " in " + seat.Slug + "'s brain; fix the id"
				}
			}
			if other := elsewhere(q); reason == "" && other != "" {
				reason = "it is text of " + other + "'s brain, not " + seat.Slug + "'s"
			}
			if reason == "" {
				reason = "it is in no quote of " + seat.Slug + "'s brain cited to " + strings.Join(cited, ", ") + ", or it runs past the cited passage"
			}
			fail(strings.Join(cited, ", "), reason)
		}
	}
	return checked, skipped, defects
}

type replyString struct{ path, text string }

func collectStrings(v any, path string, out *[]replyString) {
	switch x := v.(type) {
	case string:
		*out = append(*out, replyString{path, x})
	case []any:
		for i, item := range x {
			collectStrings(item, fmt.Sprintf("%s[%d]", path, i), out)
		}
	case map[string]any:
		for _, k := range sortedKeys(x) {
			collectStrings(x[k], path+"."+k, out)
		}
	}
}

// replyStrings is each string value of a JSON reply, unescaped, or the whole text when it is not JSON.
func replyStrings(text string) []replyString {
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "```") {
		if nl := strings.IndexByte(trimmed, '\n'); nl >= 0 {
			trimmed = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(trimmed[nl+1:]), "```"))
		}
	}
	var v any
	if err := json.Unmarshal([]byte(trimmed), &v); err == nil {
		switch v.(type) {
		case map[string]any, []any:
			var out []replyString
			collectStrings(v, "$", &out)
			return out
		}
	}
	return []replyString{{"", text}}
}

func checkReply(text string, seat *brainMaterial, others []*brainMaterial, packet []string) (checked int, defects []quoteDefect) {
	skipped := 0
	for _, rs := range replyStrings(text) {
		c, s, ds := checkBoundQuotes(rs.text, seat, others, packet)
		checked += c
		skipped += s
		for i := range ds {
			ds[i].Where = rs.path
		}
		defects = append(defects, ds...)
	}
	if checked == 0 && skipped > 0 && len(defects) == 0 {
		defects = append(defects, quoteDefect{Reason: "quotation marks enclose text, but no quotation could be checked"})
	}
	return checked, defects
}

func (d *Deps) cmdCheckQuotes(args []string) int {
	usage := "usage: lg-council check-quotes --brain <practitioner> [--packet <file>]... [--request <request.json>]... <reply>...\n" +
		"Check every quotation of 20 or more characters in a reply of the seat that holds <practitioner>. A JSON reply is read string by string. A quotation must carry a source id\n" +
		"right after it, like \"...\" (S095), and be text that practitioner's brain cites to every id's source (it may shorten the passage, never extend it), or be words of the\n" +
		"packet given with --packet or --request (exit 0 all bound, 1 defects, 2 usage/IO)."
	if len(args) == 0 || hasHelp(args) {
		fmt.Fprintln(d.Stdout, usage)
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	slug, paths, packetFiles, requestFiles := "", []string(nil), []string(nil), []string(nil)
	for i := 0; i < len(args); i++ {
		name, inline, hasInline := strings.Cut(args[i], "=")
		switch name {
		case "--brain", "--packet", "--request":
			value := inline
			if !hasInline {
				if i+1 >= len(args) {
					return d.usageError(usage)
				}
				i++
				value = args[i]
			}
			switch name {
			case "--brain":
				slug = value
			case "--packet":
				packetFiles = append(packetFiles, value)
			default:
				requestFiles = append(requestFiles, value)
			}
		default:
			if strings.HasPrefix(args[i], "--") {
				return d.usageError(usage)
			}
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
	var packet []string
	for _, path := range packetFiles {
		text, rerr := readText(path)
		if rerr != nil {
			return d.usageError(pyError(rerr, path))
		}
		packet = append(packet, " "+normQuote(text)+" ")
	}
	for _, path := range requestFiles {
		value, rerr := d.readJSON(path)
		if rerr != nil {
			return d.usageError(rerr.Error())
		}
		var strs []string
		requestStrings(value, &strs)
		for _, s := range strs {
			packet = append(packet, " "+normQuote(s)+" ")
		}
	}
	total, bad := 0, 0
	for _, path := range paths {
		text, rerr := readText(path)
		if rerr != nil {
			return d.usageError(pyError(rerr, path))
		}
		checked, defects := checkReply(text, seat, others, packet)
		total += checked
		for _, defect := range defects {
			bad++
			label := path
			if defect.Where != "" {
				label += " " + defect.Where
			}
			if defect.Quote == "" {
				fmt.Fprintf(d.Stdout, "- %s: %s\n", label, defect.Reason)
				continue
			}
			fmt.Fprintf(d.Stdout, "- %s: \"%s\" (%s): %s\n", label, defect.Quote, defect.Cited, defect.Reason)
		}
	}
	if bad > 0 {
		fmt.Fprintf(d.Stdout, "FAIL: %d of %d quote(s) are not bound to %s's sources or the packet\n", bad, total, slug)
		return 1
	}
	fmt.Fprintf(d.Stdout, "PASS: %d quote(s) checked, each bound to %s's sources or the packet\n", total, slug)
	return 0
}
