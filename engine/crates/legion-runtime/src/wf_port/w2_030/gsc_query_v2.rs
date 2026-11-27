//! Faithful port of `skills/seo/scripts/gsc_query_v2.py`, packet r38.
//!
//! `normalize_result()` (the deterministic core the docstring calls out as "replayable so
//! recorded provider fixtures can verify semantics without credentials") and `--device`/
//! `--country` filter-building were already ported. This packet closes the remaining gap: the
//! live `query()`/`service()` Search Analytics API call ([`query_with`], generalized over
//! [`SearchAnalyticsTransport`] and backed for real by [`ReqwestSearchAnalyticsTransport`]) and
//! `main()`'s CLI dispatch ([`run`]).
//!
//! Bearer-token resolution ([`resolve_bearer_token`]) reuses `google_auth`'s already-ported OAuth
//! token-file/refresh machinery (`TOKEN_PATH_SUFFIX`, `OauthClient`, `TokenHttpClient`,
//! `refresh_oauth_token`). When no usable OAuth token exists and a service-account file is
//! configured, it falls back to the service account: `google_auth` signs the RS256 JWT-bearer
//! assertion and exchanges it for a token scoped to the one API the route calls
//! ([`bearer_with_service_account_fallback`]). No token is cached; each call that needs the
//! fallback performs one exchange.

use std::path::PathBuf;

use serde_json::{json, Value};

use super::google_auth;

const SEARCH_ANALYTICS_ENDPOINT: &str = "https://www.googleapis.com/webmasters/v3/sites";

/// Percent-encodes a single URL path segment with an empty "safe" set (every non-unreserved byte
/// is escaped, including `/` and `:`), matching how `googleapiclient`'s REST path-parameter
/// substitution encodes a GSC `siteUrl` (e.g. `sc-domain:example.com` or
/// `https://example.com/`) when it is spliced into a request path.
pub fn encode_path_segment(s: &str) -> String {
    let mut out = String::with_capacity(s.len());
    for b in s.bytes() {
        match b {
            b'A'..=b'Z' | b'a'..=b'z' | b'0'..=b'9' | b'-' | b'_' | b'.' | b'~' => {
                out.push(b as char)
            }
            _ => out.push_str(&format!("%{b:02X}")),
        }
    }
    out
}

fn oauth_token_path() -> Option<PathBuf> {
    std::env::var("HOME")
        .ok()
        .map(|home| std::path::Path::new(&home).join(google_auth::TOKEN_PATH_SUFFIX))
}

fn oauth_client_path_from_config() -> Option<String> {
    let home = std::env::var("HOME").ok()?;
    let config_path = std::path::Path::new(&home).join(google_auth::CONFIG_PATH_SUFFIX);
    let text = std::fs::read_to_string(config_path).ok()?;
    let cfg: Value = serde_json::from_str(&text).ok()?;
    cfg.get("oauth_client_path")
        .and_then(Value::as_str)
        .map(str::to_string)
}

/// Resolves the saved OAuth access token (the OAuth half of [`resolve_bearer_token`]), reusing
/// `google_auth`'s OAuth token-file/refresh machinery. Mirrors the OAuth-token branch of
/// `get_oauth_credentials()`: loads the saved token, and if it is within 60s of `expires_at`,
/// refreshes it via a real HTTP POST (persisting the refreshed token back to disk, same as
/// `_refresh_oauth_token()`'s `_save_oauth_token()` call).
pub fn resolve_oauth_bearer() -> Result<String, String> {
    let path = oauth_token_path().ok_or_else(|| "HOME not set".to_string())?;
    let token = google_auth::load_oauth_token_file(&path).ok_or_else(|| {
        "No OAuth token found. Run `google_auth --auth --creds /path/to/client_secret.json` first."
            .to_string()
    })?;

    let access_token = token
        .get("access_token")
        .and_then(Value::as_str)
        .filter(|s| !s.is_empty())
        .ok_or_else(|| "OAuth token file is missing access_token".to_string())?
        .to_string();
    let expires_at = token
        .get("expires_at")
        .and_then(Value::as_f64)
        .unwrap_or(0.0);
    let now = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map(|d| d.as_secs_f64())
        .unwrap_or(0.0);
    if now <= expires_at - 60.0 {
        return Ok(access_token);
    }

    let client_path = oauth_client_path_from_config().ok_or_else(|| {
        "OAuth token expired and no oauth_client_path configured to refresh it. Re-run --auth."
            .to_string()
    })?;
    let client = google_auth::load_oauth_client_file(std::path::Path::new(&client_path))?;
    let refreshed =
        google_auth::refresh_oauth_token(&google_auth::ReqwestTokenClient, &client, token)?
            .ok_or_else(|| "OAuth token refresh failed. Re-run --auth.".to_string())?;
    if let Some(p) = oauth_token_path() {
        if let Err(error) = google_auth::save_oauth_token_file(&p, &refreshed) {
            eprintln!(
                "could not persist the refreshed OAuth token to {}: {error}",
                p.display()
            );
        }
    }
    refreshed
        .get("access_token")
        .and_then(Value::as_str)
        .map(str::to_string)
        .ok_or_else(|| "token refresh response missing access_token".to_string())
}

/// Why a route has no bearer token. Display is the text the route prints: a missing credential
/// keeps the route's existing OAuth-only message, and a configured service account that fails is
/// typed `unavailable:` with its reason.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum BearerError {
    /// No usable OAuth token and no service account configured.
    NoCredential(String),
    /// A service account is configured but produced no token. `google_auth` redacts its exchange
    /// errors (the key and the assertion never appear), and its load errors name only the file.
    ServiceAccount(String),
}

impl std::fmt::Display for BearerError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        match self {
            BearerError::NoCredential(message) => f.write_str(message),
            BearerError::ServiceAccount(reason) => write!(f, "unavailable: {reason}"),
        }
    }
}

/// Resolves the bearer token for `service` (`gsc`, `indexing` or `ga4`): the saved OAuth token when
/// it is usable, otherwise a service-account token minted for that API's scope.
pub fn resolve_bearer_token(service: &str) -> Result<String, BearerError> {
    let oauth = resolve_oauth_bearer();
    let cfg = google_auth::load_config();
    bearer_with_service_account_fallback(
        service,
        oauth,
        cfg.service_account_path.as_deref(),
        &google_auth::ReqwestTokenClient,
        &|path: &str| google_auth::load_service_account_key(path),
        google_auth::now_unix_whole_secs(),
    )
}

/// The fallback decision, with its dependencies injected so tests need no files, network or clock.
/// A usable OAuth token wins and no service-account call is made. Without a configured service
/// account the OAuth failure is returned unchanged. With one configured, its key is loaded and
/// exchanged for an access token scoped to `service` alone.
pub fn bearer_with_service_account_fallback(
    service: &str,
    oauth: Result<String, String>,
    service_account_path: Option<&str>,
    http: &dyn google_auth::TokenHttpClient,
    load_key: &dyn Fn(&str) -> Result<google_auth::ServiceAccountKey, String>,
    now_unix: u64,
) -> Result<String, BearerError> {
    let oauth_reason = match oauth {
        Ok(token) => return Ok(token),
        Err(reason) => reason,
    };
    let path = match service_account_path {
        Some(path) if !path.is_empty() => path,
        _ => return Err(BearerError::NoCredential(oauth_reason)),
    };
    let api = google_auth::service_name(service);
    let Some(scopes) = google_auth::service_account_scopes(service) else {
        return Err(BearerError::ServiceAccount(format!(
            "no service-account scope is defined for {api}"
        )));
    };
    let key = match load_key(path) {
        Ok(key) => key,
        Err(reason) => {
            return Err(BearerError::ServiceAccount(format!(
                "service account for {api} is not usable: {reason}"
            )))
        }
    };
    match google_auth::exchange_assertion(http, &key, scopes, now_unix) {
        Ok(token) => Ok(token.access_token),
        Err(reason) => Err(BearerError::ServiceAccount(format!(
            "service account token exchange failed for {api}: {reason}"
        ))),
    }
}

/// Boundary a caller plugs a real Search Analytics HTTP transport behind, so
/// [`query_with`]/tests never need live credentials or network access.
pub trait SearchAnalyticsTransport {
    fn post_json(&self, url: &str, bearer: &str, body: &Value) -> Result<(u16, String), String>;
}

/// Real transport backed by `reqwest::blocking`, posting to
/// `.../sites/{siteUrl}/searchAnalytics/query`.
pub struct ReqwestSearchAnalyticsTransport;

impl SearchAnalyticsTransport for ReqwestSearchAnalyticsTransport {
    fn post_json(&self, url: &str, bearer: &str, body: &Value) -> Result<(u16, String), String> {
        let client = reqwest::blocking::Client::new();
        let resp = client
            .post(url)
            .bearer_auth(bearer)
            .json(body)
            .send()
            .map_err(|e| e.to_string())?;
        let status = resp.status().as_u16();
        let text = resp.text().map_err(|e| e.to_string())?;
        Ok((status, text))
    }
}

#[derive(Debug, Clone)]
pub struct NormalizeParams<'a> {
    pub site_url: &'a str,
    pub start_date: &'a str,
    pub end_date: &'a str,
    pub dimensions: &'a [String],
    pub search_type: &'a str,
    /// The single dimensionless aggregate row (or an empty object if the API returned none).
    pub aggregate_row: &'a Value,
    pub rows: &'a [Value],
    pub max_rows: i64,
    pub hit_cap: bool,
    pub data_state: &'a str,
}

fn num(v: &Value, key: &str) -> f64 {
    v.get(key).and_then(|x| x.as_f64()).unwrap_or(0.0)
}

fn round4(x: f64) -> f64 {
    (x * 10_000.0).round() / 10_000.0
}

fn round3(x: f64) -> f64 {
    (x * 1_000.0).round() / 1_000.0
}

/// Port of `normalize_result()`. Faithful to field names, rounding (`round(x, 4)` / `round(x,
/// 3)`), and the `query_click_coverage` / `query_impression_coverage` divide-by-zero -> `null`
/// behavior.
pub fn normalize_result(p: &NormalizeParams) -> Value {
    let mut processed: Vec<Value> = Vec::with_capacity(p.rows.len());
    for row in p.rows {
        let mut item = serde_json::Map::new();
        item.insert(
            "clicks".to_string(),
            row.get("clicks").cloned().unwrap_or(json!(0)),
        );
        item.insert(
            "impressions".to_string(),
            row.get("impressions").cloned().unwrap_or(json!(0)),
        );
        item.insert("ctr".to_string(), json!(round4(num(row, "ctr") * 100.0)));
        item.insert("position".to_string(), json!(round3(num(row, "position"))));
        let keys = row
            .get("keys")
            .and_then(|k| k.as_array())
            .cloned()
            .unwrap_or_default();
        for (i, dim) in p.dimensions.iter().enumerate() {
            item.insert(dim.clone(), keys.get(i).cloned().unwrap_or(Value::Null));
        }
        processed.push(Value::Object(item));
    }

    let dim_clicks: f64 = p.rows.iter().map(|r| num(r, "clicks")).sum();
    let dim_impressions: f64 = p.rows.iter().map(|r| num(r, "impressions")).sum();
    let agg_clicks = num(p.aggregate_row, "clicks");
    let agg_impressions = num(p.aggregate_row, "impressions");

    let query_click_coverage = if agg_clicks != 0.0 {
        json!(round4(dim_clicks / agg_clicks))
    } else {
        Value::Null
    };
    let query_impression_coverage = if agg_impressions != 0.0 {
        json!(round4(dim_impressions / agg_impressions))
    } else {
        Value::Null
    };

    json!({
        "property": p.site_url,
        "date_range": {"start": p.start_date, "end": p.end_date},
        "search_type": p.search_type,
        "data_state": p.data_state,
        "dimensions": p.dimensions,
        "rows": processed,
        "aggregate": {
            "clicks": agg_clicks,
            "impressions": agg_impressions,
            "ctr": round4(num(p.aggregate_row, "ctr") * 100.0),
            "position": round3(num(p.aggregate_row, "position")),
            "provenance": "dimensionless Search Analytics query",
        },
        "dimension_sum": {
            "clicks": dim_clicks,
            "impressions": dim_impressions,
            "provenance": "sum of returned dimension rows; not authoritative property total",
        },
        "coverage": {
            "returned_rows": processed.len(),
            "max_rows": p.max_rows,
            "hit_client_cap": p.hit_cap,
            "query_click_coverage": query_click_coverage,
            "query_impression_coverage": query_impression_coverage,
            "complete": if p.hit_cap { json!(false) } else { Value::Null },
            "note": "Dimensioned Search Console data can omit anonymized/low-volume rows. Aggregate totals are intentionally separate; absence of a cap does not prove dimension-row completeness.",
        },
        "error": Value::Null,
    })
}

/// Port of `main()`'s pure filter-building: `--device`/`--country` become GSC
/// `dimensionFilterGroups` filters, uppercased, same as the python CLI.
pub fn build_filters(device: Option<&str>, country: Option<&str>) -> Vec<Value> {
    let mut filters = Vec::new();
    if let Some(d) = device {
        filters.push(
            json!({"dimension": "device", "operator": "equals", "expression": d.to_uppercase()}),
        );
    }
    if let Some(c) = country {
        filters.push(
            json!({"dimension": "country", "operator": "equals", "expression": c.to_uppercase()}),
        );
    }
    filters
}

/// Faithful port of `query()`: a dimensionless aggregate call (`rowLimit: 1`), then a paginated
/// dimensioned-rows loop (`startRow` advancing by each response's row count, stopping when a
/// page returns fewer rows than requested or `max_rows` is reached), fed into
/// [`normalize_result`]. Matches python's `min(max(1, page_size), 25000)` page-size clamp and its
/// `hit_cap` bookkeeping.
pub struct SearchQuery<'a> {
    pub site_url: &'a str,
    pub start_date: &'a str,
    pub end_date: &'a str,
    pub dimensions: &'a [String],
    pub search_type: &'a str,
    pub page_size: i64,
    pub max_rows: i64,
    pub filters: Option<&'a [Value]>,
    pub data_state: &'a str,
}

pub fn query_with<T: SearchAnalyticsTransport>(
    transport: &T,
    bearer: &str,
    query: SearchQuery<'_>,
) -> Value {
    let SearchQuery {
        site_url,
        start_date,
        end_date,
        dimensions,
        search_type,
        page_size,
        max_rows,
        filters,
        data_state,
    } = query;
    let url = format!(
        "{SEARCH_ANALYTICS_ENDPOINT}/{}/searchAnalytics/query",
        encode_path_segment(site_url)
    );

    let mut common = serde_json::Map::new();
    common.insert("startDate".to_string(), json!(start_date));
    common.insert("endDate".to_string(), json!(end_date));
    common.insert("type".to_string(), json!(search_type));
    common.insert("dataState".to_string(), json!(data_state));
    if let Some(filters) = filters {
        if !filters.is_empty() {
            common.insert(
                "dimensionFilterGroups".to_string(),
                json!([{"filters": filters}]),
            );
        }
    }

    let mut aggregate_body = common.clone();
    aggregate_body.insert("dimensions".to_string(), json!([]));
    aggregate_body.insert("rowLimit".to_string(), json!(1));

    let aggregate_row = match transport.post_json(&url, bearer, &Value::Object(aggregate_body)) {
        Ok((status, body)) if (200..300).contains(&status) => {
            let parsed: Value = match serde_json::from_str(&body) {
                Ok(v) => v,
                Err(e) => return json!({"error": e.to_string(), "property": site_url}),
            };
            parsed
                .get("rows")
                .and_then(Value::as_array)
                .and_then(|rows| rows.first())
                .cloned()
                .unwrap_or(json!({}))
        }
        Ok((status, body)) => {
            return json!({"error": format!("{status} {body}"), "property": site_url})
        }
        Err(e) => return json!({"error": e, "property": site_url}),
    };

    let page_size = page_size.clamp(1, 25_000);
    let mut rows: Vec<Value> = Vec::new();
    let mut start_row: i64 = 0;
    let mut hit_cap = false;

    while start_row < max_rows {
        let size = page_size.min(max_rows - start_row);
        let mut body = common.clone();
        body.insert("dimensions".to_string(), json!(dimensions));
        body.insert("rowLimit".to_string(), json!(size));
        body.insert("startRow".to_string(), json!(start_row));

        let response = match transport.post_json(&url, bearer, &Value::Object(body)) {
            Ok((status, body)) if (200..300).contains(&status) => {
                match serde_json::from_str::<Value>(&body) {
                    Ok(v) => v,
                    Err(e) => return json!({"error": e.to_string(), "property": site_url}),
                }
            }
            Ok((status, body)) => {
                return json!({"error": format!("{status} {body}"), "property": site_url})
            }
            Err(e) => return json!({"error": e, "property": site_url}),
        };

        let batch = response
            .get("rows")
            .and_then(Value::as_array)
            .cloned()
            .unwrap_or_default();
        let batch_len = batch.len() as i64;
        rows.extend(batch);
        if batch_len < size {
            break;
        }
        start_row += batch_len;
        if start_row >= max_rows {
            hit_cap = true;
            break;
        }
    }

    let params = NormalizeParams {
        site_url,
        start_date,
        end_date,
        dimensions,
        search_type,
        aggregate_row: &aggregate_row,
        rows: &rows,
        max_rows,
        hit_cap,
        data_state,
    };
    normalize_result(&params)
}

/// Faithful port of `gsc_query_v2.py`'s `main()`: real entry point wiring [`resolve_bearer_token`]
/// and [`ReqwestSearchAnalyticsTransport`]. Writes the same `json.dumps(result, indent=2)` to
/// `out`, plus to `--out <path>` if given, and returns 1 if `result["error"]` is set (else 0),
/// matching `return 1 if result.get('error') else 0`.
pub fn run(args: &[String], out: &mut dyn std::io::Write, err: &mut dyn std::io::Write) -> i32 {
    match run_checked(args, out, err) {
        Ok(code) => code,
        Err(error) => {
            eprintln!("gsc_query_v2: failed to write output: {error}");
            1
        }
    }
}

fn run_checked(
    args: &[String],
    out: &mut dyn std::io::Write,
    err: &mut dyn std::io::Write,
) -> std::io::Result<i32> {
    let mut property: Option<String> = None;
    let mut start_date: Option<String> = None;
    let mut end_date: Option<String> = None;
    let mut days: i64 = 28;
    let mut dimensions = "query,page".to_string();
    let mut search_type = "web".to_string();
    let mut page_size: i64 = 25_000;
    let mut max_rows: i64 = 100_000;
    let mut device: Option<String> = None;
    let mut country: Option<String> = None;
    let mut data_state = "final".to_string();
    let mut out_path: Option<String> = None;

    let mut i = 0;
    while i < args.len() {
        macro_rules! next {
            () => {{
                i += 1;
                args.get(i).cloned()
            }};
        }
        match args[i].as_str() {
            "--property" | "-p" => property = next!(),
            "--start-date" => start_date = next!(),
            "--end-date" => end_date = next!(),
            "--days" => {
                if let Some(v) = next!() {
                    days = v.parse().unwrap_or(28);
                }
            }
            "--dimensions" => dimensions = next!().unwrap_or(dimensions),
            "--type" => search_type = next!().unwrap_or(search_type),
            "--page-size" => {
                if let Some(v) = next!() {
                    page_size = v.parse().unwrap_or(25_000);
                }
            }
            "--max-rows" => {
                if let Some(v) = next!() {
                    max_rows = v.parse().unwrap_or(100_000);
                }
            }
            "--device" => device = next!(),
            "--country" => country = next!(),
            "--data-state" => data_state = next!().unwrap_or(data_state),
            "--out" => out_path = next!(),
            _ => {}
        }
        i += 1;
    }

    let cfg = google_auth::load_config();
    let prop = property
        .or(cfg.default_property)
        .or_else(|| std::env::var("GSC_PROPERTY").ok());
    let Some(prop) = prop else {
        writeln!(err, "--property required unless configured")?;
        return Ok(2);
    };

    let now = super::date_util::civil_now();
    let (start, end) =
        super::date_util::default_date_range(now, days, start_date.as_deref(), end_date.as_deref());
    let filters = build_filters(device.as_deref(), country.as_deref());
    let dims: Vec<String> = dimensions
        .split(',')
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .map(str::to_string)
        .collect();

    let bearer = match resolve_bearer_token("gsc") {
        Ok(b) => b,
        Err(e) => {
            let result = json!({"error": e.to_string()});
            let text = serde_json::to_string_pretty(&result).unwrap_or_default();
            writeln!(out, "{text}")?;
            return Ok(1);
        }
    };

    let result = query_with(
        &ReqwestSearchAnalyticsTransport,
        &bearer,
        SearchQuery {
            site_url: &prop,
            start_date: &start,
            end_date: &end,
            dimensions: &dims,
            search_type: &search_type,
            page_size,
            max_rows,
            filters: if filters.is_empty() {
                None
            } else {
                Some(filters.as_slice())
            },
            data_state: &data_state,
        },
    );

    let text = serde_json::to_string_pretty(&result).unwrap_or_default();
    let mut write_failed = false;
    if let Some(path) = &out_path {
        if let Err(error) = std::fs::write(path, format!("{text}\n")) {
            writeln!(err, "Error writing {path}: {error}")?;
            write_failed = true;
        }
    }
    writeln!(out, "{text}")?;
    Ok(
        if write_failed || result.get("error").map(|e| !e.is_null()).unwrap_or(false) {
            1
        } else {
            0
        },
    )
}
