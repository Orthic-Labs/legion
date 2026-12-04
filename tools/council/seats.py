import argparse
import hashlib
import http.client
import json
import os
import re
import subprocess
import sys
import threading
import time

HELPFUL_STANCES = ("improvement-path", "scope-alternatives", "user-outcome")
CHALLENGING_STANCES = ("red-team", "security-ops", "minimize")
BLOCKER_HELPFUL = ("improvement-path",)
BLOCKER_CHALLENGING = ("red-team", "security-ops")
FORBIDDEN_TOKENS = ("DECISION_SEALED", "CONTROL_PASS")
CONTRACT_BOUNDARIES = (
    "changesSealedDecision",
    "changesLockedInvariant",
    "changesAcceptance",
    "expandsScope",
    "addsMaterialDependency",
    "changesPublicBehavior",
    "altersSecurity",
    "exceedsEffectClass",
)
OUTCOMES = {
    "DECISION_CHALLENGE": ("SUPPORTED", "REVISE", "UNRESOLVED"),
    "BLOCKER_CONSULT": ("CONTRACT_SAFE", "AMENDMENT_REQUIRED", "INSUFFICIENT_EVIDENCE"),
}
RECORD_ONLY_KEYS = ("recordId", "seats", "adjudication", "outcome", "integrity", "providerMetadata", "lane")
SECTIONS = ("SEAT INSTRUCTIONS", "PACKET", "STANCE", "ROLE CARD", "RUBRIC")

SEAT_ROSTER = {
    "improvement-path": {"name": "Wonder full", "model": "muse-wonder-full-1.0", "transport": "muse"},
    "scope-alternatives": {"name": "DeepSeek V4.1 Flash", "model": "deepseek-ai/deepseek-v4.1-flash", "transport": "nim"},
    "user-outcome": {"name": "Kimi K2.6", "model": "moonshotai/kimi-k2.6", "transport": "nim"},
    "red-team": {"name": "Fable 5.1", "model": "claude-fable-5-1", "transport": "claude"},
    "security-ops": {"name": "GLM 5.3", "model": "z-ai/glm-5.3", "transport": "nim"},
    "minimize": {"name": "GLM 5.3 Flash", "model": "z-ai/glm-5.3-flash", "transport": "nim"},
}
ADJUDICATOR = {"name": "Astra 6", "model": "gpt-6-astra", "transport": "codex"}
SWAPPED_ADJUDICATOR = {"name": "Fable 5.1", "model": "claude-fable-5-1", "transport": "claude"}
SWAPPED_RED_TEAM = {"name": "Astra 6", "model": "gpt-6-astra", "transport": "codex"}
SWAP_AUTHORS = ("codex", "astra")

SEAT_MIX = {
    "code": (
        ("Senior Developer", "Lead Architect", "QA/Test Lead"),
        ("Lead Architect", "Security/Reliability Reviewer", "Senior Developer"),
    ),
    "plan": (
        ("Implementation Lead", "Decision Reviewer", "Customer/User Lens"),
        ("Risk Inversion Reviewer", "Operator", "Implementation Lead"),
    ),
    "blogs": (
        ("Editor", "SEO/Discovery Reviewer", "Brand Voice Editor"),
        ("Fact Checker", "compliance-risk:Claims/Substantiation Reviewer", "Editor"),
    ),
    "design": (
        ("Interaction Designer", "Conversion UX Reviewer", "Product Designer"),
        ("Visual Designer", "Accessibility Reviewer", "UX Copy Editor"),
    ),
    "offer": (
        ("Hormozi Offer Architect", "Pricing/Friction Reviewer", "Demand Skeptic"),
        ("Demand Skeptic", "Proof/Claims Reviewer", "Pricing/Friction Reviewer"),
    ),
    "launch": (
        ("Product Readiness Reviewer", "GTM Lead", "Comms Reviewer"),
        ("Product Readiness Reviewer", "Ops Risk Reviewer", "Analytics Reviewer"),
    ),
    "ad": (
        ("Creative Strategist", "Media Buyer", "Skeptical Buyer"),
        ("Landing Page Skeptic", "Compliance Reviewer", "Media Buyer"),
    ),
    "business-plan": (
        ("Finance/Unit Economics Reviewer", "Growth/GTM Reviewer", "Market Skeptic"),
        ("Risk Inversion Reviewer", "Operator", "Finance/Unit Economics Reviewer"),
    ),
    "brand-voice": (
        ("Brand Guardian", "Cross-Brand Isolation Reviewer", "Audience Empathy Reviewer"),
        ("Claims Police", "Cross-Brand Isolation Reviewer", "Brand Guardian"),
    ),
    "compliance-risk": (
        ("Platform Policy Reviewer", "IP/Trademark Reviewer", "Claims/Substantiation Reviewer"),
        ("Claims/Substantiation Reviewer", "Payments/Account Risk Reviewer", "IP/Trademark Reviewer"),
    ),
    "content-strategy": (
        ("Editorial Director", "Distribution Strategist", "Audience Researcher"),
        ("Editorial Director", "Distribution Strategist", "Capacity Operator"),
    ),
    "idea": (
        ("Operator", "Market Skeptic", "JTBD Reviewer"),
        ("Munger Inversion Reviewer", "Operator", "Graham Validator"),
    ),
    "image": (
        ("Art Director", "Creative Director", "Skeptical Viewer"),
        ("Creative Director", "Production QA", "Art Director"),
    ),
    "priority": (
        ("Portfolio Operator", "Strategic Fit Reviewer", "Energy/Attention Reviewer"),
        ("Opportunity Cost Reviewer", "Cashflow Reviewer", "Portfolio Operator"),
    ),
    "seo": (
        ("Technical Foundation Reviewer", "On-Page/Keyword Reviewer", "Answer-First/AEO Reviewer"),
        ("Search Skeptic", "Off-Page White-Hat Reviewer", "E-E-A-T Evidence Reviewer"),
    ),
    "video": (
        ("Editor", "Creative Director", "Skeptical Social Viewer"),
        ("Continuity Supervisor", "Production QA", "Editor"),
    ),
}

PACKET_MODE = "PACKET_ONLY — DO_NOT_RUN_COUNCIL"
PACKET_HEADINGS = (
    "# EXTERNAL REVIEW PACKET",
    "## 0. Packet Control",
    "## 1. Problem in Plain Language",
    "## 2. User Intent",
    "### Exact request",
    "### Desired outcome",
    "### Definition of success",
    "## 3. What Went Wrong",
    "## 4. Current System & State",
    "## 5. Constraints & Invariants",
    "## 6. Existing Attempts & Inputs",
    "## 7. Evidence Bundle",
    "## 8. Known Unknowns",
    "## 9. Questions for Reviewer",
    "## 10. Response Contract",
)
PACKET_LABELS = (
    "**Created:**",
    "**Mode:**",
    "**Audience:**",
    "**Packet path:**",
    "**Requested response:**",
)
FORBIDDEN_STORAGE = (
    "temp", "tmp", ".tmp", "temporary", "cache", ".cache", "review-run", "review-runs",
    ".review-runs", ".council-runs", "scratch",
)
BANNED_PHRASES = (
    "as discussed", "see previous chat", "continue where we left off", "you already know",
    "prior-thread context", "prior chat context", "earlier conversation", "inherited context",
    "remembered state", "implicit credentials", "old messages", "earlier messages",
    "prior session", "old session",
)
SECRET_PATTERNS = (
    ("literal secret", r"(?i)(?:api[_-]?key|secret|token|password)\s*[:=]\s*[`\"']?[A-Za-z0-9+/=_-]{12,}"),
    ("authorization header", r"(?i)\bAuthorization\s*:\s*(?:Bearer|Basic)\s+[A-Za-z0-9._~+/=-]{12,}"),
    ("bearer credential", r"(?i)\bBearer\s+[A-Za-z0-9._~+/=-]{20,}"),
    ("private key", r"-----BEGIN (?:RSA |EC |OPENSSH |PGP )?PRIVATE KEY-----"),
    ("OpenAI-like key", r"\bsk-[A-Za-z0-9_-]{20,}\b"),
    ("GitHub token", r"\bgh[pousr]_[A-Za-z0-9]{20,}\b"),
    ("Slack token", r"\bxox[a-z]-[A-Za-z0-9-]{10,}\b"),
    ("AWS access key", r"\bAKIA[0-9A-Z]{16}\b"),
)

NIM_HOST = "integrate.api.nvidia.com"
NIM_PATH = "/v1/chat/completions"
NIM_KEY_NAME = "NIM_API_KEY"
NIM_ALT_KEY_NAME = "NVIDIA_API_KEY"


def plugin_root():
    return (
        os.environ.get("LEGION_PLUGIN_ROOT")
        or os.environ.get("CLAUDE_PLUGIN_ROOT")
        or os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
    )


def is_int(value):
    return isinstance(value, int) and not isinstance(value, bool)


def is_number(value):
    return isinstance(value, (int, float)) and not isinstance(value, bool)


def canonical(value):
    if isinstance(value, list):
        return "[" + ",".join(canonical(v) for v in value) + "]"
    if isinstance(value, dict):
        return "{" + ",".join(json.dumps(k, ensure_ascii=False) + ":" + canonical(value[k]) for k in sorted(value)) + "}"
    return json.dumps(value, ensure_ascii=False)


def digest_value(value):
    return "sha256:" + hashlib.sha256(canonical(value).encode("utf-8")).hexdigest()


def request_digest(request):
    projection = dict(request) if isinstance(request, dict) else request
    if isinstance(projection, dict):
        projection.pop("packetDigest", None)
    return digest_value(projection)


def find_forbidden_token(value):
    if isinstance(value, str):
        for token in FORBIDDEN_TOKENS:
            if token in value:
                return token
        return None
    if isinstance(value, list):
        for item in value:
            hit = find_forbidden_token(item)
            if hit:
                return hit
    if isinstance(value, dict):
        for item in value.values():
            hit = find_forbidden_token(item)
            if hit:
                return hit
    return None


def allowed_outcomes(mode):
    return OUTCOMES.get(mode)


def decide_verdict(mode, challenging_seat_failed, adjudicator_verdict, forced_revise):
    triple = OUTCOMES.get(mode)
    if triple is None:
        return None
    supported, revise, unresolved = triple
    if challenging_seat_failed or adjudicator_verdict is None:
        return unresolved
    if adjudicator_verdict == supported:
        return revise if forced_revise else supported
    if adjudicator_verdict == revise:
        return revise
    return unresolved


def str_field(value, key):
    if isinstance(value, dict):
        item = value.get(key)
        if isinstance(item, str):
            return item
    return ""


def is_present(value, key):
    return isinstance(value, dict) and value.get(key) is not None


def seats_of(record):
    seats = record.get("seats") if isinstance(record, dict) else None
    return [s if isinstance(s, dict) else {} for s in seats] if isinstance(seats, list) else []


def adjudication_of(record):
    adj = record.get("adjudication") if isinstance(record, dict) else None
    return adj if isinstance(adj, dict) else None


def challenging_seat_failed(record):
    return any(
        str_field(s, "side") == "CHALLENGING" and str_field(s, "status") != "RETURNED"
        for s in seats_of(record)
    )


def adjudication_blocks_support(adjudication):
    findings = adjudication.get("findings")
    p0 = isinstance(findings, list) and any(str_field(f, "tier") == "P0" for f in findings)
    trace = adjudication.get("requirementTrace")
    missing = isinstance(trace, list) and any(str_field(r, "status") == "MISSING" for r in trace)
    return p0 or missing


def validate_challenging_scores(seat, label, errors):
    if seat.get("position") not in ("SUPPORTED", "REVISE", "UNRESOLVED"):
        errors.append("$.seats %s CHALLENGING seat needs position SUPPORTED|REVISE|UNRESOLVED" % label)
    score = seat.get("score")
    if not (is_int(score) and 1 <= score <= 10):
        errors.append("$.seats %s CHALLENGING seat needs an integer score 1-10" % label)
    scores = seat.get("scores")
    if isinstance(scores, dict) and scores:
        if any(not (is_number(v) and 1.0 <= v <= 10.0) for v in scores.values()):
            errors.append("$.seats %s scores must each be a number 1-10" % label)
    else:
        errors.append("$.seats %s CHALLENGING seat needs per-dimension scores" % label)


def validate_seats(record, mode, errors):
    seats = seats_of(record)
    lenses = set()
    cards = set()
    helpful = []
    challenging = []
    for seat in seats:
        lens = str_field(seat, "lens").strip()
        side = str_field(seat, "side")
        stance = str_field(seat, "stance")
        status = str_field(seat, "status")
        label = lens or "<no lens>"
        if seat.get("isolated") is not True:
            errors.append("$.seats %s must be isolated" % label)
        if not lens:
            errors.append("$.seats every seat needs a lens id")
        else:
            if lens in lenses:
                errors.append("$.seats lens %s is used by more than one seat" % lens)
            lenses.add(lens)
            card = lens.split("/", 1)[1] if "/" in lens else lens
            if (side, card) in cards:
                errors.append("$.seats card %s appears more than once on the %s side" % (card, side))
            cards.add((side, card))
            if stance and not lens.startswith(stance + "/"):
                errors.append("$.seats lens %s does not start with its stance %s/" % (lens, stance))
        if side == "HELPFUL":
            helpful.append(stance)
            if stance not in HELPFUL_STANCES:
                errors.append("$.seats %s stance %s is not a HELPFUL stance" % (label, stance))
            for key in ("position", "score", "scores"):
                if is_present(seat, key):
                    errors.append("$.seats %s is HELPFUL and must not carry %s (advice only)" % (label, key))
        elif side == "CHALLENGING":
            challenging.append(stance)
            if stance not in CHALLENGING_STANCES:
                errors.append("$.seats %s stance %s is not a CHALLENGING stance" % (label, stance))
            if status == "RETURNED":
                validate_challenging_scores(seat, label, errors)
        else:
            errors.append("$.seats %s side must be HELPFUL or CHALLENGING" % label)
        if status == "RETURNED":
            if not isinstance(seat.get("requirementTrace"), list):
                errors.append("$.seats %s RETURNED seat needs requirementTrace" % label)
            if not isinstance(seat.get("framingCheck"), dict):
                errors.append("$.seats %s RETURNED seat needs framingCheck" % label)
        elif status != "FAILED":
            errors.append("$.seats %s status must be RETURNED or FAILED" % label)
    if mode == "DECISION_CHALLENGE":
        total, helpful_allowed, challenging_allowed = 6, HELPFUL_STANCES, CHALLENGING_STANCES
    elif mode == "BLOCKER_CONSULT":
        total, helpful_allowed, challenging_allowed = 3, BLOCKER_HELPFUL, BLOCKER_CHALLENGING
    else:
        return
    if len(seats) != total:
        errors.append("$.seats %s needs exactly %d seats, found %d" % (mode, total, len(seats)))
    for side, stances, allowed in (
        ("HELPFUL", helpful, helpful_allowed),
        ("CHALLENGING", challenging, challenging_allowed),
    ):
        distinct = set(stances)
        if len(distinct) != len(stances):
            errors.append("$.seats %s seats need distinct stances" % side)
        for want in allowed:
            if want not in distinct:
                errors.append("$.seats %s is missing the %s stance %s" % (mode, side, want))
        if len(stances) != len(allowed):
            errors.append("$.seats %s needs exactly %d %s seats, found %d" % (mode, len(allowed), side, len(stances)))


def validate_adjudication_findings(record, adjudication, errors):
    lenses = set(str_field(s, "lens") for s in seats_of(record))
    rulings = adjudication.get("findingRulings")
    rulings = rulings if isinstance(rulings, list) else []
    ruled = set(str_field(r, "findingId") for r in rulings)
    merged = adjudication.get("findings")
    merged = merged if isinstance(merged, list) else []
    for finding in merged:
        fid = str_field(finding, "findingId")
        if fid not in ruled:
            errors.append("$.adjudication.findingRulings missing ruling for %s" % fid)
        raised = finding.get("raisedBy") if isinstance(finding, dict) else None
        raised = raised if isinstance(raised, list) else []
        if not raised:
            errors.append("$.adjudication.findings %s needs raisedBy seat lenses" % fid)
        for lens in raised:
            if isinstance(lens, str) and lens not in lenses:
                errors.append("$.adjudication.findings %s raisedBy %s is not a seat in this record" % (fid, lens))


def validate_adjudication_and_outcome(record, mode, errors):
    adjudication = adjudication_of(record)
    verdict_value = None
    forced_revise = False
    if adjudication is not None:
        verdict = str_field(adjudication, "verdict")
        verdict_value = verdict
        allowed = allowed_outcomes(mode)
        if allowed is not None and verdict not in allowed:
            errors.append("$.adjudication.verdict is invalid for %s" % mode)
        ruled_by = str_field(adjudication, "ruledBy")
        override = is_present(adjudication, "userOverride")
        if ruled_by == "ADJUDICATOR":
            if override:
                errors.append("$.adjudication.userOverride requires ruledBy USER")
        elif ruled_by == "USER":
            if not override:
                errors.append("$.adjudication ruledBy USER requires userOverride")
        else:
            errors.append("$.adjudication.ruledBy must be ADJUDICATOR or USER")
        if ruled_by != "USER" and adjudication_blocks_support(adjudication):
            forced_revise = True
            triple = OUTCOMES.get(mode)
            if triple and verdict == triple[0]:
                errors.append(
                    "$.adjudication.verdict %s conflicts with a merged P0 finding or a MISSING requirement; the verdict must be %s"
                    % (triple[0], triple[1])
                )
        validate_adjudication_findings(record, adjudication, errors)
    expected = decide_verdict(mode, challenging_seat_failed(record), verdict_value, forced_revise)
    if expected is not None:
        outcome = str_field(record, "outcome")
        allowed = allowed_outcomes(mode)
        if outcome != expected and allowed is not None and outcome in allowed:
            errors.append("$.outcome %s does not follow the verdict rule (expected %s)" % (outcome, expected))


def validate_record_fields(record, request):
    errors = []
    mode = str_field(record, "mode")
    if mode == "PACKET_ONLY":
        errors.append("$.mode PACKET_ONLY cannot produce a CouncilRecord")
    computed = request_digest(request) if request is not None else None
    if request is not None:
        if record.get("requestId") != request.get("requestId"):
            errors.append("$.requestId does not match request")
        if record.get("mode") != request.get("mode"):
            errors.append("$.mode does not match request")
        if request.get("packetDigest") != computed:
            errors.append("$.packetDigest does not match request content")
        if record.get("packetDigest") != computed:
            errors.append("$.packetDigest does not match computed request digest")
        if record.get("sourceRevision") != request.get("sourceRevision"):
            errors.append("$.sourceRevision does not match request")
        if record.get("round") != request.get("round"):
            errors.append("$.round does not match request")
    if "round" in record and not (is_int(record["round"]) and record["round"] in (1, 2)):
        errors.append("$.round must be 1 or 2")
    allowed = allowed_outcomes(mode)
    if allowed is not None and record.get("outcome") not in allowed:
        errors.append("$.outcome is invalid for %s" % mode)
    token = find_forbidden_token(record)
    if token:
        errors.append("$ contains forbidden authority token %s" % token)
    integrity = record.get("integrity") if isinstance(record.get("integrity"), dict) else {}
    digest_flag = integrity.get("digestVerified") is True
    digest_ok = (
        request is not None
        and request.get("packetDigest") == computed
        and record.get("packetDigest") == computed
    )
    if request is None:
        errors.append("$.request is required to verify packet digest")
    if not digest_flag:
        errors.append("$.integrity.digestVerified must be true")
    elif not digest_ok:
        errors.append("$.integrity.digestVerified cannot be accepted without a matching request digest")
    if integrity.get("mutationDetected") is True:
        errors.append("$.integrity.mutationDetected invalidates review")
    validate_seats(record, mode, errors)
    validate_adjudication_and_outcome(record, mode, errors)
    return errors


def type_matches(value, name):
    if name == "object":
        return isinstance(value, dict)
    if name == "array":
        return isinstance(value, list)
    if name == "string":
        return isinstance(value, str)
    if name == "boolean":
        return isinstance(value, bool)
    if name == "number":
        return is_number(value)
    if name == "integer":
        return is_int(value)
    if name == "null":
        return value is None
    return True


def schema_walk(value, schema, path, errors):
    if not isinstance(schema, dict):
        return
    kind = schema.get("type")
    if kind is not None:
        names = [kind] if isinstance(kind, str) else [n for n in kind if isinstance(n, str)] if isinstance(kind, list) else None
        if names is not None and not any(type_matches(value, n) for n in names):
            errors.append("%s has the wrong type" % path)
            return
    if "const" in schema and schema["const"] != value:
        errors.append("%s must equal %s" % (path, json.dumps(schema["const"], ensure_ascii=False)))
    options = schema.get("enum")
    if isinstance(options, list) and value not in options:
        errors.append("%s is not an allowed value" % path)
    if isinstance(value, str):
        min_length = schema.get("minLength")
        if is_int(min_length) and len(value) < min_length:
            errors.append("%s is shorter than %d" % (path, min_length))
        pattern = schema.get("pattern")
        if isinstance(pattern, str):
            try:
                if not re.search(pattern, value):
                    errors.append("%s does not match %s" % (path, pattern))
            except re.error:
                pass
    if is_number(value):
        minimum = schema.get("minimum")
        if is_number(minimum) and value < minimum:
            errors.append("%s is below %s" % (path, minimum))
        maximum = schema.get("maximum")
        if is_number(maximum) and value > maximum:
            errors.append("%s is above %s" % (path, maximum))
    if isinstance(value, dict):
        required = schema.get("required")
        if isinstance(required, list):
            for key in required:
                if isinstance(key, str) and key not in value:
                    errors.append("%s.%s is required" % (path, key))
        props = schema.get("properties")
        props = props if isinstance(props, dict) else {}
        for key, item in value.items():
            if key in props:
                schema_walk(item, props[key], "%s.%s" % (path, key), errors)
            elif schema.get("additionalProperties") is False:
                errors.append("%s.%s is not an allowed property" % (path, key))
    if isinstance(value, list) and isinstance(schema.get("items"), dict):
        for index, item in enumerate(value):
            schema_walk(item, schema["items"], "%s[%d]" % (path, index), errors)


def validate_against_schema(value, schema):
    errors = []
    schema_walk(value, schema, "$", errors)
    return errors


def label_value(text, label):
    m = re.search(r"^-\s*" + re.escape(label) + r"\s*(.*)$", text, re.M)
    return m.group(1).strip() if m else None


def normalized(value, windows):
    raw = value.strip().strip("`\"'").replace("\\", "/")
    if re.match(r"^[A-Za-z]:/", raw):
        result = raw.rstrip("/")
    else:
        result = os.path.abspath(os.path.expanduser(raw)).replace("\\", "/")
        if len(result) > 1:
            result = result.rstrip("/")
    return result.lower() if windows else result


def table_rows(text, start, end):
    a = text.find(start)
    b = text.find(end)
    if a < 0 or b < 0 or a >= b:
        return []
    rows = []
    for line in text[a:b].split("\n"):
        if line.startswith("|") and not re.match(r"^\|[\s:|-]+\|$", line):
            rows.append([cell.strip() for cell in line.strip().strip("|").split("|")])
    return rows


def validate_packet(text, path, inline, template, windows):
    errors = []
    cursor = -1
    for heading in PACKET_HEADINGS:
        pos = text.find(heading, cursor + 1)
        if pos < 0:
            errors.append("missing or out-of-order heading: %s" % heading)
        else:
            cursor = pos
    for label in PACKET_LABELS:
        value = label_value(text, label)
        if value is None:
            errors.append("missing label: %s" % label)
        elif not value:
            errors.append("empty label: %s" % label)
    if template:
        return sorted(set(errors))
    if re.search(r"\{\{[^{}\n]+\}\}", text):
        errors.append("unfilled placeholder remains")
    if label_value(text, "**Mode:**") != PACKET_MODE:
        errors.append("Mode must be %s" % PACKET_MODE)
    declared = label_value(text, "**Packet path:**") or ""
    if inline:
        if declared.strip("`").upper() != "INLINE":
            errors.append("inline packet must declare Packet path INLINE")
    else:
        if not os.path.isabs(path):
            errors.append("durable packet validator requires absolute file path")
        if not re.search(r"(?:[A-Za-z]:[\\/]|/)[^\n|]+", declared):
            errors.append("durable packet must declare absolute Packet path")
        elif normalized(declared, windows) != normalized(path, windows):
            errors.append("declared Packet path does not match validated file")
        parts = set(normalized(path, windows).split("/"))
        if any(s in parts for s in FORBIDDEN_STORAGE) or any(p.startswith(".validator-") for p in parts):
            errors.append("durable packet cannot use temporary/cache/review-run storage")
        if os.path.splitext(path)[1].lower() != ".md":
            errors.append("durable packet must be Markdown")
    exact_start = text.find("### Exact request")
    exact_block = ""
    if exact_start >= 0:
        exact_end = text.find("### Desired outcome", exact_start)
        exact_block = text[exact_start:exact_end] if exact_end >= 0 else text[exact_start:]
    if not re.search(r"^>\s+\S.{15,}$", exact_block, re.M):
        errors.append("Exact request must include substantive verbatim quote")
    for name, start, end in (
        ("failure", "## 3. What Went Wrong", "## 4. Current System & State"),
        ("attempt", "## 6. Existing Attempts & Inputs", "## 7. Evidence Bundle"),
    ):
        rows = table_rows(text, start, end)
        if len(rows) < 2:
            errors.append("%s table requires data row" % name)
        for index, row in enumerate(rows):
            if index == 0:
                continue
            if len(row) != 3 or any(len(cell.encode("utf-8")) < 6 for cell in row):
                errors.append("%s table row %d is incomplete" % (name, index))
    evidence_start = text.find("## 7. Evidence Bundle")
    evidence = ""
    if evidence_start >= 0:
        evidence_end = text.find("## 8. Known Unknowns", evidence_start)
        evidence = text[evidence_start:evidence_end] if evidence_end >= 0 else text[evidence_start:]
    fenced = re.search(r"```(?:text)?\s*\n(.+?)\n```", evidence, re.S)
    if not (fenced and len(fenced.group(1).strip()) >= 60):
        errors.append("Evidence Bundle requires substantive embedded evidence")
    lower = text.lower()
    for phrase in BANNED_PHRASES:
        if phrase in lower:
            errors.append("old-context dependency: %s" % phrase)
    for name, pattern in SECRET_PATTERNS:
        if re.search(pattern, text):
            errors.append("possible secret detected: %s" % name)
    if "READY_TO_IMPLEMENT" not in text or "REVISE_PACKET" not in text:
        errors.append("response contract lacks required verdict values")
    return sorted(set(errors))


def validate_external_review_packet(text, path, inline, template, windows):
    if PACKET_MODE not in text:
        return ["Mode must be %s" % PACKET_MODE]
    return validate_packet(text, path, inline, template, windows)


def lens_id(stance, domain, role):
    slug = re.sub(r"[^a-z]+", "-", role.lower()).strip("-")
    return "%s/%s:%s" % (stance, domain, slug)


def extract_card(domain_text, role):
    wanted = role.strip().lower()
    matches = list(re.finditer(r"^## (.+?)\s*$", domain_text, re.M))
    for index, m in enumerate(matches):
        if m.group(1).strip().lower() == wanted:
            end = matches[index + 1].start() if index + 1 < len(matches) else len(domain_text)
            return domain_text[m.start():end].strip()
    return None


def seat_mix(artifact):
    entry = SEAT_MIX.get(artifact)
    if entry is None:
        return None
    mix = []
    for stances, cards in ((HELPFUL_STANCES, entry[0]), (CHALLENGING_STANCES, entry[1])):
        for stance, card in zip(stances, cards):
            domain = artifact
            if ":" in card:
                domain, card = card.split(":", 1)
            mix.append({"stance": stance, "domain": domain, "role": card, "lens": lens_id(stance, domain, card)})
    return mix


def seat_roster(author=None, mode="DECISION_CHALLENGE"):
    seats = dict(SEAT_ROSTER)
    adjudicator = dict(ADJUDICATOR)
    if author and author.strip().lower() in SWAP_AUTHORS:
        adjudicator = dict(SWAPPED_ADJUDICATOR)
        seats["red-team"] = dict(SWAPPED_RED_TEAM)
    if mode == "BLOCKER_CONSULT":
        seats = dict((k, seats[k]) for k in BLOCKER_HELPFUL + BLOCKER_CHALLENGING)
    return {"seats": seats, "adjudicator": adjudicator}


def seat_command(entry, seat_file, reply_file, effort="high"):
    transport = entry["transport"]
    model = entry["model"]
    if transport == "muse":
        return ["muse", "exec", "--model", model, "--disable-write", "--disable-shell", "--prompt-file", seat_file]
    if transport == "claude":
        return ["claude", "-p", "--model", model, "--permission-mode", "plan"]
    if transport == "codex":
        return ["codex", "exec", "-m", model, "-s", "read-only", "--skip-git-repo-check", "-"]
    if transport == "nim":
        return [
            "lg-council", "nim-seat", "--model", model, "--prompt-file", seat_file,
            "--out", reply_file, "--reasoning-effort", effort,
        ]
    return None


def build_seat_payload(instructions, lens, packet_text, stance_text, card_text, rubric_text):
    blocks = [
        ("SEAT INSTRUCTIONS", instructions.strip()),
        ("PACKET", packet_text.strip()),
        ("STANCE", "LENS: %s\n\n%s" % (lens, stance_text.strip())),
        ("ROLE CARD", card_text.strip()),
        ("RUBRIC", rubric_text.strip()),
    ]
    return "\n\n".join("=== %s ===\n%s" % (name, body) for name, body in blocks) + "\n"


def payload_sections(payload):
    found = {}
    parts = re.split(r"^=== ([A-Z ]+) ===$", payload, flags=re.M)
    for index in range(1, len(parts) - 1, 2):
        found.setdefault(parts[index], []).append(parts[index + 1].strip())
    return found


def payload_lens(sections):
    stance = (sections.get("STANCE") or [""])[0]
    m = re.match(r"LENS: (\S+)", stance)
    return m.group(1) if m else None


def check_isolation(payloads):
    errors = []
    if len(payloads) < 2:
        errors.append("isolation needs at least two seat payloads")
    parsed = [payload_sections(p) for p in payloads]
    lenses = []
    packets = set()
    for index, sections in enumerate(parsed):
        name = "payload %d" % (index + 1)
        for section in SECTIONS:
            count = len(sections.get(section, []))
            if count != 1:
                errors.append("%s has %d %s sections" % (name, count, section))
        lens = payload_lens(sections)
        if lens is None:
            errors.append("%s names no lens" % name)
        elif lens in lenses:
            errors.append("%s repeats lens %s" % (name, lens))
        lenses.append(lens)
        packet = (sections.get("PACKET") or [""])[0]
        packets.add(packet)
        try:
            body = json.loads(packet)
        except ValueError:
            body = None
        if isinstance(body, dict):
            leaked = [k for k in RECORD_ONLY_KEYS if k in body]
            if leaked:
                errors.append("%s packet carries seat or record fields %s" % (name, ",".join(leaked)))
    if len(packets) > 1:
        errors.append("seat payloads do not share one identical packet")
    for index, payload in enumerate(payloads):
        for other_index, other in enumerate(lenses):
            if other_index != index and other and other in payload:
                errors.append("payload %d mentions the lens of payload %d" % (index + 1, other_index + 1))
        for marker in ("requirement_trace", "framing_check", "top_concern"):
            if marker in (parsed[index].get("PACKET") or [""])[0]:
                errors.append("payload %d packet carries a seat reply field %s" % (index + 1, marker))
    return errors


class SseAccumulator:
    def __init__(self):
        self.pending = b""
        self.content = ""
        self.reasoning = ""
        self.finish_reason = None
        self.model = None
        self.stream_error = None
        self.done = False
        self.skipped_lines = 0

    def push(self, data):
        before = len(self.content) + len(self.reasoning)
        self.pending += data
        while True:
            pos = self.pending.find(b"\n")
            if pos < 0:
                break
            line, self.pending = self.pending[:pos + 1], self.pending[pos + 1:]
            self.line(line)
        return len(self.content) + len(self.reasoning) > before

    def finish(self):
        if self.pending:
            line, self.pending = self.pending, b""
            self.line(line)

    def line(self, raw):
        text = raw.decode("utf-8", "replace").strip()
        if not text.startswith("data:"):
            return
        payload = text[5:].strip()
        if payload == "[DONE]":
            self.done = True
            return
        try:
            chunk = json.loads(payload)
        except ValueError:
            self.skipped_lines += 1
            return
        if not isinstance(chunk, dict):
            self.skipped_lines += 1
            return
        if isinstance(chunk.get("model"), str):
            self.model = chunk["model"]
        error = chunk.get("error")
        if error is not None:
            message = error.get("message") if isinstance(error, dict) else None
            self.stream_error = (message if isinstance(message, str) else "stream error")[:300]
        choices = chunk.get("choices")
        if not isinstance(choices, list):
            return
        for choice in choices:
            if not isinstance(choice, dict):
                continue
            delta = choice.get("delta")
            if isinstance(delta, dict):
                if isinstance(delta.get("content"), str):
                    self.content += delta["content"]
                part = delta.get("reasoning_content")
                if not isinstance(part, str):
                    part = delta.get("reasoning")
                if isinstance(part, str):
                    self.reasoning += part
            if isinstance(choice.get("finish_reason"), str):
                self.finish_reason = choice["finish_reason"]


def read_macos_credential(name):
    try:
        out = subprocess.run(
            ["security", "find-generic-password", "-s", name, "-w"],
            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, timeout=20,
        )
    except (OSError, subprocess.SubprocessError):
        return None
    if out.returncode != 0:
        return None
    return out.stdout.decode("utf-8", "replace").strip() or None


def read_windows_credential(name):
    try:
        import ctypes
        from ctypes import wintypes

        class Credential(ctypes.Structure):
            _fields_ = [
                ("Flags", wintypes.DWORD),
                ("Type", wintypes.DWORD),
                ("TargetName", wintypes.LPWSTR),
                ("Comment", wintypes.LPWSTR),
                ("LastWritten", wintypes.FILETIME),
                ("CredentialBlobSize", wintypes.DWORD),
                ("CredentialBlob", ctypes.POINTER(ctypes.c_ubyte)),
                ("Persist", wintypes.DWORD),
                ("AttributeCount", wintypes.DWORD),
                ("Attributes", ctypes.c_void_p),
                ("TargetAlias", wintypes.LPWSTR),
                ("UserName", wintypes.LPWSTR),
            ]

        advapi = ctypes.WinDLL("advapi32", use_last_error=True)
        advapi.CredReadW.argtypes = [wintypes.LPCWSTR, wintypes.DWORD, wintypes.DWORD, ctypes.POINTER(ctypes.POINTER(Credential))]
        advapi.CredReadW.restype = wintypes.BOOL
        advapi.CredFree.argtypes = [ctypes.c_void_p]
        pointer = ctypes.POINTER(Credential)()
        if not advapi.CredReadW(name, 1, 0, ctypes.byref(pointer)):
            return None
        cred = pointer.contents
        raw = bytes(bytearray(cred.CredentialBlob[i] for i in range(cred.CredentialBlobSize)))
        advapi.CredFree(pointer)
    except Exception:
        return None
    text = raw.decode("utf-16-le", "replace") if b"\x00" in raw else raw.decode("utf-8", "replace")
    return text.strip() or None


def resolve_key():
    for name in (NIM_KEY_NAME, NIM_ALT_KEY_NAME):
        value = (os.environ.get(name) or "").strip()
        if value:
            return value
    if sys.platform == "darwin":
        return read_macos_credential(NIM_KEY_NAME)
    if os.name == "nt":
        return read_windows_credential(NIM_KEY_NAME)
    return None


def redact(text, key):
    cleaned = text.replace(key, "[redacted]") if key else text
    return cleaned[:600]


class NimOutcome:
    def __init__(self):
        self.acc = SseAccumulator()
        self.http_status = None
        self.error = None
        self.first_token = None


def stream_nim(opts, key, prompt, started, out):
    body = {
        "model": opts["model"],
        "messages": [{"role": "user", "content": prompt}],
        "max_tokens": opts["max_tokens"],
        "stream": True,
    }
    if opts.get("reasoning_effort"):
        body["reasoning_effort"] = opts["reasoning_effort"]
    try:
        conn = http.client.HTTPSConnection(NIM_HOST, timeout=30)
        conn.connect()
        conn.sock.settimeout(opts["timeout_secs"])
        conn.request(
            "POST", NIM_PATH, body=json.dumps(body).encode("utf-8"),
            headers={"Authorization": "Bearer " + key, "Content-Type": "application/json", "Accept": "text/event-stream"},
        )
        response = conn.getresponse()
    except Exception as exc:
        out.error = "request failed: " + redact(str(exc), key)
        return
    out.http_status = response.status
    if response.status < 200 or response.status >= 300:
        text = response.read().decode("utf-8", "replace")
        out.error = "HTTP %d: %s" % (response.status, redact(text, key))
        return
    try:
        while True:
            data = response.read1(8192)
            if not data:
                break
            if out.acc.push(data) and out.first_token is None:
                out.first_token = time.monotonic() - started
            if out.acc.done:
                break
    except Exception as exc:
        out.error = "stream read failed: " + redact(str(exc), key)
    out.acc.finish()


def write_text(path, text):
    with open(path, "w", encoding="utf-8", newline="") as handle:
        handle.write(text)


def cmd_nim_seat(args):
    parser = argparse.ArgumentParser(prog="lg-council nim-seat", add_help=True)
    parser.add_argument("--model", required=True)
    parser.add_argument("--prompt-file", required=True)
    parser.add_argument("--out", required=True)
    parser.add_argument("--reasoning-effort", choices=("low", "high", "max"))
    parser.add_argument("--max-tokens", type=int, default=32768)
    parser.add_argument("--timeout-secs", type=int, default=1800)
    try:
        ns = parser.parse_args(args)
    except SystemExit as exc:
        return 0 if exc.code in (0, None) else 2
    if ns.max_tokens <= 0 or ns.timeout_secs <= 0:
        sys.stderr.write("error: --max-tokens and --timeout-secs must be positive integers\n")
        return 2
    try:
        with open(ns.prompt_file, encoding="utf-8") as handle:
            prompt = handle.read()
    except OSError as exc:
        sys.stderr.write("error: cannot read %s: %s\n" % (ns.prompt_file, exc))
        return 2
    key = resolve_key()
    if not key:
        sys.stderr.write("error: %s or %s not found in the environment or the OS credential store\n" % (NIM_KEY_NAME, NIM_ALT_KEY_NAME))
        print(json.dumps({"requestedModel": ns.model, "error": "%s unavailable" % NIM_KEY_NAME}))
        return 2
    opts = {
        "model": ns.model, "max_tokens": ns.max_tokens, "timeout_secs": ns.timeout_secs,
        "reasoning_effort": ns.reasoning_effort,
    }
    started = time.monotonic()
    out = NimOutcome()
    worker = threading.Thread(target=stream_nim, args=(opts, key, prompt, started, out), daemon=True)
    worker.start()
    worker.join(ns.timeout_secs)
    if worker.is_alive() and out.error is None:
        out.error = "timeout after %ds" % ns.timeout_secs
    total = time.monotonic() - started
    acc = out.acc
    io_error = None
    reasoning_path = ns.out + ".reasoning"
    if acc.reasoning:
        try:
            write_text(reasoning_path, acc.reasoning)
        except OSError as exc:
            io_error = "cannot write %s: %s" % (reasoning_path, exc)
    success = out.error is None and acc.stream_error is None and bool(acc.content.strip())
    content_path = ns.out if success else ns.out + ".partial"
    if acc.content:
        try:
            write_text(content_path, acc.content)
        except OSError as exc:
            io_error = "cannot write %s: %s" % (content_path, exc)
    error = out.error or acc.stream_error
    if error is None and not acc.content.strip():
        error = "empty content"
    error = error or io_error
    status = {
        "requestedModel": ns.model,
        "reportedModel": acc.model,
        "finishReason": acc.finish_reason,
        "contentChars": len(acc.content),
        "reasoningChars": len(acc.reasoning),
        "firstTokenSecs": None if out.first_token is None else round(out.first_token, 3),
        "totalSecs": round(total, 3),
        "httpStatus": out.http_status,
        "skippedLines": acc.skipped_lines,
    }
    if error:
        status["error"] = error
    print(json.dumps(status))
    return 0 if error is None else 1


def read_json(path):
    if path == "-":
        text = sys.stdin.read()
    else:
        with open(path, encoding="utf-8") as handle:
            text = handle.read()
    return json.loads(text)


def read_text(path):
    with open(path, encoding="utf-8") as handle:
        return handle.read()


def usage_error(message):
    sys.stderr.write("error: %s\n" % message)
    return 2


def cmd_digest(args):
    if args and args[0] in ("-h", "--help"):
        print("usage: lg-council digest <file|->\nPrint the canonical sha256 digest of a Council request JSON document.")
        return 0
    if len(args) != 1:
        return usage_error("expected one argument <file|->")
    try:
        value = read_json(args[0])
    except (OSError, ValueError) as exc:
        return usage_error("cannot read %s: %s" % (args[0], exc))
    print(request_digest(value))
    return 0


def cmd_validate_record(args):
    if any(a in ("-h", "--help") for a in args):
        print(
            "usage: lg-council validate-record <record.json> [--request <req.json>]\n"
            "Validate a Council record against its schema and recomputed request digest; without --request digest "
            "verification fails (exit 0 valid, 1 defects, 2 usage/IO)."
        )
        return 0
    record_path = None
    request_path = None
    index = 0
    while index < len(args):
        if args[index] == "--request":
            if index + 1 >= len(args):
                return usage_error("--request needs a path")
            request_path = args[index + 1]
            index += 2
        elif record_path is None:
            record_path = args[index]
            index += 1
        else:
            return usage_error("unexpected argument %s" % args[index])
    if record_path is None:
        return usage_error("record path is required")
    schema_path = os.path.join(plugin_root(), "skills", "council", "lib", "schemas", "council-record-v2.schema.json")
    try:
        record = read_json(record_path)
        request = read_json(request_path) if request_path else None
        schema = read_json(schema_path)
    except (OSError, ValueError) as exc:
        return usage_error(str(exc))
    if not isinstance(record, dict):
        return usage_error("record is not a JSON object")
    if request is not None and not isinstance(request, dict):
        return usage_error("request is not a JSON object")
    errors = validate_against_schema(record, schema) + validate_record_fields(record, request)
    if not errors:
        print("PASS: Council record is valid")
        return 0
    print("FAIL: %d record defect(s)" % len(errors))
    for error in errors:
        print("- %s" % error)
    return 1


def cmd_validate_packet(args):
    if any(a in ("-h", "--help") for a in args):
        print(
            "usage: lg-council validate-packet [--inline] [--template-self-check] <packet.md>\n"
            "Validate a PACKET_ONLY Council external review packet (exit 0 valid, 1 defects, 2 usage/IO)."
        )
        return 0
    inline = False
    template = False
    packet = None
    for arg in args:
        if arg == "--inline":
            inline = True
        elif arg == "--template-self-check":
            template = True
        else:
            packet = arg
    if packet is None:
        return usage_error("packet path is required")
    if not os.path.isfile(packet):
        sys.stderr.write("FAIL: packet file not found: %s\n" % packet)
        return 2
    try:
        text = read_text(packet)
    except OSError as exc:
        sys.stderr.write("FAIL: packet file not found: %s (%s)\n" % (packet, exc))
        return 2
    errors = validate_external_review_packet(text, packet, inline, template, os.name == "nt")
    if errors:
        print("FAIL: %d packet defect(s)" % len(errors))
        for error in errors:
            print("- %s" % error)
        return 1
    print("PASS: Council packet is zero-context complete & packet-only")
    return 0


def cmd_lens(args):
    if len(args) != 3:
        return usage_error("usage: lg-council lens <stance> <domain> <role>")
    print(lens_id(args[0], args[1], args[2]))
    return 0


def cmd_mix(args):
    if len(args) != 1:
        return usage_error("usage: lg-council mix <artifact-type>")
    mix = seat_mix(args[0])
    if mix is None:
        return usage_error("unknown artifact type %s; known: %s" % (args[0], ", ".join(sorted(SEAT_MIX))))
    print(json.dumps(mix, indent=2))
    return 0


def cmd_seats(args):
    author = None
    mode = "DECISION_CHALLENGE"
    index = 0
    while index < len(args):
        if args[index] == "--author" and index + 1 < len(args):
            author = args[index + 1]
            index += 2
        elif args[index] == "--mode" and index + 1 < len(args):
            mode = args[index + 1]
            index += 2
        else:
            return usage_error("usage: lg-council seats [--author <family>] [--mode DECISION_CHALLENGE|BLOCKER_CONSULT]")
    if mode not in OUTCOMES:
        return usage_error("mode must be DECISION_CHALLENGE or BLOCKER_CONSULT")
    print(json.dumps(seat_roster(author, mode), indent=2))
    return 0


def cmd_seat_payload(args):
    parser = argparse.ArgumentParser(prog="lg-council seat-payload")
    parser.add_argument("--instructions", required=True)
    parser.add_argument("--packet", required=True)
    parser.add_argument("--stance", required=True)
    parser.add_argument("--domain", required=True)
    parser.add_argument("--role", required=True)
    parser.add_argument("--rubric", required=True)
    parser.add_argument("--out")
    try:
        ns = parser.parse_args(args)
    except SystemExit as exc:
        return 0 if exc.code in (0, None) else 2
    refs = os.path.join(plugin_root(), "skills", "council", "references")
    try:
        instructions = read_text(ns.instructions)
        packet = read_text(ns.packet)
        stance = read_text(os.path.join(refs, "stances", ns.stance + ".md"))
        domain_text = read_text(os.path.join(refs, "lenses", ns.domain + ".md"))
        rubric = read_text(ns.rubric)
    except OSError as exc:
        return usage_error(str(exc))
    card = extract_card(domain_text, ns.role)
    if card is None:
        return usage_error("no role card %s in lenses/%s.md" % (ns.role, ns.domain))
    payload = build_seat_payload(instructions, lens_id(ns.stance, ns.domain, ns.role), packet, stance, card, rubric)
    if ns.out:
        write_text(ns.out, payload)
    else:
        sys.stdout.write(payload)
    return 0


def cmd_check_isolation(args):
    if len(args) < 2:
        return usage_error("usage: lg-council check-isolation <payload> <payload> [...]")
    try:
        payloads = [read_text(p) for p in args]
    except OSError as exc:
        return usage_error(str(exc))
    errors = check_isolation(payloads)
    if not errors:
        print("PASS: %d seat payloads are isolated" % len(payloads))
        return 0
    print("FAIL: %d isolation defect(s)" % len(errors))
    for error in errors:
        print("- %s" % error)
    return 1


def cmd_boundaries(args):
    print("\n".join(CONTRACT_BOUNDARIES))
    return 0


COMMANDS = {
    "digest": cmd_digest,
    "validate-record": cmd_validate_record,
    "validate-packet": cmd_validate_packet,
    "nim-seat": cmd_nim_seat,
    "lens": cmd_lens,
    "mix": cmd_mix,
    "seats": cmd_seats,
    "seat-payload": cmd_seat_payload,
    "check-isolation": cmd_check_isolation,
    "boundaries": cmd_boundaries,
}


def cli(argv):
    if not argv or argv[0] in ("-h", "--help"):
        print("usage: lg-council <%s> [args]" % "|".join(COMMANDS))
        return 0 if argv else 2
    handler = COMMANDS.get(argv[0])
    if handler is None:
        sys.stderr.write("error: unknown command %s\nusage: lg-council <%s> [args]\n" % (argv[0], "|".join(COMMANDS)))
        return 2
    return handler(argv[1:])


if __name__ == "__main__":
    sys.exit(cli(sys.argv[1:]))
