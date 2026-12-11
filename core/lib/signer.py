import hashlib
import json
import os
import subprocess
import sys
import time
import uuid

LIFETIME_MAX = 120
FUTURE_SKEW = 60
ROUND_TRIP_TIMEOUT = 125

RULE_ACTIONS = (
    "config.loosen", "receipt.change", "guard.unfreeze", "guard.careful_off", "guard.plan_off",
    "guard.reset_failures", "task.amend", "task.confirm", "task.close_force", "task.off",
    "task.replace", "signer.unsign", "hooks.rollback",
)

UNSIGNED_NOTICE = "legion: rule changes unsigned (no signer is enrolled on this host; rule changes run only from the owner's terminal)"

STRICT_TRUE = frozenset([
    "budget.dedupe", "checks.enabled", "checks.weakening", "checks.freeze", "checks.gates", "checks.cleanup",
    "checks.suppressions", "checks.drift", "checks.complexity", "stop_verify.enabled", "stop_verify.require_full",
    "stop_verify.require_commands", "gate.enabled", "gate.require_verified_delivery", "gate.secret_scan_on_commit",
])
STRICT_LISTS = frozenset(["gate.protected_branches", "gate.rules", "edits.protect", "depth.critical_paths", "run_halt.submit"])
STRICT_UP = frozenset(["budget.dedupe_ttl_h"])
STRICT_DOWN = frozenset(["loops.repeat_n", "loops.hard_stop_after", "loops.task_nudge_n", "loops.task_halt_n", "ladder.freshness_s", "approvals.ttl_s"])
STRICT_ENUM = {
    "push.policy": ["by_depth", "r3"],
    "interrupt.policy": ["minimal", "none"],
    "ladder.mode": ["local", "managed"],
    "push.qualification": ["ci", "local"],
    "run_halt.enforced_by": ["check-app", "legion"],
    "gate.raw_build_owner": ["build-control-policy", "auto", "legion"],
}
RECEIPT_KEYS = frozenset(["receipt.pins", "receipt.verify_cmd"])


def canon(obj):
    return json.dumps(obj, sort_keys=True, separators=(",", ":"), ensure_ascii=False)


def digest_of(value):
    if value is None:
        return None
    return hashlib.sha256(canon(value).encode("utf-8")).hexdigest()


def action_digest(action, repo_key, args, before, after):
    body = {"v": 1, "action": action, "repo_key": repo_key, "args": args or {}, "before": digest_of(before), "after": digest_of(after)}
    return hashlib.sha256(canon(body).encode("utf-8")).hexdigest()


def new_request_id():
    return uuid.uuid4().hex


def owner_terminal():
    try:
        return bool(sys.stdin.isatty() and sys.stdout.isatty())
    except (AttributeError, ValueError):
        return False


def classify_change(key, protected, before, after):
    if not protected:
        return None
    if before == after:
        return None
    if key in RECEIPT_KEYS:
        return "receipt.change"
    if key == "signer.command":
        return "signer.unsign"
    if key in STRICT_TRUE:
        return None if (after is True and before is not True) else "config.loosen"
    if key in STRICT_LISTS:
        return None if _list_adds(before, after) else "config.loosen"
    if key == "verify.ignore":
        return None if _list_removes(before, after) else "config.loosen"
    if key in STRICT_UP:
        return None if _num(after) and _num(before) and after > before else "config.loosen"
    if key in STRICT_DOWN:
        return None if _num(after) and _num(before) and after < before else "config.loosen"
    if key in STRICT_ENUM:
        order = STRICT_ENUM[key]
        if before in order and after in order and order.index(after) > order.index(before):
            return None
        return "config.loosen"
    return "config.loosen"


def _num(x):
    return isinstance(x, (int, float)) and not isinstance(x, bool)


def _list_adds(before, after):
    if not isinstance(before, list) or not isinstance(after, list):
        return False
    return all(item in after for item in before)


def _list_removes(before, after):
    if not isinstance(before, list) or not isinstance(after, list):
        return False
    return all(item in before for item in after)


def _fail(reason):
    return {"ok": False, "device": None, "key": None, "nonce": None, "signature": None, "issued": None, "expires": None, "reason": reason}


def run_command(command, payload, timeout=ROUND_TRIP_TIMEOUT):
    if not command or not isinstance(command, list) or not all(isinstance(x, str) for x in command):
        return _fail("no-signer-command")
    try:
        r = subprocess.run(command, input=(json.dumps(payload) + "\n").encode("utf-8"), stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=timeout, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    except subprocess.TimeoutExpired:
        return _fail("signer-timeout")
    except (OSError, ValueError, subprocess.SubprocessError) as exc:
        return _fail("signer-failed: %s" % type(exc).__name__)
    text = r.stdout.decode("utf-8", "replace").strip().splitlines()
    obj = None
    for line in reversed(text):
        line = line.strip()
        if line.startswith("{"):
            try:
                obj = json.loads(line)
            except ValueError:
                obj = None
            break
    if not isinstance(obj, dict):
        return _fail("signer-bad-output")
    if r.returncode != 0 or obj.get("ok") is not True:
        reason = obj.get("reason") if isinstance(obj.get("reason"), str) else "signer-refused"
        return _fail(reason[:200])
    out = {
        "ok": True, "device": obj.get("device"), "key": obj.get("key"), "nonce": obj.get("nonce"),
        "signature": obj.get("signature"), "issued": obj.get("issued"), "expires": obj.get("expires"), "reason": None,
    }
    for field in ("device", "key", "nonce", "signature"):
        if not isinstance(out[field], str) or not out[field]:
            return _fail("signer-incomplete-" + field)
    for field in ("issued", "expires"):
        if not isinstance(out[field], int) or isinstance(out[field], bool):
            return _fail("signer-incomplete-" + field)
    now = int(time.time())
    if out["expires"] - out["issued"] > LIFETIME_MAX or out["expires"] <= out["issued"]:
        return _fail("signature-lifetime")
    if out["issued"] > now + FUTURE_SKEW:
        return _fail("signature-from-the-future")
    if out["expires"] < now:
        return _fail("signature-expired")
    return out


def verify(action_digest_hex, cfg, action="", request="", client=""):
    signer = (cfg or {}).get("signer") or {}
    if signer.get("mode") != "signed":
        return _fail("unsigned")
    payload = {
        "v": 1, "kind": "legion", "request": request or new_request_id(), "action": action,
        "action_digest": action_digest_hex, "client": client, "expires_in": LIFETIME_MAX,
    }
    return run_command(signer.get("command"), payload)


def record_signature(store_obj, request, action, digest, args, result, mode):
    now = int(time.time())
    status = "granted" if result.get("ok") else "refused"
    if mode == "terminal":
        status = "consumed"
    with store_obj.transaction("lg-guard") as tx:
        tx.execute(
            "INSERT INTO signatures (request_id, action, action_digest, mode, status, device, key_id, nonce, signature, issued_at, expires_at, consumed_at, args_json, created_at) "
            "VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
            (
                request, action, digest, mode, status, result.get("device"), result.get("key"), result.get("nonce"),
                result.get("signature"), result.get("issued"), result.get("expires"), now if status == "consumed" else None,
                canon(args or {}), now,
            ),
        )
    return status


def consume_signature(store_obj, request):
    now = int(time.time())
    with store_obj.transaction("lg-guard") as tx:
        tx.execute("UPDATE signatures SET status = 'consumed', consumed_at = ? WHERE request_id = ? AND status = 'granted'", (now, request))


def config_digest(path):
    try:
        with open(path, "rb") as f:
            return hashlib.sha256(f.read()).hexdigest()
    except OSError:
        return None
