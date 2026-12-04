import json
import os
import re

HERE = os.path.dirname(os.path.abspath(__file__))
RULES_PATH = os.path.join(HERE, "rules.json")

RISKS = ("L0", "L1", "L2", "L3")
INTENTS = ("design", "do")
ROLES = ("legion", "scout", "sage", "alchemist", "alchemist-specialist", "oracle", "council", "sentry")
DOMAINS = ("engineering", "design", "writing", "research", "marketing", "operations", "other")
CONDITION_KEYS = ("domain", "critical_path", "failure")
ROUTE_KEYS = ("role", "intent", "risk", "conditions", "why", "tier_used", "abstained")
RULE_KEYS = ("schema", "roles", "domains", "intent", "explicit", "events", "depth")
DEPTH_KEYS = ("l0_max_files", "l0_max_changed_lines", "l2_min_packages", "l3_min_packages")
DEFAULT_DEPTH = {"l0_max_files": 1, "l0_max_changed_lines": 19, "l2_min_packages": 2, "l3_min_packages": 3}
TIER1_ROLES = ("legion", "scout", "sage", "alchemist", "oracle")
WHY_MAX = 200
LINE_MAX = 300
PROMPT_CAP = 4000

DEFAULT_CRITICAL = [
    "**/migrations/**", "**/auth/**", "**/signing/**", "**/entitlements/**", "**/*.entitlements",
    "**/payments/**", "**/billing/**",
]

UNTYPED_PREFIXES = (
    "[Pulse Chat",
    "Another Claude session sent a message",
    "<cross-session-message",
    "<task-notification>",
    "<system-reminder>",
    "<side-sessions-event>",
    "<scheduled-task",
    "<ci-monitor-event>",
    "Stop hook feedback:",
    "[SYSTEM NOTIFICATION",
)
UNTYPED_MARKERS = ("Generate 0 to 3 hyperpersonalized suggestions",)

CODE_EXT = re.compile(
    r"\.(py|pyi|js|jsx|ts|tsx|mjs|cjs|go|rs|java|kt|kts|swift|rb|php|cs|c|cc|cpp|h|hpp|m|mm|scala|sql|sh|bash|zsh|"
    r"vue|svelte|dart|ex|exs|erl|hs|ml|clj|lua|r|jl|tf|proto|graphql|json|ya?ml|toml|ini|cfg|gradle|cmake|mk)$"
    r"|(^|/)(Makefile|Dockerfile|Justfile)$",
    re.I,
)
DOC_PATH = re.compile(r"\.(md|rst|txt|adoc)$|(^|/)(docs?|LICENSE[^/]*|CHANGELOG[^/]*)(/|$)", re.I)
MANIFEST = re.compile(r"(^|/)(package\.json|Cargo\.toml|pyproject\.toml|go\.mod|requirements[^/]*\.txt|Gemfile|pom\.xml|build\.gradle[^/]*|Package\.swift)$")
PUBLIC_API = re.compile(r"(^|/)(api|public|openapi|proto|schema)(/|\.)|\.(proto|graphql|openapi\.\w+)$", re.I)
PACKAGE_ROOTS = ("packages", "crates", "apps", "libs", "engine", "services", "modules", "plugins")

_FLAGS = re.I

OPENERS = re.compile(
    r"^(?:(?:please|pls|hey|hi|ok|okay|so|now|then|and|also|first|next|just|can you|could you|would you|will you|"
    r"can we|could we|let'?s|lets|go ahead and|help me|help us|i want to|i need to|i'd like to|i would like to|"
    r"we need to|we should|you should|i want you to|i need you to)\s+)+",
    _FLAGS,
)
TOKEN = re.compile(r"[a-z0-9][a-z0-9'_./\\-]*", _FLAGS)

SOFT_CUE = re.compile(r"^(should|which|what|how|is it|would it|was it|worth|options|decide)", _FLAGS)
ASK_VERB = re.compile(r"^(write|draft|prepare|create|make|put together|sketch|outline|produce|come up with|give me|tell me|show me|recommend|suggest|advise|explain|list|help me|help us|tell us|look at|think about|consider|build|develop)\b", _FLAGS)
FORCE_DO = re.compile(r"\b(just do it|no jury|no council|skip (the )?(design|planning|plan|jury|council)|don'?t (design|plan) (it|this)|no design needed|without (a )?(plan|design))\b", _FLAGS)
FORCE_DESIGN = re.compile(r"\b(design (this|it|that) (first|properly|carefully)|design first|design this|plan (this|it) first|let'?s design|needs a design)\b", _FLAGS)

CHITCHAT = re.compile(
    r"^(hi|hello|hey|thanks|thank you|thx|ok|okay|yes|yep|yeah|no|nope|sure|cool|great|nice|got it|sounds good|go ahead|"
    r"continue|proceed|please continue|lgtm|perfect|awesome|good|fine|done|stop|never ?mind|carry on|keep going|good morning|good night)\b[\s\w,.!?'-]{0,40}$",
    _FLAGS,
)

SENTRY = re.compile(
    r"\b(monitor|babysit|poll|keep (an eye|checking|watching)|check back|ping me|remind me (to|about|every|at|when|in|on|tomorrow|later|next|this|if|each)|wake me|notify me|alert me|"
    r"(let|tell) me know (when|if|once)|(check|look in|look at|follow up|come back|circle back)( on| in on| with)? .{0,50}\b(tomorrow|tonight|later today|in \d+ ?(min|mins|minutes|hours?|hrs?|days?)|next (week|hour|day)|this (morning|afternoon|evening))|on a schedule|periodically|recurring|cron|watchdog|watch (the|this|for|my|our)|"
    r"(schedule|set up|create) (a |an )?(recurring |periodic )?(check|checks|watchdog|wake-?up|reminder)|"
    r"every (\d+ |other |few )?(second|minute|hour|day|week|morning|evening|night|monday|tuesday|wednesday|thursday|friday|weekday)s?)\b",
    _FLAGS,
)
COUNCIL = re.compile(
    r"(^|\b)(council:|the council\b|^council\b)|\b(convene (the )?council|ask the council|council (review|session|seats?)|red[- ]team|devil'?s advocate|adversarial (review|challenge)|"
    r"stress[- ]test (the|this|my|our) (plan|design|decision|proposal|approach|strategy)|poke holes|"
    r"challenge (this|the|my|our) (plan|decision|design|proposal|assumptions?|approach)|independent (jurors|panel))\b",
    _FLAGS,
)
REVIEW_OBJECT = (
    r"diff|pr|pull request|change|changes|code|commit|commits|patch|implementation|work|branch|fix|migration|tests?|"
    r"results?|output|claims?|report|plan|design|spec|proposal|draft|document|copy|analysis|findings|answer|deliverable|"
    r"refactor|rewrite|pipeline|workflow|config|configuration|script"
)
ORACLE = re.compile(
    r"\b((review|audit|inspect|check over|look over) (?:[\w'-]+ ){0,3}?(?:" + REVIEW_OBJECT + r")\b|audit (the|this|my|our|that)\b|"
    r"(code|independent|second|fresh|full) review|"
    r"verify (that|whether|if|the|it|this|my|your|everything)|validate (the|that|this|my|your|everything)|"
    r"double[- ]check|sanity[- ]check|cross[- ]check|independent(ly)? (check|verif)\w*|"
    r"(does|do) (this|it|that|the( \w+){1,3}) (meet|satisfy|match|cover|fulfil|fulfill|follow|comply)|"
    r"(did|have) (you|we|i) (miss|cover|finish|complete|implement|break)|"
    r"is (this|that|it|the( \w+){1,3}) (correct|right|done|complete|safe|ready|actually (done|fixed|working))|"
    r"against (my|the|our) (request|requirements?|spec|criteria|acceptance|ticket|task|brief|original)|"
    r"check (my|the|our|this|that) (work|changes|implementation|answer|output|result|results|fix|patch)|"
    r"(a |another )?(second|fresh) (pair of )?eyes|once[- ]over|give (it|this|that|the( \w+){1,3}) a (look|read|check|review)|take a (second )?look at (my|the|this|our) (work|changes|diff|patch|fix|code))\b",
    _FLAGS,
)
SCOUT = re.compile(
    r"\b(find (me |us )?(where|all|every|the (file|files|function|functions|class|module|code|definition|implementation|usage|usages|caller|callers|place|places|config|script|test|tests|handler|endpoint)|(a |any )?(usage|usages|caller|callers))|locate|look up|"
    r"where (is|are|does|do|did|can|would|should|was|were)|(overview|tour|rundown) of|how (the|our|this|that)( \w+){1,4} (works?|is (organi[sz]ed|structured|laid out|wired)|are (organi[sz]ed|structured|laid out|wired))|which (of (the|our|these|those) )?(file|files|module|modules|function|functions|class|classes|service|services|crate|crates|package|packages|"
    r"test|tests|script|scripts|config|endpoint|endpoints|table|tables|handler|handlers)|"
    r"what (calls|uses|references|imports|depends on|reads|writes|owns|touches)|who (calls|uses|owns|writes|reads)|"
    r"how (does|is|are|did)\b|"
    r"explain how|walk me through|understand how|trace (the|how|where)|investigate|explore|map (out )?the|"
    r"list (all |every )?(the )?(usages|callers|uses|places?|files|modules|endpoints|call ?sites|references|dependencies)|"
    r"what does .{1,60} do\b|show me (the|where|how|every|all)|call sites?|dependency graph|call graph|"
    r"search (the )?(code|codebase|repo|repository|logs?|docs?) for|grep for)\b",
    _FLAGS,
)
RESEARCH_VERB = re.compile(
    r"\b(research|look into|find (sources|studies|papers|articles|data|statistics|evidence|examples)|literature review|what do (studies|experts|reviews|sources) say|"
    r"gather (data|sources|information|evidence)|fact[- ]check|survey (the|of)|market (size|sizing|scan)|competitor (analysis|research|scan)|"
    r"who are (the|our) (competitors|rivals)|find out (about|what|how many|how much))\b",
    _FLAGS,
)
DIAG = re.compile(
    r"\b(bisect|why (is|are|does|do|did|was|were|isn'?t|aren'?t|doesn'?t|don'?t|won'?t|can'?t|would|has|have|hasn'?t|haven'?t)|find out why|figure out why|"
    r"root[- ]cause|debug|diagnose|troubleshoot|what'?s (wrong|causing|going on|happening|breaking)|what is (wrong|causing|breaking)|"
    r"what is going on|what'?s going on|what is happening|(not|isn'?t|aren'?t|stopped|stops) working|doesn'?t work|won'?t (start|run|build|compile|load|boot)|keeps? (failing|crashing|breaking|timing out|hanging))\b",
    _FLAGS,
)
BREAK = re.compile(
    r"\b(bug|bugs|broken|stack overflow|overflows?|out of memory|infinite loop|time[sd]? out|regress\w*|crash(es|ed|ing)?|regression|regressions|flaky|hangs?|hanging|deadlocks?|memory leak|leaks?|"
    r"exception|exceptions|traceback|stack ?trace|segfault|panic|wrong (result|output|value|total|answer)|off by one|"
    r"(fail|fails|failed|failing|failure|failures|errors?|errored)|(getting|got|returns?|returning|receiving|received|seeing|saw) (an? )?(5\d\d|4\d\d)\b|(5\d\d|40[0-9]|404) (error|response|status))\b",
    _FLAGS,
)
DELIVERY = re.compile(
    r"\b(commit (this|these|the|my|all|everything|it|changes)|git commit|push (this|these|the|my|it|to (main|origin|remote)|everything|changes)|git push|"
    r"(open|create|make|raise|file) (a |the |an )?(pr|pull request)|update the (pr|pull request)|ship (it|this|the|these)|"
    r"merge (the |this |my )?(pr|pull request|branch|changes)|cut (a |the )?release|tag (a |the )?release|tag (it|this|the (commit|build|branch))|deploy(ing)?|"
    r"publish (it |the |this |a )?(to )?(the )?(npm|pypi|crates|crates\.io|package|crate|release|library|module|version|build|registry)|run the release|release (it|this|the)|release v?\d[\w.]* to |rebase (this|the|my|onto|on|it|branch)|git rebase (-|origin|main|onto)|land (the|this) (pr|pull request|change))\b",
    _FLAGS,
)
DELIVERY_HIGH = re.compile(r"\b(deploy(ing)?|publish|release|merge|rebase|land|ship)\b", _FLAGS)
TRIVIAL = re.compile(
    r"\b(typos?|misspell\w*|spelling|punctuation|whitespace|indentation|trailing (space|spaces|whitespace|comma|newline|semicolon)|"
    r"capitali[sz]\w*|lowercase|uppercase|(bump|update) the (version|copyright year|year)|one[- ]line|one[- ]character|single (line|character)|"
    r"(change|update|fix|reword) the (\w+ ){0,3}(wording|text|label|title|heading|caption|tooltip|comment|message)( of| on| in| for)?|"
    r"rename (the )?(local )?(variable|var|parameter|param|argument|const|constant) \w+ to \w+|convert (this|that|the following) \w+ (to|into) \w+|blank lines?|empty lines?|extra (spaces?|lines?|newlines?)|newline at (the )?end|unused imports?|indent(ation|ing)? (the|with)|dead code)\b",
    _FLAGS,
)
EDIT = re.compile(
    r"\b(add|implement|create|build|write|refactor|rewrite|migrate|convert|port|extract|split|wire( up)?|hook up|integrate|support|introduce|replace|swap|upgrade|"
    r"remove|delete|drop|rename|move|change|update|modify|make|set up|configure|enable|disable|fix|patch|tweak|optimi[sz]e|speed up|improve|clean up|simplify|"
    r"handle|cache|retry|log|expose|deprecate|inline|parallel[il][sz]e|generate|scaffold|bump|revert|undo|stub|mock|document|install|rotate|revoke|encrypt|decrypt|sanitize|sanitise|escape|harden|backfill|dedupe|deduplicate|throttle|debounce|paginate|batch|memoize|vendor|pin|unpin|lock down|secure|redact|obfuscate|serialize|deserialize|persist|index|prefetch|lazy[- ]load|rollback|polyfill|transpile|bundle|minify)\b",
    _FLAGS,
)
FIX_VERB = re.compile(r"\b(fix|patch|repair|resolve|handle|stop|prevent|correct)\b", _FLAGS)
L2_ENG = re.compile(
    r"\b(across|everywhere|all (of )?(the |our |my )?(services|packages|modules|crates|files|endpoints|call ?sites|callers|usages|components|screens|pages|tests)|"
    r"every (service|package|module|crate|file|endpoint|component|screen|page|test)|multiple (services|packages|modules|crates|components)|"
    r"public (api|interface|surface)|breaking change|new (dependency|library|package|crate)|add (a |the )?(new )?(dependency|library|package|crate)|"
    r"monorepo|whole (codebase|repo|project|app)|entire (codebase|repo|project|app)|schema change|rewrite (the )?(whole|entire)|"
    r"(upgrade|migrate) (from|to|the) (\w+ )?(framework|major version|v\d+|version \d+)|major version)\b",
    _FLAGS,
)
CROSS_REPO = re.compile(r"\b(cross[- ]repo(sitory)?|across (all |the |both |our )?(repos|repositories)|multiple (repos|repositories)|every repo(sitory)?|all (the |our )?(repos|repositories)|both repos)\b", _FLAGS)
DEL_VERB = r"(?:delet\w*|purg\w*|wip\w*|eras\w*|drop\w*|truncat\w*|remov\w*|destroy\w*|scrub\w*)"
DEL_OBJECT = r"(?:users?|customers?|accounts?|tenants?|production|prod|databases?|db|tables?(?! of contents)|backups?|records|rows|user data|customer data|personal data|pii)"
CRITICAL_TERMS = re.compile(
    r"\b(migrations?|(db|database|schema|table|data) migrat\w+|migrat\w+ (the )?(db|database|schema|tables?|columns?|data)\b|"
    r"security|secrets?|credentials?|encrypt\w*|decrypt\w*|vulnerabilit\w+|xss|csrf|sql injection|row[- ]level|"
    r"auth|authn|authz|authentication|authorization|authorisation|oauth|jwt|sso|2fa|mfa|rbac|access control|passkeys?|"
    r"sign(ing)? (key|keys|identity|certificate|certificates|secret|secrets|the (app|build|binary|release|installer))|code[- ]?sign\w*|notari[sz]\w*|signing|entitlements?|"
    r"payments?|billing|stripe|refunds?|chargebacks?|"
    + DEL_VERB + r"\b(?:\s+\S+){0,4}?\s+" + DEL_OBJECT + r"\b|"
    r"data (deletion|erasure|retention)|erasure|gdpr|ccpa|right to be forgotten|"
    r"race conditions?|data races?|deadlocks?|mutex(es)?|semaphores?|concurren(t|cy)|thread[- ]safe\w*|lock contention|atomic(ity)?|"
    r"(add|take|hold|acquire|release|need|put) (a |the )?(lock|mutex|semaphore)\b|locking|(two|multiple|several|many|parallel) (threads|workers|processes|goroutines|writers|readers)|corrupt\w* (state|data|counter|counters))\b",
    _FLAGS,
)
PUBLISH = re.compile(
    r"\b(publish|post (it|this|that|the|our|my|a|to|on)|tweet|send (out|the|this|it|an?|our) .{0,40}(to|via|email|newsletter)|email (all|everyone|the list|subscribers|customers|the team|the whole)|"
    r"announce\w*|go live|broadcast|mass[- ]mail|blast|submit (the|this|my|our) (application|form|filing|tax|return|report)|file (the|my|our) (taxes|return|claim)|"
    r"schedule (the |this |a )?(post|campaign|email|send|newsletter)|launch (the|this|our|a) (campaign|product|site|page|newsletter|ad))\b",
    _FLAGS,
)
SPEND = re.compile(
    r"\b(buy|purchase|order (the|a|some|new)|pay (the|for|my|our|this|them)|payment of|wire (the|transfer)|transfer (the )?(funds|money|\$)|refund|charge (the|their|my|our)|"
    r"subscribe to|renew (the|my|our)|book (a|the|my|our)|ad spend|budget of|invoice (the|this|them)|increase (the )?(budget|spend))\b",
    _FLAGS,
)
DESTROY = re.compile(
    r"\b(permanently|(delete|close|terminate|deactivate) (my|the|our|this|that) (\w+ ){0,3}(account|profile)|delete (all|every|the (whole|entire))|permanently (delete|remove)|wipe|purge|erase|empty (the )?trash|shred|"
    r"cancel (my|the|our) (\w+ ){0,2}(subscription|account|policy|contract|membership|plan|booking|order))\b",
    _FLAGS,
)
PLURAL_SLICE = re.compile(
    r"\b(all (\d{2,}|twenty|thirty|forty|fifty|a hundred|hundreds of)\b|(\d{2,}|twelve|twenty|thirty|a dozen|dozens of|hundreds of) (\w+ ){0,3}(variants|versions|pages|posts|emails|files|sections|chapters|drafts|options|ideas|headlines|slides|items|products|listings|entries|articles|descriptions|translations))\b",
    _FLAGS,
)
MAKE_VERB = re.compile(r"\b(redesign|restyle|revamp|rework|write|draft|create|prepare|produce|compile|generate|build|put together|make|organi[sz]e|plan out|set up|design)\b", _FLAGS)
LOOKUP_ONLY = re.compile(r"\b(summari[sz]e|summary|translate|proofread|reformat|format|look up|convert (this|the) (to|into)|tl;?dr|what('?s| is) (the )?(time|date|weather)|define|definition of|spell|rephrase|shorten|rename (the )?files?|sort (the )?(files|list))\b", _FLAGS)
VISUAL_OBJECT = re.compile(r"\b(logo|poster|flyer|banner|icon|icons|landing page|website|web page|slide|slides|deck|layout|mock-?up|ui|interface|brand|illustration|card|brochure|packaging|palette|infographic|thumbnail|wireframe)\b", _FLAGS)
CODEISH = re.compile(r"\b(calculated|computed|implemented|defined|wired|parsed|serialized|instantiated|registered|invoked|called|imported|exported|overridden|initiali[sz]ed|dispatched)\b", _FLAGS)
CODE_TOKEN = re.compile(r"`[^`]+`|\b[a-z]+_[a-z_0-9]+\b|\b[a-z]+[A-Z][A-Za-z0-9]+\b|\b\w+\(\)")
FAIL_SIGNALS = re.compile(
    r"\b(build|builds|test|tests|ci|lint|linter|compile|compilation|typecheck|type check|pipeline|suite|job|workflow|check|checks|gate|install|installs)\b.{0,50}\b(fail|fails|failed|failing|failure|failures|broke|broken|red|errors?|errored|crash(es|ed)?)\b|"
    r"\b(fail|fails|failed|failing|failure|failures|broken|red|flaky)\b.{0,30}\b(build|builds|test|tests|ci|lint|compile|typecheck|pipeline|suite|job)\b|"
    r"\b(build|builds|test|tests|ci|pipeline|suite|job)\b.{0,20}\bflaky\b|"
    r"\btraceback\b|\bpanic:|\bexit (code|status) [1-9]|\berror\[e\d+\]|\bassertionerror\b|\bsegfault\b|\bstack ?trace\b|"
    r"\b(type|reference|syntax|import|module not found|key|value|attribute|runtime)error\b|\bnullpointerexception\b|\bnpm err!|\berror ts\d+|\bfailed:|\bcompilation error",
    _FLAGS,
)

DOMAIN_TERMS = {
    "engineering": re.compile(
        r"\b(code|codebase|repo|repository|function|functions|class|classes|method|methods|module|modules|crate|crates|package|packages|api|apis|endpoint|endpoints|"
        r"bug|bugs|build|builds|compile|compiler|test|tests|lint|linter|ci|pipeline|deploy|deployment|database|db|sql|query|queries|schema|migration|migrations|"
        r"refactor|branch|commit|commits|pr|pull request|merge|rebase|git|github|npm|pnpm|cargo|pip|python|rust|swift|kotlin|typescript|javascript|java|golang|"
        r"react|vue|backend|frontend|server|client|cli|sdk|library|dependency|dependencies|docker|kubernetes|config|configuration|webhook|webhooks|http|json|yaml|regex|"
        r"stack ?trace|traceback|exception|thread|threads|cache|caching|queue|worker|workers|middleware|auth|authentication|payments?|billing|retry|retries|backoff|"
        r"parser|serializer|handler|handlers|component|components|hook|hooks|readme|changelog|binary|installer|entitlements?|signing|notari[sz]\w*|feature flag|"
        r"settings|toggle|button|dropdown|modal|dark mode|sidebar|navbar|screen|variable|variables|file|files|path|paths|directory|"
        r"sync|offline|logging|logs?|metrics|latency|throughput|memory|performance|crash|crashes|race condition|deadlock|mutex|concurrency|ios|android|macos|xcode|gradle|lockfile|script|scripts|"
        r"monolith|microservices?|services?|architecture|plugins?|error messages?|rate limit\w*|sandbox\w*|env var|environment variable|stdout|stderr|passkeys?|tokens?|session ids?|dashboards?|spinners?|widgets?|security|tenants?|nightly|jobs?|cron|failover|region|regions|monorepo|logic|docstrings?|timeouts?|buffers?|parse|parsers?|startup|production|staging|prod|logged in|login|log in|sign[- ]in|sessions?|runtime|segfault|v?\d+\.\d+\.\d+|forms?|inputs?|validation|validate|keystrokes?|search box|debounc\w*|lookups?|call sites?|callers?|usages?|definition|implementation|signup|passwords?|columns?|fields?|payload|status code|urls?|csv|xml|gzip|rest|grpc|graphql|openapi|websockets?|memoiz\w*|paginat\w*|serializ\w*|deserializ\w*|rollback|implement|stub|mock|threads?|counter|api)\b",
        _FLAGS,
    ),
    "design": re.compile(
        r"\b(ui|ux|logo|logos|layout|mock-?ups?|wireframes?|typography|font|fonts|color palette|colour palette|palette|illustration|illustrations|icon|icons|figma|sketch|"
        r"visual identity|brand identity|poster|flyer|banner|infographic|moodboard|style guide|design system|landing page design|hero image|visual design|graphic|graphics|"
        r"spacing|padding|gradient|animation|motion design|brochure|packaging|thumbnail|slide design)\b",
        _FLAGS,
    ),
    "writing": re.compile(
        r"\b(release notes?|email|emails|blog post|blog|article|essay|draft|copy|copywriting|headline|headlines|paragraph|proofread|rewrite|tone|cover letter|speech|"
        r"press release|caption|captions|bio|story|chapter|post|memo|letter|report|abstract|summary|tagline|slogan|product descriptions?|documentation|docs)\b",
        _FLAGS,
    ),
    "research": re.compile(
        r"\b(research|literature|study|studies|paper|papers|sources|citations?|survey|market size|competitors?|competitive|benchmark|benchmarks|statistics|evidence|findings|"
        r"whitepaper|state of the art|systematic review|trend|trends|industry report|analyst|due diligence)\b",
        _FLAGS,
    ),
    "marketing": re.compile(
        r"\b(campaign|campaigns|seo|sem|ads?|advertising|positioning|pricing|price|launch|go-to-market|gtm|funnel|conversion|landing page|brand|branding|audience|"
        r"social media|instagram|tiktok|linkedin|twitter|youtube|influencer|keywords?|backlinks?|click-through|ctr|roas|cpa|lead gen|leads|webinar|promo|promotion|"
        r"newsletter strategy|customer segment|value proposition|messaging|newsletter|newsletters|content strategy|content calendar|sale|subscribers)\b",
        _FLAGS,
    ),
    "operations": re.compile(
        r"\b(calendar|meeting|meetings|meeting notes|agenda|inbox|invoice|invoices|receipt|receipts|expense|expenses|schedule|appointment|reservation|booking|travel|flight|"
        r"folder|folders|filing|payroll|timesheet|spreadsheet|to-?do|reminder|reminders|daily briefing|briefing|follow-?up|vendor|supplier|onboarding|hr|"
        r"standup|stand-up|attendees|rsvp|declutter|archive|downloads|my drive|downloads folder|tax|taxes|bookkeeping)\b",
        _FLAGS,
    ),
}
DOMAIN_ORDER = ("engineering", "design", "writing", "research", "marketing", "operations")
DOMAIN_PATH_EXT = (
    ("engineering", re.compile(r"\.(py|pyi|js|jsx|ts|tsx|mjs|cjs|go|rs|java|kt|kts|swift|rb|php|cs|c|cc|cpp|h|hpp|m|mm|scala|sql|sh|bash|vue|svelte|dart|ex|exs|toml|ya?ml|json|gradle|proto|tf|lock|md)$", _FLAGS)),
    ("design", re.compile(r"\.(png|jpe?g|svg|fig|psd|ai|sketch|ico|gif|webp|xd)$", _FLAGS)),
    ("operations", re.compile(r"\.(csv|xlsx?|ics|eml|ods)$", _FLAGS)),
    ("writing", re.compile(r"\.(docx?|txt|rtf|pages)$", _FLAGS)),
)
CODE_DIRS = ("src", "lib", "libs", "tests", "test", "core", "app", "apps", "packages", "crates", "engine", "cmd", "internal", "pkg", "scripts", "bin", ".github")

_GLOBS = {}
_COMPILED = {}
_DEFAULT = {}


def load_rules(path=None):
    with open(path or RULES_PATH, encoding="utf-8") as handle:
        return json.load(handle)


def check_rules(rules):
    problems = []
    if not isinstance(rules, dict) or set(rules) != set(RULE_KEYS):
        return ["rules keys are not exactly %s" % (list(RULE_KEYS),)]
    if rules["schema"] != 2:
        problems.append("schema is not 2")
    roles = rules["roles"]
    if not isinstance(roles, list) or not roles or any(r not in ROLES for r in roles):
        problems.append("roles")
        roles = []
    if rules["domains"] != list(DOMAINS):
        problems.append("domains")
    if not isinstance(rules["explicit"], dict):
        problems.append("explicit")
    else:
        for command, role in rules["explicit"].items():
            if not command.startswith("/") or role not in roles:
                problems.append("explicit %s targets %r" % (command, role))
    intent = rules["intent"]
    if not isinstance(intent, dict) or set(intent) != set(INTENTS):
        problems.append("intent tables")
    else:
        for name in INTENTS:
            table = intent[name]
            if not isinstance(table, list) or not table or not all(isinstance(x, str) and x for x in table):
                problems.append("intent table %s" % name)
            else:
                for entry in table:
                    try:
                        re.compile(entry)
                    except re.error:
                        problems.append("intent entry %r does not compile" % entry)
    if not isinstance(rules["events"], dict):
        problems.append("events")
    depth = rules["depth"]
    if not isinstance(depth, dict) or set(depth) != set(DEPTH_KEYS) or not all(isinstance(v, int) and not isinstance(v, bool) and v >= 0 for v in depth.values()):
        problems.append("depth")
    return problems


def _tables(rules):
    intent = rules["intent"]
    key = (tuple(intent["design"]), tuple(intent["do"]))
    found = _COMPILED.get(key)
    if found is None:
        singles = [e for e in intent["design"] if " " not in e]
        phrases = [e for e in intent["design"] if " " in e]
        found = {
            "single": re.compile(r"\b(?:%s)\b" % "|".join(singles), _FLAGS) if singles else None,
            "phrase": re.compile(r"\b(?:%s)" % "|".join(phrases), _FLAGS) if phrases else None,
            "do": re.compile(r"\b(?:%s)\b" % "|".join(intent["do"]), _FLAGS),
        }
        _COMPILED[key] = found
    return found


def _slash(path):
    return (path or "").replace("\\", "/")


def _glob_regex(pattern):
    cached = _GLOBS.get(pattern)
    if cached is not None:
        return cached
    pat = _slash(pattern)
    out = []
    i = 0
    n = len(pat)
    while i < n:
        c = pat[i]
        if c == "*":
            if pat[i:i + 3] == "**/":
                out.append("(?:.*/)?")
                i += 3
                continue
            if pat[i:i + 2] == "**":
                out.append(".*")
                i += 2
                continue
            out.append("[^/]*")
        elif c == "?":
            out.append("[^/]")
        else:
            out.append(re.escape(c))
        i += 1
    text = "".join(out)
    if text.endswith("/.*"):
        text = text[:-3] + "(?:/.*)?"
    rx = re.compile(text + r"\Z", re.I)
    _GLOBS[pattern] = rx
    return rx


def _clean_path(path):
    p = _slash(path).strip().strip("`'\"()[]{}<>,;:")
    p = re.sub(r"^[A-Za-z]:(?=/)", "", p)
    while p.startswith("./"):
        p = p[2:]
    return p.lstrip("/")


def _is_critical_path(path, cfg):
    p = _clean_path(path)
    if not p:
        return False
    for glob in _critical_globs(cfg):
        if _glob_regex(glob).match(p):
            return True
    return False


def _critical_globs(cfg):
    found = ((cfg or {}).get("depth") or {}).get("critical_paths")
    if isinstance(found, list) and all(isinstance(g, str) for g in found):
        return found
    return DEFAULT_CRITICAL


def _depth_numbers(rules):
    depth = dict(DEFAULT_DEPTH)
    given = (rules or {}).get("depth")
    if isinstance(given, dict):
        for key in DEPTH_KEYS:
            if isinstance(given.get(key), int) and not isinstance(given.get(key), bool):
                depth[key] = given[key]
    return depth


def _rules_or_default(rules):
    if isinstance(rules, dict) and "intent" in rules:
        return rules
    found = _safe_rules()
    return found if "intent" in found else load_rules()


def _is_code(path):
    return bool(CODE_EXT.search(_slash(path)))


def _is_doc(path, cfg):
    p = _slash(path)
    if DOC_PATH.search(p):
        return True
    ignore = ((cfg or {}).get("verify") or {}).get("ignore")
    if isinstance(ignore, list):
        for pat in ignore:
            if isinstance(pat, str) and _glob_regex(pat if "/" in pat else "**/" + pat).match(_clean_path(p)):
                return True
    return False


def _package_of(path):
    parts = _clean_path(path).split("/")
    if len(parts) == 1:
        return "."
    if parts[0] in PACKAGE_ROOTS and len(parts) > 2:
        if parts[0] == "engine" and parts[1] in ("crates", "bins") and len(parts) > 3:
            return "/".join(parts[:3])
        return "/".join(parts[:2])
    return parts[0]


def depth_at_edit(path, cfg):
    if _is_critical_path(path, cfg):
        return "L3"
    if _is_doc(path, cfg) or not _is_code(path):
        return "L0"
    return "L1"


def depth_from_diff(paths, changed_lines, packages, new_dependency, public_api, cfg):
    numbers = _depth_numbers(_safe_rules())
    names = [_clean_path(p) for p in (paths or []) if p]
    if not names:
        return "L0"
    if any(_is_critical_path(p, cfg) for p in names):
        return "L3"
    count = len(set(packages or []))
    if count >= numbers["l3_min_packages"]:
        return "L3"
    if count >= numbers["l2_min_packages"] or new_dependency or public_api:
        return "L2"
    lines = changed_lines if isinstance(changed_lines, int) and not isinstance(changed_lines, bool) else 0
    if len(names) <= numbers["l0_max_files"] and lines <= numbers["l0_max_changed_lines"] and all(_is_doc(p, cfg) or not _is_code(p) for p in names):
        return "L0"
    return "L1"


def _safe_rules():
    if "rules" not in _DEFAULT:
        try:
            _DEFAULT["rules"] = load_rules()
        except (OSError, ValueError):
            _DEFAULT["rules"] = {"depth": dict(DEFAULT_DEPTH)}
    return _DEFAULT["rules"]


def depth_signals(paths):
    names = [_clean_path(p) for p in (paths or []) if p]
    packages = sorted(set(_package_of(p) for p in names if not DOC_PATH.search(p)))
    return {
        "packages": packages,
        "new_dependency": any(MANIFEST.search(p) for p in names),
        "public_api": any(PUBLIC_API.search(p) for p in names),
    }


def is_typed(prompt):
    text = (prompt or "").lstrip()
    if not text:
        return False
    for prefix in UNTYPED_PREFIXES:
        if text.startswith(prefix):
            return False
    return not any(marker in text for marker in UNTYPED_MARKERS)


def _command_of(text):
    body = text.lstrip()
    if body.startswith("<command-name>"):
        word = body[len("<command-name>"):].split("</command-name>", 1)[0].strip()
        rest = body.split("</command-name>", 1)[1] if "</command-name>" in body else ""
        return word, rest
    parts = body.split(None, 1)
    if parts and parts[0].startswith("/"):
        return parts[0], parts[1] if len(parts) > 1 else ""
    return None, body


def _explicit(text, rules):
    word, rest = _command_of(text)
    if not word:
        return None, text
    name = word.lower()
    if name.startswith("/legion:"):
        name = "/" + name[len("/legion:"):]
    table = rules.get("explicit") or {}
    role = table.get(name)
    if role and role in (rules.get("roles") or ROLES):
        return (name, role), rest
    return None, text


def _path_tokens(text):
    out = []
    for raw in re.split(r"\s+", text):
        tok = _clean_path(raw)
        if not tok or len(tok) > 200:
            continue
        if "/" in tok or re.search(r"\.[A-Za-z0-9]{1,12}$", tok):
            out.append(tok.rstrip("."))
    return out


def _domain(low, paths, raw=""):
    scores = {}
    first = {}
    for name in DOMAIN_ORDER:
        found = list(DOMAIN_TERMS[name].finditer(low))
        if found:
            scores[name] = len(found)
            first[name] = found[0].start()
    path_domain = None
    for tok in paths:
        top = tok.split("/")[0]
        if "/" in tok and top in CODE_DIRS:
            scores["engineering"] = scores.get("engineering", 0) + 2
            first.setdefault("engineering", 0)
            path_domain = "engineering"
            continue
        for name, rx in DOMAIN_PATH_EXT:
            if rx.search(tok):
                weight = 2 if name == "engineering" and _is_code(tok) else 1
                scores[name] = scores.get(name, 0) + weight
                first.setdefault(name, 0)
                path_domain = path_domain or name
                break
    if raw and CODE_TOKEN.search(raw):
        scores["engineering"] = scores.get("engineering", 0) + 1
        first.setdefault("engineering", 0)
    if CODEISH.search(low):
        scores["engineering"] = scores.get("engineering", 0) + 2
        first.setdefault("engineering", 0)
    if not scores:
        return "other", None
    best = sorted(scores, key=lambda n: (-scores[n], first[n], DOMAIN_ORDER.index(n)))[0]
    return best, path_domain


def _token_index(text, pos):
    return len(TOKEN.findall(text[:pos]))


def _intent(low, rules, domain):
    if FORCE_DO.search(low):
        return "do", "wording: do"
    if FORCE_DESIGN.search(low):
        return "design", "wording: design"
    head = OPENERS.sub("", low)
    tables = _tables(rules)
    do = tables["do"].search(head)
    opos = _token_index(head, do.start()) if do else None
    cands = []
    if tables["single"]:
        hit = tables["single"].search(head)
        if hit:
            idx = _token_index(head, hit.start())
            if idx < 5:
                cands.append((idx, hit.group(0), "word"))
    if tables["phrase"]:
        hit = tables["phrase"].search(head)
        if hit:
            idx = _token_index(head, hit.start())
            if idx < 16:
                cands.append((idx, hit.group(0), "phrase"))
    if not cands:
        return "do", None
    idx, word, kind = sorted(cands)[0]
    if kind == "phrase" and SOFT_CUE.match(word.strip()) and domain == "other":
        return "do", None
    if opos is not None and opos < idx:
        asked = ASK_VERB.match(head[do.start():]) is not None and idx - opos <= 10
        if not asked:
            return "do", None
    if re.match(r"(re)?design\b", word) and VISUAL_OBJECT.search(head):
        return "do", "visual design is production"
    return "design", "intent word %s" % word.strip()


def _critical(low, domain, paths, cfg, facts):
    for tok in paths:
        if _is_critical_path(tok, cfg):
            return True, "path %s" % tok[:60]
    for p in (facts.get("paths") or []):
        if isinstance(p, str) and _is_critical_path(p, cfg):
            return True, "task path %s" % _clean_path(p)[:60]
    if domain == "engineering":
        hit = CRITICAL_TERMS.search(low)
        if hit:
            return True, "term %s" % hit.group(0)[:40]
    return False, None


def _lift(risk, floor):
    return RISKS[max(RISKS.index(risk), RISKS.index(floor))]


def _facts(facts):
    facts = facts if isinstance(facts, dict) else {}
    depth = facts.get("task_depth")
    return {
        "failure": bool(facts.get("failure")),
        "task_depth": depth if isinstance(depth, int) and not isinstance(depth, bool) and 0 <= depth <= 3 else 0,
        "paths": facts.get("paths") if isinstance(facts.get("paths"), list) else [],
    }


def _trim(text):
    return text if len(text) <= WHY_MAX else text[:WHY_MAX - 1] + "~"


def _route(role, intent, risk, domain, critical, failure, why, tier=0):
    return {
        "role": role,
        "intent": intent,
        "risk": risk,
        "conditions": {"domain": domain, "critical_path": bool(critical), "failure": bool(failure)},
        "why": _trim(why),
        "tier_used": tier,
        "abstained": role is None,
    }


def _tier0(prompt, cfg, rules, facts):
    facts = _facts(facts)
    text = (prompt or "").strip()[:PROMPT_CAP]
    events = ((rules.get("events") or {}).get("UserPromptSubmit")) or []
    if "untyped" in events and text and not is_typed(text):
        route = _route(None, "do", "L0", "other", False, False, "event rule: not a typed prompt")
        return route, False
    command, body = _explicit(text, rules)
    low = body.lower()
    paths = _path_tokens(body)
    domain, path_domain = _domain(low, paths, body)
    critical, critical_why = _critical(low, domain, paths, cfg, facts)
    failure = facts["failure"] or ("failure_text" in events and domain == "engineering" and bool(FAIL_SIGNALS.search(low)))
    intent, intent_why = _intent(low, rules, domain)
    reasons = []
    if command:
        reasons.append("explicit command %s" % command[0])
    if path_domain and paths:
        reasons.append("path rule %s" % paths[0][:40])
    if critical_why:
        reasons.append("critical %s" % critical_why)
    if intent_why:
        reasons.append(intent_why)
    eng = domain == "engineering"
    cross = bool(CROSS_REPO.search(low))
    broad = bool(L2_ENG.search(low))
    floor_other = (not eng) and bool(PUBLISH.search(low) or SPEND.search(low) or DESTROY.search(low))
    role = None
    risk = "L0"
    ambiguous = False
    rule = None

    if command:
        role = command[1]
        rule = "explicit"
    elif SENTRY.search(low):
        role, rule = "sentry", "schedule or monitor wording"
    elif COUNCIL.search(low) and not FORCE_DO.search(low):
        role, rule = "council", "challenge wording"
    elif ORACLE.search(low):
        role, rule = "oracle", "independent check wording"
    elif intent == "design" and len(TOKEN.findall(low)) >= 3:
        role, rule = "sage", "design intent"
    elif (eng and SCOUT.search(low)) or (domain in ("research", "other") and RESEARCH_VERB.search(low)) or (domain == "research" and SCOUT.search(low)):
        role, rule = "scout", "read-only lookup"
    elif eng and critical and EDIT.search(low) and not DIAG.search(low):
        role, rule = "alchemist-specialist", "critical path change"
    elif TRIVIAL.search(low) and not failure and not broad and not DIAG.search(low) and not (eng and DELIVERY.search(low)):
        role, rule = None, "trivial change"
    elif eng and (DIAG.search(low) or BREAK.search(low) or failure):
        role, rule = "legion", "diagnosis"
    elif eng and DELIVERY.search(low):
        role, rule = "legion", "delivery"
    elif CHITCHAT.match(low.strip()) or (LOOKUP_ONLY.search(low) and not eng):
        role, rule = None, "no role needed"
    elif TRIVIAL.search(low):
        role, rule = None, "trivial change"
    elif eng and EDIT.search(low):
        role, rule = "alchemist", "bounded change"
    elif (not eng) and PLURAL_SLICE.search(low) and MAKE_VERB.search(low):
        role, rule = "alchemist", "independent slices"
    elif MAKE_VERB.search(low) or EDIT.search(low) or LOOKUP_ONLY.search(low):
        role, rule = None, "inline work"
    else:
        role, rule = None, "no rule matched"
        ambiguous = len(TOKEN.findall(low)) >= 8 and not CHITCHAT.match(low.strip())

    if role is None and command is None and rule == "no rule matched" and not ambiguous:
        rule = "no role needed"
    if role == "council":
        intent = "design"

    if role == "sage":
        risk = "L2"
    elif role == "council":
        risk = "L2"
    elif role == "oracle":
        risk = "L2" if re.search(r"\b(plan|design|proposal|spec)\b", low) else "L1"
    elif role == "scout":
        risk = "L0"
    elif role == "sentry":
        risk = "L0"
    elif role == "alchemist-specialist":
        risk = "L3"
    elif role == "legion":
        if rule == "delivery":
            risk = "L2" if DELIVERY_HIGH.search(low) else "L1"
        else:
            risk = "L1"
    elif role == "alchemist":
        risk = "L2" if broad else "L1"
    else:
        if rule in ("no role needed", "trivial change") and not (floor_other or critical):
            risk = "L0"
        elif MAKE_VERB.search(low) and not LOOKUP_ONLY.search(low):
            risk = "L1"
        else:
            risk = "L0"
        if TRIVIAL.search(low) and not eng:
            risk = "L0"

    if role in ("alchemist", "legion", "oracle", "sage", "council") and broad and eng:
        risk = _lift(risk, "L2")
    if critical:
        read_only = role in ("scout", "sentry") or (role is None and not EDIT.search(low))
        risk = _lift(risk, "L2" if read_only else "L3")
    if cross:
        risk = _lift(risk, "L3")
    if floor_other:
        risk = _lift(risk, "L2")
    if facts["task_depth"] and role is not None:
        risk = _lift(risk, RISKS[facts["task_depth"]])

    why = "%s%s" % (rule, "; " + "; ".join(reasons) if reasons else "")
    route = _route(role, intent, risk, domain, critical, failure, why)
    if role is None and command is None:
        route["why"] = _trim("abstain: " + why)
    return route, ambiguous


def tier1_question(prompt):
    return (
        {"request": prompt[:6000]},
        {
            "role": {
                "type": "choice",
                "instructions": (
                    "Which helper should the lead attach for the `request`? Pick none unless the request clearly "
                    "matches one. legion: diagnose a failure or deliver work. scout: read-only investigation. "
                    "sage: decide a design or strategy. alchemist: carry out a bounded change. "
                    "oracle: independently review finished work."
                ),
                "criteria": {
                    "none": "Small direct requests, questions, chit-chat, or anything not listed.",
                    "legion": "Something is failing and needs diagnosis, or work must be committed, merged or delivered.",
                    "scout": "Find or explain where or how something works, without changing it.",
                    "sage": "A material design, strategy or architecture decision is the work itself.",
                    "alchemist": "A clearly specified change or deliverable to carry out.",
                    "oracle": "Independent review or verification of finished work.",
                },
            }
        },
    )


def _decide_backend_is_scaledown(cfg):
    value = (os.environ.get("LEGION_DECIDE_BACKEND") or ((cfg or {}).get("decide") or {}).get("backend") or "off").lower()
    if value == "scaledown":
        return True
    if value == "auto":
        try:
            import lg
            backend, _ = lg._resolve_backend(cfg)
            return backend == "scaledown"
        except Exception:
            return True
    return False


def _tier1(prompt, cfg, ask):
    if _decide_backend_is_scaledown(cfg):
        return None
    if ask is None:
        try:
            import lg
            ask = lg.decide
        except Exception:
            return None
    state, questions = tier1_question(prompt)
    try:
        answers = ask(state, questions, hook=True, cfg=cfg, label="route")
    except Exception:
        return None
    answer = (answers or {}).get("role") if isinstance(answers, dict) else None
    if not isinstance(answer, dict):
        return None
    pick = answer.get("choice")
    p = answer.get("p")
    if not isinstance(p, (int, float)) or isinstance(p, bool):
        return None
    if pick == "none":
        return {"role": None, "p": float(p)}
    if pick in TIER1_ROLES:
        return {"role": pick, "p": float(p)}
    return None


def classify(prompt, cfg, rules, facts=None, ask=None, trace=None):
    cfg = cfg if isinstance(cfg, dict) else {}
    rules = _rules_or_default(rules)
    route, ambiguous = _tier0(prompt, cfg, rules, facts)
    if trace is not None:
        trace["ambiguous"] = ambiguous
    router = cfg.get("router") or {}
    if not (ambiguous and router.get("enabled", True) and router.get("use_model", False)):
        return route
    got = _tier1((prompt or "").strip(), cfg, ask)
    if got is None:
        return route
    if trace is not None:
        trace["tier1"] = got
    min_p = router.get("min_p", 0.70)
    if router.get("shadow", True) or got["p"] < (min_p if isinstance(min_p, (int, float)) else 0.70):
        return route
    role = got["role"]
    if role is None:
        out = dict(route)
        out["tier_used"] = 1
        out["why"] = _trim("tier 1 model chose no role; p=%.2f" % got["p"])
        return out
    intent = "design" if role == "sage" else route["intent"]
    risk = _lift(route["risk"], "L2" if role == "sage" else "L1" if role in ("alchemist", "oracle", "legion") else "L0")
    cond = route["conditions"]
    return _route(role, intent, risk, cond["domain"], cond["critical_path"], cond["failure"], "tier 1 model chose %s; p=%.2f" % (role, got["p"]), tier=1)


def route_line(route):
    role = route.get("role") or "none"
    cond = route.get("conditions") or {}
    parts = ["role=%s" % role, "intent=%s" % route.get("intent"), "risk=%s" % route.get("risk"), "domain=%s" % cond.get("domain")]
    if cond.get("critical_path"):
        parts.append("critical_path")
    if cond.get("failure"):
        parts.append("failure")
    line = "legion route: " + "; ".join(parts)
    return line[:LINE_MAX]


def check_route(route):
    problems = []
    if not isinstance(route, dict) or set(route) != set(ROUTE_KEYS):
        return ["route keys"]
    if route["role"] is not None and route["role"] not in ROLES:
        problems.append("role")
    if route["intent"] not in INTENTS or route["risk"] not in RISKS:
        problems.append("intent or risk")
    cond = route["conditions"]
    if not isinstance(cond, dict) or set(cond) != set(CONDITION_KEYS):
        problems.append("conditions keys")
    elif cond["domain"] not in DOMAINS or not isinstance(cond["critical_path"], bool) or not isinstance(cond["failure"], bool):
        problems.append("condition values")
    if not isinstance(route["why"], str) or len(route["why"]) > WHY_MAX:
        problems.append("why")
    if route["tier_used"] not in (0, 1) or not isinstance(route["abstained"], bool):
        problems.append("tier or abstained")
    if (route["role"] is None) is not route["abstained"]:
        problems.append("role and abstained disagree")
    return problems
