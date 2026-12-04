def handle(event, cfg):
    extra = event.get("extra") or {}
    limit = float(((cfg.get("model_switch") or {}).get("warn_over_usd")) or 0.5)
    usd = float(extra.get("estimated_cache_write_usd") or 0)
    if not extra.get("prompt_cache_warm") or usd < limit or extra.get("source") == "sdk":
        return None
    k = int(extra.get("context_tokens") or 0) // 1000
    return {
        "decision": "allow",
        "reason": "",
        "context": "legion: switching models re-sends about %dk tokens uncached (about $%.2f). A handoff to a fresh session on the new model, or giving only the sub-task to a subagent on that model, avoids the cost." % (k, usd),
        "user_message": "Switching models re-sends about %dk tokens uncached (about $%.2f). Consider a handoff to a fresh session instead." % (k, usd),
    }
