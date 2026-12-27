//! Pumpkin MC WebAssembly plugin implementation (`pumpkin:plugin@0.2.1` / `pumpkin-plugin-api = 0.3.0`).

use std::sync::atomic::{AtomicU64, Ordering};

use pumpkin_plugin_api::command::{
    ArgumentType, Command, CommandError, CommandNode, CommandSender, ConsumedArgs, StringType,
};
use pumpkin_plugin_api::commands::CommandHandler;
use pumpkin_plugin_api::common::{NamedColor, RgbColor};
use pumpkin_plugin_api::events::{
    AsyncPlayerPreLoginEvent, BlockBreakEvent, BlockPlaceEvent, EntityDamageEvent, EventHandler,
    EventPriority, EventRef, InventoryClickEvent, InventoryCreativeEvent, PlayerChatEvent,
    PlayerCommandPreprocessEvent, PlayerDropItemEvent, PlayerInteractEntityEvent,
    PlayerInteractEvent, PlayerItemConsumeEvent, PlayerItemHeldEvent, PlayerJoinEvent,
    PlayerLeaveEvent, PlayerLocaleChangeEvent, PlayerMoveEvent, PlayerSwapHandsEvent,
};
use pumpkin_plugin_api::java_packets::{CRemoveMobEffect, CUpdateMobEffect, ClientboundPacket};
use pumpkin_plugin_api::permission::{Permission, PermissionDefault};
use pumpkin_plugin_api::player::{
    BedrockDisconnectReason, BedrockKickOptions, JavaKickOptions, SocketTeardownPolicy,
};
use pumpkin_plugin_api::scoreboard::{CollisionRule, NametagVisibility};
use pumpkin_plugin_api::team::TeamSettingsBuilder;
use pumpkin_plugin_api::text::TextComponent;
use pumpkin_plugin_api::{Context, Player, Plugin, PluginMetadata, Server, permissions, scheduler};

use crate::config::PluginConfig;
use crate::groups::{self, Rgb};
use crate::http;
use crate::i18n::Lang;
use crate::protocol::{
    LoginRequestPayload, LoginRequestResponse, LoginStatusResponse, VerifyRequest, VerifyResponse,
    parse_auth_command, strip_port,
};
use crate::state::{self, AuthorizedPlayer, HeldPlayer, PluginState, PushState};

const PLUGIN_NAME: &str = "outpost-auth";
const TICKS_PER_SECOND: u64 = 20;
/// Registry id of `minecraft:blindness` in Minecraft 26.4.
const BLINDNESS_EFFECT_ID: i32 = 14;

static CURRENT_SECOND: AtomicU64 = AtomicU64::new(0);

pub struct OutpostAuth;

impl Plugin for OutpostAuth {
    fn new() -> Self {
        OutpostAuth
    }

    fn metadata(&self) -> PluginMetadata {
        PluginMetadata {
            name: PLUGIN_NAME.into(),
            version: env!("CARGO_PKG_VERSION").into(),
            authors: vec!["Retr0".into()],
            description: "Telegram Push + /auth <token> authentication gateway for Pumpkin MC"
                .into(),
            dependencies: Vec::new(),
            permissions: vec![
                permissions::FS_READ_DATA.into(),
                permissions::FS_WRITE_DATA.into(),
                permissions::HTTP_OUTBOUND.into(),
            ],
        }
    }

    async fn on_load(&self, context: Context) -> Result<(), String> {
        let data_dir = context.get_data_folder();
        let config = PluginConfig::load_or_create(&data_dir)?;
        // Validate URL upfront so misconfiguration fails loudly at startup
        config.parse_backend_url()?;

        tracing::info!(
            "Loading {PLUGIN_NAME} v{} (backend: {}, telegram_push: {})",
            env!("CARGO_PKG_VERSION"),
            config.backend_url,
            config.enable_telegram_push
        );

        state::install(PluginState::new(config));

        // Register all event handlers synchronously before any awaits
        context.register_event_handler::<AsyncPlayerPreLoginEvent, _>(
            PreLoginHandler,
            EventPriority::Highest,
            true,
        );
        context.register_event_handler::<PlayerJoinEvent, _>(
            JoinHandler,
            EventPriority::Highest,
            true,
        );
        context.register_event_handler::<PlayerLeaveEvent, _>(
            LeaveHandler,
            EventPriority::Highest,
            true,
        );
        context.register_event_handler::<PlayerMoveEvent, _>(
            MoveHandler,
            EventPriority::Highest,
            true,
        );
        context.register_event_handler::<PlayerLocaleChangeEvent, _>(
            LocaleChangeHandler,
            EventPriority::Normal,
            false,
        );
        context.register_event_handler::<PlayerChatEvent, _>(
            ChatHandler,
            EventPriority::Highest,
            true,
        );
        context.register_event_handler::<PlayerCommandPreprocessEvent, _>(
            CommandPreprocessHandler,
            EventPriority::Highest,
            true,
        );
        context.register_event_handler::<EntityDamageEvent, _>(
            DamageHandler,
            EventPriority::Highest,
            true,
        );
        context.register_event_handler::<BlockBreakEvent, _>(
            BreakHandler,
            EventPriority::Highest,
            true,
        );
        context.register_event_handler::<BlockPlaceEvent, _>(
            PlaceHandler,
            EventPriority::Highest,
            true,
        );
        context.register_event_handler::<PlayerInteractEvent, _>(
            InteractHandler,
            EventPriority::Highest,
            true,
        );
        context.register_event_handler::<PlayerInteractEntityEvent, _>(
            InteractEntityHandler,
            EventPriority::Highest,
            true,
        );
        context.register_event_handler::<PlayerDropItemEvent, _>(
            DropHandler,
            EventPriority::Highest,
            true,
        );
        context.register_event_handler::<InventoryClickEvent, _>(
            InventoryClickHandler,
            EventPriority::Highest,
            true,
        );
        context.register_event_handler::<InventoryCreativeEvent, _>(
            InventoryCreativeHandler,
            EventPriority::Highest,
            true,
        );
        context.register_event_handler::<PlayerItemHeldEvent, _>(
            ItemHeldHandler,
            EventPriority::Highest,
            true,
        );
        context.register_event_handler::<PlayerItemConsumeEvent, _>(
            ItemConsumeHandler,
            EventPriority::Highest,
            true,
        );
        context.register_event_handler::<PlayerSwapHandsEvent, _>(
            SwapHandsHandler,
            EventPriority::Highest,
            true,
        );

        let auth_perm_node = format!("{PLUGIN_NAME}:auth");
        if let Err(err) = context.register_permission(&Permission {
            node: auth_perm_node.clone(),
            description: "Authenticate using /auth <token>".into(),
            default: PermissionDefault::Allow,
            children: Vec::new(),
        }) {
            tracing::error!("Failed to register permission {auth_perm_node}: {err}");
        }

        // Register /auth so clients display syntax/completions; actual player execution is
        // intercepted and cancelled in PlayerCommandPreprocessEvent so tokens are never logged.
        let auth_cmd = Command::new(&["auth".to_string()], "Authenticate with your personal token")
            .then(
                CommandNode::argument("token", &ArgumentType::String(StringType::Greedy))
                    .execute(AuthConsoleFallback),
            )
            .execute(AuthConsoleFallback);
        context.register_command(auth_cmd, auth_perm_node).await;

        // 1-second repeating ticker for auth timeouts, delayed Telegram push trigger, and polling
        scheduler::schedule_repeating_task(TICKS_PER_SECOND, TICKS_PER_SECOND, on_second_tick);

        tracing::info!("{PLUGIN_NAME} loaded successfully");
        Ok(())
    }

    async fn on_unload(&self, context: Context) -> Result<(), String> {
        let server = context.get_server();
        if let Some(prev) = state::uninstall() {
            for (_, held) in prev.held {
                if let Some(player) = player_by_uuid_str(&server, &held.uuid) {
                    release_visuals(&server, &player, held.prev_perm_level).await;
                }
            }
            for (_, auth) in prev.authorized_by_nick {
                if let Some(player) = player_by_uuid_str(&server, &auth.uuid) {
                    clear_group_presentation(&player, &auth.exact_nick, &auth.study_group);
                }
            }
        }
        tracing::info!("{PLUGIN_NAME} unloaded");
        Ok(())
    }
}

pumpkin_plugin_api::register_plugin!(OutpostAuth);

// --- Utility Helpers ---

fn uuid_to_string(u: pumpkin_plugin_api::uuid::Uuid) -> String {
    let bytes: [u8; 16] = {
        let mut out = [0u8; 16];
        out[..8].copy_from_slice(&u.high.to_be_bytes());
        out[8..].copy_from_slice(&u.low.to_be_bytes());
        out
    };
    format!(
        "{:02x}{:02x}{:02x}{:02x}-{:02x}{:02x}-{:02x}{:02x}-{:02x}{:02x}-{:02x}{:02x}{:02x}{:02x}{:02x}{:02x}",
        bytes[0], bytes[1], bytes[2], bytes[3],
        bytes[4], bytes[5],
        bytes[6], bytes[7],
        bytes[8], bytes[9],
        bytes[10], bytes[11], bytes[12], bytes[13], bytes[14], bytes[15]
    )
}

fn parse_uuid_str(s: &str) -> Option<pumpkin_plugin_api::uuid::Uuid> {
    let hex: String = s.chars().filter(|c| *c != '-').collect();
    if hex.len() != 32 {
        return None;
    }
    let high = u64::from_str_radix(&hex[..16], 16).ok()?;
    let low = u64::from_str_radix(&hex[16..], 16).ok()?;
    Some(pumpkin_plugin_api::uuid::Uuid { high, low })
}

fn uuid_of(player: &Player) -> String {
    uuid_to_string(player.get_id())
}

fn entity_id_of(player: &Player) -> i32 {
    i32::try_from(player.as_entity().get_id()).unwrap_or(i32::MAX)
}

fn player_by_uuid_str(server: &Server, uuid_str: &str) -> Option<Player> {
    let u = parse_uuid_str(uuid_str)?;
    server.get_player_by_uuid(u)
}

fn msg(text: &str, color: NamedColor) -> TextComponent {
    TextComponent::text(text).color_named(color)
}

fn to_rgb(color: Rgb) -> RgbColor {
    RgbColor {
        r: color.r,
        g: color.g,
        b: color.b,
    }
}

fn group_tag(group: &str, color: Rgb) -> TextComponent {
    let bracket_color = if groups::is_dark_color(color) {
        NamedColor::White
    } else {
        NamedColor::Gray
    };
    let mut inner = TextComponent::text(group).color_rgb(to_rgb(color));
    if groups::is_dark_color(color) {
        inner = inner.bold(true);
    }
    TextComponent::text("")
        .add_child(TextComponent::text("[").color_named(bracket_color))
        .add_child(inner)
        .add_child(TextComponent::text("]").color_named(bracket_color))
}

fn group_prefix(group: &str, color: Rgb) -> TextComponent {
    group_tag(group, color).add_child(TextComponent::text(" ").color_named(NamedColor::White))
}

fn tab_name_component(group: &str, nick: &str, color: Rgb) -> TextComponent {
    group_prefix(group, color).add_child(TextComponent::text(nick).color_named(NamedColor::White))
}

fn chat_line_component(group: &str, nick: &str, message: &str, color: Rgb) -> TextComponent {
    group_prefix(group, color)
        .add_child(TextComponent::text("<").color_named(NamedColor::Gray))
        .add_child(TextComponent::text(nick).color_named(NamedColor::White))
        .add_child(TextComponent::text("> ").color_named(NamedColor::Gray))
        .add_child(TextComponent::text(message).color_named(NamedColor::White))
}

fn welcome_component(lang: Lang, nick: &str, group: &str, color: Option<Rgb>) -> TextComponent {
    if let (false, Some(rgb)) = (group.is_empty(), color) {
        TextComponent::text("")
            .add_child(TextComponent::text(lang.welcome_prefix()).color_named(NamedColor::Green))
            .add_child(group_prefix(group, rgb))
            .add_child(TextComponent::text(nick).color_named(NamedColor::White))
            .add_child(TextComponent::text("!").color_named(NamedColor::Green))
    } else {
        msg(&lang.welcome(nick, group), NamedColor::Green)
    }
}

fn apply_group_presentation(
    player: &Player,
    exact_nick: &str,
    study_group: &str,
    cfg: &PluginConfig,
) {
    let group = study_group.trim();
    if group.is_empty() {
        return;
    }

    let color = groups::resolve_group_color(group, &cfg.group_colors);

    if cfg.enable_tab_group_tags {
        player.set_tab_list_name(Some(tab_name_component(group, exact_nick, color)));
    }

    if cfg.enable_nametag_group_tags {
        let team_name = groups::team_name_for_group(group);
        let settings = TeamSettingsBuilder::new()
            .display_name(TextComponent::text(group).color_rgb(to_rgb(color)))
            .prefix(group_prefix(group, color))
            .color(NamedColor::White)
            .friendly_fire(true)
            .see_friendly_invisibles(false)
            .nametag_visibility(NametagVisibility::Always)
            .collision_rule(CollisionRule::Always)
            .build();

        let world = player.get_world();
        let scoreboard = world.get_scoreboard();
        if scoreboard.get_team(&team_name).is_some() {
            scoreboard.update_team(&team_name, settings);
        } else {
            scoreboard.create_team(&team_name, settings);
        }
        scoreboard.add_player_to_team(&team_name, exact_nick);
    }
}

fn clear_group_presentation(player: &Player, exact_nick: &str, study_group: &str) {
    player.set_tab_list_name(None);
    let group = study_group.trim();
    if group.is_empty() {
        return;
    }
    let team_name = groups::team_name_for_group(group);
    let world = player.get_world();
    let scoreboard = world.get_scoreboard();
    if scoreboard.get_team(&team_name).is_some() {
        scoreboard.remove_player_from_team(&team_name, exact_nick);
    }
}

fn strip_stale_managed_team(player: &Player, nick: &str) {
    if let Some(team_name) = player.get_team() {
        if team_name.starts_with("oa_") {
            let world = player.get_world();
            world
                .get_scoreboard()
                .remove_player_from_team(&team_name, nick);
        }
    }
}

fn send_info(player: &Player, text: &str) {
    player.send_system_message(msg(text, NamedColor::Yellow), false);
}

fn send_ok(player: &Player, text: &str) {
    player.send_system_message(msg(text, NamedColor::Green), false);
}

fn send_err(player: &Player, text: &str) {
    player.send_system_message(msg(text, NamedColor::Red), false);
}

async fn set_blindness(player: &Player, on: bool) {
    let Some(java) = player.as_java() else { return };
    let entity_id = entity_id_of(player);
    let packet = if on {
        ClientboundPacket::CUpdateMobEffect(CUpdateMobEffect {
            entity_id,
            effect_id: BLINDNESS_EFFECT_ID,
            amplifier: 0,
            duration: -1,
            flags: 0,
        })
    } else {
        ClientboundPacket::CRemoveMobEffect(CRemoveMobEffect {
            entity_id,
            effect_id: BLINDNESS_EFFECT_ID,
        })
    };
    java.send_packet(packet).await;
}

fn set_visibility(server: &Server, player: &Player, visible: bool) {
    let my_uuid = uuid_of(player);
    for other in server.get_all_players() {
        if uuid_of(&other) == my_uuid {
            continue;
        }
        if let Some(handle) = server.get_player_by_uuid(player.get_id()) {
            if visible {
                other.show_player(handle);
            } else {
                other.hide_player(handle);
            }
        }
    }
}

async fn release_visuals(
    server: &Server,
    player: &Player,
    prev_level: pumpkin_plugin_api::permission::PermissionLevel,
) {
    set_blindness(player, false).await;
    set_visibility(server, player, true);
    player.set_permission_level(prev_level).await;
}

async fn kick_player(player: &Player, reason: &str) {
    if let Some(java) = player.as_java() {
        java.kick(JavaKickOptions {
            reason: msg(reason, NamedColor::Red),
            log_to_console: false,
            teardown_policy: SocketTeardownPolicy::Graceful,
        })
        .await;
    } else if let Some(bedrock) = player.as_bedrock() {
        bedrock
            .kick(BedrockKickOptions {
                reason: BedrockDisconnectReason::Kicked,
                message: reason.to_string(),
                skip_message: false,
                filtered_message: reason.to_string(),
                log_to_console: false,
                teardown_policy: SocketTeardownPolicy::Graceful,
            })
            .await;
    }
}

async fn complete_login(
    server: &Server,
    uuid: &str,
    exact_nick: String,
    full_name: String,
    study_group: String,
) {
    let clean_group = study_group.trim().to_string();
    let login_data = state::with_state(|st| {
        let h = st.held.remove(uuid)?;
        st.authorized_by_nick.insert(
            exact_nick.to_ascii_lowercase(),
            AuthorizedPlayer {
                uuid: uuid.to_string(),
                exact_nick: exact_nick.clone(),
                full_name: full_name.clone(),
                study_group: clean_group.clone(),
            },
        );
        Some((h, st.config.clone()))
    })
    .flatten();

    let Some((held, cfg)) = login_data else { return };
    if let Some(player) = player_by_uuid_str(server, uuid) {
        release_visuals(server, &player, held.prev_perm_level).await;
        apply_group_presentation(&player, &exact_nick, &clean_group, &cfg);
        let group_color = (!clean_group.is_empty())
            .then(|| groups::resolve_group_color(&clean_group, &cfg.group_colors));
        player.send_system_message(
            welcome_component(held.lang, &exact_nick, &clean_group, group_color),
            false,
        );
    }
}

fn lang_of_player(player: &Player) -> Lang {
    let uuid = uuid_of(player);
    state::with_state(|st| st.held.get(&uuid).map(|h| h.lang))
        .flatten()
        .unwrap_or_else(|| Lang::from_locale(&player.get_locale()))
}

fn lang_of_uuid(uuid: &str) -> Lang {
    state::with_state(|st| st.held.get(uuid).map(|h| h.lang))
        .flatten()
        .unwrap_or(Lang::En)
}

// --- Command Fallback (Console Only) ---

struct AuthConsoleFallback;

impl CommandHandler for AuthConsoleFallback {
    async fn handle(
        &self,
        sender: CommandSender,
        _server: Server,
        _args: ConsumedArgs,
    ) -> Result<i32, CommandError> {
        sender.send_message(msg(
            "[Auth] This command can only be used in-game by a player.",
            NamedColor::Yellow,
        ));
        Ok(0)
    }
}

// --- Event Handlers ---

struct PreLoginHandler;

impl EventHandler<AsyncPlayerPreLoginEvent> for PreLoginHandler {
    async fn handle(&self, server: Server, event: EventRef<'_, AsyncPlayerPreLoginEvent>) {
        let Ok(e) = event.get() else { return };
        let incoming_name = e.player_name.clone();

        // Protect active sessions from offline duplicate-nick kick abuse!
        let duplicate_authorized = state::with_state(|st| {
            st.is_nick_online_and_authorized(&incoming_name)
        })
        .unwrap_or(false);

        let already_online = duplicate_authorized
            || server.get_player_by_name(&incoming_name).is_some();

        if already_online {
            let _ = event.update(|ev| {
                ev.cancelled = true;
                ev.kick_message = msg(Lang::already_online_bilingual(), NamedColor::Red);
            });
        }
    }
}

struct JoinHandler;

impl EventHandler<PlayerJoinEvent> for JoinHandler {
    async fn handle(&self, server: Server, event: EventRef<'_, PlayerJoinEvent>) {
        let Ok(e) = event.get() else { return };
        let player = &e.player;
        let uuid = uuid_of(player);
        let name = player.get_name();
        let ip = strip_port(&player.get_ip());
        let lang = Lang::from_locale(&player.get_locale());
        let entity_id = entity_id_of(player);
        let prev_level = player.get_permission_level();
        let now_sec = CURRENT_SECOND.load(Ordering::Relaxed);

        let (other_held, enable_push, timeout_secs) = match state::with_state(|st| {
            let other_held: Vec<String> = st.held.keys().cloned().collect();
            let push_state = if st.config.enable_telegram_push {
                PushState::WaitingDelay
            } else {
                PushState::FallbackOnly
            };
            st.entity_to_uuid.insert(entity_id, uuid.clone());
            st.held.insert(
                uuid.clone(),
                HeldPlayer {
                    uuid: uuid.clone(),
                    name: name.clone(),
                    ip,
                    lang,
                    joined_tick: now_sec,
                    anchor_pos: None,
                    prev_perm_level: prev_level,
                    push_state,
                    verify_in_flight: false,
                    failed_attempts: 0,
                },
            );
            (
                other_held,
                st.config.enable_telegram_push,
                st.config.auth_timeout_secs,
            )
        }) {
            Some(res) => res,
            None => {
                kick_player(player, lang.initializing()).await;
                return;
            }
        };

        // Clear any leftover managed scoreboard team from a previous session before auth
        strip_stale_managed_team(player, &name);

        // Freeze visual state and drop privileges until authenticated
        player
            .set_permission_level(pumpkin_plugin_api::permission::PermissionLevel::Zero)
            .await;
        set_blindness(player, true).await;
        set_visibility(&server, player, false);

        // Also hide currently held players from the newcomer
        for other_uuid in other_held {
            if let Some(other) = player_by_uuid_str(&server, &other_uuid) {
                player.hide_player(other);
            }
        }

        send_info(player, lang.auth_required());
        if enable_push {
            send_info(player, &lang.join_prompt_push(timeout_secs));
        } else {
            send_info(player, &lang.join_prompt_token_only(timeout_secs));
        }
    }
}

struct LocaleChangeHandler;

impl EventHandler<PlayerLocaleChangeEvent> for LocaleChangeHandler {
    async fn handle(&self, _server: Server, event: EventRef<'_, PlayerLocaleChangeEvent>) {
        let Ok(e) = event.get() else { return };
        let uuid = uuid_of(&e.player);
        let new_lang = Lang::from_locale(&e.new_locale);
        state::with_state(|st| {
            if let Some(h) = st.held.get_mut(&uuid) {
                h.lang = new_lang;
            }
        });
    }
}

struct LeaveHandler;

impl EventHandler<PlayerLeaveEvent> for LeaveHandler {
    async fn handle(&self, _server: Server, event: EventRef<'_, PlayerLeaveEvent>) {
        let Ok(e) = event.get() else { return };
        let uuid = uuid_of(&e.player);
        let nick_lower = e.player.get_name().to_ascii_lowercase();
        let removed_auth = state::with_state(|st| {
            st.held.remove(&uuid);
            st.entity_to_uuid.retain(|_, u| *u != uuid);
            let matching = st
                .authorized_by_nick
                .get(&nick_lower)
                .is_some_and(|auth| auth.uuid == uuid);
            if matching {
                st.authorized_by_nick.remove(&nick_lower)
            } else {
                None
            }
        })
        .flatten();

        if let Some(auth) = removed_auth {
            clear_group_presentation(&e.player, &auth.exact_nick, &auth.study_group);
        }
    }
}

struct MoveHandler;

impl EventHandler<PlayerMoveEvent> for MoveHandler {
    async fn handle(&self, _server: Server, event: EventRef<'_, PlayerMoveEvent>) {
        let Ok(e) = event.get() else { return };
        let uuid = uuid_of(&e.player);
        let from = e.from_position;
        let to = e.to_position;

        let should_cancel = state::with_state(|st| {
            let Some(h) = st.held.get_mut(&uuid) else {
                return false;
            };
            let anchor = *h.anchor_pos.get_or_insert(from);
            let dx = to.0 - anchor.0;
            let dy = to.1 - anchor.1;
            let dz = to.2 - anchor.2;
            (dx * dx + dy * dy + dz * dz) > 0.0001
        })
        .unwrap_or(true);

        if should_cancel {
            let _ = event.update(|ev| ev.cancelled = true);
        }
    }
}

struct ChatHandler;

impl EventHandler<PlayerChatEvent> for ChatHandler {
    async fn handle(&self, server: Server, event: EventRef<'_, PlayerChatEvent>) {
        let Ok(e) = event.get() else { return };
        let uuid = uuid_of(&e.player);
        let nick_lower = e.player.get_name().to_ascii_lowercase();
        let is_held = state::with_state(|st| st.is_held(&uuid)).unwrap_or(true);
        if is_held {
            let _ = event.update(|ev| ev.cancelled = true);
            let lang = lang_of_player(&e.player);
            send_err(&e.player, lang.chat_blocked());
            return;
        }

        let chat_tag = state::with_state(|st| {
            if !st.config.enable_chat_group_tags {
                return None;
            }
            let auth = st.authorized_by_nick.get(&nick_lower)?;
            let group = auth.study_group.trim();
            if group.is_empty() {
                return None;
            }
            let color = groups::resolve_group_color(group, &st.config.group_colors);
            Some((auth.exact_nick.clone(), group.to_string(), color))
        })
        .flatten();

        if let Some((exact_nick, study_group, color)) = chat_tag {
            let _ = event.update(|ev| ev.cancelled = true);
            tracing::info!("<chat> [{}] {}: {}", study_group, exact_nick, e.message);
            if e.recipients.is_empty() {
                for world in server.get_all_worlds() {
                    world.broadcast_system_message(
                        chat_line_component(&study_group, &exact_nick, &e.message, color),
                        false,
                    );
                }
            } else {
                for recipient in &e.recipients {
                    recipient.send_system_message(
                        chat_line_component(&study_group, &exact_nick, &e.message, color),
                        false,
                    );
                }
            }
        }
    }
}

struct CommandPreprocessHandler;

impl EventHandler<PlayerCommandPreprocessEvent> for CommandPreprocessHandler {
    async fn handle(&self, _server: Server, event: EventRef<'_, PlayerCommandPreprocessEvent>) {
        let Ok(e) = event.get() else { return };
        let uuid = uuid_of(&e.player);
        let nick = e.player.get_name();
        let raw_cmd = e.command.clone();
        let lang = lang_of_player(&e.player);

        let parsed_auth = parse_auth_command(&raw_cmd).map(|opt| opt.map(str::to_string));
        let is_held = state::with_state(|st| st.is_held(&uuid)).unwrap_or(true);

        // Always cancel `/auth` BEFORE it reaches Pumpkin's command logger so tokens stay secret!
        if let Some(maybe_token) = parsed_auth {
            let _ = event.update(|ev| ev.cancelled = true);

            if !is_held {
                send_ok(&e.player, lang.already_authenticated());
                return;
            }

            let Some(token) = maybe_token else {
                send_err(&e.player, lang.usage_auth());
                return;
            };

            let cfg_opt = state::with_state(|st| {
                let h = st.held.get_mut(&uuid)?;
                if h.verify_in_flight {
                    return None;
                }
                h.verify_in_flight = true;
                Some(st.config.clone())
            })
            .flatten();

            let Some(cfg) = cfg_opt else {
                send_info(&e.player, lang.verify_in_progress());
                return;
            };

            // Offload network I/O out of the blocking command event handler so server ticks never stall.
            scheduler::schedule_delayed_task(1, move |srv| async move {
                verify_token_task(srv, cfg, uuid, nick, token).await;
            });
            return;
        }

        // Block every other command while unauthenticated
        if is_held {
            let _ = event.update(|ev| ev.cancelled = true);
            send_err(&e.player, lang.command_blocked());
        }
    }
}

async fn verify_token_task(
    server: Server,
    cfg: PluginConfig,
    uuid: String,
    nick: String,
    token: String,
) {
    let req_body = match serde_json::to_string(&VerifyRequest {
        minecraft_nick: &nick,
        auth_token: &token,
    }) {
        Ok(b) => b,
        Err(_) => {
            state::with_state(|st| {
                if let Some(h) = st.held.get_mut(&uuid) {
                    h.verify_in_flight = false;
                }
            });
            return;
        }
    };

    let http_res = http::post_json(&cfg, "/api/internal/verify", &req_body).await;

    state::with_state(|st| {
        if let Some(h) = st.held.get_mut(&uuid) {
            h.verify_in_flight = false;
        }
    });

    let Some(player) = player_by_uuid_str(&server, &uuid) else {
        return;
    };
    let lang = lang_of_uuid(&uuid);

    match http_res {
        Ok((200, body)) => {
            if let Ok(parsed) = serde_json::from_str::<VerifyResponse>(&body) {
                if parsed.status == "authorized" {
                    complete_login(
                        &server,
                        &uuid,
                        if parsed.minecraft_nick.is_empty() {
                            nick
                        } else {
                            parsed.minecraft_nick
                        },
                        parsed.full_name,
                        parsed.study_group,
                    )
                    .await;
                    return;
                }
            }
            send_err(&player, lang.backend_unexpected());
        }
        Ok((409, body)) => {
            let expected = serde_json::from_str::<VerifyResponse>(&body)
                .map(|r| r.expected_nick)
                .unwrap_or_default();
            kick_player(&player, &lang.case_mismatch(&expected)).await;
        }
        Ok((401, _)) => {
            let should_kick = state::with_state(|st| {
                let Some(h) = st.held.get_mut(&uuid) else {
                    return false;
                };
                h.failed_attempts += 1;
                h.failed_attempts >= st.config.max_auth_attempts
            })
            .unwrap_or(false);

            if should_kick {
                kick_player(&player, lang.too_many_attempts()).await;
            } else {
                send_err(&player, lang.invalid_token());
            }
        }
        Ok((status, _)) => {
            tracing::warn!("Backend /api/internal/verify returned HTTP {status}");
            send_err(&player, lang.backend_error());
        }
        Err(err) => {
            tracing::error!("Failed to contact backend /api/internal/verify: {err}");
            send_err(&player, lang.backend_unreachable());
        }
    }
}

struct DamageHandler;

impl EventHandler<EntityDamageEvent> for DamageHandler {
    async fn handle(&self, _server: Server, event: EventRef<'_, EntityDamageEvent>) {
        let Ok(e) = event.get() else { return };
        let is_held = state::with_state(|st| {
            st.entity_to_uuid
                .get(&e.entity_id)
                .is_some_and(|uuid| st.is_held(uuid))
        })
        .unwrap_or(true);
        if is_held {
            let _ = event.update(|ev| ev.cancelled = true);
        }
    }
}

fn is_player_held(player: &Player) -> bool {
    let uuid = uuid_of(player);
    state::with_state(|st| st.is_held(&uuid)).unwrap_or(true)
}

macro_rules! block_held_event {
    ($($name:ident: $event:ty),* $(,)?) => {$(
        struct $name;

        impl EventHandler<$event> for $name {
            async fn handle(&self, _server: Server, event: EventRef<'_, $event>) {
                if event.get().is_ok_and(|e| is_player_held(&e.player)) {
                    let _ = event.update(|ev| ev.cancelled = true);
                }
            }
        }
    )*};
}

block_held_event!(
    PlaceHandler: BlockPlaceEvent,
    InteractHandler: PlayerInteractEvent,
    InteractEntityHandler: PlayerInteractEntityEvent,
    DropHandler: PlayerDropItemEvent,
    InventoryClickHandler: InventoryClickEvent,
    InventoryCreativeHandler: InventoryCreativeEvent,
    ItemHeldHandler: PlayerItemHeldEvent,
    ItemConsumeHandler: PlayerItemConsumeEvent,
    SwapHandsHandler: PlayerSwapHandsEvent,
);

struct BreakHandler;

impl EventHandler<BlockBreakEvent> for BreakHandler {
    async fn handle(&self, _server: Server, event: EventRef<'_, BlockBreakEvent>) {
        if event
            .get()
            .is_ok_and(|e| e.player.as_ref().is_some_and(is_player_held))
        {
            let _ = event.update(|ev| ev.cancelled = true);
        }
    }
}

// --- 1-Second Repeating Scheduler Tick ---

enum TickAction {
    KickTimeout { uuid: String },
    TriggerPush { uuid: String, nick: String, ip: String },
    PollPush { uuid: String, request_id: String },
}

async fn on_second_tick(server: Server) {
    let now = CURRENT_SECOND.fetch_add(1, Ordering::Relaxed) + 1;

    let (cfg, actions) = match state::with_state(|st| {
        let cfg = st.config.clone();
        let mut actions = Vec::new();

        for h in st.held.values_mut() {
            let elapsed = now.saturating_sub(h.joined_tick);
            if elapsed >= cfg.auth_timeout_secs {
                actions.push(TickAction::KickTimeout {
                    uuid: h.uuid.clone(),
                });
                continue;
            }

            if !cfg.enable_telegram_push {
                continue;
            }

            match &mut h.push_state {
                PushState::WaitingDelay if elapsed >= cfg.push_delay_secs => {
                    h.push_state = PushState::RequestInFlight;
                    actions.push(TickAction::TriggerPush {
                        uuid: h.uuid.clone(),
                        nick: h.name.clone(),
                        ip: h.ip.clone(),
                    });
                }
                PushState::Pending {
                    request_id,
                    poll_in_flight,
                } if !*poll_in_flight => {
                    *poll_in_flight = true;
                    actions.push(TickAction::PollPush {
                        uuid: h.uuid.clone(),
                        request_id: request_id.clone(),
                    });
                }
                _ => {}
            }
        }

        (cfg, actions)
    }) {
        Some(res) => res,
        None => return,
    };

    for action in actions {
        match action {
            TickAction::KickTimeout { uuid } => {
                let lang = lang_of_uuid(&uuid);
                if let Some(player) = player_by_uuid_str(&server, &uuid) {
                    kick_player(&player, lang.timeout()).await;
                }
            }
            TickAction::TriggerPush { uuid, nick, ip } => {
                handle_trigger_push(&server, &cfg, &uuid, &nick, &ip).await;
            }
            TickAction::PollPush { uuid, request_id } => {
                handle_poll_push(&server, &cfg, &uuid, &request_id).await;
            }
        }
    }
}

async fn handle_trigger_push(
    server: &Server,
    cfg: &PluginConfig,
    uuid: &str,
    nick: &str,
    ip: &str,
) {
    let Ok(body) = serde_json::to_string(&LoginRequestPayload {
        minecraft_nick: nick,
        ip,
    }) else {
        return;
    };
    let lang = lang_of_uuid(uuid);

    match http::post_json(cfg, "/api/internal/login-request", &body).await {
        Ok((200, resp_body)) => {
            if let Ok(parsed) = serde_json::from_str::<LoginRequestResponse>(&resp_body) {
                // Fast path: trusted IP session remembered within last 24h
                if parsed.status == "approved" {
                    let resolved_nick = if parsed.minecraft_nick.is_empty() {
                        nick.to_string()
                    } else {
                        parsed.minecraft_nick
                    };
                    complete_login(server, uuid, resolved_nick, parsed.full_name, parsed.study_group)
                        .await;
                    return;
                }
                if parsed.status == "push_disabled" {
                    fallback_push(uuid);
                    if let Some(player) = player_by_uuid_str(server, uuid) {
                        send_info(&player, lang.push_disabled());
                    }
                    return;
                }
                if !parsed.request_id.is_empty() {
                    state::with_state(|st| {
                        if let Some(h) = st.held.get_mut(uuid) {
                            h.push_state = PushState::Pending {
                                request_id: parsed.request_id,
                                poll_in_flight: false,
                            };
                        }
                    });
                    if let Some(player) = player_by_uuid_str(server, uuid) {
                        send_info(&player, lang.push_sent());
                    }
                    return;
                }
            }
            fallback_push(uuid);
        }
        Ok((404, _)) => {
            if let Some(player) = player_by_uuid_str(server, uuid) {
                kick_player(&player, lang.unregistered()).await;
            }
        }
        Ok((409, resp_body)) => {
            let expected = serde_json::from_str::<LoginRequestResponse>(&resp_body)
                .map(|r| r.expected_nick)
                .unwrap_or_default();
            if let Some(player) = player_by_uuid_str(server, uuid) {
                kick_player(&player, &lang.case_mismatch(&expected)).await;
            }
        }
        Ok((429, resp_body)) => {
            let retry = serde_json::from_str::<LoginRequestResponse>(&resp_body)
                .map(|r| r.retry_after)
                .unwrap_or(20);
            fallback_push(uuid);
            if let Some(player) = player_by_uuid_str(server, uuid) {
                send_info(&player, &lang.push_cooldown(retry));
            }
        }
        Ok((status, _)) => {
            tracing::warn!("Backend /api/internal/login-request returned HTTP {status}");
            fallback_push(uuid);
        }
        Err(err) => {
            tracing::error!("Failed to send Telegram push request: {err}");
            fallback_push(uuid);
        }
    }
}

fn fallback_push(uuid: &str) {
    state::with_state(|st| {
        if let Some(h) = st.held.get_mut(uuid) {
            h.push_state = PushState::FallbackOnly;
        }
    });
}

async fn handle_poll_push(
    server: &Server,
    cfg: &PluginConfig,
    uuid: &str,
    request_id: &str,
) {
    let path = format!("/api/internal/login-status/{request_id}");
    match http::get_json(cfg, &path).await {
        Ok((200, resp_body)) => {
            let Ok(parsed) = serde_json::from_str::<LoginStatusResponse>(&resp_body) else {
                clear_poll_in_flight(uuid);
                return;
            };

            match parsed.status.as_str() {
                "approved" => {
                    let fallback_nick = state::with_state(|st| {
                        st.held.get(uuid).map(|h| h.name.clone())
                    })
                    .flatten()
                    .unwrap_or_default();
                    let nick = if parsed.minecraft_nick.is_empty() {
                        fallback_nick
                    } else {
                        parsed.minecraft_nick
                    };
                    complete_login(server, uuid, nick, parsed.full_name, parsed.study_group).await;
                }
                "denied" => {
                    let lang = lang_of_uuid(uuid);
                    if let Some(player) = player_by_uuid_str(server, uuid) {
                        kick_player(&player, lang.denied_in_telegram()).await;
                    }
                }
                "expired" | "consumed" => {
                    fallback_push(uuid);
                }
                _ => {
                    clear_poll_in_flight(uuid);
                }
            }
        }
        Ok((404, _)) => {
            fallback_push(uuid);
        }
        _ => {
            clear_poll_in_flight(uuid);
        }
    }
}

fn clear_poll_in_flight(uuid: &str) {
    state::with_state(|st| {
        if let Some(h) = st.held.get_mut(uuid) {
            if let PushState::Pending {
                poll_in_flight, ..
            } = &mut h.push_state
            {
                *poll_in_flight = false;
            }
        }
    });
}
