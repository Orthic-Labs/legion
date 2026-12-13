package legioncli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Rust debt::digest_hex terminates every part, including the last one.
func debtMarker(path, line string, lineNo int) (debtSuppression, bool) {
	line = strings.TrimSpace(line)
	if !strings.ContainsAny(line, "#*;") && !strings.Contains(line, "//") && !strings.Contains(line, "--") && !strings.Contains(line, "<!--") {
		return debtSuppression{}, false
	}
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' }
	for _, token := range []string{"TODO", "FIXME", "HACK", "XXX"} {
		for start := 0; start < len(line); {
			i := strings.Index(line[start:], token)
			if i < 0 {
				break
			}
			i += start
			start = i + len(token)
			before, _ := utf8.DecodeLastRuneInString(line[:i])
			after, _ := utf8.DecodeRuneInString(line[start:])
			if word(before) || word(after) {
				continue
			}
			rest := line[start:]
			var owner, reason *string
			if strings.HasPrefix(rest, "(") {
				who, tail, ok := strings.Cut(rest[1:], ")")
				if ok && strings.TrimSpace(who) != "" && !strings.Contains(who, " ") {
					who = strings.TrimSpace(who)
					owner = &who
					rest = tail
				}
			}
			if text := strings.TrimSpace(strings.TrimLeft(rest, ":")); text != "" {
				reason = &text
			}
			digest := fmt.Sprintf("%x", sha256.Sum256([]byte(line+"\x00")))
			id := fmt.Sprintf("debt:%x", sha256.Sum256([]byte(path+"\x00marker\x00"+token+"\x00"+digest+"\x00")))[:21]
			return debtSuppression{ID: id, Kind: "marker", Path: path, Line: lineNo, Token: token, TextDigest: digest, Owner: owner, Reason: reason, FirstSeen: map[string]any{"basis": "unknown"}}, true
		}
	}
	return debtSuppression{}, false
}

func debtAssessment(item debtSuppression, today string) map[string]any {
	advisories := []string{}
	if item.Owner == nil {
		advisories = append(advisories, "no-owner")
	}
	if item.Reason == nil {
		advisories = append(advisories, "no-reason")
	}
	advisories = append(advisories, "age-unknown")
	var invalid any
	if item.Kind == "suppression" && !item.Accepted && (item.Owner != nil || item.Reason != nil || item.Expiry != nil) {
		invalid = "audit-accept requires owner, reason and a valid expires date"
	}
	expired := item.Expiry != nil && today > (*item.Expiry)[:10]
	return map[string]any{"id": item.ID, "ageDays": nil, "ageBasis": nil, "advisories": advisories, "expired": expired, "deadlineExceeded": false, "invalidAcceptance": invalid}
}

func debtGitFiles(root string) (map[string]bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	// Git unavailable or outside a worktree: Rust falls back to a plain
	// walk with the same generated-directory exclusions.
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil
	}
	if err = cmd.Start(); err != nil {
		return nil, nil
	}
	const limit = 256 << 20
	raw, err := io.ReadAll(io.LimitReader(pipe, limit+1))
	if err != nil || len(raw) > limit {
		cancel()
		_ = cmd.Wait()
		return nil, nil
	}
	if err = cmd.Wait(); err != nil {
		return nil, nil
	}
	set := map[string]bool{}
	for _, name := range strings.Split(string(raw), "\x00") {
		if name != "" {
			set[name] = true
		}
	}
	return set, nil
}

func debtProjection(root, format string) (string, error) {
	if !oneOf(format, "json", "md", "markdown") {
		return "", fmt.Errorf("unsupported debt format %s", format)
	}
	snapshot, err := debtFrozenSnapshot(root)
	if err != nil {
		return "", err
	}
	var gitFiles map[string]bool
	if snapshot != nil {
		gitFiles = make(map[string]bool, len(snapshot.files))
		for name := range snapshot.files {
			gitFiles[name] = true
		}
	} else {
		gitFiles, err = debtGitFiles(root)
		if err != nil {
			return "", err
		}
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	today := time.Now().UTC().Format("2006-01-02")
	items := make([]map[string]any, 0)
	add := func(r debtSuppression) {
		items = append(items, map[string]any{"record": r, "assessment": debtAssessment(r, today)})
	}
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != root && oneOf(entry.Name(), ".git", ".audit", ".legion-cache", "node_modules", "target") {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() && entry.Type()&os.ModeSymlink == 0 {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if gitFiles != nil && !gitFiles[name] {
			return nil
		}
		var raw []byte
		const limit = 4 << 20
		if entry.Type()&os.ModeSymlink != 0 {
			if snapshot != nil {
				return fmt.Errorf("snapshot path uses symlink: %s", name)
			}
			target, readErr := os.Readlink(path)
			if readErr != nil {
				return readErr
			}
			raw = []byte(target)
		} else {
			info, infoErr := entry.Info()
			if infoErr != nil {
				return infoErr
			}
			if !info.Mode().IsRegular() || info.Size() > limit {
				return nil
			}
			if snapshot != nil {
				raw, err = debtSnapshotRead(snapshot.root, name, snapshot.files[name])
			} else {
				f, openErr := dir.Open(rel)
				if openErr != nil {
					return openErr
				}
				defer f.Close()
				opened, statErr := f.Stat()
				if statErr != nil || !os.SameFile(info, opened) {
					return fmt.Errorf("inventory changed: %s", name)
				}
				raw, err = io.ReadAll(io.LimitReader(f, limit+1))
			}
		}
		if err != nil {
			return err
		}
		if len(raw) > limit || !utf8.Valid(raw) {
			return nil
		}
		content := string(raw)
		suppressions := harvestDebtSuppressions(name, content)
		for lineNo, line := range strings.Split(content, "\n") {
			if marker, ok := debtMarker(name, line, lineNo+1); ok {
				add(marker)
			}
			if len(suppressions) > 0 && suppressions[0].Line == lineNo+1 {
				add(suppressions[0])
				suppressions = suppressions[1:]
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if format == "json" {
		b, err := json.MarshalIndent(map[string]any{"schemaVersion": 1, "kind": "audit-debt-projection", "ageBasis": "unknown: no first-seen ledger supplied", "count": len(items), "items": items}, "", "  ")
		return string(b) + "\n", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "## Audit debt\n\n%d item(s). Ages are unknown without a first-seen ledger.\n\n| Path | Line | Kind | Token | Accepted | Advisories |\n| --- | --- | --- | --- | --- | --- |\n", len(items))
	cell := strings.NewReplacer("|", "\\|", "\r", " ", "\n", " ")
	for _, item := range items {
		r := item["record"].(debtSuppression)
		adv := item["assessment"].(map[string]any)["advisories"].([]string)
		fmt.Fprintf(&b, "| %s | %d | %s | %s | %t | %s |\n", cell.Replace(r.Path), r.Line, strings.ToUpper(r.Kind[:1])+r.Kind[1:], cell.Replace(r.Token), r.Accepted, strings.Join(adv, ", "))
	}
	return b.String(), nil
}
