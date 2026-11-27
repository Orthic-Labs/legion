use std::{future::Future, pin::Pin, sync::Arc};

use legion_runtime::RuntimeError;
use serde_json::{json, Value};

use crate::error::McpError;

pub const PROTOCOL_VERSION: &str = "2024-11-05";
const MAX_OUTPUT_BYTES: usize = 1_000_000;
pub type NativeFuture<'a> = Pin<Box<dyn Future<Output = Result<Value, RuntimeError>> + Send + 'a>>;

/// The MCP adapter delegates semantics to this canonical API. It does not own policy,
/// provider selection, filesystem inspection, or report generation.
pub trait NativeApi: Send + Sync {
    /// The exact tool contract exposed by this API instance for its whole MCP
    /// session. The transport validates calls against this same snapshot.
    fn tool_definitions(&self) -> Vec<Value>;

    /// API-specific validation that cannot be represented by the MCP input
    /// schema. The default accepts every call.
    fn validate_tool_scope(&self, _operation: &str, _arguments: &Value) -> Result<(), McpError> {
        Ok(())
    }

    fn invoke(&self, operation: &str, arguments: &Value) -> Result<Value, RuntimeError>;

    fn invoke_async<'a>(&'a self, operation: &'a str, arguments: &'a Value) -> NativeFuture<'a> {
        Box::pin(async move { self.invoke(operation, arguments) })
    }
}

#[derive(Clone)]
pub struct ToolService<A> {
    api: Arc<A>,
    definitions: Vec<Value>,
}

impl<A: NativeApi> ToolService<A> {
    pub fn new(api: Arc<A>) -> Self {
        let definitions = api.tool_definitions();
        Self { api, definitions }
    }

    pub fn definitions(&self) -> &[Value] {
        &self.definitions
    }

    pub async fn call(&self, name: &str, arguments: &Value) -> Value {
        match dispatch(self.api.as_ref(), &self.definitions, name, arguments).await {
            Ok(value) => json!({
                "content": [{"type": "text", "text": value.to_string()}],
                "structuredContent": success_envelope(value),
                "isError": false
            }),
            Err(error) => json!({
                "content": [{"type": "text", "text": error.tool_message()}],
                "structuredContent": failure_envelope(&error),
                "isError": true,
            }),
        }
    }
}

fn success_envelope(data: Value) -> Value {
    json!({"status":"ok","data":data,"error":null,"truncated":false,"continuationCursor":null})
}

fn failure_envelope(error: &McpError) -> Value {
    json!({"status":"error","data":null,"error":error.data(),"truncated":false,"continuationCursor":null})
}

fn schema(definitions: &[Value], name: &str) -> Option<Value> {
    definitions
        .iter()
        .find(|tool| tool.get("name").and_then(Value::as_str) == Some(name))
        .and_then(|tool| tool.get("inputSchema").cloned())
}

async fn dispatch<A: NativeApi>(
    api: &A,
    definitions: &[Value],
    name: &str,
    arguments: &Value,
) -> Result<Value, McpError> {
    let Some(input_schema) = schema(definitions, name) else {
        return Err(McpError::ToolNotFound);
    };
    validate_arguments(&input_schema, arguments)?;
    api.validate_tool_scope(name, arguments)?;
    let result = api
        .invoke_async(name, arguments)
        .await
        .map_err(McpError::from)?;
    let result = if matches!(name, "m1_status" | "legion_m1_status") {
        observed_m1_status(name, result)
    } else {
        result
    };
    if serde_json::to_vec(&result)
        .map_err(|_| McpError::Backend)?
        .len()
        > MAX_OUTPUT_BYTES
    {
        return Err(McpError::OutputLimit);
    }
    Ok(result)
}

/// A status string alone is not an observable lifecycle state. Older M1
/// adapters returned `status: complete` without exposing any typed health or
/// availability evidence, so do not repeat that claim at the MCP boundary.
/// Adapters that can observe status must include the typed `availability` field;
/// otherwise the honest result is explicitly unknown/unavailable.
fn observed_m1_status(operation: &str, mut value: Value) -> Value {
    let typed = value
        .get("availability")
        .and_then(Value::as_str)
        .is_some_and(|availability| matches!(availability, "available" | "unavailable"));
    if typed {
        // `complete` describes an operation having returned, not the runtime's
        // health. Preserve the observed availability but remove that false
        // lifecycle claim when an older adapter supplied it.
        if value.get("status").and_then(Value::as_str) == Some("complete") {
            if let Value::Object(object) = &mut value {
                object.insert("status".into(), json!("unknown"));
            }
        }
        return value;
    }
    json!({
        "operation": operation,
        "status": "unknown",
        "availability": "unavailable",
        "reason": "MCP has no typed observation of M1 runtime status"
    })
}

fn validate_arguments(schema: &Value, arguments: &Value) -> Result<(), McpError> {
    let Some(args) = arguments.as_object() else {
        return Err(McpError::InvalidParams);
    };
    let properties = schema
        .get("properties")
        .and_then(Value::as_object)
        .ok_or(McpError::InvalidParams)?;
    if args.keys().any(|key| !properties.contains_key(key)) {
        return Err(McpError::InvalidParams);
    }
    for required in schema
        .get("required")
        .and_then(Value::as_array)
        .into_iter()
        .flatten()
        .filter_map(Value::as_str)
    {
        if !args.contains_key(required) {
            return Err(McpError::InvalidParams);
        }
    }
    for (key, rule) in properties {
        let Some(value) = args.get(key) else {
            continue;
        };
        if rule.get("type").and_then(Value::as_str) == Some("string") {
            let Some(text) = value.as_str() else {
                return Err(McpError::InvalidParams);
            };
            if rule
                .get("minLength")
                .and_then(Value::as_u64)
                .is_some_and(|min| text.chars().count() < min as usize)
            {
                return Err(McpError::InvalidParams);
            }
            if let Some(options) = rule.get("enum").and_then(Value::as_array) {
                if !options.iter().any(|option| option.as_str() == Some(text)) {
                    return Err(McpError::InvalidParams);
                }
            }
        }
    }
    Ok(())
}
