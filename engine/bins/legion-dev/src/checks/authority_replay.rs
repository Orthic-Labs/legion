//! Grades supplied observations, never routes prose or fabricates model runs.
use rightkit_evidence_contracts::{
    fold_role_decision_declarations, AuthorityKind, RoleDecisionState, RouteOutcomeTrace,
};
use serde::Deserialize;
use serde_json::{json, Value};
use std::{
    collections::{HashMap, HashSet},
    fs,
    path::Path,
};

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Label {
    role: AuthorityKind,
    eligible: Option<bool>,
    allowed_states: Vec<RoleDecisionState>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Case {
    schema: String,
    id: String,
    prompt: String,
    provenance: Value,
    labels: Vec<Label>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Observation {
    case_id: String,
    trace: RouteOutcomeTrace,
}

fn json_lines<T: for<'de> Deserialize<'de>>(text: &str) -> Result<Vec<T>, String> {
    text.lines()
        .enumerate()
        .filter(|(_, line)| !line.trim().is_empty())
        .map(|(i, line)| serde_json::from_str(line).map_err(|e| format!("line {}: {e}", i + 1)))
        .collect()
}

fn evaluate(cases: Vec<Case>, observations: Vec<Observation>) -> Result<Value, String> {
    let mut ids = HashSet::new();
    for case in &cases {
        if case.schema != "role-adoption-replay.v1"
            || case.id.trim().is_empty()
            || case.prompt.trim().is_empty()
            || !case.provenance.is_object()
            || !ids.insert(case.id.clone())
            || case.labels.is_empty()
        {
            return Err(format!("invalid/duplicate case {}", case.id));
        }
        let mut roles = Vec::new();
        for label in &case.labels {
            if roles.contains(&label.role) || label.allowed_states.is_empty() {
                return Err(format!("invalid/duplicate role label in {}", case.id));
            }
            roles.push(label.role);
        }
    }
    let mut by_case: HashMap<String, Vec<RouteOutcomeTrace>> = HashMap::new();
    let mut request_cases = HashMap::new();
    let mut trace_ids = HashSet::new();
    for observation in observations {
        if !ids.contains(&observation.case_id) {
            return Err(format!("unknown case {}", observation.case_id));
        }
        observation
            .trace
            .validate()
            .map_err(|e| format!("{}: {e}", observation.case_id))?;
        if !trace_ids.insert(observation.trace.trace_id.to_string()) {
            return Err("duplicate trace id".into());
        }
        let request = observation.trace.request_id.to_string();
        if let Some(prior) = request_cases.insert(request, observation.case_id.clone()) {
            if prior != observation.case_id {
                return Err("request id crosses replay cases".into());
            }
        }
        by_case
            .entry(observation.case_id)
            .or_default()
            .push(observation.trace);
    }
    let mut failures = Vec::new();
    let mut missing_cases = Vec::new();
    let mut unknown_decisions = 0usize;
    let mut labelled_traces = Vec::new();
    let mut results: HashMap<String, usize> = HashMap::new();
    for case in &cases {
        let Some(traces) = by_case.get(&case.id) else {
            missing_cases.push(case.id.clone());
            continue;
        };
        // A case is one request with lifecycle updates in append order.
        if traces
            .iter()
            .map(|t| t.request_id.to_string())
            .collect::<HashSet<_>>()
            .len()
            != 1
        {
            return Err(format!("{} must describe one request", case.id));
        }
        for label in &case.labels {
            let latest = traces
                .iter()
                .rev()
                .filter_map(|t| t.role_decisions.as_ref())
                .flat_map(|ds| ds.iter())
                .find(|d| d.role == label.role);
            match latest {
                None => {
                    unknown_decisions += 1;
                    failures.push(
                        json!({"case":case.id,"role":label.role,"kind":"unobserved-role-decision"}),
                    );
                }
                Some(d) if !label.allowed_states.contains(&d.state) => {
                    failures.push(json!({"case":case.id,"role":label.role,"kind":"unexpected-state","observed":d.state,"allowed":label.allowed_states}));
                }
                _ => {}
            }
        }
        for trace in traces {
            let mut labelled = trace.clone();
            if let Some(decisions) = &mut labelled.role_decisions {
                for decision in decisions {
                    // Independent labels control eligibility, not the producer's self-label.
                    decision.eligible = case
                        .labels
                        .iter()
                        .find(|l| l.role == decision.role)
                        .and_then(|l| l.eligible);
                }
            }
            labelled_traces.push(labelled);
        }
        if let Some(last) = traces.last() {
            let outcome = serde_json::to_string(&last.result).map_err(|e| e.to_string())?;
            *results.entry(outcome.trim_matches('"').into()).or_default() += 1;
        }
    }
    let metrics = fold_role_decision_declarations(&labelled_traces);
    let mut roles = serde_json::Map::new();
    for role in [
        AuthorityKind::Sage,
        AuthorityKind::Alchemist,
        AuthorityKind::Oracle,
    ] {
        let traces = labelled_traces
            .iter()
            .map(|trace| {
                let mut trace = trace.clone();
                if let Some(decisions) = &mut trace.role_decisions {
                    decisions.retain(|d| d.role == role);
                }
                trace
            })
            .collect::<Vec<_>>();
        let role_name = serde_json::to_value(role).map_err(|e| e.to_string())?;
        let Some(role_name) = role_name.as_str() else {
            return Err(format!(
                "authority role did not serialize to a string: {role_name}"
            ));
        };
        let declarations = serde_json::to_value(fold_role_decision_declarations(&traces))
            .map_err(|e| e.to_string())?;
        roles.insert(role_name.into(), declarations);
    }
    Ok(
        json!({"schemaVersion":1,"kind":"legion-authority-replay","labelSource":"independent-cases",
        "cases":cases.len(),"observedCases":by_case.len(),"missingCases":missing_cases,
        "unobservedDecisions":unknown_decisions,"failures":failures,
        "decisionDeclarations":metrics,"observedAdoptionRate":null,
        "adoptionEvidence":"unavailable: role decisions carry no host session/child identity for lifecycle joining",
        "roles":roles,"outcomes":results,"valid":!cases.is_empty() && missing_cases.is_empty() && failures.is_empty()}),
    )
}

pub fn run(root: &Path, cases: &Path, observations: &Path) -> bool {
    let result = fs::read_to_string(root.join(cases))
        .map_err(|e| e.to_string())
        .and_then(|text| json_lines::<Case>(&text))
        .and_then(|cases| {
            fs::read_to_string(root.join(observations))
                .map_err(|e| e.to_string())
                .and_then(|text| json_lines::<Observation>(&text))
                .and_then(|observations| evaluate(cases, observations))
        });
    match result {
        Ok(report) => match serde_json::to_string_pretty(&report) {
            Ok(rendered) => {
                println!("{rendered}");
                report["valid"] == true
            }
            Err(error) => {
                eprintln!("authority replay: {error}");
                false
            }
        },
        Err(error) => {
            eprintln!("authority replay: {error}");
            false
        }
    }
}
