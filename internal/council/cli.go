package council

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
)

// HTTPDoer is the HTTP transport of nim-seat. Tests inject a fake.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Deps are the process services of the CLI. Every field has a working default.
type Deps struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// Lookup reads the environment. Nil uses os.LookupEnv.
	Lookup func(string) (string, bool)
	// HTTP is the transport for nim-seat. Nil uses a plain http.Client.
	HTTP HTTPDoer
	// Now is the clock. Nil uses time.Now.
	Now func() time.Time
	// Credential reads a secret from the operating system credential store. Nil
	// uses the Windows credential store or the macOS keychain.
	Credential func(name string) string
	// PluginRoot is the plugin root. Empty resolves it as plugin_root() does.
	PluginRoot string
	// Executable is the path of the running program. Nil uses os.Executable.
	Executable func() (string, error)
	// Home is the user's home directory. Empty uses os.UserHomeDir.
	Home string
	// NIMURL replaces the NVIDIA endpoint, for tests.
	NIMURL string
}

func (d *Deps) lookup(name string) (string, bool) {
	if d.Lookup != nil {
		return d.Lookup(name)
	}
	return os.LookupEnv(name)
}

func (d *Deps) http() HTTPDoer {
	if d.HTTP != nil {
		return d.HTTP
	}
	return &http.Client{}
}

func (d *Deps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (d *Deps) credential(name string) string {
	if d.Credential != nil {
		return d.Credential(name)
	}
	return osCredential(name)
}

// pluginRoot is plugin_root(): LEGION_PLUGIN_ROOT, else CLAUDE_PLUGIN_ROOT,
// else the first directory above the executable that holds skills/council.
func (d *Deps) pluginRoot() string {
	if d.PluginRoot != "" {
		return d.PluginRoot
	}
	for _, name := range []string{"LEGION_PLUGIN_ROOT", "CLAUDE_PLUGIN_ROOT"} {
		if v, _ := d.lookup(name); v != "" && hasCouncilAssets(v) {
			return v
		}
	}
	executable := d.Executable
	if executable == nil {
		executable = os.Executable
	}
	if exe, err := executable(); err == nil {
		if root, ok := assetRootAbove(filepath.Dir(exe)); ok {
			return root
		}
		if real, rerr := filepath.EvalSymlinks(exe); rerr == nil && real != exe {
			if root, ok := assetRootAbove(filepath.Dir(real)); ok {
				return root
			}
		}
		return filepath.Dir(filepath.Dir(exe))
	}
	wd, _ := os.Getwd()
	return wd
}

// hasCouncilAssets reports whether root holds skills/council.
func hasCouncilAssets(root string) bool {
	info, err := os.Stat(filepath.Join(root, "skills", "council"))
	return err == nil && info.IsDir()
}

// assetRootAbove walks up from dir for a root that holds skills/council, also trying plugin/ and share/legion/assets/ at each level.
func assetRootAbove(dir string) (string, bool) {
	for i := 0; i < 4; i++ {
		for _, rel := range []string{"", "plugin", filepath.Join("share", "legion", "assets")} {
			if root := filepath.Join(dir, rel); hasCouncilAssets(root) {
				return root, true
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", false
}

// pyError renders an error the way Python prints an OSError for path.
func pyError(err error, path string) string {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "[Errno 2] No such file or directory: " + pyjson.Repr(path)
	case errors.Is(err, os.ErrPermission):
		return "[Errno 13] Permission denied: " + pyjson.Repr(path)
	}
	return err.Error()
}

// readText is open(path, encoding="utf-8").read(): line endings become \n.
func readText(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return decodeText(data)
}

func decodeText(data []byte) (string, error) {
	if !utf8.Valid(data) {
		return "", errors.New("'utf-8' codec can't decode the file: invalid UTF-8")
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	return strings.ReplaceAll(text, "\r", "\n"), nil
}

// readJSON is read_json: a JSON document from a file or, for "-", standard input.
func (d *Deps) readJSON(path string) (any, error) {
	var text string
	if path == "-" {
		data, err := io.ReadAll(d.Stdin)
		if err != nil {
			return nil, err
		}
		if text, err = decodeText(data); err != nil {
			return nil, err
		}
	} else {
		var err error
		if text, err = readText(path); err != nil {
			return nil, errors.New(pyError(err, path))
		}
	}
	return pyjson.Parse([]byte(text))
}

func (d *Deps) usageError(message string) int {
	fmt.Fprintf(d.Stderr, "error: %s\n", message)
	return 2
}

func (d *Deps) usageLine() string {
	return "usage: legion council <" + strings.Join(commandNames, "|") + "> [args]"
}

// Run is cli(argv): it runs one lg-council command and returns the exit status.
func Run(args []string, deps Deps) int {
	d := &deps
	if d.Stdin == nil {
		d.Stdin = os.Stdin
	}
	if d.Stdout == nil {
		d.Stdout = os.Stdout
	}
	if d.Stderr == nil {
		d.Stderr = os.Stderr
	}
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(d.Stdout, d.usageLine())
		if len(args) > 0 {
			return 0
		}
		return 2
	}
	rest := args[1:]
	switch args[0] {
	case "digest":
		return d.cmdDigest(rest)
	case "validate-record":
		return d.cmdValidateRecord(rest)
	case "validate-packet":
		return d.cmdValidatePacket(rest)
	case "nim-seat":
		return d.cmdNimSeat(rest)
	case "lens":
		return d.cmdLens(rest)
	case "mix":
		return d.cmdMix(rest)
	case "seats":
		return d.cmdSeats(rest)
	case "seat-payload":
		return d.cmdSeatPayload(rest)
	case "check-isolation":
		return d.cmdCheckIsolation(rest)
	case "brain-fetch":
		return d.cmdBrainFetch(rest)
	case "brain-check":
		return d.cmdBrainCheck(rest)
	case "brain-sources":
		return d.cmdBrainSources(rest)
	case "brain-add":
		return d.cmdBrainAdd(rest)
	case "board":
		return d.cmdBoard(rest)
	case "check-quotes":
		return d.cmdCheckQuotes(rest)
	case "ideas-payload":
		return d.cmdIdeasPayload(rest)
	case "ideas-result":
		return d.cmdIdeasResult(rest)
	case "ideas-events":
		return d.cmdIdeasEvents(rest)
	case "validate-ideas":
		return d.cmdValidateIdeas(rest)
	case "record-dir":
		return d.cmdRecordDir(rest)
	case "cruxes":
		return d.cmdCruxes(rest)
	case "debate-payload":
		return d.cmdDebatePayload(rest)
	case "debate-result":
		return d.cmdDebateResult(rest)
	case "debate-events":
		return d.cmdDebateEvents(rest)
	case "validate-debate":
		return d.cmdValidateDebate(rest)
	case "boundaries":
		fmt.Fprintln(d.Stdout, strings.Join(contractBoundaries, "\n"))
		return 0
	}
	fmt.Fprintf(d.Stderr, "error: unknown command %s\n%s\n", args[0], d.usageLine())
	return 2
}

func hasHelp(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}

func (d *Deps) cmdDigest(args []string) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprintln(d.Stdout, "usage: legion council digest <file|->\nPrint the canonical sha256 digest of a Council request JSON document.")
		return 0
	}
	if len(args) != 1 {
		return d.usageError("expected one argument <file|->")
	}
	value, err := d.readJSON(args[0])
	if err != nil {
		return d.usageError(fmt.Sprintf("cannot read %s: %s", args[0], err))
	}
	fmt.Fprintln(d.Stdout, RequestDigest(value))
	return 0
}

func (d *Deps) printDefects(kind string, errs []string) {
	fmt.Fprintf(d.Stdout, "FAIL: %d %s defect(s)\n", len(errs), kind)
	for _, e := range errs {
		fmt.Fprintf(d.Stdout, "- %s\n", e)
	}
}

func (d *Deps) cmdValidateRecord(args []string) int {
	if hasHelp(args) {
		fmt.Fprintln(d.Stdout, "usage: legion council validate-record <record.json> [--request <req.json>]\n"+
			"Validate a Council record against its schema and recomputed request digest; without --request digest "+
			"verification fails (exit 0 valid, 1 defects, 2 usage/IO).")
		return 0
	}
	recordPath, requestPath := "", ""
	haveRecord, haveRequest := false, false
	for i := 0; i < len(args); {
		switch {
		case args[i] == "--request":
			if i+1 >= len(args) {
				return d.usageError("--request needs a path")
			}
			requestPath, haveRequest = args[i+1], true
			i += 2
		case !haveRecord:
			recordPath, haveRecord = args[i], true
			i++
		default:
			return d.usageError("unexpected argument " + args[i])
		}
	}
	if !haveRecord {
		return d.usageError("record path is required")
	}
	schemaPath := filepath.Join(d.pluginRoot(), "skills", "council", "lib", "schemas", "council-record-v2.schema.json")
	record, err := d.readJSON(recordPath)
	var request, schema any
	if err == nil && haveRequest && requestPath != "" {
		request, err = d.readJSON(requestPath)
	}
	if err == nil {
		schema, err = d.readJSON(schemaPath)
	}
	if err != nil {
		return d.usageError(err.Error())
	}
	recordObj, ok := record.(*pyjson.Object)
	if !ok {
		return d.usageError("record is not a JSON object")
	}
	var requestObj *pyjson.Object
	if request != nil {
		if requestObj, ok = request.(*pyjson.Object); !ok {
			return d.usageError("request is not a JSON object")
		}
	}
	errs := append(ValidateAgainstSchema(recordObj, schema), ValidateRecordFields(recordObj, requestObj)...)
	if len(errs) == 0 {
		fmt.Fprintln(d.Stdout, "PASS: Council record is valid")
		return 0
	}
	d.printDefects("record", errs)
	return 1
}

func (d *Deps) cmdValidatePacket(args []string) int {
	if hasHelp(args) {
		fmt.Fprintln(d.Stdout, "usage: legion council validate-packet [--inline] [--template-self-check] <packet.md>\n"+
			"Validate a PACKET_ONLY Council external review packet (exit 0 valid, 1 defects, 2 usage/IO).")
		return 0
	}
	inline, template := false, false
	packet, havePacket := "", false
	for _, a := range args {
		switch a {
		case "--inline":
			inline = true
		case "--template-self-check":
			template = true
		default:
			packet, havePacket = a, true
		}
	}
	if !havePacket {
		return d.usageError("packet path is required")
	}
	if info, err := os.Stat(packet); err != nil || info.IsDir() {
		fmt.Fprintf(d.Stderr, "FAIL: packet file not found: %s\n", packet)
		return 2
	}
	text, err := readText(packet)
	if err != nil {
		fmt.Fprintf(d.Stderr, "FAIL: packet file not found: %s (%s)\n", packet, pyError(err, packet))
		return 2
	}
	errs := ValidateExternalReviewPacket(text, packet, inline, template, runtime.GOOS == "windows")
	if len(errs) > 0 {
		d.printDefects("packet", errs)
		return 1
	}
	fmt.Fprintln(d.Stdout, "PASS: Council packet is zero-context complete & packet-only")
	return 0
}

func (d *Deps) cmdLens(args []string) int {
	if len(args) != 3 {
		return d.usageError("usage: legion council lens <stance> <domain> <role>")
	}
	fmt.Fprintln(d.Stdout, LensID(args[0], args[1], args[2]))
	return 0
}

func (d *Deps) cmdMix(args []string) int {
	if len(args) != 1 {
		return d.usageError("usage: legion council mix <artifact-type>")
	}
	mix, ok := SeatMix(args[0])
	if !ok {
		return d.usageError(fmt.Sprintf("unknown artifact type %s; known: %s", args[0], strings.Join(sortedKeys(seatMix), ", ")))
	}
	list := make([]any, len(mix))
	for i, m := range mix {
		o := pyjson.NewObject()
		o.Set("stance", m.Stance)
		o.Set("domain", m.Domain)
		o.Set("role", m.Role)
		o.Set("lens", m.Lens)
		list[i] = o
	}
	fmt.Fprintln(d.Stdout, pyjson.Dumps(list, pyjson.Options{EnsureASCII: true, Indent: 2}))
	return 0
}

func (d *Deps) cmdSeats(args []string) int {
	usage := "usage: legion council seats [--mode DECISION_CHALLENGE|BLOCKER_CONSULT|DEBATE|IDEATE] [--seat <seat>=<provider>:<model>]...\n" +
		"Every seat and the adjudicator run on the host's default subagent model. --seat assigns a provider, a model or both\n" +
		"to a stance, to adjudicator or to all; providers: " + strings.Join(seatProviders, ", ") + ". Standing assignments come from\n" +
		"the JSON file named by " + seatsFileEnv + " and apply before --seat."
	mode := "DECISION_CHALLENGE"
	var assignments []SeatAssignment
	if path, _ := d.lookup(seatsFileEnv); path != "" {
		value, err := d.readJSON(path)
		if err != nil {
			return d.usageError(err.Error())
		}
		if assignments, err = seatFileAssignments(value); err != nil {
			return d.usageError(err.Error())
		}
	}
	for i := 0; i < len(args); {
		switch {
		case args[i] == "-h" || args[i] == "--help":
			fmt.Fprintln(d.Stdout, usage)
			return 0
		case args[i] == "--mode" && i+1 < len(args):
			mode = args[i+1]
			i += 2
		case args[i] == "--seat" && i+1 < len(args):
			a, err := ParseSeatAssignment(args[i+1])
			if err != nil {
				return d.usageError(err.Error())
			}
			assignments = append(assignments, a)
			i += 2
		default:
			return d.usageError(usage)
		}
	}
	if _, ok := outcomes[mode]; !ok && mode != debateMode && mode != ideateMode {
		return d.usageError("mode must be DECISION_CHALLENGE, BLOCKER_CONSULT, DEBATE or IDEATE")
	}
	roster, err := SeatRoster(mode, assignments)
	if err != nil {
		return d.usageError(err.Error())
	}
	fmt.Fprintln(d.Stdout, pyjson.Dumps(roster.object(), pyjson.Options{EnsureASCII: true, Indent: 2}))
	return 0
}

func (d *Deps) cmdCheckIsolation(args []string) int {
	if len(args) < 2 {
		return d.usageError("usage: legion council check-isolation <payload> <payload> [...]")
	}
	payloads := make([]string, len(args))
	for i, p := range args {
		text, err := readText(p)
		if err != nil {
			return d.usageError(pyError(err, p))
		}
		payloads[i] = text
	}
	errs := CheckIsolation(payloads)
	if len(errs) == 0 {
		fmt.Fprintf(d.Stdout, "PASS: %d seat payloads are isolated\n", len(payloads))
		return 0
	}
	d.printDefects("isolation", errs)
	return 1
}

func (d *Deps) cmdSeatPayload(args []string) int {
	specs := []flagSpec{
		{name: "instructions", required: true},
		{name: "packet", required: true},
		{name: "stance", required: true},
		{name: "domain"},
		{name: "role"},
		{name: "rubric"},
		{name: "brain"},
		{name: "out"},
	}
	usage := "usage: legion council seat-payload [-h] --instructions INSTRUCTIONS --packet PACKET --stance STANCE (--domain DOMAIN --role ROLE --rubric RUBRIC | --brain PRACTITIONER) [--out OUT]"
	values, code, done := d.parseFlags("legion council seat-payload", usage, specs, args)
	if done {
		return code
	}
	_, hasBrain := values["brain"]
	for _, name := range []string{"domain", "role", "rubric"} {
		if _, has := values[name]; has == hasBrain {
			fmt.Fprintln(d.Stderr, usage)
			fmt.Fprintln(d.Stderr, "legion council seat-payload: error: give --domain, --role and --rubric, or --brain alone")
			return 2
		}
	}
	refs := filepath.Join(d.pluginRoot(), "skills", "council", "references")
	read := func(path string) (string, bool) {
		text, err := readText(path)
		if err != nil {
			d.usageError(pyError(err, path))
			return "", false
		}
		return text, true
	}
	instructions, ok1 := read(values["instructions"])
	if !ok1 {
		return 2
	}
	packet, ok2 := read(values["packet"])
	if !ok2 {
		return 2
	}
	stance, ok3 := read(filepath.Join(refs, "stances", values["stance"]+".md"))
	if !ok3 {
		return 2
	}
	var card, rubric, lens string
	if hasBrain {
		var err error
		if card, rubric, err = d.brainCard(values["brain"]); err != nil {
			return d.usageError(err.Error())
		}
		lens = LensID(values["stance"], brainDomain, values["brain"])
	} else {
		domainText, ok4 := read(filepath.Join(refs, "lenses", values["domain"]+".md"))
		if !ok4 {
			return 2
		}
		var ok5, found bool
		if rubric, ok5 = read(values["rubric"]); !ok5 {
			return 2
		}
		if card, found = ExtractCard(domainText, values["role"]); !found {
			return d.usageError(fmt.Sprintf("no role card %s in lenses/%s.md", values["role"], values["domain"]))
		}
		lens = LensID(values["stance"], values["domain"], values["role"])
	}
	payload := BuildSeatPayload(instructions, lens, packet, stance, card, rubric)
	if out, has := values["out"]; has {
		if err := writeText(out, payload); err != nil {
			fmt.Fprintf(d.Stderr, "error: %s\n", pyError(err, out))
			return 1
		}
		return 0
	}
	_, _ = io.WriteString(d.Stdout, payload)
	return 0
}

func (d *Deps) cmdNimSeat(args []string) int {
	specs := []flagSpec{
		{name: "model", required: true},
		{name: "prompt-file", required: true},
		{name: "out", required: true},
		{name: "reasoning-effort", choices: []string{"low", "high", "max"}},
		{name: "max-tokens", isInt: true},
		{name: "timeout-secs", isInt: true},
	}
	usage := "usage: legion council nim-seat [-h] --model MODEL --prompt-file PROMPT_FILE --out OUT [--reasoning-effort {low,high,max}] [--max-tokens MAX_TOKENS] [--timeout-secs TIMEOUT_SECS]"
	values, code, done := d.parseFlags("legion council nim-seat", usage, specs, args)
	if done {
		return code
	}
	opts := nimOptions{model: values["model"], maxTokens: 32768, timeoutSecs: 1800, effort: values["reasoning-effort"]}
	if v, has := values["max-tokens"]; has {
		opts.maxTokens, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	}
	if v, has := values["timeout-secs"]; has {
		opts.timeoutSecs, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	}
	if opts.maxTokens <= 0 || opts.timeoutSecs <= 0 {
		fmt.Fprintln(d.Stderr, "error: --max-tokens and --timeout-secs must be positive integers")
		return 2
	}
	return d.runNimSeat(opts, values["prompt-file"], values["out"])
}

// flagSpec is one long option of an argparse-style command.
type flagSpec struct {
	name     string
	required bool
	choices  []string
	isInt    bool
}

func isNegativeNumber(s string) bool {
	if !strings.HasPrefix(s, "-") || len(s) < 2 {
		return false
	}
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

// parseFlags reads long options the way argparse does: --name value or
// --name=value, unique prefixes, -h and --help. When done is true the command
// is over and code is its exit status: 0 after help, 2 after a usage error.
func (d *Deps) parseFlags(prog, usage string, specs []flagSpec, args []string) (values map[string]string, code int, done bool) {
	fail := func(format string, a ...any) (map[string]string, int, bool) {
		fmt.Fprintln(d.Stderr, usage)
		fmt.Fprintf(d.Stderr, "%s: error: %s\n", prog, fmt.Sprintf(format, a...))
		return nil, 2, true
	}
	values = map[string]string{}
	var extras []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "-h" || arg == "--help" {
			fmt.Fprintln(d.Stdout, usage)
			return nil, 0, true
		}
		if !strings.HasPrefix(arg, "--") || arg == "--" {
			extras = append(extras, arg)
			continue
		}
		name, inline, hasInline := strings.Cut(arg[2:], "=")
		var spec *flagSpec
		var candidates []string
		for k := range specs {
			if specs[k].name == name {
				spec = &specs[k]
				candidates = nil
				break
			}
			if strings.HasPrefix(specs[k].name, name) {
				candidates = append(candidates, "--"+specs[k].name)
				spec = &specs[k]
			}
		}
		if len(candidates) > 1 {
			return fail("ambiguous option: --%s could match %s", name, strings.Join(candidates, ", "))
		}
		if spec == nil {
			extras = append(extras, arg)
			continue
		}
		var value string
		switch {
		case hasInline:
			value = inline
		case i+1 < len(args) && (!strings.HasPrefix(args[i+1], "-") || args[i+1] == "-" || isNegativeNumber(args[i+1])):
			i++
			value = args[i]
		default:
			return fail("argument --%s: expected one argument", spec.name)
		}
		if spec.choices != nil && !contains(spec.choices, value) {
			quoted := make([]string, len(spec.choices))
			for k, c := range spec.choices {
				quoted[k] = "'" + c + "'"
			}
			return fail("argument --%s: invalid choice: '%s' (choose from %s)", spec.name, value, strings.Join(quoted, ", "))
		}
		if spec.isInt {
			if _, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err != nil {
				return fail("argument --%s: invalid int value: '%s'", spec.name, value)
			}
		}
		values[spec.name] = value
	}
	var missing []string
	for _, s := range specs {
		if s.required {
			if _, has := values[s.name]; !has {
				missing = append(missing, "--"+s.name)
			}
		}
	}
	if len(missing) > 0 {
		return fail("the following arguments are required: %s", strings.Join(missing, ", "))
	}
	if len(extras) > 0 {
		return fail("unrecognized arguments: %s", strings.Join(extras, " "))
	}
	return values, 0, false
}
