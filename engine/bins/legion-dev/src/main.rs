mod audit_bench;
mod audit_capsule;
mod audit_security_controls;
mod checks;
mod ci_qualification_child;
mod generators;
mod native_cli_gate;
mod native_lint_qualification;
mod repo;
mod shared;

use clap::{Parser, Subcommand};
use std::process::ExitCode;

/// `legion-dev` — repository-contract checks and generators for Legion.
///
/// Each check exits 0 on pass and non-zero on fail.
#[derive(Parser)]
#[command(name = "legion-dev")]
struct Cli {
    #[command(subcommand)]
    command: Command,
}

#[derive(Subcommand)]
enum Command {
    /// CI only: verify pinned Oxlint/Biome assets and write the native-lint enrollment.
    NativeLintQualification {
        #[arg(long)]
        repository_root: std::path::PathBuf,
        #[arg(long)]
        output_root: Option<std::path::PathBuf>,
        /// Print `tool<TAB>url` of the pinned host assets and exit (download is the caller's curl).
        #[arg(long)]
        list_assets: bool,
        /// `tool=path` of a pre-downloaded pinned asset (oxlint and biome, once each).
        #[arg(long = "asset")]
        assets: Vec<String>,
    },
    /// Managed CI only: bound one native qualification leaf & its owned tree.
    CiQualificationChild {
        #[arg(long)]
        sequence: u64,
        #[arg(last = true, required = true)]
        command: Vec<std::ffi::OsString>,
    },
    /// Fail when a tracked file contains a developer-local path or username that is not allowlisted.
    CheckPortability {
        #[arg(long)]
        json: bool,
    },
    /// Check that every version-bearing file matches `release/version.json`; `--stable` rejects development versions.
    CheckVersionParity {
        #[arg(long)]
        json: bool,
        #[arg(long)]
        stable: bool,
    },
    /// Check that `package.json#files` and `MANIFEST.package.json#allowlistedTopLevel` are identical and every entry exists.
    CheckPublicationSurface,
    /// Dead-reference gate: skill markdown links, `legion script` names,
    /// deleted-script mentions, and `hostRequirements` ids.
    CheckSkillReferences,
    /// Structural gate for `skills/**/evals/*.json`; model-graded cases are
    /// reported as `requires-model`, never as passed.
    CheckSkillEvals,
    /// Compare optional source-bound six-dimension observations with expectations.
    /// This command never invokes a model; absent observations remain `requires-model`.
    RunSkillEvals {
        #[arg(long = "bundle")]
        bundles: Vec<String>,
        #[arg(
            long,
            value_name = "JSON",
            help = "Read source-bound legion-skill-routing-observations/v1 input; does not invoke a model"
        )]
        observations: Option<std::path::PathBuf>,
        #[arg(long)]
        json: bool,
    },
    /// Prepare one host-native spec-consistency review packet from a skill-eval case.
    PrepareSkillEval {
        #[arg(long)]
        input: std::path::PathBuf,
        #[arg(long = "case")]
        case_id: String,
        #[arg(long)]
        output: std::path::PathBuf,
    },
    /// Ingest indexed pass/fail/unverified judgments for a prepared skill-eval packet.
    IngestSkillEval {
        #[arg(long)]
        packet: std::path::PathBuf,
        #[arg(long)]
        results: std::path::PathBuf,
        #[arg(long)]
        json: bool,
    },
    /// Every path deleted under skills/, scripts/, hooks/, doctrine/,
    /// docs/agent-rules*, or engine/bins/*/src/commands/ since the baseline
    /// commit needs a row in `docs/provenance/retirements.md`.
    CheckRetirements,
    /// Check that `agents/<role>.md` matches `src/roster/<role>.md` and that `doctrine/<role>.md` declares no description.
    CheckAuthorityParity,
    /// Grade recorded role decisions against independently labelled replay cases.
    EvaluateAuthorityReplay {
        #[arg(
            long,
            default_value = "src/evals/architecture/authority-adoption.jsonl"
        )]
        cases: std::path::PathBuf,
        #[arg(long)]
        observations: std::path::PathBuf,
    },
    /// Rebuild `qualification/generated-catalogs.json`; `--check` fails on drift.
    GenerateCatalogs {
        #[arg(long)]
        check: bool,
    },
    /// Scan tracked files for retired role names and verify canonical naming invariants.
    CheckCanonicalNames {
        #[arg(long)]
        json: bool,
    },
    /// Reject lint waivers under `engine/`: `allow`/`expect` attributes (also under `cfg_attr`), `[lints]` levels set to `allow`, and rustflags that disable lints.
    CheckWaivers {
        #[arg(long)]
        json: bool,
    },
    /// Check that `.agent/config.json` is a regular JSON file declaring every required `ignoredPrefixes` entry.
    CheckBlueprintConfig {
        #[arg(long)]
        json: bool,
    },
    /// Check that public channels have an explicit grant bound to the current shipped surface.
    CheckPublicationPolicy {
        #[arg(long)]
        channel: Option<String>,
    },
    /// Cross-validate distribution, publication, channel, package, and release config against the frozen invariants.
    CheckDistributionContract,
    /// Validate `release/obligations.json`: each obligation names a real evidence producer or an explicit gap.
    CheckReleaseObligations,
    /// Generate the committed JSON schemas from the code-owned contract enums; `--check` fails on drift.
    GenerateSchemas {
        #[arg(long)]
        check: bool,
    },
    /// Generate the package manifest from the provider registry; `--check` fails on drift.
    GenerateManifest {
        #[arg(long)]
        check: bool,
        #[arg(long)]
        registry: Option<std::path::PathBuf>,
        #[arg(long)]
        out: Option<std::path::PathBuf>,
    },
    /// Normalize raw provider output against a plan-contract fragment.
    NormalizeProviderResult {
        /// Path to a JSON plan-contract fragment (`{id, denominator, benchmark}`).
        #[arg(long)]
        contract: Option<std::path::PathBuf>,
        /// Path to the raw provider output JSON to normalize.
        #[arg(long)]
        raw: Option<std::path::PathBuf>,
        /// Run the built-in self-test instead of normalizing files.
        #[arg(long)]
        self_test: bool,
    },
    /// Freeze the Node/Rust CLI command and nested-route inventory.
    NativeCliInventory,
    /// Fail on retained Node Legion CLI entrypoints and product tests that invoke them.
    /// `--phase` accepts exactly `enforce` (fails on any issue) or `record` (reports only); any other value is a usage error.
    CheckNativeCliSurface {
        #[arg(long, default_value = "record")]
        phase: String,
    },
    /// Generate host projections from roster and skill sources; `--check` fails on drift.
    GenerateHostProjection {
        #[arg(long)]
        check: bool,
    },
    /// Export the skills listed in `src/registry/skill-export.json` for a host as plain skill
    /// folders plus a plugin folder; fails on any private link, slash command, budget key or
    /// program call without a declared alternative.
    ExportSkills {
        #[arg(long)]
        host: String,
        /// Output directory (default: the host's `defaultOut`).
        #[arg(long)]
        out: Option<std::path::PathBuf>,
        /// Export only this skill id; repeatable.
        #[arg(long = "skill")]
        skills: Vec<String>,
        /// Also export skills not yet marked ready.
        #[arg(long)]
        include_pending: bool,
    },
    /// Fail when a committed skill export was edited, is stale, or no longer matches `skills/`.
    CheckExport {
        #[arg(long, default_value = "grok-bot")]
        host: String,
        #[arg(long)]
        out: Option<std::path::PathBuf>,
        #[arg(long = "skill")]
        skills: Vec<String>,
        #[arg(long)]
        include_pending: bool,
    },
    /// Generate the skill catalog; `--check` fails on drift.
    GenerateSkillCatalog {
        #[arg(long)]
        check: bool,
    },
    /// Generate the Codex skill sidecar files; `--check` fails on drift.
    GenerateCodexSkillSidecars {
        #[arg(long)]
        check: bool,
    },
    /// Refresh the `skills/manifests` digests for the named bundles.
    RefreshLocalSkillManifests {
        #[arg(long)]
        check: bool,
        #[arg(value_name = "BUNDLE")]
        bundles: Vec<String>,
    },
    /// Verify the plugin tree matches its packaged sources; `--structural-only` skips installed-binary checks.
    VerifyPluginParity {
        #[arg(long)]
        check: bool,
        #[arg(long)]
        structural_only: bool,
    },
    /// Convert a Legion report JSON into SARIF; `--report` and `--out` are both required.
    ReportToSarif {
        #[arg(long)]
        report: std::path::PathBuf,
        #[arg(long)]
        out: std::path::PathBuf,
    },
    /// Verify the live plugin surface, then print the steps to load it for development.
    PluginDev,
    /// Verify each bundle's dependency declaration and resource closure.
    CheckDependencyClosure {
        /// Assembled portable plugin tree; also require `skills/_shared/*` dependencies there.
        #[arg(long)]
        plugin_root: Option<std::path::PathBuf>,
    },
    /// Verify static relative ESM imports resolve inside the packed npm tarball.
    CheckPackedImportClosure,
    /// Check installed native CLI parity. Windows-only
    /// (qualifies the installer-owned stable `legion.exe`); fails immediately
    /// off Windows.
    NativeCliParityInstalled,
    /// Capture native CLI characterization from the Rust build. `--diagnostic` never fails on
    /// fixture mismatches (setup and capture errors still fail) and its output does not qualify.
    NativeCliCaptureRust {
        #[arg(long)]
        diagnostic: bool,
    },
    /// Observe completed security pipeline controls without executing models or issuing qualification.
    AuditSecurityControls {
        #[arg(long)]
        corpus: std::path::PathBuf,
        #[arg(long)]
        runs_root: std::path::PathBuf,
    },
    /// Score an installed `legion audit` against the planted-case fixtures in `evals/audit-bench/`.
    /// Deterministic audit baseline; optionally run the installed host's controlled reviewer.
    /// `--repeats N` repeats the run (1..=10); `--aa` adds identical twin arms for an A/A band.
    AuditBench {
        /// Installed `legion` binary to measure.
        #[arg(long)]
        legion: std::path::PathBuf,
        /// Fixture name (`<name>.bundle`); repeatable. Default: every bundle.
        #[arg(long = "fixture")]
        fixtures: Vec<String>,
        /// Exact semantic capsule id; repeatable. Requires explicit model pins & capsule budgets.
        #[arg(long = "capsule")]
        capsules: Vec<String>,
        /// Separate opt-in allowance for semantic capsule model calls.
        #[arg(long = "capsule-token-budget")]
        capsule_token_budget: Option<u64>,
        #[arg(long = "capsule-case-token-budget")]
        capsule_case_token_budget: Option<u64>,
        /// Case id to run; repeatable. Selected cases alone form scoring denominators.
        #[arg(long = "case")]
        cases: Vec<String>,
        #[arg(long = "repeats", alias = "repeat", default_value_t = 1)]
        repeat: u32,
        /// Aggregate model-token allowance shared by all cases, repeats and A/A arms.
        #[arg(long = "token-budget", default_value_t = audit_bench::DEFAULT_TOKEN_BUDGET)]
        token_budget: u64,
        /// Maximum token reservation for one case; bounded by aggregate remaining.
        #[arg(long = "case-token-budget", default_value_t = audit_bench::DEFAULT_CASE_TOKEN_BUDGET)]
        case_token_budget: u64,
        /// Native Claude executable forwarded to `audit run-reasoning`.
        #[arg(long)]
        claude: Option<std::path::PathBuf>,
        /// Model id forwarded to `audit run-reasoning`.
        #[arg(long)]
        model: Option<String>,
        /// Run an identical second arm and report the A/A band.
        #[arg(long)]
        aa: bool,
        /// Run bounded `legion audit run-reasoning` after each deterministic audit.
        #[arg(long = "with-lenses")]
        with_lenses: bool,
        /// Scratch directory for clones and audit output (default: `.cache/audit-bench`).
        #[arg(long = "work-dir")]
        work_dir: Option<std::path::PathBuf>,
        /// Keep the scratch clones and per-case audit output.
        #[arg(long)]
        keep: bool,
        #[arg(long)]
        json: bool,
    },
}

fn main() -> ExitCode {
    legion_identity::declare();
    // `pnpm <script> -- --flag` forwards a literal `--` separator; drop it so clap sees the flags.
    let mut argv: Vec<std::ffi::OsString> = std::env::args_os().collect();
    if argv.len() > 2 && argv[2] == "--" {
        argv.remove(2);
    }
    let cli = Cli::parse_from(argv);
    let root = match repo::find_root() {
        Ok(root) => root,
        Err(err) => {
            eprintln!("legion-dev: {err}");
            return ExitCode::FAILURE;
        }
    };

    let ok = match cli.command {
        Command::CiQualificationChild { sequence, command } => {
            // Preserve native shell status rather than boolean check status.
            return ExitCode::from(ci_qualification_child::run(sequence, &command));
        }
        Command::NativeLintQualification {
            repository_root,
            output_root,
            list_assets,
            assets,
        } => native_lint_qualification::run(
            &repository_root,
            output_root.as_deref(),
            list_assets,
            &assets,
        ),
        Command::CheckPortability { json } => checks::portability::run(&root, json),
        Command::CheckVersionParity { json, stable } => {
            checks::version_parity::run(&root, json, stable)
        }
        Command::CheckPublicationSurface => checks::publication_surface::run(&root),
        Command::CheckSkillReferences => checks::skill_references::run(&root),
        Command::CheckSkillEvals => checks::skill_evals::run(&root),
        Command::RunSkillEvals {
            bundles,
            observations,
            json,
        } => checks::run_skill_evals::run_with_observations(
            &root,
            &bundles,
            json,
            observations.as_deref(),
        ),
        Command::PrepareSkillEval {
            input,
            case_id,
            output,
        } => checks::skill_eval_judging::prepare(&root, &input, &case_id, &output),
        Command::IngestSkillEval {
            packet,
            results,
            json,
        } => checks::skill_eval_judging::ingest_files(&packet, &results, json),
        Command::CheckRetirements => checks::retirements::run(&root),
        Command::CheckAuthorityParity => checks::authority_parity::run(&root),
        Command::EvaluateAuthorityReplay {
            cases,
            observations,
        } => checks::authority_replay::run(&root, &cases, &observations),
        Command::GenerateCatalogs { check } => generators::catalogs::run(&root, check),
        Command::CheckCanonicalNames { json } => checks::canonical_names::run(&root, json),
        Command::CheckWaivers { json } => checks::waivers::run(&root, json),
        Command::CheckBlueprintConfig { json } => checks::blueprint_config::run(&root, json),
        Command::CheckPublicationPolicy { channel } => {
            checks::publication_policy::run(&root, channel.as_deref())
        }
        Command::CheckDistributionContract => checks::distribution_contract::run(&root),
        Command::CheckReleaseObligations => checks::release_obligations::run(&root),
        Command::GenerateSchemas { check } => generators::schemas::run(&root, check),
        Command::GenerateManifest {
            check,
            registry,
            out,
        } => generators::manifest::run(&root, check, registry.as_deref(), out.as_deref()),
        Command::NormalizeProviderResult {
            contract,
            raw,
            self_test,
        } => generators::provider_result_cli::run(contract.as_deref(), raw.as_deref(), self_test),
        Command::NativeCliInventory => generators::native_cli_inventory::run(&root),
        Command::CheckNativeCliSurface { phase } => checks::native_cli_surface::run(&root, &phase),
        Command::GenerateHostProjection { check } => generators::host_projection::run(&root, check),
        Command::ExportSkills {
            host,
            out,
            skills,
            include_pending,
        } => generators::skill_export::run_export(
            &root,
            &host,
            out.as_deref(),
            &skills,
            include_pending,
        ),
        Command::CheckExport {
            host,
            out,
            skills,
            include_pending,
        } => generators::skill_export::run_check(
            &root,
            &host,
            out.as_deref(),
            &skills,
            include_pending,
        ),
        Command::GenerateSkillCatalog { check } => generators::skill_catalog::run(&root, check),
        Command::GenerateCodexSkillSidecars { check } => {
            generators::codex_skill_sidecars::run(&root, check)
        }
        Command::RefreshLocalSkillManifests { check, bundles } => {
            generators::refresh_local_skill_manifests::run_with_args(&root, check, &bundles)
        }
        Command::VerifyPluginParity {
            check,
            structural_only,
        } => generators::verify_plugin_parity::run_opts(&root, check, structural_only),
        Command::ReportToSarif { report, out } => generators::report_to_sarif::run(&report, &out),
        Command::PluginDev => generators::plugin_dev::run(&root),
        Command::CheckDependencyClosure { plugin_root } => {
            checks::dependency_closure::run(&root, plugin_root.as_deref())
        }
        Command::CheckPackedImportClosure => checks::packed_import_closure::run(&root),
        Command::NativeCliParityInstalled => generators::native_cli_installed_parity::run(&root),
        Command::NativeCliCaptureRust { diagnostic } => {
            generators::native_cli_rust_characterization::run(&root, diagnostic)
        }
        Command::AuditSecurityControls { corpus, runs_root } => {
            match audit_security_controls::run(&corpus, &runs_root) {
                Ok(observations) => match serde_json::to_string_pretty(&observations) {
                    Ok(rendered) => {
                        println!("{rendered}");
                        observations["status"] == "observed-controls-unadjudicated"
                    }
                    Err(error) => {
                        eprintln!("audit-security-controls: {error}");
                        false
                    }
                },
                Err(error) => {
                    eprintln!("audit-security-controls: {error}");
                    false
                }
            }
        }
        Command::AuditBench {
            legion,
            fixtures,
            capsules,
            capsule_token_budget,
            capsule_case_token_budget,
            cases,
            repeat,
            token_budget,
            case_token_budget,
            claude,
            model,
            aa,
            with_lenses,
            work_dir,
            keep,
            json,
        } => audit_bench::run(
            &root,
            audit_bench::Options {
                legion,
                fixtures,
                capsules,
                capsule_token_budget,
                capsule_case_token_budget,
                cases,
                repeat,
                token_budget,
                case_token_budget,
                claude,
                model,
                aa,
                with_lenses,
                work_dir,
                keep,
                json,
            },
        ),
    };

    if ok {
        ExitCode::SUCCESS
    } else {
        ExitCode::FAILURE
    }
}
