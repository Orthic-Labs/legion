# SEO CLI setup

The `seo` skill runs the upstream `bogusyogi/SEO` CLI at the pin recorded in `../UPSTREAM`, through the
launcher `legion seo`. The CLI keeps its own Python environment and requirements file. This package holds no
copy of the CLI, no vendored code and no MCP server.

## Install, once per pin

1. Read `UPSTREAM`: the repository, the pin and the entry script.
2. Check out the upstream at the pin into `~/.legion/tools/seo/<pin>/`. Never use a symlink.
3. Create its environment: `python3 -m venv ~/.legion/tools/seo/<pin>/venv` (Windows: `py -3 -m venv`).
4. Install the upstream's own requirements into that environment only, with its `requirements.txt`.
5. Record the entry script in `UPSTREAM` as `entry:`, relative to the checkout.
6. Check with `legion seo --help`. It must print the upstream's help from the clean environment.

## Update

Check out the upstream at the new pin into a new `~/.legion/tools/seo/<new pin>/` folder and repeat the
install. Change `pin:`, `checkout:`, `environment:` and `entry:` in `UPSTREAM` together. Keep the old folder
until `legion seo --help` runs from the new one.

## Not verified

- The upstream's entry script name, its requirements file and its help output were not read in this lane.
  `UPSTREAM` keeps `entry:` unrecorded until step 5 is done from the checkout.
- No install was run in this lane. Step 6 is not verified.
