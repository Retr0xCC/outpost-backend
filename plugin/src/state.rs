//! Thread-safe in-memory state for unauthenticated (held) and authenticated players.
//!
//! Locks MUST NEVER be held across `.await` points! Always acquire, mutate/clone, and drop
//! the mutex guard inside a short synchronous closure via [`with_state`].

use std::collections::HashMap;
use std::sync::{Mutex, OnceLock};

use pumpkin_plugin_api::permission::PermissionLevel;

use crate::config::PluginConfig;
use crate::i18n::Lang;

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum PushState {
    /// Waiting `push_delay_secs` after join so optional client mods can auto-send `/auth <token>`.
    WaitingDelay,
    /// HTTP `POST /api/internal/login-request` is currently in flight.
    RequestInFlight,
    /// Telegram Push notification was sent; polling `GET /api/internal/login-status/{request_id}`.
    Pending {
        request_id: String,
        poll_in_flight: bool,
    },
    /// Push disabled or failed/expired; player can still complete `/auth <token>` before timeout.
    FallbackOnly,
}

#[derive(Debug, Clone)]
pub struct HeldPlayer {
    pub uuid: String,
    pub name: String,
    pub ip: String,
    pub lang: Lang,
    pub joined_tick: u64,
    pub anchor_pos: Option<(f64, f64, f64)>,
    pub prev_perm_level: PermissionLevel,
    pub push_state: PushState,
    pub verify_in_flight: bool,
    pub failed_attempts: u32,
}

#[derive(Debug, Clone)]
#[allow(dead_code)]
pub struct AuthorizedPlayer {
    pub uuid: String,
    pub exact_nick: String,
    pub full_name: String,
    pub study_group: String,
}

pub struct PluginState {
    pub config: PluginConfig,
    /// Players currently frozen awaiting authentication (keyed by UUID string).
    pub held: HashMap<String, HeldPlayer>,
    /// Currently online authenticated players (keyed by lowercase nick) for duplicate protection.
    pub authorized_by_nick: HashMap<String, AuthorizedPlayer>,
    /// Entity ID -> UUID mapping for fast damage cancellation.
    pub entity_to_uuid: HashMap<i32, String>,
}

impl PluginState {
    pub fn new(config: PluginConfig) -> Self {
        Self {
            config,
            held: HashMap::new(),
            authorized_by_nick: HashMap::new(),
            entity_to_uuid: HashMap::new(),
        }
    }

    pub fn is_held(&self, uuid: &str) -> bool {
        self.held.contains_key(uuid)
    }

    pub fn is_nick_online_and_authorized(&self, nick: &str) -> bool {
        self.authorized_by_nick
            .contains_key(&nick.to_ascii_lowercase())
    }
}

static STATE: OnceLock<Mutex<Option<PluginState>>> = OnceLock::new();

fn cell() -> &'static Mutex<Option<PluginState>> {
    STATE.get_or_init(|| Mutex::new(None))
}

pub fn install(state: PluginState) {
    let mut guard = cell()
        .lock()
        .unwrap_or_else(std::sync::PoisonError::into_inner);
    *guard = Some(state);
}

pub fn uninstall() -> Option<PluginState> {
    let mut guard = cell()
        .lock()
        .unwrap_or_else(std::sync::PoisonError::into_inner);
    guard.take()
}

pub fn with_state<R>(f: impl FnOnce(&mut PluginState) -> R) -> Option<R> {
    let mut guard = cell()
        .lock()
        .unwrap_or_else(std::sync::PoisonError::into_inner);
    guard.as_mut().map(f)
}
