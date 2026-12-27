use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Serialize)]
pub struct VerifyRequest<'a> {
    pub minecraft_nick: &'a str,
    pub auth_token: &'a str,
}

#[derive(Debug, Clone, Deserialize)]
pub struct VerifyResponse {
    pub status: String,
    #[serde(default)]
    pub minecraft_nick: String,
    #[serde(default)]
    pub full_name: String,
    #[serde(default)]
    pub study_group: String,
    #[serde(default)]
    pub expected_nick: String,
    #[serde(default)]
    pub error: String,
}

#[derive(Debug, Clone, Serialize)]
pub struct LoginRequestPayload<'a> {
    pub minecraft_nick: &'a str,
    pub ip: &'a str,
}

#[derive(Debug, Clone, Deserialize)]
pub struct LoginRequestResponse {
    pub status: String,
    #[serde(default)]
    pub request_id: String,
    #[serde(default)]
    pub minecraft_nick: String,
    #[serde(default)]
    pub full_name: String,
    #[serde(default)]
    pub study_group: String,
    #[serde(default)]
    pub trusted_ip: bool,
    #[serde(default)]
    pub expected_nick: String,
    #[serde(default)]
    pub retry_after: u64,
    #[serde(default)]
    pub expires_in: u64,
    #[serde(default)]
    pub error: String,
}

#[derive(Debug, Clone, Deserialize)]
pub struct LoginStatusResponse {
    pub status: String,
    #[serde(default)]
    pub minecraft_nick: String,
    #[serde(default)]
    pub full_name: String,
    #[serde(default)]
    pub study_group: String,
    #[serde(default)]
    pub error: String,
}

/// Parses a raw player command from `PlayerCommandPreprocessEvent`.
/// Returns:
/// - `None` if the command is not `/auth`
/// - `Some(None)` if `/auth` was called without a token argument
/// - `Some(Some(token))` if `/auth <token>` was provided
pub fn parse_auth_command(raw: &str) -> Option<Option<&str>> {
    let trimmed = raw.trim();
    let without_slash = trimmed.strip_prefix('/').unwrap_or(trimmed);
    let mut parts = without_slash.split_whitespace();
    let cmd = parts.next()?;
    if !cmd.eq_ignore_ascii_case("auth") {
        return None;
    }
    let token = parts.next();
    Some(token)
}

/// Strips `:port` suffix from a socket address string (handles IPv4 and `[IPv6]:port`).
pub fn strip_port(addr: &str) -> String {
    let s = addr.trim();
    if let Some(rest) = s.strip_prefix('[') {
        if let Some(end) = rest.find(']') {
            return rest[..end].to_string();
        }
    }
    if let Some((host, _port)) = s.rsplit_once(':') {
        // Avoid splitting bare IPv6 addresses without brackets
        if !host.contains(':') {
            return host.to_string();
        }
    }
    s.to_string()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_auth_commands() {
        assert_eq!(parse_auth_command("/auth abc123"), Some(Some("abc123")));
        assert_eq!(parse_auth_command("auth   token_xyz  "), Some(Some("token_xyz")));
        assert_eq!(parse_auth_command("/AUTH"), Some(None));
        assert_eq!(parse_auth_command("/help"), None);
        assert_eq!(parse_auth_command("/authenticate foo"), None);
    }

    #[test]
    fn strips_ports_cleanly() {
        assert_eq!(strip_port("192.168.1.5:54321"), "192.168.1.5");
        assert_eq!(strip_port("[::1]:54321"), "::1");
        assert_eq!(strip_port("203.0.113.10"), "203.0.113.10");
        assert_eq!(strip_port("2001:db8::1"), "2001:db8::1");
    }

    #[test]
    fn serializes_and_deserializes_protocol_json() {
        let req = serde_json::to_string(&VerifyRequest {
            minecraft_nick: "Retr0",
            auth_token: "tok123",
        })
        .expect("serialize verify request");
        assert!(req.contains("\"minecraft_nick\":\"Retr0\""));

        let resp: LoginStatusResponse = serde_json::from_str(
            r#"{"status":"approved","minecraft_nick":"Retr0","full_name":"Ivan","study_group":"P-11"}"#,
        )
        .expect("deserialize login status");
        assert_eq!(resp.status, "approved");
        assert_eq!(resp.study_group, "P-11");
    }
}
