package hooks

import (
	"slices"
	"strings"
)

// This file reads a shell command as the code it runs, apart from the data it
// carries. The blocking rules of gate_rules.go match what a command executes;
// a quoted message, a comment or a document written through a here-document is
// data, and the same words in it decide nothing. What the shell hands to
// another shell (a sh -c payload, an eval argument, a document or here-string
// fed to one, data piped into one) is read again as code.

// hgExecText is the executable syntax of one command text.
type hgExecText struct {
	// shell holds the bare text of the command and of every shell payload in it.
	shell []string
	// entries are the commands of the payloads that ParseShellEntries leaves
	// out: here-document bodies and here-strings that an interpreter runs,
	// eval arguments and find -exec commands.
	entries []ShellEntry
	// husky is set when an assignment word turns HUSKY off.
	husky bool
	seen  map[string]bool
}

func hgExecView(text string, entries []ShellEntry) hgExecText {
	v := hgExecText{seen: map[string]bool{}}
	v.scan(text, entries, 0)
	return v
}

var hgHuskyOff = hgRx(`(?i)^HUSKY\s*=\s*0\b`)

var hgEnvSetters = hgSet("export", "declare", "typeset", "readonly", "local", "setenv")

// hgHuskyOffIn reports a command that turns the hook runner off through the
// environment: as an assignment word or an env argument before the command, or
// as an argument of export and its kind. The values are read, so a quoted word
// is the same assignment; the same words later in another command (a commit
// message) are data.
func hgHuskyOffIn(cmd []hgWord) bool {
	lead, setter, wrapper := true, false, ""
	for i := 0; i < len(cmd); i++ {
		w := cmd[i]
		if lead {
			if hgHuskyOff.MatchString(w.value) {
				return true
			}
			if hgShellLead[w.rebuilt] {
				continue
			}
			name := strings.ToLower(hgExeName(w.value))
			if strings.HasPrefix(w.value, "-") {
				// A wrapper option that takes a value (env -u NAME) takes the next word.
				if hgWrapperValueFlags[wrapper][w.value] {
					i++
				}
				continue
			}
			if hgAssign.MatchString(w.value) {
				continue
			}
			if hgWrappers[name] {
				wrapper = name
				continue
			}
			lead, setter = false, hgEnvSetters[name]
			continue
		}
		if setter && hgHuskyOff.MatchString(w.value) {
			return true
		}
	}
	return false
}

// hgSubstitutions lists the command substitutions the shell expands in text:
// $(...) and backtick pairs that are not escaped.
func hgSubstitutions(body string) []string {
	var out []string
	for i := 0; i < len(body); i++ {
		switch {
		case body[i] == '\\':
			i++
		case body[i] == '$' && i+1 < len(body) && body[i+1] == '(':
			k := matchingShell(body, i+1, '(', ')')
			out = append(out, body[i+2:k])
			i = k
		case body[i] == '`':
			k := len(body)
			for q := i + 1; q < len(body); q++ {
				if body[q] == '\\' {
					q++
				} else if body[q] == '`' {
					k = q
					break
				}
			}
			out = append(out, body[i+1:k])
			i = k
		}
	}
	return out
}

// hgPipeToCode finds a pipe whose receiving command may take its program from
// standard input. Group 2 is the command word, group 3 its arguments.
var hgPipeToCode = hgRx(`\|&?\s*((?:(?:sudo|env|command|exec|nohup|time|nice)\s+(?:-\S+\s+)*)*)([A-Za-z][\w.+-]*|\.)([^|;&\n)\x60]*)`)

func (v *hgExecText) scan(text string, entries []ShellEntry, depth int) {
	if v.seen["s:"+text] || depth > hgMaxNest {
		return
	}
	v.seen["s:"+text] = true
	stripped, docs := hgSplitHeredocs(text)
	lx := hgLex(stripped)
	v.shell = append(v.shell, lx.bare)
	for _, cmd := range lx.cmds {
		if hgHuskyOffIn(cmd) {
			v.husky = true
		}
	}
	if entries == nil {
		entries = ParseShellEntries(text)
		v.entries = append(v.entries, entries...)
	}
	for _, e := range entries {
		v.code(e, depth)
	}
	for _, h := range lx.here {
		var rebuilt []string
		for _, w := range h.cmd {
			rebuilt = append(rebuilt, w.rebuilt)
		}
		if es := hgParseShell(strings.Join(rebuilt, " "), hgMaxNest); len(es) > 0 {
			v.fed(es[0], h.value, depth)
		}
	}
	for _, d := range docs {
		es := hgParseShell(d.line[:d.pos], hgMaxNest)
		if len(es) > 0 {
			v.fed(es[len(es)-1], d.body, depth)
		} else if es = hgParseShell(d.line, hgMaxNest); len(es) > 0 {
			v.fed(es[0], d.body, depth)
		}
	}
	// A here-document whose end marker is not quoted is expanded: a command
	// substitution in it runs, whatever the document is written to.
	for _, d := range docs {
		if !d.quoted {
			for _, sub := range hgSubstitutions(d.body) {
				v.payload(sub, depth)
			}
		}
	}
	// What is piped into a program reader is code: the documents, here-strings
	// and echoed or printed words that feed it are read as commands, and the
	// whole text is read as it was before data was set apart.
	if langs := hgPipedCode(lx.bare); len(langs) > 0 {
		if !v.seen["r:"+text] {
			v.seen["r:"+text] = true
			v.shell = append(v.shell, text)
		}
		var data []string
		for _, d := range docs {
			data = append(data, d.body)
		}
		for _, h := range lx.here {
			data = append(data, h.value)
		}
		for _, e := range entries {
			if e.Exe == "echo" || e.Exe == "printf" {
				data = append(data, strings.NewReplacer(`\n`, "\n", `\t`, " ").Replace(strings.Join(e.Argv, " ")))
			}
		}
		for _, d := range data {
			for _, lang := range langs {
				if hgShellish(lang) {
					v.payload(d, depth)
				}
			}
		}
	}
}

// fed handles a document or here-string handed to a command: when the command
// reads standard input as its program, the data is that program.
func (v *hgExecText) fed(e ShellEntry, data string, depth int) {
	if !hgStdinIsProgram(e.Exe, e.Argv) {
		return
	}
	if hgShellish(hgLang(e.Exe)) {
		v.payload(data, depth)
	}
}

func (v *hgExecText) payload(text string, depth int) {
	v.scan(text, nil, depth+1)
}

// code reads the code a command runs from its own arguments.
func (v *hgExecText) code(e ShellEntry, depth int) {
	if lang, program, ok := hgInlineProgram(e); ok && hgShellish(lang) {
		v.payload(program, depth)
	}
	switch e.Exe {
	case "eval":
		v.payload(strings.Join(e.Argv, " "), depth)
	case "ssh":
		// A remote shell runs the words after the host as one command line.
		if i := hgSSHHost(e.Argv); i >= 0 && i+1 < len(e.Argv) {
			v.payload(strings.Join(e.Argv[i+1:], " "), depth)
		}
	case "win":
		// The Windows bridge runs its argument as a command line there; a
		// trailing stray quote (win "rd /s /q C:\") is dropped.
		v.payload(strings.TrimRight(strings.Join(e.Argv, " "), "\"'"), depth)
	case "find":
		for i, a := range e.Argv {
			switch a {
			case "-exec", "-execdir", "-ok", "-okdir":
				j := i + 1
				for j < len(e.Argv) && e.Argv[j] != ";" && e.Argv[j] != "+" {
					j++
				}
				v.payload(hgQuoteJoin(e.Argv[i+1:j]), depth)
			}
		}
	case "git":
		if g := hgGitPartsOf(e); g.sub == "submodule" {
			if at := slices.Index(g.args, "foreach"); at >= 0 {
				words := g.args[at+1:]
				for len(words) > 0 && strings.HasPrefix(words[0], "-") {
					words = words[1:]
				}
				v.payload(hgCommandLine(words), depth)
			}
		}
	case "xcrun":
		if at := slices.Index(e.Argv, "git"); at >= 0 && len(hgDropValues(e.Argv[:at], hgSet("--sdk", "-sdk", "--toolchain", "-toolchain"))) == 0 {
			v.payload(hgQuoteJoin(e.Argv[at:]), depth)
		}
	case "su":
		for i := 0; i+1 < len(e.Argv); i++ {
			if e.Argv[i] == "-c" || e.Argv[i] == "--command" {
				v.payload(e.Argv[i+1], depth)
			}
		}
	}
}

// hgCommandLine is the command a shell is given as its last words: one word is
// the text itself, and several keep the bounds the quotes gave them.
func hgCommandLine(words []string) string {
	if len(words) == 1 {
		return words[0]
	}
	return hgQuoteJoin(words)
}

func hgQuoteJoin(words []string) string {
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
	}
	return strings.Join(quoted, " ")
}

// hgPipedCode names the kind of each interpreter a pipe feeds that runs what it
// reads.
func hgPipedCode(bare string) []string {
	var langs []string
	for _, m := range hgPipeToCode.FindAllStringSubmatch(bare, -1) {
		exe := strings.ToLower(hgExeName(m[2]))
		if hgStdinIsProgram(exe, strings.Fields(m[3])) {
			langs = append(langs, hgLang(exe))
		}
	}
	return langs
}

var hgPythonName = hgRx(`^(?:python[0-9.]*|py|pypy[0-9.]*)$`)

// hgLang names the kind of interpreter an executable is: shell, pwsh, cmd,
// python, js, ruby, perl, php, or iex. It is empty for anything else.
func hgLang(exe string) string {
	if hgPythonName.MatchString(exe) {
		return "python"
	}
	switch exe {
	case "sh", "bash", "zsh", "dash", "ksh", "ash":
		return "shell"
	case "pwsh", "powershell":
		return "pwsh"
	case "cmd":
		return "cmd"
	case "node", "nodejs", "deno", "bun":
		return "js"
	case "ruby", "perl", "php":
		return exe
	case "iex", "invoke-expression":
		return "iex"
	case "source", ".":
		return "shell"
	}
	return ""
}

func hgShellish(lang string) bool { return lang == "shell" || lang == "pwsh" || lang == "cmd" }

var (
	hgShellInline  = hgRx(`^-[a-zA-Z]*c$`)
	hgPythonInline = hgRx(`^-[A-Za-z]*c$`)
	hgScriptInline = hgRx(`^-[A-Za-z]*[eE]$`)
)

// hgInlineFlag reports a flag whose next word is the program itself.
func hgInlineFlag(lang, flag string) bool {
	f := strings.ToLower(flag)
	switch lang {
	case "shell":
		return hgShellInline.MatchString(flag)
	case "pwsh":
		return f == "-c" || f == "-command"
	case "cmd":
		return f == "/c" || f == "/k"
	case "python":
		return hgPythonInline.MatchString(flag)
	case "js":
		return flag == "-e" || flag == "--eval" || flag == "-p" || flag == "--print" || flag == "-pe" || flag == "-ep"
	case "ruby", "perl":
		return hgScriptInline.MatchString(flag)
	case "php":
		return flag == "-r"
	}
	return false
}

// hgSourceFlag reports a flag that names where the program is, other than
// standard input: a module, a file or an encoded command.
func hgSourceFlag(lang, flag string) bool {
	f := strings.ToLower(flag)
	switch lang {
	case "python":
		return flag == "-m"
	case "pwsh":
		return f == "-f" || f == "-file" || f == "-e" || f == "-ec" || f == "-enc" || f == "-encodedcommand"
	case "php":
		return flag == "-f"
	}
	return false
}

var hgValueFlags = map[string]map[string]bool{
	"shell":  hgSet("-o", "+o", "-O", "+O", "--rcfile", "--init-file"),
	"python": hgSet("-W", "-X"),
	"js":     hgSet("-r", "--require", "--import", "--loader", "--input-type"),
	"ruby":   hgSet("-I", "-r", "-C"),
	"perl":   hgSet("-I"),
	"php":    hgSet("-d"),
	"pwsh":   hgSet("-executionpolicy", "-ep", "-workingdirectory", "-wd", "-version", "-v", "-outputformat", "-of", "-inputformat", "-if", "-windowstyle", "-w", "-configurationname", "-config"),
}

func hgValueFlag(lang, flag string) bool {
	if lang == "pwsh" {
		flag = strings.ToLower(flag)
	}
	return hgValueFlags[lang][flag]
}

// hgTakesRest reports a shell whose command flag takes every word after it:
// cmd /c git status, pwsh -Command git status.
func hgTakesRest(lang string) bool { return lang == "cmd" || lang == "pwsh" }

// hgInlineProgram returns the program an interpreter is given in its own
// arguments (-c, -e, --eval, -r, /c, -Command).
func hgInlineProgram(e ShellEntry) (lang, program string, ok bool) {
	lang = hgLang(e.Exe)
	if lang == "" || lang == "iex" {
		return "", "", false
	}
	if lang == "js" && (e.Exe == "deno" || e.Exe == "bun") && len(e.Argv) > 1 && e.Argv[0] == "eval" {
		return lang, e.Argv[1], true
	}
	for i := 0; i < len(e.Argv); i++ {
		a := e.Argv[i]
		switch {
		case hgInlineFlag(lang, a):
			if i+1 < len(e.Argv) {
				if hgTakesRest(lang) {
					return lang, hgCommandLine(e.Argv[i+1:]), true
				}
				return lang, e.Argv[i+1], true
			}
			return "", "", false
		case hgSourceFlag(lang, a), !strings.HasPrefix(a, "-") && !(lang == "cmd" && strings.HasPrefix(a, "/")) && !(lang == "shell" && strings.HasPrefix(a, "+")):
			return "", "", false
		case hgValueFlag(lang, a):
			i++
		}
	}
	return "", "", false
}

// hgStdinIsProgram decides whether a command reads its standard input as
// program text, as `sh`, `python3` and `python3 -` do, or as data, as `python3
// -c "..."`, `python3 script.py` and `python3 -m json.tool` do.
func hgStdinIsProgram(exe string, argv []string) bool {
	lang := hgLang(exe)
	switch lang {
	case "":
		return false
	case "iex":
		return true
	}
	if exe == "source" || exe == "." {
		// They run a file; only standard input is a program read from the pipe.
		for _, a := range argv {
			if a == "-" || a == "/dev/stdin" || a == "/dev/fd/0" {
				return true
			}
		}
		return false
	}
	sawS := false
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		switch {
		case a == "-" || a == "/dev/stdin" || a == "/dev/fd/0":
			return true
		case a == "--":
			// After -s the words that follow are the program's arguments.
			return sawS || i+1 >= len(argv)
		case lang == "cmd" && strings.HasPrefix(a, "/"):
			if hgInlineFlag(lang, a) {
				return false
			}
		case !strings.HasPrefix(a, "-") && !(lang == "shell" && strings.HasPrefix(a, "+")):
			return sawS
		case hgInlineFlag(lang, a), hgSourceFlag(lang, a):
			// pwsh -Command - reads the command from standard input.
			return lang == "pwsh" && hgInlineFlag(lang, a) && i+1 < len(argv) && argv[i+1] == "-"
		case lang == "shell" && a == "-s":
			sawS = true
		case hgValueFlag(lang, a):
			i++
		}
	}
	return lang != "cmd"
}

// ---- destructive operations, by what they act on ---------------------------

// hgSSHValueFlags are ssh options that take the next word as their value.
var hgSSHValueFlags = hgSet("-b", "-c", "-D", "-E", "-e", "-F", "-I", "-i", "-J", "-L", "-l", "-m", "-O", "-o", "-p", "-Q", "-R", "-S", "-W", "-w")

// hgSSHHost is the index of the host word in ssh's arguments, or -1.
func hgSSHHost(argv []string) int {
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		switch {
		case a == "--":
			if i+1 < len(argv) {
				return i + 1
			}
			return -1
		case hgSSHValueFlags[a]:
			i++
		case strings.HasPrefix(a, "-"):
		default:
			return i
		}
	}
	return -1
}

// ---- inline decoders, links, SQLite ----------------------------------------

var hgSqliteDot = hgSet(".tables", ".table", ".schema", ".indexes", ".indices", ".databases", ".headers", ".header", ".mode", ".width",
	".separator", ".nullvalue", ".help", ".show", ".dbinfo", ".fullschema", ".timer", ".print", ".stats", ".bail", ".echo", ".eqp", ".explain", ".dump")
var hgSqliteFlags = hgSet("-readonly", "-batch", "-header", "-noheader", "-csv", "-column", "-json", "-line", "-list", "-html", "-table",
	"-markdown", "-box", "-quote", "-ascii", "-tabs", "-echo", "-bail", "-stats", "-version", "-help", "-safe")
var hgSqliteValueFlags = hgSet("-separator", "-nullvalue", "-newline", "-mmap", "-vfs")
var hgSqliteWrite = hgRx(`\b(?:insert|update|delete|drop|create|alter|attach|detach|vacuum|reindex|analyze|load_extension|writefile|readfile|fts3_tokenizer)\b|\bedit\s*\(|\breplace\s+into\b`)
var hgSqliteStart = hgRx(`^(?:select|with|values|explain)\b|^pragma\s+(?:\w+\.)?(?:table_info|table_xinfo|table_list|index_list|index_info|index_xinfo|foreign_key_list|database_list|integrity_check|quick_check|compile_options|function_list|collation_list|page_count|freelist_count)\b[^=]*$`)

// hgSqliteReadOnly reports a sqlite3 call that provably only reads one
// database: -readonly, a database operand, and nothing but queries and the
// dot-commands that print. A dot-command that starts a process or writes a
// file, ATTACH, a write and any option it does not know are outside it.
func hgSqliteReadOnly(argv []string) bool {
	readonly, db := false, ""
	var rest []string
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		if db == "" && strings.HasPrefix(a, "-") && a != "-" {
			f := "-" + strings.TrimLeft(a, "-")
			switch {
			case f == "-readonly":
				readonly = true
			case f == "-cmd":
				if i+1 >= len(argv) || !hgSqliteSafe(argv[i+1]) {
					return false
				}
				i++
			case hgSqliteValueFlags[f]:
				i++
			case hgSqliteFlags[f]:
			default:
				return false
			}
			continue
		}
		if db == "" {
			db = a
			continue
		}
		rest = append(rest, a)
	}
	if !readonly || db == "" || len(rest) == 0 {
		return false
	}
	for _, r := range rest {
		if !hgSqliteSafe(r) {
			return false
		}
	}
	return true
}

func hgSqliteSafe(input string) bool {
	var sql []string
	for _, line := range strings.Split(input, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, ".") {
			if !hgSqliteDot[strings.ToLower(strings.Fields(t)[0])] {
				return false
			}
			continue
		}
		sql = append(sql, line)
	}
	code, ok := hgSqliteCode(strings.Join(sql, "\n"))
	if !ok || hgSqliteWrite.MatchString(code) {
		return false
	}
	for _, stmt := range strings.Split(code, ";") {
		if s := strings.TrimSpace(stmt); s != "" && !hgSqliteStart.MatchString(s) {
			return false
		}
	}
	return true
}

// hgSqliteCode lowercases SQL and blanks its comments and quoted text; ok is
// false for text that does not close a quote.
func hgSqliteCode(sql string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(sql); {
		c := sql[i]
		switch {
		case c == '-' && i+1 < len(sql) && sql[i+1] == '-':
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(sql) && sql[i+1] == '*':
			k := strings.Index(sql[i+2:], "*/")
			if k < 0 {
				return "", false
			}
			i += k + 4
		case c == '\'' || c == '"' || c == '`' || c == '[':
			closer := c
			if c == '[' {
				closer = ']'
			}
			j := i + 1
			for j < len(sql) {
				if sql[j] == closer {
					if closer != ']' && j+1 < len(sql) && sql[j+1] == closer {
						j += 2
						continue
					}
					break
				}
				j++
			}
			if j >= len(sql) {
				return "", false
			}
			b.WriteString(`""`)
			i = j + 1
		default:
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), true
}
