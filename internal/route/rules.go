package route

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// defaultRulesJSON is the copy of core/router/rules.json that the router loads.
//
//go:embed rules.json
var defaultRulesJSON []byte

// Rules is the router's rules document (rules.json, schema 2).
type Rules struct {
	Schema   int                 `json:"schema"`
	Roles    []string            `json:"roles"`
	Domains  []string            `json:"domains"`
	Intent   map[string][]string `json:"intent"`
	Explicit map[string]string   `json:"explicit"`
	Events   map[string][]string `json:"events"`
	Depth    map[string]int      `json:"depth"`
}

var roleNames = []string{"legion", "scout", "sage", "alchemist", "alchemist-specialist", "oracle", "council", "sentry"}
var domainNames = []string{"engineering", "design", "writing", "research", "marketing", "operations", "other"}

// DefaultRules returns the parsed rules.json shipped with this package.
func DefaultRules() (Rules, error) {
	return LoadRules(defaultRulesJSON)
}

// LoadRules parses a rules document. Unknown keys are ignored, as json.load does.
func LoadRules(data []byte) (Rules, error) {
	var r Rules
	if err := json.Unmarshal(data, &r); err != nil {
		return Rules{}, err
	}
	return r, nil
}

// CheckRules is check_rules: the list of problems with a rules document, empty when valid.
func CheckRules(r Rules) []string {
	var problems []string
	if r.Schema != 2 {
		problems = append(problems, "schema is not 2")
	}
	roles := r.Roles
	if len(roles) == 0 {
		problems = append(problems, "roles")
		roles = nil
	}
	for _, role := range roles {
		if !contains(roleNames, role) {
			problems = append(problems, "roles")
			break
		}
	}
	if strings.Join(r.Domains, ",") != strings.Join(domainNames, ",") {
		problems = append(problems, "domains")
	}
	for command, role := range r.Explicit {
		if !strings.HasPrefix(command, "/") || !contains(roles, role) {
			problems = append(problems, fmt.Sprintf("explicit %s targets %q", command, role))
		}
	}
	for _, name := range []string{"design", "do"} {
		table := r.Intent[name]
		if len(table) == 0 {
			problems = append(problems, "intent table "+name)
			continue
		}
		for _, entry := range table {
			if entry == "" {
				problems = append(problems, "intent table "+name)
				break
			}
			if _, err := regexp.Compile("(?i)" + entry); err != nil {
				problems = append(problems, fmt.Sprintf("intent entry %q does not compile", entry))
			}
		}
	}
	if len(r.Intent) != 2 {
		problems = append(problems, "intent tables")
	}
	return problems
}

func contains(list []string, value string) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}
