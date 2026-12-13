package research

import (
	"encoding/json"
	"fmt"
)

func runMeter(o Options) (map[string]any, *Error) {
	b, e := read(o.MeterState)
	if e != nil {
		return nil, usage(e.Error())
	}
	var raw map[string]map[string]uint64
	if jsonErr := json.Unmarshal(b, &raw); jsonErr != nil {
		return nil, usage("invalid meter state: " + jsonErr.Error())
	}
	budget := raw["budget"]
	use := raw["usage"]
	for _, k := range []string{"external_requests", "workers"} {
		if _, ok := budget[k]; !ok {
			return nil, usage("meter state field " + k + " must be an unsigned integer")
		}
	}
	for _, k := range []string{"external_requests", "workers_active", "workers_started"} {
		if _, ok := use[k]; !ok {
			return nil, usage("meter state field " + k + " must be an unsigned integer")
		}
	}
	units := o.Units
	effect := o.Effect
	var workerEvent any
	if o.WorkerEvent != "" {
		workerEvent = o.WorkerEvent
	}
	result := map[string]any{"ok": true}
	next := map[string]uint64{"external_requests": use["external_requests"], "workers_active": use["workers_active"], "workers_started": use["workers_started"]}
	if effect == "external_request" {
		proposed := next["external_requests"]
		if units > ^uint64(0)-proposed {
			proposed = ^uint64(0)
		} else {
			proposed += units
		}
		if proposed > budget["external_requests"] {
			result["ok"] = false
			result["reason"] = fmt.Sprintf("research budget exceeded: external_requests %d > %d", proposed, budget["external_requests"])
		} else {
			next["external_requests"] = proposed
		}
	} else if effect == "worker" {
		if o.WorkerEvent != "start" && o.WorkerEvent != "finish" {
			return nil, usage("worker effect requires worker_event=start|finish")
		}
		if o.WorkerEvent == "start" {
			proposed := next["workers_active"]
			if units > ^uint64(0)-proposed {
				proposed = ^uint64(0)
			} else {
				proposed += units
			}
			if proposed > budget["workers"] {
				result["ok"] = false
				result["reason"] = fmt.Sprintf("research budget exceeded: workers_active %d > %d", proposed, budget["workers"])
			} else {
				next["workers_active"] = proposed
				started := next["workers_started"]
				if units > ^uint64(0)-started {
					next["workers_started"] = ^uint64(0)
				} else {
					next["workers_started"] = started + units
				}
			}
		} else if units >= next["workers_active"] {
			next["workers_active"] = 0
		} else {
			next["workers_active"] -= units
		}
	} else {
		return nil, usage("unknown metered effect: " + effect)
	}
	if result["ok"] == true {
		result["usage"] = next
		result["budget"] = budget
		result["events"] = []any{map[string]any{"type": "budget.consumed", "effect": effect, "units": units, "worker_event": workerEvent}}
	} else {
		result["events"] = []any{map[string]any{"type": "budget.refused", "effect": effect, "units": units, "worker_event": workerEvent, "reason": result["reason"]}}
	}
	result["persisted"] = false
	status := "ok"
	code := (*Error)(nil)
	if result["ok"] != true {
		status = "failed"
		code = &Error{2, result["reason"].(string)}
	}
	return envelope("meter", status, result), code
}
