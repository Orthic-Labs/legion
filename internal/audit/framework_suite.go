package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type frameworkRule struct{ id, level, pattern, message string }

func fwRule(id, level, pattern, message string) frameworkRule {
	return frameworkRule{id, level, pattern, message}
}

var frameworkRules = map[string][]frameworkRule{
	"react": {
		fwRule("react-async-effect", "warning", `\buse(?:Layout|Insertion)?Effect\s*\(\s*async\s*(?:function\b|\([^)]*\)\s*=>)`, "An async effect returns a promise where React expects a cleanup function or no return value."),
		fwRule("react-unstable-key", "warning", `\bkey\s*=\s*\{\s*(?:Math\.random|crypto\.randomUUID|Date\.now)\s*\(\s*\)\s*\}`, "A key generated during rendering can remount this element and reset its local state."),
	},
	"next":      {fwRule("next-public-secret", "error", `NEXT_PUBLIC_[A-Z0-9_]*(?:SECRET|TOKEN|KEY|PASSWORD)`, "Secret-like configuration uses the browser-exposed NEXT_PUBLIC_ prefix."), fwRule("next-unsafe-html", "warning", `dangerouslySetInnerHTML\s*=`, "Raw HTML rendering requires a proven sanitization boundary."), fwRule("next-unvalidated-redirect", "warning", `(?:redirect|NextResponse\.redirect)\s*\([^\n]*(?:searchParams|query|request\.url)`, "Request-controlled data may reach a redirect target.")},
	"vue":       {fwRule("vue-v-html", "warning", `\bv-html\s*=`, "v-html renders raw HTML and requires sanitization.")},
	"nuxt":      {fwRule("nuxt-public-secret", "error", `(?i)public\s*:\s*\{[\s\S]{0,400}(?:secret|token|password|privateKey)\s*:`, "Secret-like runtime configuration is placed in Nuxt public config."), fwRule("nuxt-ssr-disabled", "note", `\bssr\s*:\s*false`, "SSR is disabled; confirm this matches product and security assumptions.")},
	"angular":   {fwRule("angular-trust-bypass", "error", `bypassSecurityTrust(?:Html|Script|Style|Url|ResourceUrl)\s*\(`, "Angular sanitization is explicitly bypassed."), fwRule("angular-inner-html", "warning", `\[innerHTML\]\s*=`, "Dynamic HTML binding requires trust and sanitization review.")},
	"svelte":    {fwRule("svelte-raw-html", "warning", `\{@html\s+`, "Svelte raw HTML rendering requires sanitization.")},
	"sveltekit": {fwRule("sveltekit-public-env-secret", "error", `\$env/(?:static|dynamic)/public[\s\S]{0,160}(?:SECRET|TOKEN|PASSWORD|PRIVATE_KEY)`, "Secret-like value is imported through SvelteKit public environment APIs."), fwRule("sveltekit-unvalidated-redirect", "warning", `redirect\s*\([^,]+,\s*(?:url|event\.url|searchParams)`, "Request-controlled data may reach a redirect target.")},
	"astro":     {},
	"remix":     {},
	"express":   {fwRule("express-trust-proxy-all", "warning", `set\s*\(\s*['"]trust proxy['"]\s*,\s*true\s*\)`, "Express trusts every proxy; verify deployment boundaries."), fwRule("express-open-cors", "warning", `cors\s*\(\s*(?:\{|\))[^\n]{0,200}(?:origin\s*:\s*['"]\*['"]|$)`, "Express CORS appears broadly permissive."), fwRule("express-error-leak", "warning", `res\.(?:send|json)\s*\([^\n]*(?:err\.stack|error\.stack)`, "Server error stack may be returned to clients.")},
	"fastify":   {fwRule("fastify-open-cors", "warning", `register\s*\([^\n]*cors[\s\S]{0,250}origin\s*:\s*(?:true|['"]\*['"])`, "Fastify CORS accepts arbitrary origins."), fwRule("fastify-schema-missing", "note", `\.(?:get|post|put|patch|delete)\s*\(\s*['"][^'"]+['"]\s*,\s*(?:async\s*)?\(`, "Route declaration has no visible validation schema.")},
	"nest":      {fwRule("nest-open-cors", "warning", `enableCors\s*\(\s*(?:\{|\))[^\n]{0,200}(?:origin\s*:\s*(?:true|['"]\*['"])|$)`, "Nest CORS appears broadly permissive."), fwRule("nest-validation-missing-transform", "note", `useGlobalPipes\s*\(\s*new\s+ValidationPipe\s*\(\s*\{`, "Nest ValidationPipe does not visibly enable transformation.")},
	"electron":  {fwRule("electron-node-integration", "error", `nodeIntegration\s*:\s*true`, "Electron renderer has Node integration enabled."), fwRule("electron-context-isolation", "error", `contextIsolation\s*:\s*false`, "Electron context isolation is disabled."), fwRule("electron-web-security", "error", `webSecurity\s*:\s*false`, "Electron web security is disabled."), fwRule("electron-shell-open-external", "warning", `shell\.openExternal\s*\([^\n]*(?:url|href|input|request)`, "Potentially untrusted URL reaches shell.openExternal.")},
	"django":    {fwRule("django-debug", "error", `(?m)^\s*DEBUG\s*=\s*True\b`, "Django DEBUG is enabled in tracked configuration."), fwRule("django-hosts-all", "warning", `(?m)^\s*ALLOWED_HOSTS\s*=\s*\[[^\]]*['"]\*['"]`, "Django accepts every Host header."), fwRule("django-csrf-exempt", "warning", `@csrf_exempt\b`, "Django CSRF protection is bypassed for this view."), fwRule("django-mark-safe", "warning", `\bmark_safe\s*\(`, "Django output is explicitly marked safe.")},
	"fastapi":   {fwRule("fastapi-open-cors", "warning", `allow_origins\s*=\s*\[[^\]]*['"]\*['"]`, "FastAPI CORS accepts every origin."), fwRule("fastapi-no-response-model", "note", `@(?:app|router)\.(?:get|post|put|patch|delete)\s*\([^\n]*\)\s*\n(?:async\s+)?def\s+`, "FastAPI route has no visible response_model contract.")},
	"flask":     {fwRule("flask-debug", "error", `app\.run\s*\([^)]*debug\s*=\s*True`, "Flask debug mode is enabled."), fwRule("flask-secret-fallback", "high", `SECRET_KEY['"]?\s*\]\s*=\s*(?:os\.environ\.get\([^)]*\)\s+or\s+)?['"][^'"]+['"]`, "Flask secret key has a tracked fallback value."), fwRule("flask-render-template-string", "warning", `render_template_string\s*\([^\n]*(?:request|input|user)`, "Request-controlled data may reach a Jinja template source.")},
	"spring":    {fwRule("spring-csrf-disabled", "warning", `csrf\s*\([^)]*\)\s*\.disable\s*\(|(?s)csrf\s*\{[^}]*disable\s*\(`, "Spring Security CSRF protection is disabled; prove the application is stateless."), fwRule("spring-sensitive-permit-all", "error", `(?is)requestMatchers\s*\([^)]*(?:admin|internal|actuator)[^)]*\)\s*\.permitAll\s*\(`, "Sensitive-looking Spring route is configured permitAll."), fwRule("spring-spel-input", "error", `SpelExpressionParser[\s\S]{0,500}parseExpression\s*\(\s*(?:request|input|value|expression)`, "Potentially variable input reaches a SpEL parser.")},
	"ktor":      {fwRule("ktor-any-host", "warning", `anyHost\s*\(\s*\)`, "Ktor CORS permits any host."), fwRule("ktor-forwarded-headers", "note", `XForwardedHeaders`, "Forwarded headers are trusted; verify proxy boundaries.")},
	"rails":     {fwRule("rails-forgery-skip", "warning", `skip_(?:before_action|before_filter)\s+:verify_authenticity_token|skip_forgery_protection`, "Rails request forgery protection is bypassed."), fwRule("rails-html-safe", "warning", `\.html_safe\b|raw\s*\(`, "Rails output is explicitly marked HTML-safe."), fwRule("rails-constantize-input", "error", `(?:params|request)[^\n]*\.constantize\b`, "Request-controlled value may select a Ruby constant.")},
	"phoenix":   {fwRule("phoenix-check-origin-disabled", "warning", `check_origin:\s*false`, "Phoenix origin checks are disabled."), fwRule("phoenix-raw-html", "warning", `raw\s*\(`, "Phoenix template emits raw HTML.")},
	"flutter":   {fwRule("flutter-bad-cert-callback", "error", `badCertificateCallback\s*=\s*[^;]*=>\s*true`, "Flutter/Dart accepts every TLS certificate."), fwRule("flutter-webview-js-unrestricted", "warning", `JavaScriptMode\.unrestricted`, "Flutter WebView enables unrestricted JavaScript.")},
	"go-web":    {fwRule("go-http-no-timeouts", "warning", `http\.Server\s*\{`, "Go HTTP server has no visible timeout configuration."), fwRule("go-template-html", "warning", `template\.HTML\s*\([^\n]*(?:request|input|user)`, "Potentially untrusted content is cast to trusted template HTML.")},
	"rust-web":  {fwRule("rust-web-unbounded-body", "note", `(?:axum|actix_web|warp|rocket)[\s\S]{0,800}(?:Bytes|String|Json)<|web::Payload`, "Request body handling should have an explicit size bound."), fwRule("rust-web-command-input", "error", `Command::new\s*\([^)]*\)[\s\S]{0,200}arg\s*\([^\n]*(?:query|path|body|input)`, "Request-derived data may reach a process argument.")},
}

var frameworkModules = map[string]string{"next": "next", "react": "react", "vue": "vue", "nuxt": "nuxt", "angular": "angular", "@angular/core": "angular", "svelte": "svelte", "@sveltejs/kit": "sveltekit", "astro": "astro", "remix": "remix", "@remix-run/react": "remix", "@remix-run/node": "remix", "express": "express", "fastify": "fastify", "@nestjs/core": "nest", "@nestjs/common": "nest", "electron": "electron", "django": "django", "flask": "flask", "fastapi": "fastapi", "rails": "rails", "phoenix": "phoenix", "flutter": "flutter", "axum": "rust-web", "actix-web": "rust-web", "rocket": "rust-web", "warp": "rust-web", "github.com/gin-gonic/gin": "go-web", "github.com/labstack/echo": "go-web", "github.com/gofiber/fiber": "go-web", "github.com/go-chi/chi": "go-web", "github.com/gorilla/mux": "go-web", "org.springframework": "spring", "org.springframework.boot": "spring", "io.ktor": "ktor", "io.ktor.plugin": "ktor"}

func frameworkFamily(dep string) string {
	l := strings.ToLower(dep)
	if f, ok := frameworkModules[l]; ok {
		return f
	}
	if strings.Contains(l, ":") {
		p := strings.SplitN(l, ":", 2)[0]
		if p == "org.springframework" || strings.HasPrefix(p, "org.springframework.") {
			return "spring"
		}
		if p == "io.ktor" {
			return "ktor"
		}
	}
	for m, f := range frameworkModules {
		if strings.HasPrefix(l, m+"/") && strings.HasPrefix(m, "github.com/") {
			return f
		}
	}
	return ""
}

func frameworkExt(f, p string) bool {
	e := strings.TrimPrefix(strings.ToLower(path.Ext(p)), ".")
	sets := map[string]map[string]bool{"django": {"py": true}, "flask": {"py": true}, "fastapi": {"py": true}, "rust-web": {"rs": true}, "go-web": {"go": true}, "spring": {"java": true, "kt": true, "kts": true}, "ktor": {"java": true, "kt": true, "kts": true}, "rails": {"rb": true, "erb": true}, "phoenix": {"ex": true, "exs": true, "heex": true, "eex": true}, "flutter": {"dart": true}}
	if s, ok := sets[f]; ok {
		return s[e]
	}
	return map[string]bool{"js": true, "jsx": true, "ts": true, "tsx": true, "mjs": true, "cjs": true, "mts": true, "cts": true, "vue": true, "svelte": true, "astro": true, "html": true}[e]
}

func frameworkSeverity(level string) string {
	if level == "error" || level == "high" {
		return "high"
	}
	if level == "warning" {
		return "medium"
	}
	return "low"
}
func frameworkID(rule, file string, line int) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%d", rule, file, line)))
	return "sha256:" + hex.EncodeToString(h[:])
}

func frameworkRuleMatch(r frameworkRule, text string) []int {
	re, err := regexp.Compile(r.pattern)
	if err != nil {
		return nil
	}
	if r.id != "nest-validation-missing-transform" && r.id != "go-http-no-timeouts" {
		return re.FindStringIndex(text)
	}
	window := 200
	if r.id == "go-http-no-timeouts" {
		window = 500
	}
	timeout := regexp.MustCompile(`ReadHeaderTimeout|ReadTimeout|WriteTimeout|IdleTimeout`)
	transform := regexp.MustCompile(`transform\s*:\s*true`)
	for _, found := range re.FindAllStringIndex(text, -1) {
		tail := text[found[1]:]
		check := timeout
		if r.id == "nest-validation-missing-transform" {
			check = transform
		}
		suppressed := false
		for _, token := range check.FindAllStringIndex(tail, -1) {
			if len(utf16.Encode([]rune(tail[:token[0]]))) <= window {
				suppressed = true
				break
			}
		}
		if !suppressed {
			return found
		}
	}
	return nil
}

// RunFrameworkSuite is candidate-only, matching legacy.framework.major-suite.
func RunFrameworkSuite(root string, inventory []byte, digest string) (map[string]any, error) {
	return frameworkSuite(root, inventory, digest, nil)
}

// A dependency selector returns source paths. Its manifest is still required
// for attribution, but must not inflate the count of examined source files.
func frameworkSuite(root string, inventory []byte, digest string, manifests []inventoryEntryDoc) (map[string]any, error) {
	if err := verifyInventoryDigest(inventory, digest); err != nil {
		return nil, err
	}
	var inv inventoryDoc
	if err := json.Unmarshal(inventory, &inv); err != nil {
		return nil, err
	}
	type src struct {
		path, text string
		families   map[string]bool
	}
	files := []src{}
	gaps := []string{}
	examined := 0
	scopes := map[string][]string{}
	addScope := func(e inventoryEntryDoc) {
		if fixturePath(e.Path) {
			return
		}
		dir := path.Dir(strings.ReplaceAll(e.Path, `\`, "/"))
		if dir == "." {
			dir = ""
		}
		for _, d := range e.Dependencies {
			if f := frameworkFamily(d); f != "" {
				scopes[f] = append(scopes[f], dir)
			}
		}
	}
	for _, e := range manifests {
		if _, err := readSealedInput(root, e, inventoryReadLimit); err != nil {
			gaps = append(gaps, "framework-manifest-unverified:"+e.Path)
			continue
		}
		addScope(e)
	}
	for _, e := range inv.Entries {
		addScope(e)
	}
	for _, e := range inv.Entries {
		b, err := readSealedInput(root, e, inventoryReadLimit)
		if err != nil || !utf8.Valid(b) {
			gaps = append(gaps, "framework-input-unverified:"+e.Path)
			continue
		}
		examined++
		fs := map[string]bool{}
		for _, d := range e.Dependencies {
			if f := frameworkFamily(d); f != "" {
				fs[f] = true
			}
		}
		for f, dirs := range scopes {
			if frameworkExt(f, e.Path) {
				for _, dir := range dirs {
					if dir == "" || strings.HasPrefix(strings.ReplaceAll(e.Path, `\`, "/"), dir+"/") {
						fs[f] = true
						break
					}
				}
			}
		}
		files = append(files, src{e.Path, string(b), fs})
	}
	all := map[string][]any{}
	for _, f := range files {
		for family := range f.families {
			for _, r := range frameworkRules[family] {
				if _, err := regexp.Compile(r.pattern); err != nil {
					gaps = append(gaps, "framework-suite-pattern-invalid:"+r.id)
					continue
				}
				if m := frameworkRuleMatch(r, f.text); m != nil {
					line := 1 + strings.Count(f.text[:m[0]], "\n")
					all[family] = append(all[family], map[string]any{"id": frameworkID(r.id, f.path, line), "ruleId": r.id, "severityHint": frameworkSeverity(r.level), "claim": r.message, "file": f.path, "line": line, "evidence": []any{map[string]any{"file": f.path, "line": line, "endLine": line}}})
				}
			}
		}
	}
	results := []any{}
	candidates := []any{}
	families := map[string]bool{}
	for f := range scopes {
		families[f] = true
	}
	for _, f := range files {
		for family := range f.families {
			families[family] = true
		}
	}
	ordered := make([]string, 0, len(families))
	for family := range families {
		ordered = append(ordered, family)
	}
	sort.Strings(ordered)
	unreadable := len(gaps) > 0
	for _, family := range ordered {
		rows := append([]any{}, all[family]...)
		candidates = append(candidates, rows...)
		fg := []string{}
		complete := !unreadable
		status := map[bool]string{true: "candidates", false: "pass"}[len(rows) > 0]
		applicable := false
		for _, file := range files {
			if file.families[family] && (frameworkExt(family, file.path) || len(rows) > 0) {
				applicable = true
				break
			}
		}
		if !applicable {
			fg = append(fg, "no-applicable-source-for-family:"+family)
			complete = false
			status = "unproven"
			gaps = append(gaps, fg[0])
		}
		if len(frameworkRules[family]) == 0 {
			fg = []string{"no-rules-for-family:" + family}
			complete = false
			status = "unproven"
			gaps = append(gaps, fg[0])
		}
		results = append(results, map[string]any{"family": "framework." + family, "status": status, "complete": complete, "candidates": rows, "findings": []any{}, "coverageGaps": fg})
	}
	if len(results) == 0 {
		kind := "framework-no-family-detected"
		if len(inv.Entries) == 0 {
			kind = "framework-denominator-zero"
		}
		gaps = append(gaps, kind)
		results = append(results, map[string]any{"status": "unproven", "complete": false, "coverageGaps": []string{kind}})
	}
	status := "pass"
	if len(candidates) > 0 {
		status = "candidates"
	}
	if len(gaps) > 0 {
		status = "unproven"
	}
	return map[string]any{"schemaVersion": 1, "provider": "framework.major-suite", "providerVersion": "1.0.0", "ownerProvider": "framework.major-suite", "phase": "runtime", "role": "candidate-generator", "status": status, "complete": len(gaps) == 0, "applicable": true, "required": true, "coverage": map[string]any{"pathCount": len(inv.Entries), "examined": examined, "rules": len(frameworkRules)}, "results": results, "candidates": candidates, "findings": []any{}, "receipts": []any{}, "coverageGaps": gaps, "degradation": []any{}}, nil
}
