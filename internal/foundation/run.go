package foundation

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

// runValidation is run_validation: the output text, exit code, revision
// binding and the number of data rows.
func runValidation(reportText, mode string, opts *options, reportPath string) (string, int, *binding, int) {
	header := effectiveHeader(reportText, mode)
	if header == nil {
		return fmt.Sprintf("FAIL: unknown mode `%s`", mode), 1, newBinding(), 0
	}
	rows, err := parseTable(reportText, header)
	if err != nil {
		return "FAIL: " + err.Error(), 1, newBinding(), 0
	}
	b := bindReportRevisions(rows, header, mode, opts)
	historicalFinal := mode == "final" && sameHeader(header, finalHistoricalHeader)
	var problems []string
	if containsString(tableModes, mode) || historicalFinal {
		problems = validateTableMode(mode, rows, header, opts)
	} else {
		problems = validate(rows, header, mode, opts)
	}
	problems = append(problems, b.errors...)
	if len(problems) > 0 {
		var text strings.Builder
		fmt.Fprintf(&text, "FAIL: %d issue(s)\n", len(problems))
		for _, issue := range problems {
			text.WriteString("- " + issue + "\n")
		}
		return pyRstrip(text.String()), 1, b, len(rows)
	}
	return fmt.Sprintf("PASS: %s (%d rows, mode=%s)", reportPath, len(rows), mode), 0, b, len(rows)
}

func sameHeader(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// parseUsize is parse_usize: a decimal 0 to 2**64-1 with an optional plus.
func parseUsize(text *string) (uint64, bool) {
	if text == nil {
		return 0, false
	}
	digits := strings.TrimPrefix(*text, "+")
	if digits == "" {
		return 0, false
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return 0, false
		}
	}
	value, err := strconv.ParseUint(digits, 10, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

// optionValue is option_value: the argument after position, or nil.
func optionValue(args []string, position int) *string {
	if position+1 < len(args) {
		return &args[position+1]
	}
	return nil
}

// validateArgs is the dict parse_validate_args returns.
type validateArgs struct {
	report           *string
	mode             *string
	expectedRows     *uint64
	maxRepeat        uint64
	manifest         *string
	writeReceipt     *string
	repository       *string
	canon            *string
	ledgers          []string
	requireRevisions bool
}

func parseValidateArgs(args []string) *validateArgs {
	parsed := &validateArgs{maxRepeat: 8}
	for i := 0; i < len(args); {
		arg := args[i]
		switch arg {
		case "--mode":
			parsed.mode = optionValue(args, i)
			i += 2
		case "--expected-rows":
			parsed.expectedRows = nil
			if v, ok := parseUsize(optionValue(args, i)); ok {
				parsed.expectedRows = &v
			}
			i += 2
		case "--max-repeat":
			if v, ok := parseUsize(optionValue(args, i)); ok {
				parsed.maxRepeat = v
			}
			i += 2
		case "--manifest":
			parsed.manifest = optionValue(args, i)
			i += 2
		case "--repository":
			parsed.repository = optionValue(args, i)
			i += 2
		case "--canon":
			parsed.canon = optionValue(args, i)
			i += 2
		case "--ledgers":
			var paths []string
			i++
			for i < len(args) && !strings.HasPrefix(args[i], "--") {
				paths = append(paths, args[i])
				i++
			}
			parsed.ledgers = paths
		case "--write-receipt":
			parsed.writeReceipt = optionValue(args, i)
			i += 2
		case "--require-revisions":
			parsed.requireRevisions = true
			i++
		default:
			if parsed.report == nil && !strings.HasPrefix(arg, "--") {
				report := arg
				parsed.report = &report
			}
			i++
		}
	}
	return parsed
}

func emit(w io.Writer, text string) { _, _ = io.WriteString(w, text+"\n") }

func sha256File(path string) (string, error) {
	data, err := readBytes(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// receiptJSON renders the PASS receipt exactly as json.dumps(indent=2,
// ensure_ascii=False) would, keys in insertion order.
func receiptJSON(parsed *validateArgs, args []string, output string, b *binding, actualRows int, reportSum string, manifestSum string) string {
	var out strings.Builder
	out.WriteString("{\n")
	out.WriteString("  \"schema_version\": 1,\n")
	out.WriteString("  \"producer\": \"lg-foundation validate-atom-report\",\n")
	out.WriteString("  \"result\": \"PASS\",\n")
	out.WriteString("  \"output\": " + jsonString(output) + ",\n")
	out.WriteString("  \"mode\": " + jsonString(*parsed.mode) + ",\n")
	if parsed.expectedRows != nil {
		out.WriteString("  \"expected_rows\": " + jsonUint(*parsed.expectedRows) + ",\n")
	} else {
		out.WriteString("  \"expected_rows\": null,\n")
	}
	out.WriteString("  \"actual_rows\": " + strconv.Itoa(actualRows) + ",\n")
	out.WriteString("  \"report\": {\n")
	out.WriteString("    \"path\": " + jsonString(*parsed.report) + ",\n")
	out.WriteString("    \"sha256\": " + jsonString(reportSum) + "\n")
	out.WriteString("  },\n")
	if parsed.manifest != nil {
		out.WriteString("  \"manifest\": {\n")
		out.WriteString("    \"path\": " + jsonString(*parsed.manifest) + ",\n")
		out.WriteString("    \"sha256\": " + jsonString(manifestSum) + "\n")
		out.WriteString("  },\n")
	} else {
		out.WriteString("  \"manifest\": null,\n")
	}
	if b.revisionBound {
		out.WriteString("  \"revisionBound\": true,\n")
	} else {
		out.WriteString("  \"revisionBound\": false,\n")
	}
	out.WriteString("  \"declaredRevisions\": ")
	if len(b.declared) == 0 {
		out.WriteString("{},\n")
	} else {
		out.WriteString("{\n")
		repos := sortedKeys(b.declared)
		for i, repo := range repos {
			out.WriteString("    " + jsonString(repo) + ": " + jsonString(b.declared[repo]))
			if i < len(repos)-1 {
				out.WriteString(",")
			}
			out.WriteString("\n")
		}
		out.WriteString("  },\n")
	}
	out.WriteString("  \"observedRevisions\": ")
	if len(b.observed) == 0 {
		out.WriteString("{},\n")
	} else {
		out.WriteString("{\n")
		repos := sortedKeys(b.observed)
		for i, repo := range repos {
			seen := b.observed[repo]
			clean := "false"
			if seen.clean {
				clean = "true"
			}
			out.WriteString("    " + jsonString(repo) + ": {\n")
			out.WriteString("      \"commit\": " + jsonString(seen.commit) + ",\n")
			out.WriteString("      \"clean\": " + clean + "\n")
			out.WriteString("    }")
			if i < len(repos)-1 {
				out.WriteString(",")
			}
			out.WriteString("\n")
		}
		out.WriteString("  },\n")
	}
	out.WriteString("  \"argv\": [\n")
	for i, arg := range args {
		out.WriteString("    " + jsonString(arg))
		if i < len(args)-1 {
			out.WriteString(",")
		}
		out.WriteString("\n")
	}
	out.WriteString("  ]\n")
	out.WriteString("}\n")
	return out.String()
}

// writeReceipt is write_receipt: the manifest and report are hashed first,
// then the receipt file is written.
func writeReceipt(path string, parsed *validateArgs, args []string, output string, b *binding, actualRows int) error {
	manifestSum := ""
	if parsed.manifest != nil {
		sum, err := sha256File(*parsed.manifest)
		if err != nil {
			return err
		}
		manifestSum = sum
	}
	reportSum, err := sha256File(*parsed.report)
	if err != nil {
		return err
	}
	text := receiptJSON(parsed, args, output, b, actualRows, reportSum, manifestSum)
	if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
		return newReportError("%s", ioMessage(err))
	}
	return nil
}

// validateCommand is validate_command.
func validateCommand(args []string, stdout, stderr io.Writer) int {
	parsed := parseValidateArgs(args)
	if parsed.report == nil || parsed.mode == nil {
		emit(stderr, validateUsage)
		return 1
	}
	reportText, err := readText(*parsed.report)
	if err != nil {
		emit(stdout, "FAIL: "+err.Error())
		return 1
	}
	var m *manifest
	if parsed.manifest != nil {
		m, err = loadManifest(*parsed.manifest)
		if err != nil {
			emit(stdout, "FAIL: "+err.Error())
			return 1
		}
	}
	opts := &options{
		expectedRows:     parsed.expectedRows,
		maxRepeat:        parsed.maxRepeat,
		manifest:         m,
		repository:       parsed.repository,
		canon:            parsed.canon,
		ledgers:          parsed.ledgers,
		requireRevisions: parsed.requireRevisions,
	}
	output, code, b, actualRows := runValidation(reportText, *parsed.mode, opts, *parsed.report)
	emit(stdout, output)
	if code == 0 && parsed.writeReceipt != nil {
		receiptPath := *parsed.writeReceipt
		if err := writeReceipt(receiptPath, parsed, args, output, b, actualRows); err != nil {
			emit(stdout, "FAIL: could not write PASS receipt: "+err.Error())
			return 1
		}
		emit(stdout, "RECEIPT: "+receiptPath)
	}
	return code
}

// csvLine is csv_line: one CRLF-terminated record.
func csvLine(fields []string) string {
	parts := make([]string, len(fields))
	for i, field := range fields {
		if strings.ContainsAny(field, ",\"\r\n") {
			parts[i] = `"` + strings.ReplaceAll(field, `"`, `""`) + `"`
		} else {
			parts[i] = field
		}
	}
	return strings.Join(parts, ",") + "\r\n"
}

func csvText(header []string, rows [][]string) string {
	var b strings.Builder
	b.WriteString(csvLine(header))
	for _, r := range rows {
		b.WriteString(csvLine(r))
	}
	return b.String()
}

// exportFile is one CSV to write.
type exportFile struct {
	name    string
	content string
}

// exportTables is export_tables: the three CSV files and the card, atom and
// sole-provider counts.
func exportTables(canonText string, cardTexts []string) ([]exportFile, int, int, int, error) {
	canonHeader := headers["canon"]
	cardHeader := headers["mechanism-cards"]
	canonRows, err := parseTable(canonText, canonHeader)
	if err != nil {
		return nil, 0, 0, 0, err
	}
	canon := make([][]string, len(canonRows))
	for i, r := range canonRows {
		canon[i] = r.cells
	}
	var cards [][]string
	for _, text := range cardTexts {
		cardRows, err := parseTable(text, cardHeader)
		if err != nil {
			return nil, 0, 0, 0, err
		}
		for _, r := range cardRows {
			cards = append(cards, r.cells)
		}
	}
	if len(canon) == 0 || len(cards) == 0 {
		return nil, 0, 0, 0, newReportError("ERROR: canon & mechanism cards must contain data rows")
	}

	canonScope := indexOfHeader(canonHeader, "Scope")
	canonDomain := indexOfHeader(canonHeader, "Domain")
	canonAtomID := indexOfHeader(canonHeader, "Atom ID")
	canonAtom := indexOfHeader(canonHeader, "Atom")
	cardScope := indexOfHeader(cardHeader, "Scope")
	cardDomain := indexOfHeader(cardHeader, "Domain")
	cardAtomID := indexOfHeader(cardHeader, "Atom ID")
	cardRepo := indexOfHeader(cardHeader, "Repository")
	cardPlatform := indexOfHeader(cardHeader, "Platform")
	cardStatus := indexOfHeader(cardHeader, "Status")

	canonKeys := newTupleSet()
	for _, r := range canon {
		if canonKeys.has(r[canonScope], r[canonDomain], r[canonAtomID]) {
			return nil, 0, 0, 0, newReportError("ERROR: duplicate canon tuple")
		}
		canonKeys.add(r[canonScope], r[canonDomain], r[canonAtomID])
	}

	cardKeys := newTupleSet()
	for _, r := range cards {
		atomKey := []string{r[cardScope], r[cardDomain], r[cardAtomID]}
		if !canonKeys.has(atomKey...) {
			return nil, 0, 0, 0, newReportError("ERROR: card references unknown canon tuple: %s", pyTuple(atomKey))
		}
		cardKey := append(append([]string{}, atomKey...), r[cardRepo], r[cardPlatform])
		if cardKeys.has(cardKey...) {
			return nil, 0, 0, 0, newReportError("ERROR: duplicate mechanism card: %s", pyTuple(cardKey))
		}
		cardKeys.add(cardKey...)
	}

	statusOf := func(r []string) string { return strings.ToUpper(r[cardStatus]) }

	var summaryRows [][]string
	soleProviderCount := 0
	for _, atom := range canon {
		observedSet := map[string]bool{}
		unclear, notFound := 0, 0
		for _, r := range cards {
			if r[cardScope] != atom[canonScope] || r[cardDomain] != atom[canonDomain] || r[cardAtomID] != atom[canonAtomID] {
				continue
			}
			switch statusOf(r) {
			case "OBSERVED":
				observedSet[r[cardRepo]] = true
			case "UNCLEAR":
				unclear++
			case "NOT FOUND":
				notFound++
			}
		}
		observed := sortedKeys(observedSet)
		sole := ""
		if len(observed) == 1 {
			sole = observed[0]
			soleProviderCount++
		}
		summaryRows = append(summaryRows, []string{
			atom[canonScope], atom[canonDomain], atom[canonAtomID], atom[canonAtom],
			strings.Join(observed, ";"), strconv.Itoa(len(observed)), strconv.Itoa(unclear), strconv.Itoa(notFound), sole,
		})
	}

	domainSet := newTupleSet()
	for _, r := range canon {
		domainSet.add(r[canonScope], r[canonDomain])
	}
	domainKeys := domainSet.sorted()
	repoSet := map[string]bool{}
	for _, r := range cards {
		repoSet[r[cardRepo]] = true
	}
	var coverageRows [][]string
	for _, repo := range sortedKeys(repoSet) {
		values := []string{repo}
		for _, sd := range domainKeys {
			observed, unclear := 0, 0
			for _, r := range cards {
				if r[cardRepo] != repo || r[cardScope] != sd[0] || r[cardDomain] != sd[1] {
					continue
				}
				switch statusOf(r) {
				case "OBSERVED":
					observed++
				case "UNCLEAR":
					unclear++
				}
			}
			values = append(values, strconv.Itoa(observed), strconv.Itoa(unclear))
		}
		coverageRows = append(coverageRows, values)
	}
	coverageHeader := []string{"repository"}
	for _, sd := range domainKeys {
		coverageHeader = append(coverageHeader, sd[0]+" :: "+sd[1]+" observed", sd[0]+" :: "+sd[1]+" unresolved")
	}

	files := []exportFile{
		{cardsFile, csvText(cardHeader, cards)},
		{summaryFile, csvText(summaryHeader, summaryRows)},
		{coverageFile, csvText(coverageHeader, coverageRows)},
	}
	return files, len(cards), len(canon), soleProviderCount, nil
}

// exportArgs is the (canon, out_dir, cards) triple parse_export_args returns.
type exportArgs struct {
	canon  *string
	outDir *string
	cards  []string
}

func parseExportArgs(args []string) (*exportArgs, string) {
	parsed := &exportArgs{}
	for i := 0; i < len(args); {
		arg := args[i]
		switch arg {
		case "--canon":
			parsed.canon = optionValue(args, i)
			i += 2
		case "--out-dir":
			parsed.outDir = optionValue(args, i)
			i += 2
		case "--cards":
			i++
			for i < len(args) && !strings.HasPrefix(args[i], "--") {
				parsed.cards = append(parsed.cards, args[i])
				i++
			}
		default:
			return nil, "error: unrecognized argument: " + arg
		}
	}
	return parsed, ""
}

// mkdirMessage is io_message for a failed os.mkdir: Windows reports the Win32
// error there, other systems the errno.
func mkdirMessage(err error) string {
	if runtime.GOOS == "windows" {
		var errno syscall.Errno
		if errors.As(err, &errno) {
			return osError(strings.TrimRight(errno.Error(), ". \r\n"), int(errno))
		}
	}
	return ioMessage(err)
}

// makeDirs is os.makedirs(path, exist_ok=True).
func makeDirs(path string) error {
	if path == "" {
		if runtime.GOOS == "windows" {
			return newReportError("%s", osError("The system cannot find the path specified", 3))
		}
		return newReportError("%s", osError("No such file or directory", 2))
	}
	if err := os.MkdirAll(path, 0o777); err != nil {
		if info, statErr := os.Stat(path); statErr == nil && !info.IsDir() {
			if runtime.GOOS == "windows" {
				return newReportError("%s", osError("Cannot create a file when that file already exists", 183))
			}
			return newReportError("%s", osError("File exists", 17))
		}
		return newReportError("%s", mkdirMessage(err))
	}
	return nil
}

// exportCommand is export_command.
func exportCommand(args []string, stdout, stderr io.Writer) int {
	parsed, problem := parseExportArgs(args)
	if problem != "" {
		emit(stderr, problem)
		emit(stderr, exportUsage)
		return 2
	}
	if parsed.canon == nil || parsed.outDir == nil || len(parsed.cards) == 0 {
		emit(stderr, exportUsage)
		return 2
	}
	canon, outDir := *parsed.canon, *parsed.outDir
	canonText, err := readText(canon)
	if err != nil {
		emit(stderr, fmt.Sprintf("ERROR: cannot read canon %s: %s", canon, err.Error()))
		return 1
	}
	var cardTexts []string
	for _, path := range parsed.cards {
		text, err := readText(path)
		if err != nil {
			emit(stderr, fmt.Sprintf("ERROR: cannot read cards %s: %s", path, err.Error()))
			return 1
		}
		cardTexts = append(cardTexts, text)
	}
	files, cardCount, atomCount, soleCount, err := exportTables(canonText, cardTexts)
	if err != nil {
		emit(stderr, err.Error())
		return 1
	}
	if err := makeDirs(outDir); err != nil {
		emit(stderr, fmt.Sprintf("ERROR: cannot create %s: %s", outDir, err.Error()))
		return 1
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(outDir, f.name), []byte(f.content), 0o666); err != nil {
			emit(stderr, fmt.Sprintf("ERROR: cannot write %s: %s", f.name, ioMessage(err)))
			return 1
		}
	}
	emit(stdout, fmt.Sprintf("PASS: exported %d cards, %d atoms, %d sole-provider atoms to %s", cardCount, atomCount, soleCount, outDir))
	return 0
}

// Run is lg-foundation's main: it returns the process exit status.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		emit(stderr, usage)
		return 2
	}
	command := args[0]
	switch command {
	case "-h", "--help", "help":
		emit(stdout, usage)
		return 0
	case "validate-atom-report":
		return validateCommand(args[1:], stdout, stderr)
	case "export-analytics":
		return exportCommand(args[1:], stdout, stderr)
	}
	emit(stderr, fmt.Sprintf("lg-foundation: unknown command `%s`", command))
	emit(stderr, usage)
	return 2
}
