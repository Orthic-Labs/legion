use crate::commands::{self, CommandResult};
use clap::{error::ErrorKind, CommandFactory, Parser, Subcommand};
use serde::Deserialize;
use serde_json::{json, Value};
use std::{
    collections::BTreeSet,
    ffi::OsString,
    path::{Path, PathBuf},
    sync::Arc,
};
use tokio_util::sync::CancellationToken;
#[derive(Debug, Parser)]
#[command(
    name = "legion",
    version = env!("CARGO_PKG_VERSION"),
    about = "evidence-governed repository audit",
    disable_help_subcommand = true
)]
pub struct Cli {
    #[arg(long = "json")]
    _json: bool,
    #[command(subcommand)]
    command: Option<Command>,
}
#[derive(Debug, Subcommand)]
enum Command {
    /// Native Apple tools, documentation, diagnostics & App Store Connect.
    Apple(commands::apple::AppleArgs),
    /// Report the native M1 installed-release status.
    ///
    /// The composition comes from --config, else the installed release.
    Status(M1ConfigArgs),
    /// Inspect the resolved repository composition.
    Inspect(RootArgs),
    /// List the audit targets discovered for a repository.
    Targets(RootArgs),
    /// List the capability components available to a repository.
    Components(RootArgs),
    /// List the technology stacks detected for a repository.
    Stacks(RootArgs),
    /// List the policy controls in force for a repository.
    Controls(RootArgs),
    /// List the languages this Legion release can qualify.
    Languages(CommonArgs),
    /// Count, list, strip and verify code comments under the no-comments ratchet.
    Comments(commands::comments::CommentsArgs),
    /// List the audit providers this Legion release composes.
    Providers(CommonArgs),
    /// Render the workspace and package rule set.
    Rules(commands::rules::RulesArgs),
    /// Run an evidence-governed repository audit or a frozen reasoning run.
    Audit(Box<AuditCommandArgs>),
    /// Verify audit facts against a sealed provider plan.
    Verify(commands::verify::VerifyArgs),
    /// Explain an audit finding or coverage gap by id (not capabilities).
    ///
    /// Usage: legion explain <finding-or-gap-id> [--run <run-dir>]
    Explain(CommonArgs),
    /// Render a stored audit report in another format.
    Report(commands::report::ReportArgs),
    /// List repair classes (dry-run), or apply them with --apply.
    ///
    /// Usage: legion fix [--apply] [--class <id>] [--client <id>]. Each applier
    /// is existing machinery (`legion setup repair --confirm`); classes with no
    /// applier are listed as manual with the command to run. `legion fix --plan
    /// <sealed-remediation-plan>` validates a sealed plan (digest and shape);
    /// applying it is manual (Alchemist).
    Fix(CommonArgs),
    /// Provision the host key ring that signs and verifies Arcane evidence.
    ///
    /// Usage: legion keys init [--key-dir <dir>]
    ///
    /// Creates 32 bytes of OS-random key material in the key directory
    /// (--key-dir, else ARCANE_KEY_DIR, else $HOME/.codex/arcane-keys) with
    /// exclusive creation: an existing ring or key is never overwritten, and
    /// symlinked paths are refused. Unix: directory 0700, files 0600; other
    /// platforms refuse until owner-only ACLs are implemented. Loading refuses
    /// group/world-readable keys. Trust boundary: this protects evidence
    /// integrity against other users and processes on the host, not against
    /// the same user, who can read the key and fabricate evidence.
    Keys(CommonArgs),
    /// Route an evidence research request.
    Research(Box<commands::research::ResearchArgs>),
    /// Summarize imported quality measurements without certifying their claims.
    Quality(commands::engineering::QualityArgs),
    /// Install, check, or purge the installed Legion product.
    Setup(commands::setup::SetupArgs),
}
#[derive(Debug, clap::Args)]
struct AuditCommandArgs {
    #[command(subcommand)]
    command: Option<AuditSubcommand>,
    #[command(flatten)]
    legacy: commands::audit::AuditArgs,
}
#[derive(Debug, Subcommand)]
enum AuditSubcommand {
    /// Prepare an explicit linked continuation within original cumulative caps.
    Continue(commands::audit::ContinueAuditArgs),
    /// Report whether a frozen run is release-eligible: eligible, blocked-findings or incomplete.
    Gate(commands::audit_assurance::GateArgs),
    /// Run the frozen reasoning plan in an existing audit run directory.
    RunReasoning(commands::audit_runtime::RunReasoningArgs),
}
#[derive(Clone, Debug, clap::Args)]
struct M1ConfigArgs {
    /// Versioned explicit composition source for the native M1 API.
    #[arg(long)]
    config: Option<PathBuf>,
}
#[derive(Debug, clap::Args)]
pub(crate) struct CommonArgs {
    #[arg(long)]
    pub(crate) json: bool,
    #[arg(trailing_var_arg = true, allow_hyphen_values = true)]
    pub(crate) args: Vec<OsString>,
}
#[derive(Debug, clap::Args)]
pub(crate) struct RootArgs {
    #[arg(default_value = ".")]
    pub(crate) root: std::path::PathBuf,
    #[arg(long)]
    pub(crate) json: bool,
}
const M1_COMPOSITION_SCHEMA_VERSION: u32 = 1;
const M1_STATE_SCHEMA_VERSION: u32 = 1;
const M1_REPAIR: &str = "legion setup repair --confirm";
const M1_RIGHTKIT_AX_VERSION: &str = "0.2.1";
const M1_RIGHTKIT_AX_SOURCE_COMMIT: &str = "4c1a414269d8ffdb95b4b1e685440bd34784b41b";
const M1_INSTALLED_COMPOSITION: &str = "share/legion/composition.json";
/// Installed composition is explicit and versioned so the CLI never infers
/// release assets from a source checkout or developer environment.
#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
struct M1CompositionConfig {
    schema_version: u32,
    kind: String,
    release_manifest_path: PathBuf,
    release_binding: M1BindingConfig,
    catalog_root: PathBuf,
    catalog_index_path: PathBuf,
    policy_pack: rightkit_policy_rules::model::PolicyPack,
    providers: Vec<M1ProviderConfig>,
}

#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
struct M1ProviderConfig {
    id: String,
}

#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
struct M1BindingConfig {
    runtime_provenance: String,
    catalog_path: PathBuf,
    alias_catalog_path: Option<PathBuf>,
    mcp_tool_schema_path: PathBuf,
    declarative_assets_path: PathBuf,
    declarative_assets_kind: M1AssetsKind,
}

#[derive(Debug, Deserialize)]
#[serde(rename_all = "lowercase")]
enum M1AssetsKind {
    File,
    Directory,
}

impl M1CompositionConfig {
    fn provider_count(&self) -> Result<usize, commands::CommandError> {
        if self.providers.is_empty() {
            return Err(commands::CommandError::usage(
                "M1 composition must declare at least one provider",
            ));
        }
        let mut ids = BTreeSet::new();
        for provider in &self.providers {
            if provider.id.trim().is_empty() || !ids.insert(provider.id.as_str()) {
                return Err(commands::CommandError::usage(
                    "M1 composition provider ids must be non-empty and unique",
                ));
            }
        }
        Ok(self.providers.len())
    }

    fn into_inputs(
        self,
        config_path: &Path,
    ) -> Result<legion_application::M1ApplicationInputs, commands::CommandError> {
        if self.schema_version != M1_COMPOSITION_SCHEMA_VERSION {
            return Err(commands::CommandError::usage(format!(
                "unsupported M1 composition schema version {}",
                self.schema_version
            )));
        }
        self.provider_count()?;
        if self.kind != "legion-m1-composition" {
            return Err(commands::CommandError::usage(
                "M1 composition kind must be legion-m1-composition",
            ));
        }
        let base = config_path.parent().unwrap_or_else(|| Path::new("."));
        let resolve = |path: PathBuf| {
            if path.is_absolute() {
                path
            } else {
                base.join(path)
            }
        };
        let assets_path = resolve(self.release_binding.declarative_assets_path);
        let declarative_assets = match self.release_binding.declarative_assets_kind {
            M1AssetsKind::File => legion_runtime::DeclarativeAssets::File(assets_path),
            M1AssetsKind::Directory => legion_runtime::DeclarativeAssets::Directory(assets_path),
        };
        Ok(legion_application::M1ApplicationInputs {
            release_manifest_path: resolve(self.release_manifest_path),
            release_binding_inputs: legion_runtime::ReleaseBindingInputs {
                release_version: env!("CARGO_PKG_VERSION").into(),
                runtime_path: std::env::current_exe().map_err(commands::io_error)?,
                runtime_platform: std::env::consts::OS.into(),
                runtime_architecture:
                    legion_runtime::release_binding::current_runtime_architecture().into(),
                runtime_provenance: self.release_binding.runtime_provenance,
                catalog_path: resolve(self.release_binding.catalog_path),
                mcp_tool_schema_path: resolve(self.release_binding.mcp_tool_schema_path),
                declarative_assets,
                state_schema_version: M1_STATE_SCHEMA_VERSION,
                rightkit_ax: legion_runtime::RightkitAxIdentity {
                    version: M1_RIGHTKIT_AX_VERSION.into(),
                    source_commit: M1_RIGHTKIT_AX_SOURCE_COMMIT.into(),
                },
            },
            catalog_root: resolve(self.catalog_root),
            catalog_index_path: self.catalog_index_path,
            alias_catalog_path: self.release_binding.alias_catalog_path.map(resolve),
            policy_pack: self.policy_pack,
            development: None,
        })
    }
}

fn load_m1_application(
    args: &M1ConfigArgs,
) -> Result<Arc<legion_application::M1Application>, commands::CommandError> {
    let (config_path, origin) = if let Some(config) = args.config.clone() {
        let executable = std::env::current_exe().map_err(commands::io_error)?;
        (
            config,
            legion_runtime::release_binding::RuntimeOriginEvidence::development(executable),
        )
    } else {
        let installed =
            legion_runtime::release_binding::load_installed_release().map_err(|error| {
                commands::CommandError::incomplete(format!(
                    "installed release binding unavailable: {error}; run {M1_REPAIR}"
                ))
            })?;
        let config_path = installed
            .manifest_path
            .parent()
            .map(|directory| directory.join("composition.json"))
            .ok_or_else(|| {
                commands::CommandError::incomplete(
                    "installed composition has no release manifest parent",
                )
            })?;
        (config_path, installed.origin_evidence())
    };
    if matches!(
        &origin.origin,
        legion_runtime::release_binding::RuntimeOrigin::Installed
    ) {
        legion_runtime::release_binding::verify_stable_current_path(
            &origin,
            &config_path,
            "stable current composition",
        )
        .map_err(|error| {
            commands::CommandError::incomplete(format!(
                "installed composition binding unavailable: {error}; run {M1_REPAIR}"
            ))
        })?;
    }
    let bytes = std::fs::read(&config_path).map_err(commands::io_error)?;
    let config: M1CompositionConfig = serde_json::from_slice(&bytes)
        .map_err(|error| commands::CommandError::usage(error.to_string()))?;
    let inputs = config.into_inputs(&config_path)?;
    legion_application::M1Application::from_inputs_with_origin(inputs, origin)
        .map(Arc::new)
        .map_err(|error| commands::CommandError::incomplete(error.to_string()))
}

pub(crate) fn installed_m1_composition() -> Result<PathBuf, commands::CommandError> {
    let installed = legion_runtime::release_binding::load_installed_release().map_err(|error| {
        commands::CommandError::incomplete(format!(
            "installed release binding unavailable: {error}; run {M1_REPAIR}"
        ))
    })?;
    let composition = installed
        .manifest_path
        .parent()
        .map(|directory| directory.join("composition.json"))
        .ok_or_else(|| {
            commands::CommandError::incomplete(
                "installed composition has no release manifest parent",
            )
        })?;
    if composition.is_file() {
        Ok(composition)
    } else {
        Err(commands::CommandError::incomplete(format!(
            "installed M1 composition {M1_INSTALLED_COMPOSITION} was not found; run {M1_REPAIR}"
        )))
    }
}

/// The product-level gaps M1 does not close. One owner, because the CLI and the
/// MCP tool must not be able to disagree about them.
const M1_UNVERIFIED_CHECKS: [&str; 3] = [
    "Codex hook enforcement qualification has not been observed",
    "native CLI projection qualification has not been observed",
    "installed product qualification has not been observed",
];

fn m1_status_value(status: &legion_application::M1Status) -> Result<Value, serde_json::Error> {
    let mut value = serde_json::to_value(status)?;
    if let Value::Object(object) = &mut value {
        object.insert("scope".into(), json!("m1-vertical-slice"));
        // This says the M1 vertical slice is complete, which is true, and says
        // nothing about the product. Nested under "native" that was clear, but
        // the MCP tool returns this value at the top level, where a bare
        // "status": "complete" reads as product status while the CLI answers
        // "incomplete" with three named gaps. Name the scope it belongs to.
        object.insert("sliceStatus".into(), json!("complete"));
        object.remove("status");
    }
    Ok(value)
}

async fn native_m1_status(args: M1ConfigArgs) -> CommandResult {
    match load_m1_application(&args) {
        Ok(application) => {
            let native = application
                .status()
                .map_err(|error| commands::CommandError::incomplete(error.to_string()))?;
            let native_value = m1_status_value(&native)
                .map_err(|error| commands::CommandError::internal(error.to_string()))?;
            // installRoot is product root; executable preserves stable current.
            Ok(json!({
                "schemaVersion": 1,
                "kind": "legion-m1-status",
                "status": "unknown",
                "fidelity": "unknown",
                "scope": "legion-product",
                "origin": native.origin.clone(),
                "executable": native.executable.clone(),
                "installRoot": native.install_root.clone(),
                "generation": native.generation.clone(),
                "unverifiedChecks": M1_UNVERIFIED_CHECKS,
                "native": native_value,
            }))
        }
        Err(error) => {
            let evidence =
                legion_runtime::release_binding::detect_runtime_origin().unwrap_or_else(|_| {
                    legion_runtime::release_binding::RuntimeOriginEvidence::development(
                        PathBuf::from("<current_exe>"),
                    )
                });
            // installRoot is product root; executable preserves stable current.
            Ok(json!({
                "schemaVersion": 1,
                "kind": "legion-m1-status",
                "status": "failed",
                "fidelity": "unknown",
                "scope": "legion-product",
                "origin": evidence.origin,
                "executable": evidence.executable,
                "installRoot": evidence.install_root,
                "generation": evidence.generation,
                "gaps": [error.message],
            }))
        }
    }
}

pub async fn run_with_cancellation<I>(args: I, cancellation: CancellationToken) -> i32
where
    I: IntoIterator<Item = OsString>,
{
    let args: Vec<OsString> = args.into_iter().collect();
    let is_help_flag = |value: &OsString| matches!(value.to_str(), Some("--help" | "-h"));
    // With no command supplied, print the native root help (clap-generated from
    // the command enum, so it can never drift from the real command set) on
    // stdout and exit 4, keeping the established "usage on stdout" channel.
    if args.is_empty() || args == [OsString::from("--json")] {
        print!("{}", Cli::command().render_help());
        return 4;
    }
    if args.len() == 1 && matches!(args[0].to_str(), Some("--version" | "-V")) {
        println!("{}", env!("CARGO_PKG_VERSION"));
        return 0;
    }
    if args.len() == 1
        && !is_help_flag(&args[0])
        && args[0].to_str().is_some_and(|value| value.starts_with('-'))
    {
        eprintln!(
            "Unknown option '{}'. Run `legion --help` for the list of commands.",
            args[0].to_string_lossy(),
        );
        return 4;
    }
    match Cli::try_parse_from(std::iter::once(OsString::from("legion")).chain(args.clone())) {
        Ok(cli) => {
            let result = tokio::select! {
                _ = cancellation.cancelled() => Err(commands::CommandError::cancelled()),
                result = dispatch(cli, cancellation.clone()) => result,
            };
            finish(result)
        }
        Err(error)
            if matches!(
                error.kind(),
                ErrorKind::DisplayHelp | ErrorKind::DisplayVersion
            ) =>
        {
            // clap has already selected the requested command's help. Rendering
            // the root here loses subcommand options and even replaces version
            // output with help.
            if error.kind() == ErrorKind::DisplayVersion {
                println!("{}", env!("CARGO_PKG_VERSION"));
            } else {
                print!("{error}");
            }
            0
        }
        Err(error) => {
            let root_command = args
                .iter()
                .find(|arg| !arg.to_string_lossy().starts_with('-'))
                .filter(|name| {
                    !Cli::command()
                        .get_subcommands()
                        .any(|command| name.to_str() == Some(command.get_name()))
                });
            match root_command {
                Some(name) if error.kind() == ErrorKind::InvalidSubcommand => {
                    eprintln!("unknown command: {}", name.to_string_lossy());
                }
                _ => eprintln!("{error}"),
            }
            4
        }
    }
}

async fn dispatch(cli: Cli, cancellation: CancellationToken) -> commands::CommandResult {
    let Some(command) = cli.command else {
        return Err(commands::CommandError::usage(
            Cli::command().render_help().to_string(),
        ));
    };
    if cancellation.is_cancelled() {
        return Err(commands::CommandError::cancelled());
    }
    let result: CommandResult = match command {
        Command::Apple(args) => commands::apple::run(args, cancellation.clone()).await,
        Command::Status(args) => native_m1_status(args).await,
        Command::Audit(args) => match args.command {
            Some(AuditSubcommand::Continue(args)) => commands::audit::continue_command(args),
            Some(AuditSubcommand::Gate(args)) => commands::audit_assurance::gate(args),
            Some(AuditSubcommand::RunReasoning(args)) => commands::audit_runtime::run(args).await,
            None => commands::audit::run(args.legacy, cancellation.clone()).await,
        },
        Command::Research(args) => commands::research::run(*args, cancellation.clone()),
        Command::Quality(args) => commands::engineering::quality(args),
        Command::Setup(args) => commands::setup::run(args, cancellation.clone()).await,
        Command::Providers(args) => commands::providers::run(args),
        Command::Languages(args) => commands::languages::run(args),
        Command::Comments(args) => commands::comments::run(args),
        Command::Inspect(args) => commands::topology::run_inspect(args),
        Command::Targets(args) => commands::topology::run_targets(args),
        Command::Components(args) => commands::topology::run_components(args),
        Command::Stacks(args) => commands::topology::run_stacks(args),
        Command::Controls(args) => commands::topology::run_controls(args),
        Command::Verify(args) => commands::verify::run(args, cancellation.clone()).await,
        Command::Explain(args) => commands::explain::run(args),
        Command::Report(args) => commands::report::run(args, cancellation.clone()).await,
        Command::Fix(args) => commands::fix::run(args, cancellation.clone()).await,
        Command::Keys(args) => commands::keys::run(args),
        Command::Rules(args) => commands::rules::run(args),
    };
    result
}
fn finish(result: CommandResult) -> i32 {
    match result {
        Ok(mut value) => {
            if let Some(code) = value.get("__json_exit_code").and_then(Value::as_i64) {
                if let Some(object) = value.as_object_mut() {
                    object.shift_remove("__json_exit_code");
                }
                println!(
                    "{}",
                    serde_json::to_string_pretty(&value).unwrap_or_else(|_| "{}".into())
                );
                return code as i32;
            }
            if let Some(code) = value.get("__exit_code").and_then(Value::as_i64) {
                return code as i32;
            }
            if let Some(raw) = value.get("__raw").and_then(Value::as_str) {
                print!("{raw}");
                return 0;
            }
            if value.get("__silent").and_then(Value::as_bool) == Some(true) {
                return 0;
            }
            if value.get("json").and_then(Value::as_bool) == Some(false) {
                if let Some(lines) = value.get("text").and_then(Value::as_array) {
                    for line in lines.iter().filter_map(Value::as_str) {
                        println!("{line}");
                    }
                    return 0;
                }
            }
            let compact = value.get("__compact").and_then(Value::as_bool) == Some(true);
            if compact {
                if let Some(object) = value.as_object_mut() {
                    object.shift_remove("__compact");
                }
            }
            let rendered = if compact {
                serde_json::to_string(&value)
            } else {
                serde_json::to_string_pretty(&value)
            };
            println!("{}", rendered.unwrap_or_else(|_| "{}".into()));
            if let Some(code) = commands::engineering::diagnostic_exit_code(&value) {
                return code;
            }
            if value
                .get("integrity")
                .and_then(Value::as_object)
                .and_then(|integrity| integrity.get("valid"))
                .and_then(Value::as_bool)
                == Some(false)
            {
                return 5;
            }
            if value.get("valid").and_then(Value::as_bool) == Some(false)
                || value.get("decision").and_then(Value::as_str) == Some("deny")
            {
                return 1;
            }
            if value.get("kind").and_then(Value::as_str) == Some("legion-explain")
                && value.get("found").and_then(Value::as_bool) == Some(false)
            {
                return 4;
            }
            if value.get("status").and_then(Value::as_str) == Some("fail")
                && value.get("findings").and_then(Value::as_array).is_some()
                && value.get("count").and_then(Value::as_u64).is_some()
            {
                return 5;
            }
            if value.get("allowed").and_then(Value::as_bool) == Some(false)
                && value.get("kind").is_none()
                && (value.get("code").is_some() || value.get("detail").is_some())
            {
                return 2;
            }
            if value.get("complete").and_then(Value::as_bool) == Some(false) {
                return 2;
            }
            if value.get("artifact").is_some()
                && value.get("selectionTrace").is_some()
                && value.get("complete").is_none()
            {
                return 2;
            }
            if value.get("artifact").is_some()
                && value.pointer("/artifact/kind").and_then(Value::as_str)
                    == Some("legion-control-baseline")
                && value.get("selectionTrace").is_none()
            {
                return 2;
            }
            if value.get("outcome").is_some()
                && value.get("consumable").and_then(Value::as_bool) != Some(true)
            {
                return 2;
            }
            match value
                .get("auditStatus")
                .or_else(|| value.get("status"))
                .and_then(Value::as_str)
            {
                Some("incomplete")
                | Some("unproven")
                | Some("partial")
                | Some("failed")
                | Some("cancelled")
                | Some("unavailable")
                | Some("unknown")
                | Some("not-found")
                | Some("not-implemented") => 2,
                Some("fail") | Some("denied") => 1,
                _ => 0,
            }
        }
        Err(error) => {
            eprintln!("{}", error.message);
            error.code
        }
    }
}
