#!/usr/bin/env python3
import argparse
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(os.path.dirname(HERE))

LIMITS = {
    "session_rules": 1200,
    "orders": 4096,
    "router_line": 301,
    "blueprint_line": 400,
    "role_card_body": 1536,
    "generated_agent": 2048,
    "skill_body": 3072,
    "soul": 1024,
}

COMMANDS = ("alchemist", "oracle", "council", "watchdog", "wake", "debugger", "dispatch", "tasklist", "delivery", "gotchas")
LIBRARY_DOMAINS = ("core", "engineering", "design", "writing", "research", "marketing", "operations")


def split_frontmatter(text):
    if not text.startswith("---"):
        return "", text
    end = text.find("\n---", 3)
    if end < 0:
        return "", text
    return text[3:end], text[end + 4:].lstrip("\n")


def walk(root, suffix=None, name=None):
    for dirpath, dirs, files in os.walk(os.path.join(REPO, root)):
        dirs[:] = [d for d in dirs if d not in ("node_modules", ".git", "target")]
        for f in files:
            if (suffix and f.endswith(suffix)) or (name and f == name):
                yield os.path.join(dirpath, f)


def check_skills(errors):
    for root in ("library", "skills"):
        for p in walk(root, name="SKILL.md"):
            rel = os.path.relpath(p, REPO).replace(os.sep, "/")
            parts = rel.split("/")
            if root == "library" and not (len(parts) == 4 and parts[1] in LIBRARY_DOMAINS):
                continue
            if root == "skills" and not (len(parts) == 3 and parts[1] in COMMANDS):
                continue
            with open(p, encoding="utf-8") as f:
                front, body = split_frontmatter(f.read())
            n = len(body.encode("utf-8"))
            if n > LIMITS["skill_body"]:
                errors.append(f"{rel}: body {n} bytes, limit {LIMITS['skill_body']}")


def check_roster(errors):
    root = os.path.join(REPO, "roster")
    if os.path.isdir(root):
        for name in sorted(os.listdir(root)):
            p = os.path.join(root, name, "SOUL.md")
            if os.path.isfile(p):
                n = os.path.getsize(p)
                if n > LIMITS["soul"]:
                    errors.append(f"roster/{name}/SOUL.md: {n} bytes, limit {LIMITS['soul']}")
    cards = os.path.join(REPO, "adapters", "cards")
    if os.path.isdir(cards):
        for name in sorted(os.listdir(cards)):
            if not name.endswith(".md"):
                continue
            with open(os.path.join(cards, name), encoding="utf-8") as f:
                front, body = split_frontmatter(f.read())
            n = len(body.encode("utf-8"))
            if n > LIMITS["role_card_body"]:
                errors.append(f"adapters/cards/{name}: body {n} bytes, limit {LIMITS['role_card_body']}")


def check_generated_agents(errors):
    for sub, suffix in (("adapters/claude/agents", ".md"), ("adapters/codex/agents", ".toml")):
        root = os.path.join(REPO, sub)
        if not os.path.isdir(root):
            continue
        for name in sorted(os.listdir(root)):
            if name.endswith(suffix):
                n = os.path.getsize(os.path.join(root, name))
                if n > LIMITS["generated_agent"]:
                    errors.append(f"{sub}/{name}: {n} bytes, limit {LIMITS['generated_agent']}")


def check_text(errors, label, text, limit):
    n = len(text.encode("utf-8"))
    if n > limit:
        errors.append(f"{label}: {n}, limit {limit}")


def check_file(errors, label, path, limit, chars=False):
    with open(path, encoding="utf-8") as f:
        text = f.read()
    n = len(text) if chars else len(text.encode("utf-8"))
    if n > limit:
        errors.append(f"{label}: {n}, limit {limit}")


COMMENT = re.compile(r"^\s*(#(?!!)|//|--\s|/\*|\*)")


def check_new_file_comments(errors, files):
    for rel in files:
        if not rel.endswith((".py", ".mjs", ".js", ".sh", ".rs", ".json")) and "/" in rel and not rel.startswith("bin/"):
            continue
        p = os.path.join(REPO, rel)
        if not os.path.isfile(p) or rel.endswith(".json"):
            continue
        with open(p, encoding="utf-8", errors="replace") as f:
            for i, line in enumerate(f, 1):
                if COMMENT.match(line):
                    errors.append(f"{rel}:{i}: comment line in a new file")
                    break


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--session-rules")
    ap.add_argument("--orders")
    ap.add_argument("--router-line")
    ap.add_argument("--blueprint-line")
    ap.add_argument("--new-files", nargs="*", default=[])
    ap.add_argument("--skip-skills", action="store_true")
    a = ap.parse_args()
    errors = []
    if not a.skip_skills:
        check_skills(errors)
    check_roster(errors)
    check_generated_agents(errors)
    if a.session_rules:
        check_file(errors, "session rules", a.session_rules, LIMITS["session_rules"])
    if a.orders:
        check_file(errors, "orders", a.orders, LIMITS["orders"])
    if a.router_line:
        check_file(errors, "router line", a.router_line, LIMITS["router_line"], chars=True)
    if a.blueprint_line:
        check_file(errors, "blueprint line", a.blueprint_line, LIMITS["blueprint_line"], chars=True)
    if a.new_files:
        check_new_file_comments(errors, a.new_files)
    if errors:
        sys.exit("\n".join(errors[:60]) + f"\n{len(errors)} budget error(s)")
    print("budgets ok")


if __name__ == "__main__":
    main()
