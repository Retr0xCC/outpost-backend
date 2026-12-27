use std::collections::HashMap;

use serde::Deserialize;

pub const DEFAULT_CONFIG_TOML: &str = r##"# Outpost Auth plugin configuration for Pumpkin MC
# Ensure this plugin has `http.outbound`, `fs.read.data`, and `fs.write.data` permissions in pumpkin.toml.

# Base URL of the local Go authentication backend
backend_url = "http://127.0.0.1:8080"

# Must match INTERNAL_API_SECRET in the Go backend .env (leave empty only in local dev)
internal_secret = ""

# Seconds before unauthenticated players are disconnected
auth_timeout_secs = 60

# Seconds to wait after join before contacting backend for trusted-IP check / Telegram Push.
# Gives optional client-side auto-auth mods time to send `/auth <token>` silently.
push_delay_secs = 1

# Enable interactive Telegram Push login approval alongside `/auth <token>`
enable_telegram_push = true

# Maximum failed `/auth <token>` attempts before disconnect
max_auth_attempts = 5

# Show colored MIET study group tags (`[ИКТ-21] Nick`) in Tab list, chat, and overhead nametags
enable_tab_group_tags = true
enable_chat_group_tags = true
enable_nametag_group_tags = true

# Optional hex RGB overrides per group prefix (e.g. "ИКТ") or exact group (e.g. "ИКТ-21")
[group_colors]
# "ИКТ" = "#5588FF"
"##;

#[derive(Debug, Clone, Deserialize)]
#[serde(default)]
pub struct PluginConfig {
    pub backend_url: String,
    pub internal_secret: String,
    pub auth_timeout_secs: u64,
    pub push_delay_secs: u64,
    pub enable_telegram_push: bool,
    pub max_auth_attempts: u32,
    pub enable_tab_group_tags: bool,
    pub enable_chat_group_tags: bool,
    pub enable_nametag_group_tags: bool,
    pub group_colors: HashMap<String, String>,
}

impl Default for PluginConfig {
    fn default() -> Self {
        Self {
            backend_url: "http://127.0.0.1:8080".to_string(),
            internal_secret: String::new(),
            auth_timeout_secs: 60,
            push_delay_secs: 1,
            enable_telegram_push: true,
            max_auth_attempts: 5,
            enable_tab_group_tags: true,
            enable_chat_group_tags: true,
            enable_nametag_group_tags: true,
            group_colors: HashMap::new(),
        }
    }
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ParsedBackendUrl {
    pub is_https: bool,
    pub authority: String,
    pub base_path: String,
}

impl PluginConfig {
    pub fn parse_backend_url(&self) -> Result<ParsedBackendUrl, String> {
        let trimmed = self.backend_url.trim().trim_end_matches('/');
        let (is_https, rest) = if let Some(r) = trimmed.strip_prefix("https://") {
            (true, r)
        } else if let Some(r) = trimmed.strip_prefix("http://") {
            (false, r)
        } else {
            return Err(format!("backend_url must start with http:// or https://: {trimmed}"));
        };

        let (authority, base_path) = match rest.find('/') {
            Some(idx) => (&rest[..idx], rest[idx..].trim_end_matches('/').to_string()),
            None => (rest, String::new()),
        };

        if authority.is_empty() {
            return Err("backend_url authority (host:port) cannot be empty".to_string());
        }

        Ok(ParsedBackendUrl {
            is_https,
            authority: authority.to_string(),
            base_path,
        })
    }

    pub fn load_or_create(data_dir: &str) -> Result<Self, String> {
        let _ = std::fs::create_dir_all(data_dir);
        let path = format!("{data_dir}/config.toml");
        match std::fs::read_to_string(&path) {
            Ok(content) => toml::from_str::<Self>(&content)
                .map_err(|e| format!("failed to parse {path}: {e}")),
            Err(_) => {
                let _ = std::fs::write(&path, DEFAULT_CONFIG_TOML);
                Ok(Self::default())
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_default_config_toml() {
        let cfg: PluginConfig = toml::from_str(DEFAULT_CONFIG_TOML).expect("valid default toml");
        assert_eq!(cfg.backend_url, "http://127.0.0.1:8080");
        assert_eq!(cfg.auth_timeout_secs, 60);
        assert_eq!(cfg.push_delay_secs, 1);
        assert!(cfg.enable_telegram_push);
        assert_eq!(cfg.max_auth_attempts, 5);
        assert!(cfg.enable_tab_group_tags);
        assert!(cfg.enable_chat_group_tags);
        assert!(cfg.enable_nametag_group_tags);
        assert!(cfg.group_colors.is_empty());
    }

    #[test]
    fn parses_custom_group_color_overrides() {
        let raw = r##"
enable_nametag_group_tags = false
[group_colors]
"ИКТ" = "#1155FF"
"ПИН-21" = "#00FF88"
"##;
        let cfg: PluginConfig = toml::from_str(raw).expect("valid override toml");
        assert!(cfg.enable_tab_group_tags);
        assert!(cfg.enable_chat_group_tags);
        assert!(!cfg.enable_nametag_group_tags);
        assert_eq!(cfg.group_colors.get("ИКТ").map(String::as_str), Some("#1155FF"));
        assert_eq!(cfg.group_colors.get("ПИН-21").map(String::as_str), Some("#00FF88"));
    }

    #[test]
    fn parses_http_and_https_backend_urls() {
        let mut cfg = PluginConfig::default();
        assert_eq!(
            cfg.parse_backend_url().unwrap(),
            ParsedBackendUrl {
                is_https: false,
                authority: "127.0.0.1:8080".to_string(),
                base_path: String::new(),
            }
        );

        cfg.backend_url = "https://auth.example.com/subpath/".to_string();
        assert_eq!(
            cfg.parse_backend_url().unwrap(),
            ParsedBackendUrl {
                is_https: true,
                authority: "auth.example.com".to_string(),
                base_path: "/subpath".to_string(),
            }
        );
    }
}
