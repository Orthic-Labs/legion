import os
import sys

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "lib"))

import checks
import lg


def handle(event, cfg):
    proj = event["proj"]
    if not lg._is_git(proj):
        return None
    task = lg.active_task(proj)
    depth = max(int((task or {}).get("depth") or 0), checks.worktree_depth(proj, cfg))
    status = checks.status_text(checks.evidence_view(proj, cfg), checks.required_rungs(cfg, depth, proj=proj))
    lines = ["legion: context was compacted. Lifecycle: %s; %s." % ((task or {}).get("state") or "none", status)]
    if task:
        scope = task.get("scope") or []
        lines.append("active task %s: %s%s" % (task["id"], task["title"], ("; scope: %s" % ", ".join(scope[:8])) if scope else ""))
    freeze = checks.guard_value(proj, "freeze")
    plan = checks.guard_value(proj, "plan")
    lane = checks.guard_value(proj, "lane")
    if freeze or plan or lane:
        lines.append("guards: freeze=%s active-plan=%s lane=%s" % (freeze or "off", plan or "none", lane or "off"))
    handoffs = os.path.join(proj, ".legion", "handoff")
    if os.path.isdir(handoffs):
        files = sorted((f for f in os.listdir(handoffs) if f.endswith(".md")), key=lambda f: os.path.getmtime(os.path.join(handoffs, f)))
        if files:
            lines.append("latest handoff: .legion/handoff/%s (read it first if the summary is thin)" % files[-1])
    return {"context": "\n".join(lines)}
