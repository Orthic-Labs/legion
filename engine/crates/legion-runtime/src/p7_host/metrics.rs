//! Port of src/lib/metrics/economics.mjs.

use serde_json::{json, Value};

pub fn run_summary(records: &[Value]) -> Value {
    let total = |field: &str| -> f64 {
        records
            .iter()
            .filter_map(|r| r.get(field).and_then(Value::as_f64))
            .sum()
    };
    json!({
        "schemaVersion": 1,
        "kind": "legion-economics-summary",
        "providers": records.len(),
        "totalDurationMs": total("durationMs"),
        "totalCpuMs": total("cpuMs"),
        "totalMemoryMb": total("memoryMb"),
        "totalToolCost": total("toolCost"),
        "totalModelTokens": total("modelTokens"),
        "totalModelCost": total("modelCost"),
    })
}
