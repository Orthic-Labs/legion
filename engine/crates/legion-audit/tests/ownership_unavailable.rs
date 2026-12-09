use legion_audit::{
    canonical_report, execute, native_providers::NativeProviderRegistry, AuditPlan,
    FilesystemInventorySource, InventorySource,
};
use rightkit_evidence_contracts::ProviderSpec;
use serde_json::Value;

const OWNERSHIP: &str = "governance.capability-ownership";

fn ownership_spec() -> ProviderSpec {
    let registry: Value = serde_json::from_str(include_str!(concat!(
        env!("CARGO_MANIFEST_DIR"),
        "/../../../src/registry/providers.json"
    )))
    .unwrap();
    let spec = registry["providers"]
        .as_array()
        .unwrap()
        .iter()
        .find(|provider| provider["id"] == OWNERSHIP)
        .unwrap()
        .clone();
    serde_json::from_value(spec).unwrap()
}

#[test]
fn an_audit_reports_the_ownership_scan_unavailable_never_clean() {
    let root = std::env::temp_dir().join(format!("legion-ownership-{}", std::process::id()));
    let _ = std::fs::remove_dir_all(&root);
    std::fs::create_dir_all(root.join("src")).unwrap();
    std::fs::write(root.join("src/lib.rs"), "pub fn fixture() {}\n").unwrap();
    let root = std::fs::canonicalize(&root).unwrap();
    let repository = root.to_string_lossy().into_owned();
    let inventory = FilesystemInventorySource::new(&root)
        .unwrap()
        .inventory(&repository)
        .unwrap();
    let plan = AuditPlan::compile_with_root(Some(root.as_path()), &inventory, &[ownership_spec()])
        .unwrap()
        .freeze(Some(b"ownership-fixture-key"))
        .unwrap();
    let provider = plan
        .providers()
        .iter()
        .find(|provider| provider.id == OWNERSHIP)
        .unwrap();
    assert!(provider.host_declaration_absent());
    assert!(!provider.required);

    let execution = execute(&plan, &inventory, &NativeProviderRegistry::new(&root)).unwrap();
    let result = &execution
        .results
        .iter()
        .find(|entry| entry.provider == OWNERSHIP)
        .unwrap()
        .result;
    assert!(!result.complete, "{result:#?}");
    assert!(!result.applicable, "{result:#?}");
    assert!(result.findings.is_empty());

    let report = serde_json::to_value(canonical_report(&repository, &execution).unwrap()).unwrap();
    let text = report.to_string();
    assert!(
        text.contains("ownership-scan-unavailable:no host scan command in a release build"),
        "{report:#}"
    );
    assert_ne!(report["status"], Value::String("pass".into()), "{report:#}");
    let _ = std::fs::remove_dir_all(&root);
}
