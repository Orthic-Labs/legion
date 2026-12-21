package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

func jsonBody(in ToolReadInput) ([]byte, error) {
	body, err := reportBody(in)
	if err == nil && string(body) == "null" {
		return nil, errors.New("the tool printed a null report")
	}
	return body, err
}

func reportBody(in ToolReadInput) ([]byte, error) {
	body := bytes.TrimSpace(in.Stdout)
	if in.Inv.Output != "" {
		if in.Inv.Output == "stderr" {
			body = bytes.TrimSpace(in.Stderr)
		} else {
			body = bytes.TrimSpace(in.File)
		}
	}
	if len(body) == 0 {
		return nil, errors.New("the tool printed no report")
	}
	return body, nil
}

func exitMatchesFindings(in ToolReadInput, found int) error {
	if (in.Exit != 0) != (found > 0) {
		return fmt.Errorf("exit status %d does not match %d findings", in.Exit, found)
	}
	return nil
}

func readGitleaks(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	var leaks []gitleaksLeak
	if err := json.Unmarshal(body, &leaks); err != nil {
		return nil, fmt.Errorf("gitleaks report is not a JSON array: %w", err)
	}
	if err := exitMatchesFindings(in, len(leaks)); err != nil {
		return nil, err
	}
	var out []ToolFinding
	for _, l := range leaks {
		if gitleaksDigest(in, l) {
			continue
		}
		message := l.Description
		if l.Commit != "" {
			message += " (commit " + l.Commit[:min(8, len(l.Commit))] + ")"
		}
		out = append(out, newToolFinding("gitleaks", l.RuleID, "high", in.relative(l.File), l.StartLine, message))
	}
	return out, nil
}

// gitleaksDigestRe is a quoted value of exactly 64 hex characters.
var gitleaksDigestRe = regexp.MustCompile(`["']([0-9a-fA-F]{64})["']`)

// gitleaksDigest reports a generic-api-key finding whose secret is exactly 64 hex characters: a pinned SHA-256 digest,
// not a credential. The report is redacted, so the value is read from the frozen line the report names. Git-history
// findings are kept: their commit is not the frozen tree, so the line cannot be read safely.
type gitleaksLeak struct {
	RuleID      string
	Description string
	File        string
	StartLine   int
	EndLine     int
	StartColumn int
	EndColumn   int
	Commit      string
}

func gitleaksDigest(in ToolReadInput, l gitleaksLeak) bool {
	if l.RuleID != "generic-api-key" || l.Commit != "" || l.StartLine < 1 || l.StartLine != l.EndLine || !filepath.IsLocal(filepath.FromSlash(l.File)) {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(in.Root, filepath.FromSlash(l.File)))
	if err != nil {
		return false
	}
	lines := strings.Split(string(raw), "\n")
	if l.StartLine > len(lines) {
		return false
	}
	line := lines[l.StartLine-1]
	// Gitleaks' span runs from the key name to the value, so the digest is the quoted value that lies inside it.
	start, end := max(l.StartColumn-1, 0), min(l.EndColumn, len(line))
	for _, m := range gitleaksDigestRe.FindAllStringSubmatchIndex(line, -1) {
		if m[2] >= start && m[2] < end {
			return true
		}
	}
	return false
}

func readJscpd(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	var report struct {
		Duplicates *[]struct {
			Lines     int
			FirstFile struct {
				Name  string
				Start int
			}
			SecondFile struct {
				Name  string
				Start int
			}
		}
	}
	if err := json.Unmarshal(body, &report); err != nil || report.Duplicates == nil {
		return nil, errors.New("jscpd report has no duplicates list")
	}
	var out []ToolFinding
	for _, d := range *report.Duplicates {
		msg := fmt.Sprintf("%d duplicated lines, also in %s:%d", d.Lines, d.SecondFile.Name, d.SecondFile.Start)
		out = append(out, newToolFinding("jscpd", "duplicated-block", "low", in.relative(d.FirstFile.Name), d.FirstFile.Start, msg))
	}
	return out, nil
}

func readKnip(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		return nil, fmt.Errorf("knip report is not a JSON object: %w", err)
	}
	_, hasFiles := top["files"]
	_, hasIssues := top["issues"]
	if !hasFiles && !hasIssues {
		return nil, errors.New("knip report has neither files nor issues")
	}
	var out []ToolFinding
	var files []string
	if raw, ok := top["files"]; ok {
		if err := json.Unmarshal(raw, &files); err != nil {
			return nil, fmt.Errorf("knip files list: %w", err)
		}
	}
	for _, f := range files {
		out = append(out, newToolFinding("knip", "unused-file", "low", in.relative(f), 0, "the file is not used"))
	}
	var issues []map[string]json.RawMessage
	if raw, ok := top["issues"]; ok {
		if err := json.Unmarshal(raw, &issues); err != nil {
			return nil, fmt.Errorf("knip issues list: %w", err)
		}
	}
	for _, issue := range issues {
		var file string
		if raw, ok := issue["file"]; ok {
			_ = json.Unmarshal(raw, &file)
		}
		kinds := make([]string, 0, len(issue))
		for k := range issue {
			if k != "file" && k != "owners" {
				kinds = append(kinds, k)
			}
		}
		sort.Strings(kinds)
		for _, kind := range kinds {
			var items []struct {
				Name string
				Line int
			}
			if json.Unmarshal(issue[kind], &items) != nil {
				continue
			}
			for _, it := range items {
				out = append(out, newToolFinding("knip", "unused-"+kind, "low", in.relative(file), it.Line, it.Name))
			}
		}
	}
	return out, nil
}

var tscLine = regexp.MustCompile(`^(.+?)\((\d+),\d+\): (error|warning) (TS\d+): (.*)$`)

func readTsc(in ToolReadInput) ([]ToolFinding, error) {
	var out []ToolFinding
	for _, line := range strings.Split(string(in.Stdout), "\n") {
		if m := tscLine.FindStringSubmatch(strings.TrimRight(line, "\r")); m != nil {
			n, _ := strconv.Atoi(m[2])
			out = append(out, newToolFinding("tsc", m[4], m[3], in.relative(m[1]), n, m[5]))
		}
	}
	if in.Exit == 0 && len(out) == 0 {
		return nil, nil
	}
	if in.Exit != 0 && len(out) == 0 {
		return nil, errors.New("tsc failed and printed no diagnostic Legion can read")
	}
	return out, nil
}

var (
	mypyLine    = regexp.MustCompile(`^(.+?):(\d+):\d+: (error|warning): (.*?)(?:  \[([\w-]+)\])?$`)
	mypyFound   = regexp.MustCompile(`^Found (\d+) errors? in `)
	mypySuccess = regexp.MustCompile(`^Success: no issues found in `)
)

func readMypy(in ToolReadInput) ([]ToolFinding, error) {
	var out []ToolFinding
	declared, success := -1, false
	for _, line := range strings.Split(string(in.Stdout), "\n") {
		line = strings.TrimRight(line, "\r")
		if m := mypyLine.FindStringSubmatch(line); m != nil {
			n, _ := strconv.Atoi(m[2])
			rule := m[5]
			if rule == "" {
				rule = "mypy"
			}
			out = append(out, newToolFinding("mypy", rule, m[3], in.relative(m[1]), n, m[4]))
		} else if m := mypyFound.FindStringSubmatch(line); m != nil {
			declared, _ = strconv.Atoi(m[1])
		} else if mypySuccess.MatchString(line) {
			success = true
		}
	}
	switch {
	case in.Exit == 0 && success && len(out) == 0:
		return nil, nil
	case in.Exit == 1 && declared > 0 && declared == len(out):
		return out, nil
	case in.Exit == 2 && len(in.Inv.Files) == 1 && declared > 0 && declared == len(out) && !slices.ContainsFunc(out, func(f ToolFinding) bool { return f.Title != "syntax" }):
		// Mypy exits 2 when a file does not parse and checks nothing further. For a single file that report is complete.
		return out, nil
	}
	return nil, fmt.Errorf("mypy summary does not match its diagnostics (%d parsed, %d declared)", len(out), declared)
}

func readRuff(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Code     string
		Message  string
		Filename string
		Location struct{ Row int }
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("ruff report is not a JSON array: %w", err)
	}
	if err := exitMatchesFindings(in, len(rows)); err != nil {
		return nil, err
	}
	var out []ToolFinding
	for _, r := range rows {
		out = append(out, newToolFinding("ruff", r.Code, "warning", in.relative(r.Filename), r.Location.Row, r.Message))
	}
	return out, nil
}

func readBiome(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	start := bytes.IndexByte(body, '{')
	if start < 0 {
		return nil, errors.New("biome printed no JSON object")
	}
	var report struct {
		Diagnostics *[]struct {
			Category    string
			Severity    string
			Description string
			Location    struct {
				Path json.RawMessage
			}
		}
	}
	if err := json.NewDecoder(bytes.NewReader(body[start:])).Decode(&report); err != nil || report.Diagnostics == nil {
		return nil, errors.New("biome report has no diagnostics list")
	}
	var out []ToolFinding
	for _, d := range *report.Diagnostics {
		var file string
		var wrapped struct{ File string }
		if json.Unmarshal(d.Location.Path, &file) != nil {
			if json.Unmarshal(d.Location.Path, &wrapped) == nil {
				file = wrapped.File
			}
		}
		out = append(out, newToolFinding("biome", d.Category, d.Severity, in.relative(file), 0, d.Description))
	}
	if in.Exit == 1 && len(out) == 0 {
		return nil, errors.New("biome exited with 1 and listed no diagnostic")
	}
	return out, nil
}

func readSwiftlint(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		File     string
		Line     int
		Severity string
		RuleID   string `json:"rule_id"`
		Reason   string
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("swiftlint report is not a JSON array: %w", err)
	}
	var out []ToolFinding
	for _, r := range rows {
		out = append(out, newToolFinding("swiftlint", r.RuleID, r.Severity, in.relative(r.File), r.Line, r.Reason))
	}
	return out, nil
}

func readHadolint(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Code    string
		File    string
		Level   string
		Line    int
		Message string
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("hadolint report is not a JSON array: %w", err)
	}
	if err := exitMatchesFindings(in, len(rows)); err != nil {
		return nil, err
	}
	var out []ToolFinding
	for _, r := range rows {
		out = append(out, newToolFinding("hadolint", r.Code, r.Level, in.relative(r.File), r.Line, r.Message))
	}
	return out, nil
}

func readActionlint(in ToolReadInput) ([]ToolFinding, error) {
	// The actionlint template emits null for a successful empty input list.
	body, err := reportBody(in)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Message  string
		Filepath string
		Line     int
		Kind     string
	}
	if string(body) != "null" {
		if err := json.Unmarshal(body, &rows); err != nil {
			return nil, fmt.Errorf("actionlint report is not a JSON array: %w", err)
		}
	}
	if err := exitMatchesFindings(in, len(rows)); err != nil {
		return nil, err
	}
	var out []ToolFinding
	for _, r := range rows {
		rule := r.Kind
		if rule == "" {
			rule = "actionlint"
		}
		out = append(out, newToolFinding("actionlint", rule, "warning", in.relative(r.Filepath), r.Line, r.Message))
	}
	return out, nil
}

func readNodeAudit(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	var top struct {
		Vulnerabilities map[string]struct {
			Severity string
			Via      []json.RawMessage
			Range    string
		}
		Advisories map[string]struct {
			ModuleName         string `json:"module_name"`
			Severity           string
			Title              string
			VulnerableVersions string `json:"vulnerable_versions"`
		}
		Metadata json.RawMessage
		Error    json.RawMessage
	}
	if err := json.Unmarshal(body, &top); err != nil {
		return nil, fmt.Errorf("audit report is not JSON: %w", err)
	}
	if len(top.Error) > 0 && string(top.Error) != "null" {
		return nil, errors.New("the audit command reported an error instead of a report")
	}
	manifest := in.relative("package.json")
	var out []ToolFinding
	switch {
	case top.Vulnerabilities != nil:
		names := make([]string, 0, len(top.Vulnerabilities))
		for n := range top.Vulnerabilities {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			v := top.Vulnerabilities[n]
			title := "vulnerable " + n + " " + v.Range
			for _, via := range v.Via {
				var advisory struct{ Title string }
				if json.Unmarshal(via, &advisory) == nil && advisory.Title != "" {
					title = advisory.Title
					break
				}
			}
			out = append(out, newToolFinding("npm-audit", n, v.Severity, manifest, 0, title))
		}
	case top.Advisories != nil:
		ids := make([]string, 0, len(top.Advisories))
		for id := range top.Advisories {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			a := top.Advisories[id]
			out = append(out, newToolFinding("npm-audit", a.ModuleName, a.Severity, manifest, 0, a.Title+" ("+a.VulnerableVersions+")"))
		}
	default:
		return nil, errors.New("audit report has neither vulnerabilities nor advisories")
	}
	return out, nil
}

func readLicenseChecker(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	var rows map[string]struct{ Licenses json.RawMessage }
	if err := json.Unmarshal(body, &rows); err != nil || rows == nil {
		return nil, errors.New("license-checker report is not a JSON object")
	}
	names := make([]string, 0, len(rows))
	for n := range rows {
		names = append(names, n)
	}
	sort.Strings(names)
	manifest := in.relative("package.json")
	flagged := regexp.MustCompile(`(?i)\b(a?gpl|unlicensed|unknown)`)
	var out []ToolFinding
	for _, n := range names {
		license := strings.Trim(string(rows[n].Licenses), `"[]`)
		if flagged.MatchString(license) {
			out = append(out, newToolFinding("license-checker", "license", "low", manifest, 0, n+" is licensed "+license))
		}
	}
	return out, nil
}

func readNodeOutdated(in ToolReadInput) ([]ToolFinding, error) {
	body := bytes.TrimSpace(in.Stdout)
	if len(body) == 0 {
		if in.Exit == 0 {
			return nil, nil
		}
		return nil, errors.New("outdated exited with 1 and printed nothing")
	}
	var rows map[string]struct {
		Current string
		Wanted  string
		Latest  string
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("outdated report is not a JSON object: %w", err)
	}
	if in.Exit == 1 && len(rows) == 0 {
		return nil, errors.New("outdated exited with 1 and listed nothing")
	}
	names := make([]string, 0, len(rows))
	for n := range rows {
		names = append(names, n)
	}
	sort.Strings(names)
	manifest := in.relative("package.json")
	var out []ToolFinding
	for _, n := range names {
		r := rows[n]
		out = append(out, newToolFinding("outdated", n, "low", manifest, 0, fmt.Sprintf("%s is at %s, latest is %s", n, r.Current, r.Latest)))
	}
	return out, nil
}

func readPipAudit(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	type dep struct {
		SkipReason string `json:"skip_reason"`
		Name       string
		Version    string
		Vulns      []struct {
			ID          string
			Description string
		}
	}
	var deps []dep
	var wrapped struct{ Dependencies *[]dep }
	if json.Unmarshal(body, &wrapped) == nil && wrapped.Dependencies != nil {
		deps = *wrapped.Dependencies
	} else if err := json.Unmarshal(body, &deps); err != nil {
		return nil, fmt.Errorf("pip-audit report is not readable: %w", err)
	}
	file := ""
	for i, a := range in.Inv.Args {
		if a == "--requirement" && i+1 < len(in.Inv.Args) {
			file = in.Inv.Args[i+1]
		}
	}
	if in.Inv.Source != "" {
		file = in.Inv.Source
	}
	expected := map[string]bool{}
	for _, pair := range in.Inv.Expected {
		expected[pair] = true
	}
	var out []ToolFinding
	for _, d := range deps {
		name, ok := CanonicalPythonRequirementName(d.Name)
		pair := name + "==" + d.Version
		if !ok || d.SkipReason != "" || d.Version == "" || d.Vulns == nil || len(in.Inv.Expected) > 0 && !expected[pair] {
			return nil, errors.New("pip-audit reported an unexpected, skipped or incomplete package")
		}
		delete(expected, pair)
		for _, v := range d.Vulns {
			out = append(out, newToolFinding("pip-audit", v.ID, "high", in.relative(file), 0, d.Name+" "+d.Version+": "+v.Description))
		}
	}
	if len(expected) > 0 {
		return nil, errors.New("pip-audit omitted a frozen dependency")
	}
	if err := exitMatchesFindings(in, len(out)); err != nil {
		return nil, err
	}
	return out, nil
}

func readCargoAudit(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	var report struct {
		Vulnerabilities *struct {
			Found *bool
			Count *int
			List  []struct {
				Advisory struct{ ID, Title string }
				Package  struct{ Name, Version string }
			}
		}
	}
	if err := json.Unmarshal(body, &report); err != nil || report.Vulnerabilities == nil {
		return nil, errors.New("cargo-audit report has no vulnerabilities section")
	}
	vulns := report.Vulnerabilities
	if vulns.Found == nil || vulns.Count == nil || vulns.List == nil || *vulns.Count != len(vulns.List) || *vulns.Found != (len(vulns.List) > 0) {
		return nil, errors.New("cargo-audit totals do not match its advisory list")
	}
	lock := in.relative("Cargo.lock")
	var out []ToolFinding
	for _, v := range report.Vulnerabilities.List {
		out = append(out, newToolFinding("cargo-audit", v.Advisory.ID, "high", lock, 0, v.Package.Name+" "+v.Package.Version+": "+v.Advisory.Title))
	}
	if err := exitMatchesFindings(in, len(out)); err != nil {
		return nil, err
	}
	return out, nil
}

func readCargoDeny(in ToolReadInput) ([]ToolFinding, error) {
	type counts struct {
		Errors, Warnings *int
	}
	dec := json.NewDecoder(bytes.NewReader(in.Stderr))
	manifest := in.relative("Cargo.toml")
	var out []ToolFinding
	summary, nerr, nwarn := false, 0, 0
	for {
		var line struct {
			Type   string
			Fields struct {
				Code, Message, Severity, Level      string
				Advisories, Bans, Licenses, Sources *counts
			}
		}
		err := dec.Decode(&line)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || summary {
			return nil, errors.New("malformed cargo-deny output or extra data after its summary")
		}
		f := line.Fields
		switch line.Type {
		case "summary":
			summary = true
			wantErr, wantWarn := 0, 0
			for _, c := range []*counts{f.Advisories, f.Bans, f.Licenses, f.Sources} {
				if c == nil || c.Errors == nil || c.Warnings == nil || *c.Errors < 0 || *c.Warnings < 0 || *c.Errors > nerr || *c.Warnings > nwarn {
					return nil, errors.New("cargo-deny summary is missing or inconsistent")
				}
				wantErr += *c.Errors
				wantWarn += *c.Warnings
			}
			if nerr != wantErr || nwarn != wantWarn || (nerr > 0) != (in.Exit != 0) {
				return nil, errors.New("cargo-deny diagnostics disagree with its summary or exit status")
			}
		case "diagnostic":
			switch f.Severity {
			case "error":
				nerr++
			case "warning":
				nwarn++
			case "note", "help":
				continue
			default:
				return nil, errors.New("unsupported cargo-deny diagnostic severity")
			}
			if f.Message == "" {
				return nil, errors.New("cargo-deny diagnostic has no message")
			}
			if f.Code == "" {
				f.Code = "cargo-deny"
			}
			out = append(out, newToolFinding("cargo-deny", f.Code, f.Severity, manifest, 0, f.Message))
		case "log":
			if strings.EqualFold(f.Level, "error") {
				return nil, errors.New("cargo-deny could not check the offline inputs and policy database")
			}
		default:
			return nil, errors.New("unsupported cargo-deny record")
		}
	}
	if !summary {
		return nil, errors.New("cargo-deny printed no summary line")
	}
	return out, nil
}

func readCargoMachete(in ToolReadInput) ([]ToolFinding, error) {
	text := string(in.Stdout)
	if in.Exit == 0 && strings.Contains(text, "didn't find any unused dependencies") {
		return nil, nil
	}
	if in.Exit != 1 || !strings.Contains(text, "found the following unused dependencies") {
		return nil, errors.New("cargo-machete output is neither clean nor a list of unused dependencies")
	}
	var out []ToolFinding
	manifest := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case strings.Contains(line, " -- ") && strings.HasSuffix(line, ":"):
			parts := strings.SplitN(line, " -- ", 2)
			manifest = in.relative(strings.TrimSuffix(parts[1], ":"))
		case strings.HasPrefix(line, "\t") && manifest != "":
			out = append(out, newToolFinding("cargo-machete", "unused-dependency", "low", manifest, 0, strings.TrimSpace(line)))
		}
	}
	if len(out) == 0 {
		return nil, errors.New("cargo-machete exited 1 and listed no dependency")
	}
	return out, nil
}

func readCargoOutdated(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	// A workspace emits one JSON document per crate, including crates with
	// no updates. Never discard later members or accept a malformed tail.
	dec := json.NewDecoder(bytes.NewReader(body))
	lock := in.relative("Cargo.lock")
	var out []ToolFinding
	seen := map[string]bool{}
	for {
		var report struct {
			Crate        string `json:"crate_name"`
			Dependencies *[]struct{ Name, Project, Latest string }
		}
		err := dec.Decode(&report)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || report.Crate == "" || seen[report.Crate] || report.Dependencies == nil {
			return nil, errors.New("cargo-outdated report has a missing, repeated or malformed crate")
		}
		seen[report.Crate] = true
		for _, d := range *report.Dependencies {
			if d.Name == "" || d.Project == "" || d.Latest == "" {
				return nil, errors.New("incomplete cargo-outdated dependency")
			}
			if d.Latest != "---" && d.Latest != d.Project {
				out = append(out, newToolFinding("cargo-outdated", d.Name, "low", lock, 0, fmt.Sprintf("%s uses %s %s, latest in the offline index is %s", report.Crate, d.Name, d.Project, d.Latest)))
			}
		}
	}
	if len(seen) == 0 {
		return nil, errors.New("cargo-outdated printed no crate reports")
	}
	return out, nil
}

func readStaticcheck(in ToolReadInput) ([]ToolFinding, error) {
	dec := json.NewDecoder(bytes.NewReader(in.Stdout))
	var out []ToolFinding
	for {
		var row struct {
			Code     string
			Severity string
			Location struct {
				File string
				Line int
			}
			Message string
		}
		err := dec.Decode(&row)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("staticcheck output is not JSON lines: %w", err)
		}
		if row.Severity == "ignored" {
			continue
		}
		out = append(out, newToolFinding("staticcheck", row.Code, row.Severity, in.relative(row.Location.File), row.Location.Line, row.Message))
	}
	if err := exitMatchesFindings(in, len(out)); err != nil {
		return nil, err
	}
	return out, nil
}

func readGovulncheck(in ToolReadInput) ([]ToolFinding, error) {
	dec := json.NewDecoder(bytes.NewReader(in.Stdout))
	configured := false
	var out []ToolFinding
	for {
		var msg struct {
			Config  json.RawMessage
			Finding *struct {
				OSV          string
				FixedVersion string `json:"fixed_version"`
				Trace        []struct {
					Module   string
					Version  string
					Function string
					Position *struct {
						Filename string
						Line     int
					}
				}
			}
		}
		err := dec.Decode(&msg)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("govulncheck output is not a JSON stream: %w", err)
		}
		if msg.Config != nil {
			configured = true
		}
		f := msg.Finding
		if f == nil || len(f.Trace) == 0 || f.Trace[0].Function == "" {
			continue
		}
		file, line := "", 0
		for i := len(f.Trace) - 1; i >= 0; i-- {
			if p := f.Trace[i].Position; p != nil && p.Filename != "" {
				file, line = in.relative(p.Filename), p.Line
				break
			}
		}
		if file == "" {
			file = in.relative("go.mod")
		}
		message := fmt.Sprintf("%s %s calls %s; fixed in %s", f.Trace[0].Module, f.Trace[0].Version, f.Trace[0].Function, f.FixedVersion)
		out = append(out, newToolFinding("govulncheck", f.OSV, "high", file, line, message))
	}
	if !configured {
		return nil, errors.New("govulncheck printed no config message")
	}
	return out, nil
}

func readOsv(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	var report struct {
		Results *[]struct {
			Source   struct{ Path string }
			Packages []struct {
				Package struct{ Name, Version string }
				Vulns   []struct{ ID, Summary string } `json:"vulnerabilities"`
				Groups  []struct {
					IDs         []string `json:"ids"`
					MaxSeverity string   `json:"max_severity"`
				}
			}
		}
	}
	if err := json.Unmarshal(body, &report); err != nil || report.Results == nil {
		return nil, errors.New("osv-scanner report has no results list")
	}
	var out []ToolFinding
	for _, r := range *report.Results {
		for _, p := range r.Packages {
			for _, v := range p.Vulns {
				maxSeverity := ""
				for _, g := range p.Groups {
					if slices.Contains(g.IDs, v.ID) {
						maxSeverity = g.MaxSeverity
					}
				}
				severity := cvssSeverity(maxSeverity)
				out = append(out, newToolFinding("osv-scanner", v.ID, severity, in.relative(r.Source.Path), 0, p.Package.Name+" "+p.Package.Version+": "+v.Summary))
			}
		}
	}
	if err := exitMatchesFindings(in, len(out)); err != nil {
		return nil, err
	}
	return out, nil
}

func readSquawk(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		File     string
		RuleName string `json:"rule_name"`
		Line     int
		Level    string
		Messages []json.RawMessage
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("squawk report is not a JSON array: %w", err)
	}
	if err := exitMatchesFindings(in, len(rows)); err != nil {
		return nil, err
	}
	var out []ToolFinding
	for _, r := range rows {
		out = append(out, newToolFinding("squawk", r.RuleName, r.Level, in.relative(r.File), r.Line, squawkMessage(r.Messages)))
	}
	return out, nil
}

func readSqlfluff(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	var files []struct {
		Filepath   string
		Violations []struct {
			LineNo      int    `json:"line_no"`
			StartLine   int    `json:"start_line_no"`
			Code        string `json:"code"`
			Description string
			Warning     bool
		}
	}
	if err := json.Unmarshal(body, &files); err != nil {
		return nil, fmt.Errorf("sqlfluff report is not a JSON array: %w", err)
	}
	var out []ToolFinding
	for _, f := range files {
		for _, v := range f.Violations {
			severity, line := "medium", max(v.LineNo, v.StartLine)
			if v.Warning {
				severity = "low"
			}
			out = append(out, newToolFinding("sqlfluff", v.Code, severity, in.relative(f.Filepath), line, v.Description))
		}
	}
	if err := exitMatchesFindings(in, len(out)); err != nil {
		return nil, err
	}
	return out, nil
}

func readZizmor(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Ident          string
		Desc           string
		Determinations struct{ Severity string }
		Locations      []struct {
			Symbolic struct {
				Key struct {
					Local struct {
						GivenPath    string `json:"given_path"`
						VerbatimPath string `json:"verbatim_path"`
					}
				}
			}
			Concrete struct {
				Location struct {
					StartPoint struct{ Row int } `json:"start_point"`
				}
			}
		}
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("zizmor report is not a JSON array: %w", err)
	}
	var out []ToolFinding
	for _, r := range rows {
		file, line := "", 0
		if len(r.Locations) > 0 {
			local := r.Locations[0].Symbolic.Key.Local
			file, line = local.GivenPath, r.Locations[0].Concrete.Location.StartPoint.Row+1
			if file == "" {
				file = local.VerbatimPath
			} else if local.VerbatimPath != "" && local.VerbatimPath != file {
				return nil, errors.New("zizmor workflow paths disagree")
			}
		}
		if file == "" {
			return nil, errors.New("zizmor finding names no workflow file")
		}
		out = append(out, newToolFinding("zizmor", r.Ident, r.Determinations.Severity, in.relative(file), line, r.Desc))
	}
	return out, nil
}

func scannerPath(in ToolReadInput, raw string) (string, error) {
	p := in.relative(raw)
	if strings.TrimSpace(raw) == "" || !safeReasoningPath(p) || strings.ContainsAny(p, ":\r\n") ||
		!filepath.IsLocal(filepath.FromSlash(p)) || len(in.Inv.Files) > 0 && !slices.Contains(in.Inv.Files, p) {
		return "", errors.New("scanner location is outside its assigned input")
	}
	return p, nil
}

func scannerFinding(in ToolReadInput, tool, rule, severity, file string, line int, message string) (ToolFinding, error) {
	if strings.TrimSpace(rule) == "" || strings.TrimSpace(message) == "" || severity == "" || line <= 0 {
		return ToolFinding{}, errors.New("incomplete scanner diagnostic")
	}
	p, err := scannerPath(in, file)
	if err != nil {
		return ToolFinding{}, err
	}
	return newToolFinding(tool, rule, severity, p, line, message), nil
}

func readSemgrep(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	var report struct {
		Results *[]struct {
			CheckID string `json:"check_id"`
			Path    string
			Start   struct{ Line int }
			Extra   struct{ Message, Severity string }
		}
		Errors  *[]json.RawMessage
		Paths   struct{ Scanned *[]string }
		Skipped []json.RawMessage `json:"skipped_rules"`
	}
	if err := json.Unmarshal(body, &report); err != nil || report.Results == nil || report.Errors == nil || report.Paths.Scanned == nil || len(report.Skipped) != 0 {
		return nil, errors.New("semgrep report lacks results, error or input accounting, or skipped rules")
	}
	if len(*report.Errors) > 0 {
		return nil, fmt.Errorf("the scanner reported %d errors, so some files were not scanned", len(*report.Errors))
	}
	scanned := map[string]bool{}
	for _, file := range *report.Paths.Scanned {
		p, err := scannerPath(in, file)
		if err != nil || scanned[p] {
			return nil, errors.New("semgrep reported duplicate or invalid inputs")
		}
		scanned[p] = true
	}
	severity := map[string]string{"ERROR": "high", "WARNING": "medium", "INFO": "low", "CRITICAL": "high", "HIGH": "high", "MEDIUM": "medium", "LOW": "low"}
	var out []ToolFinding
	for _, r := range *report.Results {
		f, err := scannerFinding(in, "semgrep", r.CheckID, severity[r.Extra.Severity], r.Path, r.Start.Line, r.Extra.Message)
		if err != nil || !scanned[in.relative(r.Path)] {
			return nil, errors.New("semgrep returned an invalid or unscanned diagnostic")
		}
		out = append(out, f)
	}
	if len(scanned) == 0 || len(in.Inv.Files) > 0 && len(scanned) != len(in.Inv.Files) {
		return out, fmt.Errorf("scanner reported %d examined inputs for %d explicit inputs", len(scanned), len(in.Inv.Files))
	}
	return out, nil
}

func readAstGrep(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		File     string
		RuleID   string `json:"ruleId"`
		Message  string
		Severity string
		Range    struct{ Start struct{ Line *int } }
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("ast-grep report is not a JSON array: %w", err)
	}
	var out []ToolFinding
	for _, r := range rows {
		if r.Range.Start.Line == nil || !slices.Contains([]string{"error", "warning", "info", "hint"}, r.Severity) {
			return nil, errors.New("ast-grep returned a missing line or unknown severity")
		}
		f, err := scannerFinding(in, "ast-grep", r.RuleID, r.Severity, r.File, *r.Range.Start.Line+1, r.Message)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

// squawkMessage joins squawk's messages, which are plain strings or {"Note": ...} and {"Help": ...} objects by version.
func squawkMessage(raw []json.RawMessage) string {
	var parts []string
	for _, m := range raw {
		var text string
		if json.Unmarshal(m, &text) == nil {
			parts = append(parts, text)
			continue
		}
		var tagged map[string]string
		if json.Unmarshal(m, &tagged) == nil {
			keys := make([]string, 0, len(tagged))
			for k := range tagged {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				parts = append(parts, k+": "+tagged[k])
			}
		}
	}
	return strings.Join(parts, "; ")
}

// cvssSeverity maps an OSV group's CVSS score. An advisory with no score is medium: informational notices such as
// "crate is unmaintained" carry none and must not block. A score that is present but unparseable stays high.
func cvssSeverity(score string) string {
	if strings.TrimSpace(score) == "" {
		return "medium"
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(score), 64)
	switch {
	case err != nil || v >= 7:
		return "high"
	case v >= 4:
		return "medium"
	}
	return "low"
}

// readSemgrepAsHigh reads Legion's pinned pack, whose every rule is a high-severity sink, as the earlier check did.
func readSemgrepAsHigh(in ToolReadInput) ([]ToolFinding, error) {
	out, err := readSemgrep(in)
	for i := range out {
		out[i].Severity = "high"
	}
	return out, err
}

var errTrivyUnexamined = errors.New("Trivy provided no configuration checks for selected inputs")

func readTrivyConfig(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	var report struct {
		SchemaVersion int
		Results       []struct {
			Class             string
			Target            string
			MisconfSummary    *struct{ Successes, Failures, Exceptions int }
			Misconfigurations []struct {
				ID, Title, Message, Severity, Status string
				CauseMetadata                        struct{ StartLine int }
			}
		}
	}
	if json.Unmarshal(body, &report) != nil || report.SchemaVersion != 2 || len(in.Inv.Expected) == 0 {
		return nil, errors.New("unsupported Trivy report or missing input scope")
	}
	pending := map[string]bool{}
	for _, p := range in.Inv.Expected {
		pending[p] = true
	}
	var out []ToolFinding
	for _, r := range report.Results {
		p, err := scannerPath(in, r.Target)
		if err != nil || r.Class != "config" || !pending[p] || r.MisconfSummary == nil || len(r.Misconfigurations) == 0 {
			return nil, errors.New("trivy returned an invalid, unexpected or empty target")
		}
		delete(pending, p)
		summary := *r.MisconfSummary
		for _, m := range r.Misconfigurations {
			if strings.TrimSpace(m.ID) == "" {
				return nil, errors.New("trivy omitted a check ID")
			}
			switch m.Status {
			case "PASS":
				summary.Successes--
			case "FAIL":
				summary.Failures--
				if strings.TrimSpace(m.Title) == "" || !slices.Contains([]string{"UNKNOWN", "LOW", "MEDIUM", "HIGH", "CRITICAL"}, m.Severity) {
					return nil, errors.New("trivy returned an incomplete failure")
				}
				out = append(out, newToolFinding("trivy", m.ID, m.Severity, p, m.CauseMetadata.StartLine, m.Title+": "+m.Message))
			default:
				return nil, errors.New("trivy left an unaccounted configuration check")
			}
		}
		if summary.Successes != 0 || summary.Failures != 0 || summary.Exceptions != 0 {
			return nil, errors.New("trivy check totals disagree")
		}
	}
	if len(pending) > 0 {
		return out, fmt.Errorf("%w (%d of %d)", errTrivyUnexamined, len(pending), len(in.Inv.Expected))
	}
	return out, nil
}

// readSarif requires a completed run, including an explicit empty array for a clean result.
func readSarif(tool string) func(ToolReadInput) ([]ToolFinding, error) {
	return func(in ToolReadInput) ([]ToolFinding, error) {
		body, err := jsonBody(in)
		if err != nil {
			return nil, err
		}
		var log struct {
			Version string
			Runs    []struct {
				Tool struct {
					Driver struct{ Name, Version, SemanticVersion string }
				}
				Invocations []struct {
					ExecutionSuccessful *bool
					ExitCode            *int
				}
				Results *[]struct {
					RuleID    string `json:"ruleId"`
					Level     string
					Message   struct{ Text string }
					Locations []struct {
						PhysicalLocation struct {
							ArtifactLocation struct{ URI string }
							Region           struct{ StartLine int }
						}
					}
				}
			}
		}
		if json.Unmarshal(body, &log) != nil || log.Version != "2.1.0" || len(log.Runs) == 0 {
			return nil, errors.New("expected a SARIF 2.1.0 log with at least one run")
		}
		var out []ToolFinding
		for _, run := range log.Runs {
			// Detekt 1.23.8 omits SARIF invocations. A process observed by
			// Legion, a fresh private report, exact argv, the probed version and
			// its exit are stronger evidence than an in-file assertion. Imported
			// reports have no such observation and require invocation evidence.
			driver := run.Tool.Driver
			direct := tool == "detekt" && in.observedTool == tool && in.observedVersion != "" &&
				(driver.Version == in.observedVersion || driver.SemanticVersion == in.observedVersion) &&
				len(log.Runs) == 1 && in.Inv.Output == "detekt.sarif" && len(in.File) > 0 &&
				(in.Exit == 0 || in.Exit == 2) && len(in.Inv.Expected) > 0 &&
				slices.Equal(in.Inv.Args, []string{"--input", strings.Join(in.Inv.Expected, ","), "--report", "sarif:" + toolOutDir + "/detekt.sarif"})
			if !strings.EqualFold(driver.Name, tool) || run.Results == nil || len(run.Invocations) == 0 && !direct {
				return nil, errors.New("unexpected SARIF producer or missing invocation or results")
			}
			for _, inv := range run.Invocations {
				if inv.ExecutionSuccessful == nil || !*inv.ExecutionSuccessful || (inv.ExitCode != nil && *inv.ExitCode != in.Exit) {
					return nil, errors.New("unsuccessful SARIF invocation")
				}
			}
			for _, r := range *run.Results {
				if len(r.Locations) == 0 || !slices.Contains([]string{"warning", "error", "note", "none"}, r.Level) {
					return nil, errors.New("SARIF diagnostic lacks a location or has unknown severity")
				}
				loc := r.Locations[0].PhysicalLocation
				u, err := url.Parse(loc.ArtifactLocation.URI)
				if err != nil || u.Host != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" ||
					(u.Scheme != "" && (u.Scheme != "file" || !strings.HasPrefix(u.Path, "/"))) {
					return nil, errors.New("unsupported SARIF file URI")
				}
				file := u.Path
				if u.Scheme == "file" && filepath.Separator == '\\' && len(file) > 3 && file[2] == ':' {
					file = file[1:]
				}
				f, err := scannerFinding(in, tool, r.RuleID, r.Level, file, loc.Region.StartLine, r.Message.Text)
				if err != nil {
					return nil, err
				}
				if len(in.Inv.Expected) > 0 && !slices.Contains(in.Inv.Expected, locationPath(f.Location)) {
					return nil, errors.New("SARIF diagnostic outside assigned sources")
				}
				out = append(out, f)
			}
		}
		if in.Exit != 0 && len(out) == 0 {
			return nil, errors.New("nonzero SARIF producer exit without any reported diagnostic")
		}
		return out, nil
	}
}
