package hooks

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// LiveDependencies defers callback binding until the host has opened the
// repository store. Each request closes over only its own DB and clock.
func LiveDependencies() DispatchDependencies {
	return DispatchDependencies{live: true, Now: time.Now().Unix()}
}

// liveEditPolicy is the protected-edit policy that decides an edit when its
// guard fails or runs out of time: Legion's state and policy, secrets, git's own
// files, a frozen path, and a link that leads out of the project.
func liveEditPolicy(project string, cfg map[string]any) ClassificationPolicy {
	return ClassificationPolicy{ProtectedPath: func(rel string) bool {
		if liveProtectedPath(rel) {
			return true
		}
		state, _ := hgPathState(rel, project, cfg)
		return state != ""
	}}
}

func bindLiveHandlers(deps *DispatchDependencies) {
	db := deps.DB
	cfg := deps.Config
	deps.Policy = liveEditPolicy(deps.ProjectRoot, cfg)
	deps.PreTool = func(ctx context.Context, name string, env Envelope) (HookResult, error) {
		switch name {
		case "bash_gate":
			return liveShellGateCfg(ctx, db, env, cfg)
		case "skill_records":
			return liveSkillRecords(ctx, db, env)
		case "edit_guard":
			groundWarm(env, cfg)
			return liveEditGuardCfg(ctx, db, env, cfg)
		default:
			return HookResult{}, fmt.Errorf("pre-tool handler %s unavailable", name)
		}
	}
	deps.Stop = func(ctx context.Context, name string, env Envelope) ([]StopResult, error) {
		switch name {
		case "progress":
			result, err := liveProgressStop(ctx, db, env)
			return []StopResult{result}, err
		case "designer":
			result, err := liveDesignerStop(ctx, db, env)
			return []StopResult{result}, err
		case "stop_verify":
			followAtStop(ctx, db, env, cfg)
			return liveStopChecksCfg(ctx, db, deps.Repo, env, cfg)
		}
		return nil, fmt.Errorf("stop handler %s unavailable", name)
	}
	deps.Arbiter = func(ctx context.Context, env Envelope, results []StopResult) (HookResult, error) {
		if note := supervisionNote(ctx, db, env); note != "" {
			results = append(results, StopResult{Module: "supervision", Kind: "supervision", Reason: note})
		}
		if nudge, ok := liveStopNudge(ctx, db, env, cfg); ok {
			results = append(results, nudge)
		}
		return arbitrateConfiguredStop(ctx, db, env, results)
	}
	deps.Generic = func(ctx context.Context, name string, env Envelope) (HookResult, bool, error) {
		switch name {
		case "session_start":
			return genericResult(liveSessionStartCfg(ctx, liveSessionStores{DB: db, Repo: deps.Repo, User: deps.User}, env, cfg))
		case "subagent_start":
			result, err := liveSubagentStart(ctx, db, env)
			if line := subagentPlanLine(ctx, db, env, cfg); line != "" {
				cognitionLog(ctx, db, env, cognitionNote{Handler: "subagent_start", Type: "check", Trigger: "plan_state"})
				result.Context = strings.TrimSpace(result.Context + "\n" + line)
			}
			return result, false, err
		case "model_switch":
			return genericResult(liveModelSwitchCfg(env, cfg))
		case "blueprint_status":
			return genericResult(liveBlueprintStatusCfg(ctx, deps.User, env, cfg))
		case "precompact":
			return genericResult(livePreCompactCfg(ctx, db, env, cfg))
		case "postcompact":
			return genericResult(livePostCompactCfg(ctx, db, env, cfg))
		case "skill_records":
			return genericResult(liveSkillRecords(ctx, db, env))
		case "progress":
			return genericResult(liveProgressPost(ctx, db, env))
		case "designer":
			return genericResult(liveDesignerPost(ctx, db, env))
		case "squeeze":
			failed := env.Tool != nil && env.Tool.Failure
			var planErr error
			if !failed {
				planErr = livePlanOnEdit(ctx, db, env)
			}
			result, handled, err := genericResult(liveSqueezePostCfg(ctx, db, env, cfg, deps.Home))
			if !failed {
				if line := groundEdit(ctx, db, env, cfg); line != "" {
					result.Context = strings.TrimSpace(result.Context + "\n" + line)
				}
			}
			return result, handled, errors.Join(err, planErr)
		case "injection_screen":
			return genericResult(liveInjectionScreenCfg(ctx, db, env, cfg))
		case "router":
			result, err := livePromptRouterCfg(ctx, db, env, cfg)
			if line := groundPrompt(ctx, db, env, cfg); line != "" {
				result.Context = strings.TrimSpace(result.Context + "\n" + line)
			}
			return result, false, err
		case "orders":
			if deps.User == nil || deps.User.Newer {
				return HookResult{}, false, nil
			}
			if env.Event == "session_start" {
				return livePromptDeliver(ctx, deps.User, env, true, 4096), false, nil
			}
			return genericResult(livePromptOrders(ctx, deps.User, env, 4096))
		case "record_turn":
			return HookResult{}, false, livePromptRecordTurn(ctx, db, env)
		case "loop_guard":
			result, err := liveLoopGuardCfg(ctx, db, env, cfg)
			followRetrieve(ctx, db, env, cfg)
			if result.Decision == "" {
				if line := groundFailure(ctx, db, env, cfg); line != "" {
					result.Context = strings.TrimSpace(result.Context + " " + line)
				}
			}
			return result, false, err
		default:
			return HookResult{}, false, fmt.Errorf("hook handler %s unavailable", name)
		}
	}
}

func genericResult(r HookResult, err error) (HookResult, bool, error) { return r, false, err }
