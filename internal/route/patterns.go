package route

import "regexp"

// ci compiles a pattern with Python's re.I semantics. The Python originals use
// lookaheads in two places; their Go forms are handled in classify.go and paths.go.
func ci(pattern string) *regexp.Regexp {
	return regexp.MustCompile("(?i)" + pattern)
}

var (
	codeExt = ci(`\.(py|pyi|js|jsx|ts|tsx|mjs|cjs|go|rs|java|kt|kts|swift|rb|php|cs|c|cc|cpp|h|hpp|m|mm|scala|sql|sh|bash|zsh|` +
		`vue|svelte|dart|ex|exs|erl|hs|ml|clj|lua|r|jl|tf|proto|graphql|json|ya?ml|toml|ini|cfg|gradle|cmake|mk)$` +
		`|(^|/)(Makefile|Dockerfile|Justfile)$`)
	docPath    = ci(`\.(md|rst|txt|adoc)$|(^|/)(docs?|LICENSE[^/]*|CHANGELOG[^/]*)(/|$)`)
	manifestRE = regexp.MustCompile(`(^|/)(package\.json|Cargo\.toml|pyproject\.toml|go\.mod|requirements[^/]*\.txt|Gemfile|pom\.xml|build\.gradle[^/]*|Package\.swift)$`)
	publicAPI  = ci(`(^|/)(api|public|openapi|proto|schema)(/|\.)|\.(proto|graphql|openapi\.\w+)$`)

	openers = ci(`^(?:(?:please|pls|hey|hi|ok|okay|so|now|then|and|also|first|next|just|can you|could you|would you|will you|` +
		`can we|could we|let'?s|lets|go ahead and|help me|help us|i want to|i need to|i'd like to|i would like to|` +
		`we need to|we should|you should|i want you to|i need you to)\s+)+`)
	tokenRE = ci(`[a-z0-9][a-z0-9'_./\\-]*`)

	// A method request must be a positive, direct QA action, not a mention of
	// tests, a request to write tests, or a request to diagnose a failed check.
	// Restrict generic testing/qualification verbs to issue, artifact or journey
	// targets. Explicit QA commands are handled separately in classify.go.
	qaCorrection = ci(`^(?:(?:no[,!]|you will|we will|i want you to|i need you to|please|now|then|just|can you|could you|will you|you should|let'?s|go ahead and)\s+)+`)
	qaRequest    = ci(`^(?:qa\b(?:\s*$|\s+(?:the|this|that|these|those|our|all|both|on|for)\s+|\s+now\b|\s+[a-z0-9-]+\s+(?:app|build|journeys?)\b)|(?:run|start|perform|do|execute)\s+(?:the |a |an )?(?:qa\b|(?:declared |native |go |desktop |integration |customer |user |end-to-end |e2e |test ){0,3}journeys?\b|(?:customer|user|integrated)\s+(?:onboarding|checkout|sign-in|login)\s+journeys?\b)|` +
		`test\s+and\s+close\b|(?:test|exercise)\s+(?:and verify\s+)?(?:the |this |that |these |those |all (?:the )?|both )?(?:installed |signed |native |integrated |desktop |mobile |candidate |actual ){0,2}(?:app|application|build|artifact|customer journeys?|user journeys?|ui flows?|issues?|[0-9]+\s+issues?)\b|` +
		`check\s+(?:the |this |that |our )?(?:customer|user)\s+(?:onboarding|checkout|sign-in|login)\s+(?:flow|journey)\b\s+(?:from|through)\s+\S|` +
		`(?:qualify|requalify)\s+(?:the |this |that |these |those |all (?:the )?|both )?(?:installed |signed |native |integrated |desktop |mobile |candidate |actual )?(?:app|application|build|artifact|release candidate|journeys?|issues?|[0-9]+(?:\s+issues?)?|pr|pull request|[a-z0-9-]+\s+(?:app|build|journeys?))\b)`)

	// Match direct actions and their distinguishing objects, not mentions of
	// skill names, comparisons, generic coding verbs, or generic "design".
	methodNegation             = ci(`^(?:don't|do not|never|skip|no)\s+(?:(?:run|start|perform|do|execute)\s+)?(?:the\s+)?(?:qa|test|debug|diagnose|review|audit|design|architect|work[ -]orders?|write|draft)\b`)
	approvedWorkorderExecution = ci(`^(?:implement|execute|apply)\s+(?:(?:the|this|that|an?|our)\s+)?(?:approved|frozen|settled)\s+work[ -]orders?\b`)
	directMethodRequests       = []struct {
		skill   string
		pattern *regexp.Regexp
	}{
		{"legion:workorder", ci(`^(?:(?:create|prepare|generate|draft|write)\s+(?:(?:the|a|our|these|independent|executable|testable)\s+){0,4}work[ -]orders?\b|(?:turn|convert|break|split|decompose)\s+.{1,120}\b(?:into|down into)\s+(?:(?:small|independent|executable|testable|implementation)\s+){0,3}(?:work[ -]orders?|tasks|slices)\b)`)},
		{"legion:review", ci(`^(?:review|inspect|check over|look over)\s+(?:(?:the|this|that|our|my|staged|current|changed|proposed|latest|combined|code)\s+){0,4}(?:diff|pr|pull request|patch|commits?|branch|changes?)\b`)},
		{"legion:audit", ci(`^(?:audit\s+(?:(?:the|this|our|my|entire|whole|full|current|existing)\s+){0,4}(?:repo(?:sitory)?|codebase|subsystem|architecture)\b|(?:assess|measure|audit)\s+(?:the |our )?(?:historical|project-wide|repo-wide)\s+regression\s+coverage\b)`)},
		{"legion:designer", ci(`^(?:design|redesign|restyle|mock up|critique|polish|create|build)\s+(?:(?:the|this|that|our|my|an?|new|visual|mobile|desktop|web|onboarding|settings|responsive)\s+){0,5}(?:screen|page|dashboard|wireframe|mockup|mock-up|logo|poster|layout|ui|slide|banner)\b`)},
		{"legion:writing", ci(`^(?:draft|write|rewrite|edit|proofread)\s+(?:(?:the|this|that|our|my|an?|new|public|customer|internal|external|short)\s+){0,5}(?:email|letter|blog post|post|article|copy|release (?:notes|announcement)|changelog|documentation|prose|speech|paragraph)\b`)},
		{"legion:architect", ci(`^(?:(?:architect|design|redesign|propose|settle|choose)\s+(?:(?:the|this|that|our|my|an?|new|technical|system|software)\s+){0,4}(?:architecture|technical shape|service boundary|module boundaries|api contract|storage model|migration strategy|engineering design)\b|(?:write|draft|prepare)\s+(?:(?:the|this|our|an?)\s+){0,2}(?:engineering spec(?:ification)?|technical design|architecture decision|adr|observable acceptance criteria)\b|how should (?:we|i)\s+(?:architect|structure|design)\s+(?:(?:the|this|our|an?)\s+){0,3}(?:api|engine|system|service|subsystem|storage|module)\b)`)},
	}

	// Test is selected only for a direct test action. Keep the target words
	// bounded so ordinary engineering edits do not become Test, while allowing
	// realistic target qualifiers (browser, handler, trace, performance, etc.).
	historicalSuiteScope = ci(`\b(?:historical|repo-wide|project-wide|system-wide) (?:regression )?(?:gaps|coverage)\b`)
	legacySuiteRequest   = ci(`^(?:audit|assess)\s+(?:(?:the|our|this|existing|legacy)\s+){0,3}test suite(?:$|[.!?]| for (?:gaps|coverage|redundancy|historical)\b)`)
	testSuiteRequest     = ci(`^replay (?:our |the )?(?:old bugs|regressions|historical failures)\b`)
	// Negating a target or environment leaves the requested authoring action intact.
	testScopeConstraint    = ci(`\b(?:do not|don't|don’t|never|avoid|skip|no)\s+(?:(?:run|execute|write|add)\s+)?(?:(?:the|these|those|any|unit|regression|integration)\s+){0,3}tests?\s+(?:against|outside|on|using|with|in|via|under|from)\s+[^\s,;.]+`)
	testAuthorAlias        = ci(`^\s*test-author\b`)
	testAbsence            = ci(`\b(?:(?:there (?:are|were)|(?:we|they|i) (?:have|had)|(?:it|this|that) has) no (?:existing )?tests?|no (?:existing )?tests? (?:covers?|checks?|exists?|exercises?|verifies|verify|fails?|catches|catch|handles?|protects?|detects?|reproduces?))\b`)
	testCancellation       = ci(`\b(?:(?:do not|don't|don’t|never|cancel|skip|avoid|stop)\s+(?:write|add|run|execute|author|create)\s+(?:any|them|those|these)(?:\s+(?:yet|now|at all))?\s*(?:$|[.,;!\n])|(?:do not|don't|don’t|never|no)\s+(?:(?:run|execute|write|add|the|any|unit|regression)\s+){0,4}tests?\s+(?:in any environment|on any host|anywhere|at all)\b)`)
	testPlusRepair         = ci(`(?:\b(?:and|then)\s+|[;\n]\s*(?:then\s+)?)(?:also\s+)?(?:fix|repair|patch|implement|correct)\b`)
	repairTestFirst        = ci(`^(?:fix|repair|patch|implement|correct)\b.+\btest[ -]first[.!?]?$`)
	testRequest            = ci(`^(?:(?:write|author|create|add|run|execute)\s+(?:(?:a|an|the|this|these|our|new|focused|existing|browser|go|rust|python|java|swift|handler|api|trace|performance|perf|only|for)\s+){0,7}(?:unit|component|integration|regression|property|fuzz|invariant|race|browser|trace|performance|perf)?\s*tests?(?:$|[.,;!?]|\s+(?:only|for|on|that|to|against|covering|using|with|in|of|through|via|and|before|after)\b))`)
	methodQAComponent      = ci(`\b(?:unit tests?|component tests?|build scripts?|test fixtures?|test code)\b`)
	methodFixAction        = ci(`^(?:fix|patch|repair|resolve|handle|stop|prevent|correct)\b`)
	methodDiagnosticAction = ci(`^(?:debug|diagnose|troubleshoot|investigate|find out why|figure out why|find the cause|why)\b`)
	methodHistoricalFault  = ci(`\b(?:earlier|prior|previous|previously|yesterday|last (?:build|run|test|week))\b`)

	// Negation anywhere in the prompt overrides the same selected method,
	// not an unrelated method. Do not infer a positive action from the veto.
	methodVetoPrefix = `\b(?:don't|don’t|do not|never|skip|avoid|no|not)\s+(?:(?:run|start|perform|do|execute|load|use|the|a|an|this|that|any)\s+){0,4}`
	methodVetoes     = map[string]*regexp.Regexp{
		"legion:architect": ci(methodVetoPrefix + `(?:architect(?:ure)?|design|specify)\b`),
		"legion:workorder": ci(methodVetoPrefix + `(?:(?:create|prepare|generate|draft|write)\s+)?work[ -]orders?\b`),
		"legion:review":    ci(methodVetoPrefix + `(?:code\s+)?review\b`),
		"legion:audit":     ci(methodVetoPrefix + `audit\b`),
		"legion:designer":  ci(methodVetoPrefix + `(?:design|redesign|restyle|mock up)\b`),
		"legion:writing":   ci(methodVetoPrefix + `(?:write|draft|rewrite|edit|proofread|revise|polish)\b`),
		"legion:delivery":  ci(methodVetoPrefix + `(?:deliver|start|execute|run)\b`),
		"legion:test":      ci(methodVetoPrefix + `(?:tests?|regression|test-first)\b`),
		"legion:qa":        ci(methodVetoPrefix + `(?:qa|tests?|exercise|qualify|requalify)\b`),
		"legion:debug":     ci(methodVetoPrefix + `(?:debug(?:ging)?|diagnos(?:e|is|ing)|troubleshoot|investigate|find the cause|find out why)\b`),
	}
	methodReviewScopeVeto = ci(`\b(?:not|rather than|instead of|without)\s+(?:(?:a|an|the|this|that|any|actual|code|reviewing)\s+){0,4}(?:diff|pr|pull request|patch|commits?|branch|changed files)\b`)
	methodExecutionVeto   = ci(methodVetoPrefix + `(?:implement|execute|apply|build)\b`)

	softCue  = ci(`^(should|which|what|how|is it|would it|was it|worth|options|decide)`)
	askVerb  = ci(`^(write|draft|prepare|create|make|put together|sketch|outline|produce|come up with|give me|tell me|show me|recommend|suggest|advise|explain|list|help me|help us|tell us|look at|think about|consider|build|develop)\b`)
	forceDo  = ci(`\b(just do it|no jury|no council|skip (the )?(design|planning|plan|jury|council)|don'?t (design|plan) (it|this)|no design needed|without (a )?(plan|design))\b`)
	forceDes = ci(`\b(design (this|it|that) (first|properly|carefully)|design first|design this|plan (this|it) first|let'?s design|needs a design)\b`)

	chitchat = ci(`^(hi|hello|hey|thanks|thank you|thx|ok|okay|yes|yep|yeah|no|nope|sure|cool|great|nice|got it|sounds good|go ahead|` +
		`continue|proceed|please continue|lgtm|perfect|awesome|good|fine|done|stop|never ?mind|carry on|keep going|good morning|good night)\b[\s\w,.!?'-]{0,40}$`)

	sentry = ci(`\b(monitor|babysit|poll|keep (an eye|checking|watching)|check back|ping me|remind me (to|about|every|at|when|in|on|tomorrow|later|next|this|if|each)|wake me|notify me|alert me|` +
		`(let|tell) me know (when|if|once)|(check|look in|look at|follow up|come back|circle back)( on| in on| with)? .{0,50}\b(tomorrow|tonight|later today|in \d+ ?(min|mins|minutes|hours?|hrs?|days?)|next (week|hour|day)|this (morning|afternoon|evening))|on a schedule|periodically|recurring|cron|watchdog|watch (the|this|for|my|our)|` +
		`(schedule|set up|create) (a |an )?(recurring |periodic )?(check|checks|watchdog|wake-?up|reminder)|` +
		`every (\d+ |other |few )?(second|minute|hour|day|week|morning|evening|night|monday|tuesday|wednesday|thursday|friday|weekday)s?)\b`)
	council = ci(`(^|\b)(council:|the council\b|^council\b)|\b(convene (the )?council|ask the council|council (review|session|seats?)|red[- ]team|devil'?s advocate|adversarial (review|challenge)|` +
		`stress[- ]test (the|this|my|our) (plan|design|decision|proposal|approach|strategy)|poke holes|` +
		`challenge (this|the|my|our) (plan|decision|design|proposal|assumptions?|approach)|independent (jurors|panel))\b`)

	reviewObject = `diff|pr|pull request|change|changes|code|commit|commits|patch|implementation|work|branch|fix|migration|tests?|` +
		`results?|output|claims?|report|plan|design|spec|proposal|draft|document|copy|analysis|findings|answer|deliverable|` +
		`refactor|rewrite|pipeline|workflow|config|configuration|script`
	oracle = ci(`\b((review|audit|inspect|check over|look over) (?:[\w'-]+ ){0,3}?(?:` + reviewObject + `)\b|audit (the|this|my|our|that)\b|` +
		`(code|independent|second|fresh|full) review|` +
		`verify (that|whether|if|the|it|this|my|your|everything)|validate (the|that|this|my|your|everything)|` +
		`double[- ]check|sanity[- ]check|cross[- ]check|independent(ly)? (check|verif)\w*|` +
		`(does|do) (this|it|that|the( \w+){1,3}) (meet|satisfy|match|cover|fulfil|fulfill|follow|comply)|` +
		`(did|have) (you|we|i) (miss|cover|finish|complete|implement|break)|` +
		`is (this|that|it|the( \w+){1,3}) (correct|right|done|complete|safe|ready|actually (done|fixed|working))|` +
		`against (my|the|our) (request|requirements?|spec|criteria|acceptance|ticket|task|brief|original)|` +
		`check (my|the|our|this|that) (work|changes|implementation|answer|output|result|results|fix|patch)|` +
		`(a |another )?(second|fresh) (pair of )?eyes|once[- ]over|give (it|this|that|the( \w+){1,3}) a (look|read|check|review)|take a (second )?look at (my|the|this|our) (work|changes|diff|patch|fix|code))\b`)
	scout = ci(`\b(find (me |us )?(where|all|every|the (file|files|function|functions|class|module|code|definition|implementation|usage|usages|caller|callers|place|places|config|script|test|tests|handler|endpoint)|(a |any )?(usage|usages|caller|callers))|locate|look up|` +
		`where (is|are|does|do|did|can|would|should|was|were)|(overview|tour|rundown) of|how (the|our|this|that)( \w+){1,4} (works?|is (organi[sz]ed|structured|laid out|wired)|are (organi[sz]ed|structured|laid out|wired))|which (of (the|our|these|those) )?(file|files|module|modules|function|functions|class|classes|service|services|crate|crates|package|packages|` +
		`test|tests|script|scripts|config|endpoint|endpoints|table|tables|handler|handlers)|` +
		`what (calls|uses|references|imports|depends on|reads|writes|owns|touches)|who (calls|uses|owns|writes|reads)|` +
		`how (does|is|are|did)\b|` +
		`explain how|walk me through|understand how|trace (the|how|where)|investigate|explore|map (out )?the|` +
		`list (all |every )?(the )?(usages|callers|uses|places?|files|modules|endpoints|call ?sites|references|dependencies)|` +
		`what does .{1,60} do\b|show me (the|where|how|every|all)|call sites?|dependency graph|call graph|` +
		`search (the )?(code|codebase|repo|repository|logs?|docs?) for|grep for)\b`)
	researchVerb = ci(`\b(research|look into|find (sources|studies|papers|articles|data|statistics|evidence|examples)|literature review|what do (studies|experts|reviews|sources) say|` +
		`gather (data|sources|information|evidence)|fact[- ]check|survey (the|of)|market (size|sizing|scan)|competitor (analysis|research|scan)|` +
		`who are (the|our) (competitors|rivals)|find out (about|what|how many|how much))\b`)
	diag = ci(`\b(bisect|why (is|are|does|do|did|was|were|isn'?t|aren'?t|doesn'?t|don'?t|won'?t|can'?t|would|has|have|hasn'?t|haven'?t)|find out why|figure out why|` +
		`root[- ]cause|debug|diagnose|troubleshoot|what'?s (wrong|causing|going on|happening|breaking)|what is (wrong|causing|breaking)|` +
		`what is going on|what'?s going on|what is happening|(not|isn'?t|aren'?t|stopped|stops) working|doesn'?t work|won'?t (start|run|build|compile|load|boot)|keeps? (failing|crashing|breaking|timing out|hanging))\b`)
	brk = ci(`\b(bug|bugs|broken|stack overflow|overflows?|out of memory|infinite loop|time[sd]? out|regress\w*|crash(es|ed|ing)?|regression|regressions|flaky|hangs?|hanging|deadlocks?|memory leak|leaks?|` +
		`exception|exceptions|traceback|stack ?trace|segfault|panic|wrong (result|output|value|total|answer)|off by one|` +
		`(fail|fails|failed|failing|failure|failures|errors?|errored)|(getting|got|returns?|returning|receiving|received|seeing|saw) (an? )?(5\d\d|4\d\d)\b|(5\d\d|40[0-9]|404) (error|response|status))\b`)
	delivery = ci(`\b(commit (this|these|the|my|all|everything|it|changes)|git commit|push (this|these|the|my|it|to (main|origin|remote)|everything|changes)|git push|` +
		`(open|create|make|raise|file) (a |the |an )?(pr|pull request)|update the (pr|pull request)|ship (it|this|the|these)|` +
		`merge (the |this |my )?(pr|pull request|branch|changes)|cut (a |the )?release|tag (a |the )?release|tag (it|this|the (commit|build|branch))|deploy(ing)?|` +
		`publish (it |the |this |a )?(to )?(the )?(npm|pypi|crates|crates\.io|package|crate|release|library|module|version|build|registry)|run the release|release (it|this|the)|release v?\d[\w.]* to |rebase (this|the|my|onto|on|it|branch)|git rebase (-|origin|main|onto)|land (the|this) (pr|pull request|change))\b`)
	deliveryHigh = ci(`\b(deploy(ing)?|publish|release|merge|rebase|land|ship)\b`)
	trivial      = ci(`\b(typos?|misspell\w*|spelling|punctuation|whitespace|indentation|trailing (space|spaces|whitespace|comma|newline|semicolon)|` +
		`capitali[sz]\w*|lowercase|uppercase|(bump|update) the (version|copyright year|year)|one[- ]line|one[- ]character|single (line|character)|` +
		`(change|update|fix|reword) the (\w+ ){0,3}(wording|text|label|title|heading|caption|tooltip|comment|message)( of| on| in| for)?|` +
		`rename (the )?(local )?(variable|var|parameter|param|argument|const|constant) \w+ to \w+|convert (this|that|the following) \w+ (to|into) \w+|blank lines?|empty lines?|extra (spaces?|lines?|newlines?)|newline at (the )?end|unused imports?|indent(ation|ing)? (the|with)|dead code)\b`)
	edit = ci(`\b(add|implement|create|build|write|refactor|rewrite|migrate|convert|port|extract|split|wire( up)?|hook up|integrate|support|introduce|replace|swap|upgrade|` +
		`remove|delete|drop|rename|move|change|update|modify|make|set up|configure|enable|disable|fix|patch|tweak|optimi[sz]e|speed up|improve|clean up|simplify|` +
		`handle|cache|retry|log|expose|deprecate|inline|parallel[il][sz]e|generate|scaffold|bump|revert|undo|stub|mock|document|install|rotate|revoke|encrypt|decrypt|sanitize|sanitise|escape|harden|backfill|dedupe|deduplicate|throttle|debounce|paginate|batch|memoize|vendor|pin|unpin|lock down|secure|redact|obfuscate|serialize|deserialize|persist|index|prefetch|lazy[- ]load|rollback|polyfill|transpile|bundle|minify)\b`)
	fixVerb = ci(`\b(fix|patch|repair|resolve|handle|stop|prevent|correct)\b`)
	l2Eng   = ci(`\b(across|everywhere|all (of )?(the |our |my )?(services|packages|modules|crates|files|endpoints|call ?sites|callers|usages|components|screens|pages|tests)|` +
		`every (service|package|module|crate|file|endpoint|component|screen|page|test)|multiple (services|packages|modules|crates|components)|` +
		`public (api|interface|surface)|breaking change|new (dependency|library|package|crate)|add (a |the )?(new )?(dependency|library|package|crate)|` +
		`monorepo|whole (codebase|repo|project|app)|entire (codebase|repo|project|app)|schema change|rewrite (the )?(whole|entire)|` +
		`(upgrade|migrate) (from|to|the) (\w+ )?(framework|major version|v\d+|version \d+)|major version)\b`)
	crossRepo = ci(`\b(cross[- ]repo(sitory)?|across (all |the |both |our )?(repos|repositories)|multiple (repos|repositories)|every repo(sitory)?|all (the |our )?(repos|repositories)|both repos)\b`)

	delVerb   = `(?:delet\w*|purg\w*|wip\w*|eras\w*|drop\w*|truncat\w*|remov\w*|destroy\w*|scrub\w*)`
	delObject = `(?:users?|customers?|accounts?|tenants?|production|prod|databases?|db|tables?|backups?|records|rows|user data|customer data|personal data|pii)`

	// criticalTerms carries "tables?" without the Python lookahead (?! of contents);
	// criticalHit applies that exclusion to each match.
	criticalTerms = ci(`\b(migrations?|(db|database|schema|table|data) migrat\w+|migrat\w+ (the )?(db|database|schema|tables?|columns?|data)\b|` +
		`security|secrets?|credentials?|encrypt\w*|decrypt\w*|vulnerabilit\w+|xss|csrf|sql injection|row[- ]level|` +
		`auth|authn|authz|authentication|authorization|authorisation|oauth|jwt|sso|2fa|mfa|rbac|access control|passkeys?|` +
		`sign(ing)? (key|keys|identity|certificate|certificates|secret|secrets|the (app|build|binary|release|installer))|code[- ]?sign\w*|notari[sz]\w*|signing|entitlements?|` +
		`payments?|billing|stripe|refunds?|chargebacks?|` +
		delVerb + `\b(?:\s+\S+){0,4}?\s+` + delObject + `\b|` +
		`data (deletion|erasure|retention)|erasure|gdpr|ccpa|right to be forgotten|` +
		`race conditions?|data races?|deadlocks?|mutex(es)?|semaphores?|concurren(t|cy)|thread[- ]safe\w*|lock contention|atomic(ity)?|` +
		`(add|take|hold|acquire|release|need|put) (a |the )?(lock|mutex|semaphore)\b|locking|(two|multiple|several|many|parallel) (threads|workers|processes|goroutines|writers|readers)|corrupt\w* (state|data|counter|counters))\b`)
	publish = ci(`\b(publish|post (it|this|that|the|our|my|a|to|on)|tweet|send (out|the|this|it|an?|our) .{0,40}(to|via|email|newsletter)|email (all|everyone|the list|subscribers|customers|the team|the whole)|` +
		`announce\w*|go live|broadcast|mass[- ]mail|blast|submit (the|this|my|our) (application|form|filing|tax|return|report)|file (the|my|our) (taxes|return|claim)|` +
		`schedule (the |this |a )?(post|campaign|email|send|newsletter)|launch (the|this|our|a) (campaign|product|site|page|newsletter|ad))\b`)
	spend = ci(`\b(buy|purchase|order (the|a|some|new)|pay (the|for|my|our|this|them)|payment of|wire (the|transfer)|transfer (the )?(funds|money|\$)|refund|charge (the|their|my|our)|` +
		`subscribe to|renew (the|my|our)|book (a|the|my|our)|ad spend|budget of|invoice (the|this|them)|increase (the )?(budget|spend))\b`)
	destroy = ci(`\b(permanently|(delete|close|terminate|deactivate) (my|the|our|this|that) (\w+ ){0,3}(account|profile)|delete (all|every|the (whole|entire))|permanently (delete|remove)|wipe|purge|erase|empty (the )?trash|shred|` +
		`cancel (my|the|our) (\w+ ){0,2}(subscription|account|policy|contract|membership|plan|booking|order))\b`)
	pluralSlice  = ci(`\b(all (\d{2,}|twenty|thirty|forty|fifty|a hundred|hundreds of)\b|(\d{2,}|twelve|twenty|thirty|a dozen|dozens of|hundreds of) (\w+ ){0,3}(variants|versions|pages|posts|emails|files|sections|chapters|drafts|options|ideas|headlines|slides|items|products|listings|entries|articles|descriptions|translations))\b`)
	makeVerb     = ci(`\b(polish|redesign|restyle|revamp|rework|write|draft|create|prepare|produce|compile|generate|build|put together|make|organi[sz]e|plan out|set up|design)\b`)
	lookupOnly   = ci(`\b(summari[sz]e|summary|translate|proofread|reformat|format|look up|convert (this|the) (to|into)|tl;?dr|what('?s| is) (the )?(time|date|weather)|define|definition of|spell|rephrase|shorten|rename (the )?files?|sort (the )?(files|list))\b`)
	visualObject = ci(`\b(logo|poster|flyer|banner|icon|icons|landing page|website|web page|slide|slides|deck|layout|mock-?up|ui|interface|brand|illustration|card|brochure|packaging|palette|infographic|thumbnail|wireframe)\b`)
	// uiPhrase is a visual word and a place in the interface in one request. The
	// place alone (screen, dashboard, settings) stays an engineering word.
	uiPhrase = ci(`\b(polish|redesign|restyle|layout|style|styling|spacing|visuals?|theme|ux|ui)\b.*\b(screens?|dashboards?|settings|modals?|sidebar|navbar|onboarding)\b|` +
		`\b(screens?|dashboards?|settings|modals?|sidebar|navbar|onboarding)\b.*\b(polish|redesign|restyle|layout|style|styling|spacing|visuals?|theme|ux|ui)\b`)
	// sageShape is what makes a design Sage's: a contested choice, or a shape that
	// several programs, a migration or an irreversible step hang on. A design on a
	// critical path is Sage's too (tier0).
	sageShape = ci(`\b(trade-?offs?|pros and cons|compare|evaluate|weigh up|think through|versus|vs|should (we|i|the|this|our|it|that|these)|which (approach|option|design|architecture)|` +
		`what (approach|architecture|design)|options for|decide (whether|between|on)|worth (it|doing|the (effort|cost|trouble)|switching|migrating|adopting)|(best|better|good|right|ideal) (\w+ ){0,3}(strategy|approach|architecture|structure|pattern|way)|` +
		`how (would|should|do|can|could) (you|we|i) (approach|structure|design|architect|model|organi[sz]e|plan|go about|roll ?out|migrate)|(two|three|four|five|\d+) (ways|options|alternatives)|` +
		`migrat\w+|cutover|irreversible|one-way|without downtime|splitting the \w+|cross-cutting|third parties|` +
		`(two|three|four|five|\d+|several|multiple|many|all|both|every) (\w+ ){0,3}(apps?|applications|services|clients|platforms|products|teams))\b`)
	codeish = ci(`\b(calculated|computed|implemented|defined|wired|parsed|serialized|instantiated|registered|invoked|called|imported|exported|overridden|initiali[sz]ed|dispatched)\b`)
	// codeToken is case-sensitive in Python (no re.I).
	codeToken   = regexp.MustCompile("\x60[^\x60]+\x60|\\b[a-z]+_[a-z_0-9]+\\b|\\b[a-z]+[A-Z][A-Za-z0-9]+\\b|\\b\\w+\\(\\)")
	failSignals = ci(`\b(qa journeys?|build|builds|test|tests|ci|lint|linter|compile|compilation|typecheck|type check|pipeline|suite|job|workflow|check|checks|gate|install|installs)\b.{0,50}\b(fail|fails|failed|failing|failure|failures|broke|broken|red|errors?|errored|crash(es|ed)?)\b|` +
		`\b(fail|fails|failed|failing|failure|failures|broken|red|flaky)\b.{0,30}\b(build|builds|test|tests|ci|lint|compile|typecheck|pipeline|suite|job)\b|` +
		`\b(build|builds|test|tests|ci|pipeline|suite|job)\b.{0,20}\bflaky\b|` +
		`\btraceback\b|\bpanic:|\bexit (code|status) [1-9]|\berror\[e\d+\]|\bassertionerror\b|\bsegfault\b|\bstack ?trace\b|` +
		`\b(type|reference|syntax|import|module not found|key|value|attribute|runtime)error\b|\bnullpointerexception\b|\bnpm err!|\berror ts\d+|\bfailed:|\bcompilation error`)

	domainEngineering = ci(`\b(code|codebase|repo|repository|function|functions|class|classes|method|methods|module|modules|crate|crates|package|packages|api|apis|endpoint|endpoints|` +
		`bug|bugs|build|builds|compile|compiler|test|tests|qa journeys?|lint|linter|ci|pipeline|deploy|deployment|database|db|sql|query|queries|schema|migration|migrations|` +
		`refactor|branch|commit|commits|pr|pull request|merge|rebase|git|github|npm|pnpm|cargo|pip|python|rust|swift|kotlin|typescript|javascript|java|golang|` +
		`react|vue|backend|frontend|server|client|cli|sdk|library|dependency|dependencies|docker|kubernetes|config|configuration|webhook|webhooks|http|json|yaml|regex|` +
		`stack ?trace|traceback|exception|thread|threads|cache|caching|queue|worker|workers|middleware|auth|authentication|payments?|billing|retry|retries|backoff|` +
		`parser|serializer|handler|handlers|component|components|hook|hooks|readme|changelog|binary|installer|entitlements?|signing|notari[sz]\w*|feature flag|` +
		`settings|toggle|button|dropdown|modal|dark mode|sidebar|navbar|screen|variable|variables|file|files|path|paths|directory|` +
		`sync|offline|logging|logs?|metrics|latency|throughput|memory|performance|crash|crashes|race condition|deadlock|mutex|concurrency|ios|android|macos|xcode|gradle|lockfile|script|scripts|` +
		`monolith|microservices?|services?|architecture|plugins?|error messages?|rate limit\w*|sandbox\w*|env var|environment variable|stdout|stderr|passkeys?|tokens?|session ids?|dashboards?|spinners?|widgets?|security|tenants?|nightly|jobs?|cron|failover|region|regions|monorepo|logic|docstrings?|timeouts?|buffers?|parse|parsers?|startup|production|staging|prod|logged in|login|log in|sign[- ]in|sessions?|runtime|segfault|v?\d+\.\d+\.\d+|forms?|inputs?|validation|validate|keystrokes?|search box|debounc\w*|lookups?|call sites?|callers?|usages?|definition|implementation|signup|passwords?|columns?|fields?|payload|status code|urls?|csv|xml|gzip|rest|grpc|graphql|openapi|websockets?|memoiz\w*|paginat\w*|serializ\w*|deserializ\w*|rollback|implement|stub|mock|threads?|counter|api)\b`)
	domainDesign = ci(`\b(ui|ux|logo|logos|layout|mock-?ups?|wireframes?|typography|font|fonts|color palette|colour palette|palette|illustration|illustrations|icon|icons|figma|sketch|` +
		`visual identity|brand identity|poster|flyer|banner|infographic|moodboard|style guide|design system|landing page design|hero image|visual design|graphic|graphics|` +
		`spacing|padding|gradient|animation|motion design|brochure|packaging|thumbnail|slide design)\b`)
	domainWriting = ci(`\b(release notes?|email|emails|blog post|blog|article|essay|draft|copy|copywriting|headline|headlines|paragraph|proofread|rewrite|tone|cover letter|speech|` +
		`press release|caption|captions|bio|story|chapter|post|memo|letter|report|abstract|summary|tagline|slogan|product descriptions?|documentation|docs)\b`)
	domainResearch = ci(`\b(research|literature|study|studies|paper|papers|sources|citations?|survey|market size|competitors?|competitive|benchmark|benchmarks|statistics|evidence|findings|` +
		`whitepaper|state of the art|systematic review|trend|trends|industry report|analyst|due diligence)\b`)
	domainMarketing = ci(`\b(campaign|campaigns|seo|sem|ads?|advertising|positioning|pricing|price|launch|go-to-market|gtm|funnel|conversion|landing page|brand|branding|audience|` +
		`social media|instagram|tiktok|linkedin|twitter|youtube|influencer|keywords?|backlinks?|click-through|ctr|roas|cpa|lead gen|leads|webinar|promo|promotion|` +
		`newsletter strategy|customer segment|value proposition|messaging|newsletter|newsletters|content strategy|content calendar|sale|subscribers)\b`)
	domainOperations = ci(`\b(calendar|meeting|meetings|meeting notes|agenda|inbox|invoice|invoices|receipt|receipts|expense|expenses|schedule|appointment|reservation|booking|travel|flight|` +
		`folder|folders|filing|payroll|timesheet|spreadsheet|to-?do|reminder|reminders|daily briefing|briefing|follow-?up|vendor|supplier|onboarding|hr|` +
		`standup|stand-up|attendees|rsvp|declutter|archive|downloads|my drive|downloads folder|tax|taxes|bookkeeping)\b`)

	extEngineering = ci(`\.(py|pyi|js|jsx|ts|tsx|mjs|cjs|go|rs|java|kt|kts|swift|rb|php|cs|c|cc|cpp|h|hpp|m|mm|scala|sql|sh|bash|vue|svelte|dart|ex|exs|toml|ya?ml|json|gradle|proto|tf|lock|md)$`)
	extDesign      = ci(`\.(png|jpe?g|svg|fig|psd|ai|sketch|ico|gif|webp|xd)$`)
	extOperations  = ci(`\.(csv|xlsx?|ics|eml|ods)$`)
	extWriting     = ci(`\.(docx?|txt|rtf|pages)$`)

	pathLineNumber = regexp.MustCompile(`\.[A-Za-z0-9]{1,12}$`)
	windowsDrive   = regexp.MustCompile(`^[A-Za-z]:`)
	tierWordRE     = regexp.MustCompile(`\s+`)
	designWord     = regexp.MustCompile(`^(re)?design\b`)
	planWord       = ci(`\b(plan|design|proposal|spec)\b`)
	delVerbPrefix  = ci(`^(?:delet|purg|wip|eras|drop|truncat|remov|destroy|scrub)`)
)
