pub mod accessibility;
pub mod candidate_suites;
pub mod common;
pub mod framework;
pub mod governance;
pub mod governance_ownership;
pub mod ownership_sdk;
pub mod visual;
pub(crate) mod visual_png;

pub use accessibility as accessibility_internal_suite;
pub use common::ProviderExecutorAdapter;
pub use framework as framework_major_suite;
pub use governance as governance_policy;

pub mod visual_core {
    pub use super::visual::{audit_visual_artifacts, build_coverage_matrix, execute};
}
