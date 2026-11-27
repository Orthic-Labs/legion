#![cfg(test)]

use std::{
    collections::BTreeSet,
    fs,
    io::{BufRead, BufReader, Write},
    path::PathBuf,
    process::{Child, ChildStdin, ChildStdout, Stdio},
    sync::atomic::{AtomicU64, Ordering},
    time::{SystemTime, UNIX_EPOCH},
};

use rightkit_policy_rules::model::{
    ApprovalState, CanonicalPath, CapabilityCeiling, CapabilityGrant, ContractVersion, EffectClass,
    EnforcementLevel, HostEnforcement, LeasePolicy, LeaseState, PathOperation, PathScope,
    PolicyContext, PolicyPack, PolicyRule, ReceiptRequirements, ReceiptState, RuleDecision,
    RulePredicate, SymlinkState, TrustLevel, TrustMinima, UnclassifiedEffect,
    POLICY_SCHEMA_VERSION,
};
use serde_json::{json, Value};

struct Fixture {
    root: PathBuf,
    config: PathBuf,
    policy_context: Value,
}

static NEXT_FIXTURE_ID: AtomicU64 = AtomicU64::new(0);

impl Drop for Fixture {
    fn drop(&mut self) {
        match rightkit_fs::remove_tree(&self.root, &rightkit_fs::RemoveOptions::new()) {
            Ok(report) if report.retained > 0 => eprintln!(
                "test cleanup failed: {} entries retained in {:?}",
                report.retained, self.root
            ),
            Ok(_) => {}
            Err(error) => eprintln!("test cleanup failed: {error}"),
        }
    }
}

fn values<T: Ord>(values: impl IntoIterator<Item = T>) -> BTreeSet<T> {
    values.into_iter().collect()
}

fn policy_pack() -> PolicyPack {
    PolicyPack {
        schema_version: POLICY_SCHEMA_VERSION,
        kind: "arcane-policy-pack".into(),
        policy_id: "m1-cli-test-policy".into(),
        version: 1,
        contract_versions: vec![ContractVersion {
            name: "m1".into(),
            major: 1,
            minor: 0,
        }],
        unclassified_effect: UnclassifiedEffect::Deny,
        effect_rules: vec![PolicyRule {
            schema_version: POLICY_SCHEMA_VERSION,
            id: "allow-m1-capability".into(),
            effect_class: EffectClass::FileWrite,
            rule: RuleDecision::Allow,
            predicate: RulePredicate::default(),
            approval_required: false,
            trust_minimum: TrustLevel::CapabilitySignature,
            required_enforcement: EnforcementLevel::Strong,
            receipt_required: false,
            exception_capable: false,
            note: Some("M1 CLI fixture".into()),
        }],
        capability: CapabilityCeiling {
            effects: values([EffectClass::FileWrite]),
            operations: values(["write".into()]),
            targets: BTreeSet::new(),
            max_ttl_seconds: 60,
            max_uses: 1,
            delegable: false,
            trust: TrustLevel::CapabilitySignature,
        },
        leases: LeasePolicy {
            max_ttl_seconds: 60,
            max_uses: 1,
            delegable: false,
        },
        trust_minima: TrustMinima {
            mutation: TrustLevel::CapabilitySignature,
            read_only: TrustLevel::Unauthenticated,
            claim_release: TrustLevel::CapabilitySignature,
            legacy_import: TrustLevel::CapabilitySignature,
        },
        host_enforcement: HostEnforcement {
            required_for_mutation: EnforcementLevel::Strong,
            required_for_read_only: EnforcementLevel::ReadOnly,
        },
        receipt_requirements: ReceiptRequirements {
            effect_receipt: false,
            bind_policy_digest: true,
            bind_capability_id: true,
        },
    }
}

fn policy_context() -> PolicyContext {
    let repository = "repo".to_string();
    let worktree = "main".to_string();
    PolicyContext {
        schema_version: POLICY_SCHEMA_VERSION,
        contract: ContractVersion {
            name: "m1".into(),
            major: 1,
            minor: 0,
        },
        effect_class: EffectClass::FileWrite,
        operation: PathOperation::Write,
        path: Some(
            CanonicalPath::from_relative(
                "m1-cli-test-root",
                PathScope {
                    repository: repository.clone(),
                    worktree: worktree.clone(),
                },
                "skills/demo/SKILL.md",
                SymlinkState::NotFollowed,
            )
            .expect("canonical path"),
        ),
        repository,
        worktree,
        trust: TrustLevel::CapabilitySignature,
        enforcement: EnforcementLevel::Strong,
        approval: ApprovalState::None,
        lease: LeaseState::Active,
        receipt: ReceiptState::NotRequired,
        grant: Some(CapabilityGrant {
            schema_version: POLICY_SCHEMA_VERSION,
            id: "m1-cli-grant".into(),
            effects: values([EffectClass::FileWrite]),
            operations: values(["write".into()]),
            targets: BTreeSet::new(),
            ttl_seconds: 60,
            max_uses: 1,
            delegable: false,
            trust: TrustLevel::CapabilitySignature,
            lease_id: Some("m1-cli-lease".into()),
        }),
        tags: BTreeSet::new(),
    }
}

fn fixture(with_body: bool) -> Fixture {
    let root = std::env::temp_dir().join(format!(
        "legion-m1-cli-{}-{}-{}",
        std::process::id(),
        SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .expect("clock")
            .as_nanos(),
        NEXT_FIXTURE_ID.fetch_add(1, Ordering::Relaxed)
    ));
    fs::create_dir_all(root.join("registry")).expect("registry directory");
    fs::write(
        root.join("registry/index.json"),
        r#"{"schemaVersion":2,"bundles":[{"id":"demo","source":"skills/demo/SKILL.md","description":"M1 fixture"}]}"#,
    )
    .expect("compact catalog");
    if with_body {
        write_body(&root, "deterministic body");
    }
    fs::write(root.join("mcp-schema.json"), "mcp schema").expect("schema");
    fs::write(
        root.join("assets.json"),
        r#"{"schemaVersion":1,"aliases":{"/demo-mode":"/demo inspect"}}"#,
    )
    .expect("assets");
    let digest =
        |name: &str| legion_catalog::hex_digest(&fs::read(root.join(name)).expect("digest source"));
    let manifest = legion_runtime::ReleaseManifest {
        release_version: env!("CARGO_PKG_VERSION").into(),
        runtime: legion_runtime::RuntimeIdentity {
            platform: std::env::consts::OS.into(),
            architecture: legion_runtime::release_binding::current_runtime_architecture().into(),
            sha256: legion_catalog::hex_digest(
                &fs::read(env!("CARGO_BIN_EXE_legion")).expect("Legion executable"),
            ),
            provenance: "rightkit-release://m1-cli-fixture".into(),
        },
        capability_catalog_sha256: digest("registry/index.json"),
        mcp_tool_schema_sha256: digest("mcp-schema.json"),
        declarative_assets_sha256: digest("assets.json"),
        state_schema_version: 1,
        rightkit_ax: legion_runtime::RightkitAxIdentity {
            version: "0.2.1".into(),
            source_commit: "4c1a414269d8ffdb95b4b1e685440bd34784b41b".into(),
        },
        portable_core_sha256: None,
        plugin_sha256: None,
        native_marketplaces: None,
        source_revision: None,
    };
    fs::write(
        root.join("release.json"),
        serde_json::to_vec(&manifest).expect("manifest JSON"),
    )
    .expect("manifest");
    let config = root.join("m1-composition.json");
    fs::write(
        &config,
        serde_json::to_vec(&json!({
            "schemaVersion": 1,
            "kind": "legion-m1-composition",
            "releaseManifestPath": "release.json",
            "catalogRoot": ".",
            "catalogIndexPath": "registry/index.json",
            "providers": [{"id":"m1-native-capability"}],
            "policyPack": policy_pack(),
            "releaseBinding": {
                "runtimeProvenance": "rightkit-release://m1-cli-fixture",
                "catalogPath": "registry/index.json",
                "aliasCatalogPath": "assets.json",
                "mcpToolSchemaPath": "mcp-schema.json",
                "declarativeAssetsPath": "assets.json",
                "declarativeAssetsKind": "file",
            }
        }))
        .expect("composition JSON"),
    )
    .expect("composition");
    Fixture {
        root,
        config,
        policy_context: serde_json::to_value(policy_context()).expect("policy context JSON"),
    }
}

fn write_body(root: &std::path::Path, body: &str) {
    fs::create_dir_all(root.join("skills/demo")).expect("skill directory");
    fs::write(root.join("skills/demo/SKILL.md"), body).expect("skill body");
}

fn legion(arguments: &[&str], config: &std::path::Path) -> std::process::Output {
    rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(arguments)
        .arg("--config")
        .arg(config)
        .output()
        .expect("native Legion CLI must execute")
}

fn start_stdio(config: &std::path::Path) -> (Child, ChildStdin, BufReader<ChildStdout>) {
    let mut child = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["serve", "--stdio"])
        .arg("--config")
        .arg(config)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .spawn()
        .expect("native MCP server must start");
    let stdin = child.stdin.take().expect("stdin");
    let stdout = BufReader::new(child.stdout.take().expect("stdout"));
    (child, stdin, stdout)
}

#[test]
fn installed_composition_is_resolved_from_the_executable() {
    let root = std::env::temp_dir().join(format!(
        "legion-m1-installed-{}-{}",
        std::process::id(),
        SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .expect("clock")
            .as_nanos()
    ));
    let data_root = root.join("data");
    #[cfg(windows)]
    let product_root = data_root.join("Orthic Labs/Legion");
    #[cfg(windows)]
    let stable_root = product_root.join("current");
    #[cfg(windows)]
    let stable_env = ("LOCALAPPDATA", data_root.clone());
    #[cfg(target_os = "macos")]
    let product_root = data_root.join("Library/Application Support/Orthic Labs/Legion");
    #[cfg(target_os = "macos")]
    let stable_root = product_root.join("current");
    #[cfg(target_os = "macos")]
    let stable_env = ("HOME", data_root.clone());
    #[cfg(all(not(windows), not(target_os = "macos")))]
    let product_root = data_root.join("Orthic Labs/Legion");
    #[cfg(all(not(windows), not(target_os = "macos")))]
    let stable_root = product_root.join("current");
    #[cfg(all(not(windows), not(target_os = "macos")))]
    let stable_env = ("XDG_DATA_HOME", data_root.clone());
    let executable_name = if cfg!(windows) {
        "legion.exe"
    } else {
        "legion"
    };
    let executable = stable_root.join("bin").join(executable_name);
    let share = stable_root.join("share/legion");
    let assets = share.join("assets");
    fs::create_dir_all(assets.join("registry")).expect("installed registry directory");
    fs::create_dir_all(assets.join("skills/demo")).expect("installed skill directory");
    rightkit_fs::copy_tree(
        std::path::Path::new(env!("CARGO_BIN_EXE_legion")),
        &executable,
        rightkit_fs::CopyOptions::new(false, false),
    )
    .unwrap_or_else(|_| {
        fs::create_dir_all(executable.parent().expect("executable parent"))
            .expect("installed bin directory");
        rightkit_fs::copy_tree(
            std::path::Path::new(env!("CARGO_BIN_EXE_legion")),
            &executable,
            rightkit_fs::CopyOptions::new(false, false),
        )
        .expect("installed executable")
    });
    fs::write(
        assets.join("registry/index.json"),
        r#"{"schemaVersion":2,"bundles":[{"id":"demo","source":"skills/demo/SKILL.md","description":"installed fixture"}]}"#,
    )
    .expect("installed catalog");
    fs::write(assets.join("skills/demo/SKILL.md"), "installed body").expect("installed skill");
    fs::write(assets.join("mcp-schema.json"), "installed schema").expect("installed schema");
    fs::write(
        assets.join("registry/capability-aliases.json"),
        r#"{"schemaVersion":1,"aliases":{"/demo-mode":"/demo inspect"}}"#,
    )
    .expect("installed assets");
    let digest = |path: &std::path::Path| {
        legion_catalog::hex_digest(&fs::read(path).expect("installed digest source"))
    };
    let manifest = legion_runtime::ReleaseManifest {
        release_version: env!("CARGO_PKG_VERSION").into(),
        runtime: legion_runtime::RuntimeIdentity {
            platform: std::env::consts::OS.into(),
            architecture: legion_runtime::release_binding::current_runtime_architecture().into(),
            sha256: digest(&executable),
            provenance: "rightkit-release://installed-test".into(),
        },
        capability_catalog_sha256: digest(&assets.join("registry/index.json")),
        mcp_tool_schema_sha256: digest(&assets.join("mcp-schema.json")),
        declarative_assets_sha256: digest(&assets.join("registry/capability-aliases.json")),
        state_schema_version: 1,
        rightkit_ax: legion_runtime::RightkitAxIdentity {
            version: "0.2.1".into(),
            source_commit: "4c1a414269d8ffdb95b4b1e685440bd34784b41b".into(),
        },
        portable_core_sha256: None,
        plugin_sha256: None,
        native_marketplaces: None,
        source_revision: None,
    };
    fs::write(
        share.join("release.json"),
        serde_json::to_vec(&manifest).expect("installed manifest JSON"),
    )
    .expect("installed manifest");
    fs::write(
        share.join("composition.json"),
        serde_json::to_vec(&json!({
            "schemaVersion": 1,
            "kind": "legion-m1-composition",
            "releaseManifestPath": "release.json",
            "catalogRoot": "assets",
            "catalogIndexPath": "registry/index.json",
            "providers": [{"id":"m1-native-capability"}],
            "policyPack": policy_pack(),
            "releaseBinding": {
                "runtimeProvenance": "rightkit-release://installed-test",
                "catalogPath": "assets/registry/index.json",
                "aliasCatalogPath": "assets/registry/capability-aliases.json",
                "mcpToolSchemaPath": "assets/mcp-schema.json",
                "declarativeAssetsPath": "assets/registry/capability-aliases.json",
                "declarativeAssetsKind": "file",
            }
        }))
        .expect("installed composition JSON"),
    )
    .expect("installed composition");

    let output = rightkit_child_process::command_std(&executable)
        .args(["--json", "status"])
        .env_remove("LEGION_M1_CONFIG")
        .env(stable_env.0, &stable_env.1)
        .output()
        .expect("installed Legion status");
    assert_eq!(
        output.status.code(),
        Some(2),
        "{}",
        String::from_utf8_lossy(&output.stderr)
    );
    let value: Value = serde_json::from_slice(&output.stdout).expect("installed status JSON");
    assert_eq!(value["kind"], "legion-m1-status");
    assert_eq!(value["status"], "unknown");
    assert_eq!(value["fidelity"], "unknown");
    assert_eq!(value["scope"], "legion-product");
    assert_eq!(value["origin"], "installed");
    let resolved_command = rightkit_child_process::command_std(&executable)
        .args([
            "--json",
            "skills",
            "resolve",
            "/demo-mode",
            "--literal",
            "tail value",
            "--help",
        ])
        .env_remove("LEGION_M1_CONFIG")
        .env(stable_env.0, &stable_env.1)
        .output()
        .expect("installed explicit command resolution");
    assert_eq!(
        resolved_command.status.code(),
        Some(0),
        "{}",
        String::from_utf8_lossy(&resolved_command.stderr)
    );
    let resolved_value: Value =
        serde_json::from_slice(&resolved_command.stdout).expect("resolved command JSON");
    assert_eq!(resolved_value["resolvedCommand"]["capabilityId"], "demo");
    assert_eq!(
        resolved_value["resolvedCommand"]["modeTokens"],
        json!(["inspect"])
    );
    assert_eq!(
        resolved_value["resolvedCommand"]["arguments"],
        json!(["--literal", "tail value", "--help"])
    );
    assert_eq!(resolved_value["skillPath"], "skills/demo/SKILL.md");
    let reported_executable =
        PathBuf::from(value["executable"].as_str().expect("top-level executable"));
    let expected_executable = product_root
        .join("current")
        .join("bin")
        .join(executable_name);
    assert_eq!(
        normalized_path_for_assertion(&reported_executable),
        normalized_path_for_assertion(&expected_executable)
    );
    let reported_install_root = PathBuf::from(
        value["installRoot"]
            .as_str()
            .expect("top-level install root"),
    );
    assert_eq!(
        normalized_path_for_assertion(&reported_install_root),
        normalized_path_for_assertion(&product_root)
    );
    assert_eq!(value["native"]["scope"], "m1-vertical-slice");
    assert_eq!(value["native"]["origin"], "installed");
    let reported_native_executable = PathBuf::from(
        value["native"]["executable"]
            .as_str()
            .expect("native executable"),
    );
    assert_eq!(
        normalized_path_for_assertion(&reported_native_executable),
        normalized_path_for_assertion(&expected_executable)
    );
    let reported_native_install_root = PathBuf::from(
        value["native"]["installRoot"]
            .as_str()
            .expect("native install root"),
    );
    assert_eq!(
        normalized_path_for_assertion(&reported_native_install_root),
        normalized_path_for_assertion(&product_root)
    );
    assert_eq!(value["native"]["generation"], env!("CARGO_PKG_VERSION"));
    assert!(value["unverifiedChecks"]
        .as_array()
        .is_some_and(|gaps| !gaps.is_empty()));
    // Windows can hold the just-exited copied executable open briefly; the
    // fixture lives in the temp directory, so cleanup is best effort.
    match rightkit_fs::remove_tree(&root, &rightkit_fs::RemoveOptions::new()) {
        Ok(report) if report.retained > 0 => eprintln!(
            "test cleanup failed: {} entries retained in {:?}",
            report.retained, root
        ),
        Ok(_) => {}
        Err(error) => eprintln!("test cleanup failed: {error}"),
    }
}

fn normalized_path_for_assertion(path: &std::path::Path) -> String {
    let normalized = path.to_string_lossy().replace('\\', "/");
    if cfg!(windows) {
        normalized.to_ascii_lowercase()
    } else {
        normalized
    }
}

fn request(stdin: &mut ChildStdin, stdout: &mut BufReader<ChildStdout>, request: Value) -> Value {
    writeln!(stdin, "{}", request).expect("write MCP request");
    stdin.flush().expect("flush MCP request");
    let mut line = String::new();
    stdout.read_line(&mut line).expect("read MCP response");
    serde_json::from_str(&line).expect("MCP response JSON")
}

#[test]
fn actual_binary_serves_the_shared_m1_surface_and_lazy_capability_body() {
    let fixture = fixture(false);
    let status = legion(&["status"], &fixture.config);
    assert_eq!(status.status.code(), Some(2));
    let status: Value = serde_json::from_slice(&status.stdout).expect("status JSON");
    assert_eq!(status["status"], "unknown");
    assert_eq!(status["origin"], "development");
    assert!(status["installRoot"].is_null());
    assert_eq!(
        status["native"]["releaseVersion"],
        env!("CARGO_PKG_VERSION")
    );
    assert_eq!(status["native"]["origin"], "development");
    assert!(status["native"]["installRoot"].is_null());
    assert!(status["native"]["generation"].is_null());
    // The slice claim is now `sliceStatus`: a bare `status` here read as
    // product status when the MCP tool returned this value at the top level.
    assert_eq!(status["native"]["sliceStatus"], "complete");
    assert!(status["native"]["status"].is_null());

    let (mut child, mut stdin, mut stdout) = start_stdio(&fixture.config);
    write_body(&fixture.root, "late body");

    let initialized = request(
        &mut stdin,
        &mut stdout,
        json!({"jsonrpc":"2.0", "id":1, "method":"initialize", "params":{}}),
    );
    assert_eq!(
        initialized["result"]["releaseIdentity"]["releaseVersion"],
        env!("CARGO_PKG_VERSION")
    );
    assert_eq!(
        initialized["result"]["releaseIdentity"]["runtime"]["provenance"],
        "rightkit-release://m1-cli-fixture"
    );

    let listed = request(
        &mut stdin,
        &mut stdout,
        json!({"jsonrpc":"2.0", "id":2, "method":"tools/list", "params":{}}),
    );
    let names = listed["result"]["tools"]
        .as_array()
        .expect("tools")
        .iter()
        .map(|tool| tool["name"].as_str().unwrap())
        .collect::<Vec<_>>();
    assert_eq!(
        names,
        ["legion_m1_status", "legion_m1_invoke", "legion_apple"]
    );

    let apple = request(
        &mut stdin,
        &mut stdout,
        json!({"jsonrpc":"2.0", "id":20, "method":"tools/call", "params":{
            "name":"legion_apple", "arguments":{"operation":"catalog"}
        }}),
    );
    assert_eq!(
        apple["result"]["structuredContent"]["data"]["backend"], "legion-apple",
        "{apple}"
    );
    let denied = request(
        &mut stdin,
        &mut stdout,
        json!({"jsonrpc":"2.0", "id":21, "method":"tools/call", "params":{
            "name":"legion_apple", "arguments":{
                "operation":"app-store", "arguments":{"action":"apps", "execute":true}
            }
        }}),
    );
    assert_eq!(
        denied["result"]["isError"], true,
        "unguarded account execution must fail: {denied}"
    );
    assert_eq!(
        denied["result"]["structuredContent"]["error"]["code"],
        "INVALID_PARAMS"
    );
    assert!(denied["result"]["structuredContent"]["data"].is_null());

    let ambiguous_invoke = request(
        &mut stdin,
        &mut stdout,
        json!({
            "jsonrpc":"2.0",
            "id":22,
            "method":"tools/call",
            "params": {
                "name":"legion_m1_invoke",
                "arguments":{"capabilityId":"demo", "command":"/demo-mode", "arguments":[], "policyContext":fixture.policy_context}
            }
        }),
    );
    assert_eq!(ambiguous_invoke["result"]["isError"], true);
    assert_eq!(
        ambiguous_invoke["result"]["structuredContent"]["error"]["code"],
        "INVALID_PARAMS"
    );

    let invoked = request(
        &mut stdin,
        &mut stdout,
        json!({
            "jsonrpc":"2.0",
            "id":3,
            "method":"tools/call",
            "params": {
                "name":"legion_m1_invoke",
                "arguments":{"capabilityId":"demo", "policyContext":fixture.policy_context}
            }
        }),
    );
    let result = &invoked["result"]["structuredContent"]["data"];
    assert_eq!(
        result["capability"]["body_sha256"],
        legion_catalog::hex_digest(b"late body"),
        "{invoked}"
    );
    assert_eq!(result["policyEvaluation"]["decision"]["outcome"], "allow");
    assert_eq!(result["policyReceipt"]["decision"]["outcome"], "allow");
    assert_eq!(
        result["invocationReceipt"]["provider"],
        "m1-native-capability"
    );
    assert_eq!(result["invocationReceipt"]["complete"], true);

    let resolved = request(
        &mut stdin,
        &mut stdout,
        json!({
            "jsonrpc":"2.0",
            "id":4,
            "method":"tools/call",
            "params": {
                "name":"legion_m1_invoke",
                "arguments":{"command":"/demo-mode", "arguments":["--literal", "tail value"], "policyContext":fixture.policy_context}
            }
        }),
    );
    let resolved = &resolved["result"]["structuredContent"]["data"]["resolvedCommand"];
    assert_eq!(resolved["capabilityId"], "demo");
    assert_eq!(resolved["modeTokens"], json!(["inspect"]));
    assert_eq!(resolved["arguments"], json!(["--literal", "tail value"]));

    drop(stdin);
    assert!(child.wait().expect("server exit").success());
}

#[test]
fn mismatch_remains_a_stdio_protocol_failure_without_tools() {
    let fixture = fixture(true);
    let mut config: Value =
        serde_json::from_slice(&fs::read(&fixture.config).expect("composition")).expect("JSON");
    config["releaseBinding"]["runtimeProvenance"] = json!("wrong-provenance");
    fs::write(&fixture.config, serde_json::to_vec(&config).expect("JSON")).expect("composition");

    let (mut child, mut stdin, mut stdout) = start_stdio(&fixture.config);
    let initialized = request(
        &mut stdin,
        &mut stdout,
        json!({"jsonrpc":"2.0", "id":1, "method":"initialize", "params":{}}),
    );
    assert_eq!(
        initialized["error"]["message"],
        "legion setup repair --confirm"
    );
    assert!(initialized.get("result").is_none());

    let listed = request(
        &mut stdin,
        &mut stdout,
        json!({"jsonrpc":"2.0", "id":2, "method":"tools/list", "params":{}}),
    );
    assert_eq!(listed["error"]["message"], "legion setup repair --confirm");
    assert!(listed.get("result").is_none());

    drop(stdin);
    assert!(child.wait().expect("server exit").success());
}
