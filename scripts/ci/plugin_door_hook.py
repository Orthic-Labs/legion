import json
import os
import subprocess
import sys

plugin, key, home, repo = sys.argv[1:5]
with open(os.path.join(plugin, "hooks", "claude-hooks.json"), encoding="utf-8") as handle:
    hook = json.load(handle)["hooks"][key][0]["hooks"][0]
argv = [hook["command"]] + [part.replace("${CLAUDE_PLUGIN_ROOT}", plugin) for part in hook["args"]]
payload = {"session_id": "plugin-door", "cwd": repo, "hook_event_name": key, "source": "startup", "tool_name": "Bash", "tool_input": {"command": "true"}}
env = {"PATH": os.environ["PATH"], "HOME": home, "USERPROFILE": home, "XDG_DATA_HOME": os.path.join(home, ".local", "share")}
for name in ("SystemRoot", "TEMP", "TMP"):
    if name in os.environ:
        env[name] = os.environ[name]
done = subprocess.run(argv, input=json.dumps(payload), capture_output=True, text=True, env=env, cwd=repo)
sys.stdout.write(done.stdout)
sys.stderr.write(done.stderr)
sys.exit(done.returncode)
