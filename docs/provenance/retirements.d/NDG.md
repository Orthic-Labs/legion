# Retirements: NDG (the stop nudge's trained model, 29 December 2026)

| path | action | successor or reason |
| --- | --- | --- |
| `internal/hooks/stop_nudge_model.go`, `internal/hooks/stop_nudge_model.bin` | deleted | `internal/hooks/stop_nudge.go`: the agent is asked whether it is done, and it judges. Adrian, 29 December: "Isn't it simpler if we take the thinking out of this hook and just nudge the model?" |
| `internal/devcli/replay_stop_nudge.go`, `internal/devcli/train_stop_nudge.go` | deleted | intentionally dropped: there is no model to teach or replay |
