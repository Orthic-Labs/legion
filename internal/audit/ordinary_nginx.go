package audit

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode"
)

// Only read the frozen configuration. Running nginx -T could load project
// modules. Tokens remember locations but directive arguments stay out of facts.
type nginxDirective struct {
	file     string
	line     int
	words    []string
	children []nginxDirective
}

type nginxReader struct {
	input                     toolPlanInput
	prefix                    string
	active, read              map[string]bool
	count, servers, locations int
	gaps                      []string
	findings                  []ToolFinding
}

func (r *nginxReader) gap(file string, line int, reason string) {
	r.gaps = append(r.gaps, fmt.Sprintf("nginx-%s:%s:%d", reason, file, line))
}

func (r *nginxReader) parse(file string, depth, nesting int) []nginxDirective {
	if depth > 32 || nesting > 64 || r.active[file] {
		r.gap(file, 1, "cycle-or-depth")
		return nil
	}
	text, ok := r.input.text(file)
	if !ok {
		r.gap(file, 1, "unreadable")
		return nil
	}
	r.active[file], r.read[file] = true, true
	defer delete(r.active, file)
	var blocks [][]nginxDirective
	blocks = append(blocks, nil)
	line := 1
	cur := nginxDirective{file: file}
	var word strings.Builder
	quote := rune(0)
	escaped, comment, variable := false, false, false
	flush := func() {
		if word.Len() > 0 {
			cur.words = append(cur.words, word.String())
			word.Reset()
		}
	}
	for _, ch := range text {
		if ch == '\n' {
			line++
			comment = false
		}
		if comment {
			continue
		}
		if escaped {
			escaped = false
			word.WriteRune(ch)
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			} else {
				word.WriteRune(ch)
			}
			continue
		}
		if variable {
			word.WriteRune(ch)
			if ch == '}' {
				variable = false
			}
			continue
		}
		if ch == '#' {
			comment = true
			continue
		}
		if unicode.IsSpace(ch) {
			flush()
			continue
		}
		if cur.line == 0 {
			cur.line = line
		}
		if ch == '\'' || ch == '"' {
			quote = ch
			continue
		}
		if ch == '{' && strings.HasSuffix(word.String(), "$") {
			word.WriteRune(ch)
			variable = true
			continue
		}
		if ch != '{' && ch != '}' && ch != ';' {
			word.WriteRune(ch)
			continue
		}
		flush()
		j := len(blocks) - 1
		if ch == '}' {
			// An embedded module may use a different statement terminator.
			// Keep its parent context and report unsupported semantics below.
			if j > 0 {
				parent := blocks[j-1]
				if strings.HasSuffix(parent[len(parent)-1].words[0], "_by_lua_block") {
					cur.words = nil
				}
			}
			if j == 0 || len(cur.words) > 0 {
				r.gap(file, line, "invalid-block")
				return nil
			}
			parent := blocks[j-1]
			parent[len(parent)-1].children = blocks[j]
			blocks = blocks[:j]
		} else {
			r.count++
			if len(cur.words) == 0 || r.count > 200000 || (ch == '{' && nesting+j >= 64) {
				r.gap(file, line, "invalid-or-oversize")
				return nil
			}
			if cur.words[0] == "include" && ch == ';' {
				if len(cur.words) != 2 || strings.Contains(cur.words[1], "$") || !safeReasoningPath(cur.words[1]) {
					r.gap(file, line, "unresolved-include")
				} else {
					pattern := path.Join(r.prefix, cur.words[1])
					match := false
					for _, p := range r.input.Paths {
						if ok, _ := path.Match(pattern, p); ok {
							match = true
							blocks[j] = append(blocks[j], r.parse(p, depth+1, nesting+j)...)
						}
					}
					if !match {
						r.gap(file, line, "missing-include")
					}
				}
			} else {
				blocks[j] = append(blocks[j], cur)
				if ch == '{' {
					blocks = append(blocks, []nginxDirective{})
				}
			}
		}
		cur = nginxDirective{file: file}
	}
	if len(blocks) != 1 || quote != 0 || escaped || variable || word.Len() != 0 || len(cur.words) > 0 {
		r.gap(file, line, "incomplete-syntax")
		return nil
	}
	return blocks[0]
}

type nginxScope map[string][]nginxDirective

func (s nginxScope) value(name string) string {
	if ds := s[name]; len(ds) > 0 {
		return strings.Join(ds[len(ds)-1].words[1:], " ")
	}
	return ""
}

func nginxNames(ds []nginxDirective) map[string]bool {
	out := map[string]bool{}
	for _, d := range ds {
		if len(d.words) > 1 {
			out[strings.ToLower(d.words[1])] = true
		}
	}
	return out
}

func (r *nginxReader) finding(d nginxDirective, id, reason string) {
	r.findings = append(r.findings, repoFinding(id, "medium", d.file, d.line, reason))
}

func (r *nginxReader) inspect(parent nginxDirective, inherited nginxScope, locations map[string]bool) {
	local := nginxScope{}
	for _, d := range parent.children {
		name := d.words[0]
		if d.children == nil {
			local[name] = append(local[name], d)
		}
		if name == "load_module" || strings.HasSuffix(name, "_by_lua_block") || name == "more_set_headers" {
			r.gap(d.file, d.line, "module-semantics-unverified")
		}
	}
	scope := nginxScope{}
	for k, v := range inherited {
		scope[k] = v
	}
	for k, v := range local {
		scope[k] = v
	}
	if local.value("add_header_inherit") == "merge" {
		scope["add_header"] = append(slices.Clone(inherited["add_header"]), local["add_header"]...)
	}
	for _, d := range local["ssl_protocols"] {
		for _, p := range d.words[1:] {
			if slices.Contains([]string{"SSLv2", "SSLv3", "TLSv1", "TLSv1.1"}, p) {
				r.finding(d, "tls-weak-protocol", "TLS protocol list includes a retired version.")
				break
			}
		}
	}
	switch parent.words[0] {
	case "server":
		r.servers++
		locations = map[string]bool{}
		for _, d := range parent.children {
			if d.words[0] == "location" && len(d.words) > 1 {
				locations[d.words[len(d.words)-1]] = true
			}
		}
	case "location":
		r.locations++
		route := parent.words[len(parent.words)-1]
		headers := nginxNames(scope["add_header"])
		for name := range nginxNames(inherited["add_header"]) {
			if !headers[name] && slices.Contains([]string{"strict-transport-security", "x-frame-options", "content-security-policy", "x-content-type-options"}, name) {
				r.finding(parent, "header-inheritance-loss", "Location replaces a response header set declared by its parent.")
				break
			}
		}
		if alias := scope.value("alias"); alias != "" && strings.HasPrefix(route, "/") && strings.HasSuffix(route, "/") != strings.HasSuffix(alias, "/") {
			r.finding(parent, "alias-path-mismatch", "Location and alias have inconsistent trailing slashes.")
		}
		if auth := scope.value("auth_request"); auth != "" && auth != "off" && !locations[auth] {
			r.gap(parent.file, parent.line, "auth-request-target-missing")
		}
		proxy := scope.value("proxy_pass")
		if proxy != "" {
			if strings.Contains(proxy, "$") {
				r.gap(parent.file, parent.line, "dynamic-upstream")
			}
			if strings.HasPrefix(route, "/") && !strings.HasSuffix(route, "/") && strings.HasSuffix(proxy, "/") {
				r.finding(parent, "proxy-pass-slash-mismatch", "Location and upstream URI use different trailing slashes.")
			}
			if nginxNames(inherited["proxy_set_header"])["x-request-id"] && !nginxNames(scope["proxy_set_header"])["x-request-id"] {
				r.finding(parent, "request-id-propagation", "Overridden proxy headers drop the inherited request ID.")
			}
			for _, d := range local["proxy_set_header"] {
				if len(d.words) > 2 && strings.HasPrefix(d.words[2], "$http_") && slices.Contains([]string{"host", "x-forwarded-for", "x-real-ip", "x-forwarded-host", "x-forwarded-proto"}, strings.ToLower(d.words[1])) {
					r.finding(d, "forwarded-host-trust", "A forwarding header uses the client value without a declared normalization step.")
				}
			}
			auth, cache := scope.value("auth_request"), scope.value("proxy_cache")
			if auth != "" && auth != "off" && cache != "" && cache != "off" && (scope.value("proxy_no_cache") == "" || scope.value("proxy_cache_bypass") == "") {
				r.finding(parent, "cache-private-shared", "Authenticated location enables shared caching without paired bypass and no-cache directives.")
			}
		}
	}
	for _, d := range parent.children {
		if d.children != nil {
			r.inspect(d, scope, locations)
		}
	}
}

func inspectNginx(in toolPlanInput) ([]ToolFinding, []string, bool) {
	roots := in.named(func(p string) bool { return path.Base(p) == "nginx.conf" && !fixturePath(p) })
	fragments := in.named(func(p string) bool {
		return !fixturePath(p) && strings.Contains("/"+p, "/nginx/") && slices.Contains([]string{"conf", "inc", "template", "j2"}, repoExt(p))
	})
	if len(roots) == 0 && len(fragments) == 0 {
		return nil, nil, false
	}
	r := nginxReader{input: in, active: map[string]bool{}, read: map[string]bool{}}
	for _, p := range roots {
		r.prefix = path.Dir(p)
		r.inspect(nginxDirective{words: []string{"root"}, children: r.parse(p, 0, 0)}, nil, nil)
	}
	for _, p := range fragments {
		if !r.read[p] {
			r.gap(p, 1, "unbound-fragment")
		}
	}
	if r.servers == 0 {
		r.gaps = append(r.gaps, "nginx-no-server-context")
	}
	in.observe("configurationFiles", r.read)
	in.observe("servers", r.servers)
	in.observe("locations", r.locations)
	in.observe("directives", r.count)
	return r.findings, r.gaps, true
}
