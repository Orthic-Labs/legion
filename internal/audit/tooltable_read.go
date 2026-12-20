package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

func jsonBody(in ToolReadInput) ([]byte, error) {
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
	var leaks []struct {
		RuleID      string
		Description string
		File        string
		StartLine   int
		Commit      string
	}
	if err := json.Unmarshal(body, &leaks); err != nil {
		return nil, fmt.Errorf("gitleaks report is not a JSON array: %w", err)
	}
	if err := exitMatchesFindings(in, len(leaks)); err != nil {
		return nil, err
	}
	var out []ToolFinding
	for _, l := range leaks {
		message := l.Description
		if l.Commit != "" {
			message += " (commit " + l.Commit[:min(8, len(l.Commit))] + ")"
		}
		out = append(out, newToolFinding("gitleaks", l.RuleID, "high", in.relative(l.File), l.StartLine, message))
	}
	return out, nil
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
	body, err := jsonBody(in)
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
				severity := "high"
				for _, g := range p.Groups {
					if slices.Contains(g.IDs, v.ID) {
						severity = cvssSeverity(g.MaxSeverity)
					}
				}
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
		Errors []json.RawMessage
	}
	if err := json.Unmarshal(body, &report); err != nil || report.Results == nil {
		return nil, errors.New("semgrep report has no results list")
	}
	if len(report.Errors) > 0 {
		return nil, fmt.Errorf("the scanner reported %d errors, so some files were not scanned", len(report.Errors))
	}
	severity := map[string]string{"ERROR": "high", "WARNING": "medium", "INFO": "low"}
	var out []ToolFinding
	for _, r := range *report.Results {
		out = append(out, newToolFinding("semgrep", r.CheckID, severity[r.Extra.Severity], in.relative(r.Path), r.Start.Line, r.Extra.Message))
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
		Range    struct{ Start struct{ Line int } }
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("ast-grep report is not a JSON array: %w", err)
	}
	var out []ToolFinding
	for _, r := range rows {
		out = append(out, newToolFinding("ast-grep", r.RuleID, r.Severity, in.relative(r.File), r.Range.Start.Line+1, r.Message))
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

// cvssSeverity maps an OSV group's CVSS score; an advisory with no score stays high rather than being lowered on no evidence.
func cvssSeverity(score string) string {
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

func readTrivyConfig(in ToolReadInput) ([]ToolFinding, error) {
	body, err := jsonBody(in)
	if err != nil {
		return nil, err
	}
	var report struct {
		Results []struct {
			Target            string
			Misconfigurations []struct {
				ID, AVDID, Title, Message, Severity, Status string
				CauseMetadata                               struct{ StartLine int }
			}
		}
	}
	if err := json.Unmarshal(body, &report); err != nil {
		return nil, fmt.Errorf("trivy report is not JSON: %w", err)
	}
	var out []ToolFinding
	for _, r := range report.Results {
		for _, m := range r.Misconfigurations {
			if m.Status != "" && m.Status != "FAIL" {
				continue
			}
			out = append(out, newToolFinding("trivy", m.ID, m.Severity, in.relative(r.Target), m.CauseMetadata.StartLine, m.Title+": "+m.Message))
		}
	}
	return out, nil
}

// readSarif reads a SARIF 2.1 log: every result of every run, at its first physical location.
func readSarif(tool string) func(ToolReadInput) ([]ToolFinding, error) {
	return func(in ToolReadInput) ([]ToolFinding, error) {
		body, err := jsonBody(in)
		if err != nil {
			return nil, err
		}
		var log struct {
			Runs *[]struct {
				Results []struct {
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
		if err := json.Unmarshal(body, &log); err != nil || log.Runs == nil {
			return nil, errors.New("the SARIF log has no runs")
		}
		var out []ToolFinding
		for _, run := range *log.Runs {
			for _, r := range run.Results {
				file, line := "", 0
				if len(r.Locations) > 0 {
					loc := r.Locations[0].PhysicalLocation
					file, line = strings.TrimPrefix(loc.ArtifactLocation.URI, "file://"), loc.Region.StartLine
				}
				out = append(out, newToolFinding(tool, r.RuleID, r.Level, in.relative(file), line, r.Message.Text))
			}
		}
		return out, nil
	}
}
