package legioncli

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// debtSuppression is the Rust debt::DebtRecord suppression projection.
// First-seen remains unknown because report projections have no ledger.
type debtSuppression struct {
	ID         string  `json:"id"`
	Kind       string  `json:"kind"`
	Path       string  `json:"path"`
	Line       int     `json:"line"`
	Token      string  `json:"token"`
	TextDigest string  `json:"textDigest"`
	Owner      *string `json:"owner"`
	Reason     *string `json:"reason"`
	Expiry     *string `json:"expiry"`
	Accepted   bool    `json:"accepted"`
	FirstSeen  any     `json:"firstSeen"`
}

var debtSuppressionTokens = []string{
	"eslint-disable", "@ts-ignore", "@ts-expect-error", "nosec", "NOSONAR", "noqa",
	"#[allow(", "@SuppressWarnings", "swiftlint:disable", "#pragma warning disable",
	"@Suppress(", "pylint: disable",
}

// harvestDebtSuppressions ports Rust debt::harvest suppression recognition.
// It returns one record per line containing the first recognised token.
func harvestDebtSuppressions(path, content string) []debtSuppression {
	path = strings.ReplaceAll(path, `\`, "/")
	var out []debtSuppression
	for lineNo, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		token := ""
		for _, candidate := range debtSuppressionTokens {
			if strings.Contains(trimmed, candidate) {
				token = candidate
				break
			}
		}
		if token == "" {
			continue
		}
		owner, reason, expiry := suppressionAcceptance(trimmed)
		hash := sha256.Sum256([]byte(trimmed + "\x00"))
		textDigest := fmt.Sprintf("%x", hash)
		idHash := sha256.Sum256([]byte(path + "\x00suppression\x00" + token + "\x00" + textDigest + "\x00"))
		id := "debt:" + fmt.Sprintf("%x", idHash)[:16]
		out = append(out, debtSuppression{
			ID: id, Kind: "suppression", Path: path, Line: lineNo + 1, Token: token,
			TextDigest: textDigest, Owner: owner, Reason: reason, Expiry: expiry,
			Accepted:  owner != nil && reason != nil && expiry != nil,
			FirstSeen: map[string]any{"basis": "unknown"},
		})
	}
	return out
}

func suppressionAcceptance(line string) (owner, reason, expiry *string) {
	const tag = "audit-accept:"
	i := strings.Index(line, tag)
	if i < 0 {
		return nil, nil, nil
	}
	attrs := line[i+len(tag):]
	return suppressionAttr(attrs, "owner"), suppressionAttr(attrs, "reason"), validSuppressionDate(suppressionAttr(attrs, "expires"))
}

func suppressionAttr(text, key string) *string {
	needle := key + "="
	i := strings.Index(text, needle)
	if i < 0 {
		return nil
	}
	value := text[i+len(needle):]
	if strings.HasPrefix(value, `"`) {
		value = strings.TrimPrefix(value, `"`)
		if end := strings.IndexByte(value, '"'); end >= 0 {
			value = value[:end]
		}
	} else if fields := strings.Fields(value); len(fields) > 0 {
		value = fields[0]
	} else {
		return nil
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func validSuppressionDate(value *string) *string {
	if value == nil || len(*value) < 10 {
		return nil
	}
	date := (*value)[:10]
	parts := strings.Split(date, "-")
	if len(parts) != 3 || len(parts[0]) != 4 || len(parts[1]) != 2 || len(parts[2]) != 2 {
		return nil
	}
	for _, part := range parts {
		for _, r := range part {
			if r < '0' || r > '9' {
				return nil
			}
		}
	}
	month, day := 0, 0
	for _, r := range parts[1] {
		month = month*10 + int(r-'0')
	}
	for _, r := range parts[2] {
		day = day*10 + int(r-'0')
	}
	if month < 1 || month > 12 || day < 1 || day > 31 {
		return nil
	}
	return value
}
