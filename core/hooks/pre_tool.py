import os
import sys
import time

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "lib"))

import store

SECONDS_PENDING = 86400


def what_of(event):
    tool = event.get("tool") or {}
    if tool.get("kind") == "shell":
        return "shell:" + (tool.get("command") or "").strip()
    return "edit:" + "|".join(sorted((e.get("path") or "") for e in event.get("edits") or []))


def digest_of(what):
    return store.sha256(what)


def key_of(what):
    return digest_of(what)[:8]


def convert_ask(event, cfg, merged):
    proj = event.get("proj")
    what = what_of(event)
    digest = digest_of(what)
    key = digest[:8]
    ttl = int((cfg.get("approvals") or {}).get("ttl_s") or 900)
    now = int(time.time())
    st = store.try_repo(proj)
    if st is not None and not st.newer:
        try:
            with st.transaction("pre_tool") as tx:
                tx.execute("UPDATE approvals SET status = 'expired' WHERE status = 'approved' AND expires_at < ?", (now,))
                tx.execute("UPDATE approvals SET status = 'expired' WHERE status = 'pending' AND requested_at < ?", (now - SECONDS_PENDING,))
                row = tx.one("SELECT id FROM approvals WHERE status = 'approved' AND action_digest = ? AND expires_at >= ? ORDER BY id LIMIT 1", (digest, now))
                if row:
                    tx.execute("UPDATE approvals SET status = 'used', used_at = ? WHERE id = ?", (now, row["id"]))
                    out = {"decision": "allow", "reason": "", "context": "legion: running with the owner's approval (%s)." % key, "user_message": ""}
                    if merged.get("context"):
                        out["context"] = merged["context"] + "\n" + out["context"]
                    return out
                open_row = tx.one("SELECT id FROM approvals WHERE key = ? AND status IN ('pending', 'approved')", (key,))
                if not open_row:
                    tx.execute(
                        "INSERT INTO approvals (key, action_digest, what, why, harness, session, status, requested_at) VALUES (?, ?, ?, ?, ?, ?, 'pending', ?)",
                        (key, digest, what[:300], (merged.get("reason") or "")[:300], event.get("harness") or "-", event.get("session") or "-", now))
        except Exception as exc:
            store.hook_error(event.get("harness"), "pre_tool", "pre_tool", proj, "other", "%s: %s" % (type(exc).__name__, exc), "denied")
        finally:
            st.close()
    minutes = max(1, ttl // 60)
    reason = "%s\nlegion: this needs the owner's OK. Ask the owner. If they agree, THEY run `lg-guard approve %s` in their own terminal (it is blocked for you), then you retry the exact same call within %d min. Do not work around this with a different command." % (merged.get("reason") or "Needs the owner's OK.", key, minutes)
    out = {"decision": "deny", "reason": reason, "context": merged.get("context") or "", "user_message": ""}
    if merged.get("code"):
        out["code"] = merged["code"]
    return out


def handle(event, cfg):
    return None
