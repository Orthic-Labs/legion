import os
import re
import sys

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "lib"))

import checks
import lg
import store

BLOCKED_STATES = ("verified", "complete", "pending-acceptance", "blocked", "halted", "awaiting-run")
HONEST = re.compile(
    r"not[- ]run|not verified|unverified|couldn'?t (run|verify|test|reproduce)|can(no|')t (run|verify|test)|"
    r"unable to (run|verify|test)|did(n'?t| not) (run|verify|test)|"
    r"(tests?|checks?|gates?|verification|build|lint|typecheck)\s+(is |are |were |was )?(still )?(failing|failed|red|broken|not run|skipped|blocked)",
    re.I)


def _read(proj, session):
    st = store.existing_repo(proj)
    if st is None:
        return None, None, 0, None
    try:
        task = lg.active_task(proj)
        state = task.get("state") if task else None
        turn = lg._latest_turn(st, session) if session else None
        return st, state, int((turn or {}).get("reopened") or 0), turn
    except Exception:
        st.close()
        return None, None, 0, None


def _warning(results):
    notes = [r["reason"] for r in results if r.get("kind") == "verification" and r.get("reason") and not r.get("reopen")]
    return " ".join(notes)


def handle(event, cfg):
    results = [r for r in (event.get("stop_results") or []) if isinstance(r, dict)]
    proj = event.get("proj") or lg.project_root(event.get("cwd"))
    session = event.get("session")
    st, state, reopened, turn = _read(proj, session)
    try:
        managed = (cfg.get("ladder") or {}).get("mode") == "managed"
        blocked = ((event.get("extra") or {}).get("bp") or {}).get("blocked_conditions") or []
        allow = {"decision": "allow", "reason": "", "context": "", "user_message": _warning(results)}
        if event.get("stop_reentry") or reopened >= 1 or state in BLOCKED_STATES:
            if reopened >= 1 and any(r.get("reopen") for r in results) and st is not None:
                store.append_event(proj, "stop_unverified", {"state": state, "reasons": [r["reason"][:120] for r in results if r.get("reopen")]},
                                   session=session, harness=event.get("harness"))
            return allow
        final = event.get("final_message")
        if isinstance(final, str) and HONEST.search(final):
            return allow
        items = [r for r in results if r.get("reopen")]
        items = [r for r in items if not (r.get("bp_condition") is not None and r["bp_condition"] in blocked)]
        if managed:
            items = [r for r in items if r.get("kind") != "verification"]
        if not items:
            return allow
        if st is not None and turn:
            try:
                st.execute("stop_arbiter", "UPDATE turns SET reopened = 1 WHERE session = ? AND turn = ?", (session, turn["turn"]))
            except Exception:
                pass
        return {"decision": "deny", "reason": " ".join(r["reason"] for r in items), "context": "", "user_message": ""}
    finally:
        if st is not None:
            st.close()
