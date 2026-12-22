# Retirements: UPD (the update side doors, 21 December 2026)

Adrian, 21 December 2026: "nah, remove ther side door, it was invented by a fucking agent and i dind't pay attention. wtf are these retarded fucking bypasses for?" "and why update confirm, just legion update should work" "don't worry, we will install it fresh on both machines, do what i ask. no exceptions" "we must never install from the workspace, i worked really hard on the separation between installed app and workspace".

Legion installs only from a published release. `legion update --from`, `legion update --confirm`, the installers' `--archive` and `--from-source`, and the cloud-container script that built Legion from a checkout are removed (contract C10, 15R-39).

| path | action | successor or reason |
| --- | --- | --- |
| `packaging/cloud-install.sh` | deleted | It built Legion from a checkout with Go and installed that build under the home directory, which installs the live installation from the workspace. Successor: `packaging/install.sh`, which downloads the published release (`releases/latest/download/install.sh` with `--non-interactive`). |
| `internal/host/hostreg_*.go` | deleted | The installer that registers Legion with every harness is shared with other products: RightKit's `plugin-install` module (`docs/PLUGIN-INSTALL.md` there), with its tests. Legion's own names, hook files and old entries are in `internal/host/product.go`. |
