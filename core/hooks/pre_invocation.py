import json
import os
import sys

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "lib"))

import lg
import store


def _new_prompt(st, event):
    prompt = (event.get("prompt") or "")
    if not prompt:
        return False
    turn = lg._latest_turn(st, event.get("session") or "default")
    return turn is None or (turn.get("prompt") or "") != prompt[:300]


def _pending(st, session):
    last =st.scalar("SELECT data_json FROM events WHERE kind = 'agy_nudge_seen' AND session = ? ORDER BY id DESC LIMIT 1", (session,), None)
    after = 0
    if last:
        try:
            after = int(json.loads(last).get("upto") or 0)
        except ValueError:
            after = 0
    return st.rows("SELECT id, data_json FROM events WHERE kind = 'agy_nudge' AND session = ? AND id > ? ORDER BY id", (session, after))


def handle(event, cfg):
    proj = event["proj"]
    session = event.get("session") or "default"
    st = store.existing_repo(proj)
    if st is None:
        event["_new_prompt"] = bool(event.get("prompt"))
        return None
    try:
        if st.newer:
            return None
        event["_new_prompt"] = _new_prompt(st, event)
        rows = _pending(st, session)
    finally:
        st.close()
    if not rows:
        return None
    store.append_event(proj, "agy_nudge_seen", {"upto": rows[-1]["id"]}, session=session, harness="agy")
    parts = []
    for row in rows:
        try:
            data = json.loads(row["data_json"])
        except ValueError:
            continue
        if data.get("decision") == "halt":
            return {"decision": "halt", "reason": data.get("reason") or "halted by the loop guard"}
        if data.get("context"):
            parts.append(data["context"])
    return {"context": "\n".join(parts)} if parts else None
