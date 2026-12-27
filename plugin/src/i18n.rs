//! Bilingual RU/EN in-game messages driven by the Minecraft client's locale (`player.get_locale()`).

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Lang {
    Ru,
    En,
}

impl Lang {
    /// Resolves a Minecraft locale string (e.g. `"ru_ru"`, `"en_us"`) to RU or EN.
    pub fn from_locale(locale: &str) -> Self {
        let lower = locale.trim().to_ascii_lowercase();
        if lower.starts_with("ru") {
            Self::Ru
        } else {
            Self::En
        }
    }

    pub fn already_online_bilingual() -> &'static str {
        "[Auth] Этот никнейм уже на сервере.\nThis nickname is already online on the server."
    }

    pub fn initializing(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Плагин авторизации ещё загружается. Попробуйте через пару секунд.",
            Self::En => "[Auth] Authentication plugin is still initializing. Please try again.",
        }
    }

    pub fn auth_required(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Для входа на сервер требуется авторизация.",
            Self::En => "[Auth] Authentication required before playing.",
        }
    }

    pub fn join_prompt_push(self, timeout_secs: u64) -> String {
        match self {
            Self::Ru => format!(
                "[Auth] Подтвердите вход в Telegram или введите /auth <токен> (таймаут {timeout_secs}с)."
            ),
            Self::En => format!(
                "[Auth] Approve the login notification in Telegram or run /auth <token> ({timeout_secs}s timeout)."
            ),
        }
    }

    pub fn join_prompt_token_only(self, timeout_secs: u64) -> String {
        match self {
            Self::Ru => format!("[Auth] Введите /auth <токен> в течение {timeout_secs}с для входа."),
            Self::En => format!("[Auth] Run /auth <token> within {timeout_secs}s to enter."),
        }
    }

    pub fn push_sent(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Запрос на вход отправлен в Telegram. Нажмите «Войти».",
            Self::En => "[Auth] Login confirmation sent to your Telegram. Tap Approve to enter.",
        }
    }

    pub fn push_disabled(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Telegram Push отключён в профиле. Введите /auth <токен>.",
            Self::En => "[Auth] Telegram Push is disabled in your profile. Run /auth <token>.",
        }
    }

    pub fn push_cooldown(self, retry_secs: u64) -> String {
        match self {
            Self::Ru => format!(
                "[Auth] Задержка перед повторным пушем в Telegram ({retry_secs}с). Можно войти сразу через /auth <токен>."
            ),
            Self::En => format!(
                "[Auth] Telegram push cooldown ({retry_secs}s). Use /auth <token> to sign in immediately."
            ),
        }
    }

    pub fn welcome_prefix(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Добро пожаловать, ",
            Self::En => "[Auth] Welcome, ",
        }
    }

    pub fn welcome(self, nick: &str, group: &str) -> String {
        match (self, group.is_empty()) {
            (Self::Ru, true) => format!("[Auth] Добро пожаловать, {nick}!"),
            (Self::Ru, false) => format!("[Auth] Добро пожаловать, [{group}] {nick}!"),
            (Self::En, true) => format!("[Auth] Welcome, {nick}!"),
            (Self::En, false) => format!("[Auth] Welcome, [{group}] {nick}!"),
        }
    }

    pub fn already_authenticated(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Вы уже авторизованы.",
            Self::En => "[Auth] You are already authenticated.",
        }
    }

    pub fn usage_auth(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Использование: /auth <токен>",
            Self::En => "[Auth] Usage: /auth <token>",
        }
    }

    pub fn verify_in_progress(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Проверка токена уже выполняется...",
            Self::En => "[Auth] Verification already in progress...",
        }
    }

    pub fn chat_blocked(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Авторизуйтесь перед отправкой сообщений в чат.",
            Self::En => "[Auth] Please authenticate before chatting.",
        }
    }

    pub fn command_blocked(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Сначала подтвердите вход в Telegram или введите /auth <токен>.",
            Self::En => "[Auth] Please approve login in Telegram or run /auth <token> first.",
        }
    }

    pub fn invalid_token(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Неверный токен или незарегистрированный никнейм.",
            Self::En => "[Auth] Invalid token or unregistered nickname.",
        }
    }

    pub fn too_many_attempts(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Слишком много неудачных попыток авторизации.",
            Self::En => "[Auth] Too many failed authentication attempts.",
        }
    }

    pub fn case_mismatch(self, expected: &str) -> String {
        match (self, expected.is_empty()) {
            (Self::Ru, true) => {
                "[Auth] Неверный регистр букв в никнейме. Перезайдите с точным регистром."
                    .to_string()
            }
            (Self::Ru, false) => {
                format!("[Auth] Неверный регистр никнейма. Перезайдите точно под ником: {expected}")
            }
            (Self::En, true) => {
                "[Auth] Nickname case mismatch. Please reconnect with exact registered casing."
                    .to_string()
            }
            (Self::En, false) => {
                format!("[Auth] Nickname case mismatch. Reconnect using exact nickname: {expected}")
            }
        }
    }

    pub fn unregistered(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Никнейм не зарегистрирован. Сначала привяжите аккаунт в Telegram-боте.",
            Self::En => "[Auth] Nickname is not registered. Link your account in the Telegram bot first.",
        }
    }

    pub fn timeout(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Время авторизации истекло. Переподключитесь к серверу.",
            Self::En => "[Auth] Authentication timed out. Please reconnect.",
        }
    }

    pub fn denied_in_telegram(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Вход был отклонён в Telegram.",
            Self::En => "[Auth] Login request was denied in Telegram.",
        }
    }

    pub fn backend_unexpected(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Некорректный ответ сервера авторизации.",
            Self::En => "[Auth] Unexpected response from auth backend.",
        }
    }

    pub fn backend_error(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Ошибка сервиса авторизации. Попробуйте ещё раз.",
            Self::En => "[Auth] Authentication service error. Please try again.",
        }
    }

    pub fn backend_unreachable(self) -> &'static str {
        match self {
            Self::Ru => "[Auth] Сервис авторизации временно недоступен.",
            Self::En => "[Auth] Authentication service is temporarily unreachable.",
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn resolves_minecraft_locales() {
        assert_eq!(Lang::from_locale("ru_ru"), Lang::Ru);
        assert_eq!(Lang::from_locale("RU_RU"), Lang::Ru);
        assert_eq!(Lang::from_locale("ru"), Lang::Ru);
        assert_eq!(Lang::from_locale("en_us"), Lang::En);
        assert_eq!(Lang::from_locale("en_gb"), Lang::En);
        assert_eq!(Lang::from_locale("de_de"), Lang::En);
        assert_eq!(Lang::from_locale(""), Lang::En);
    }

    #[test]
    fn formats_welcome_and_case_mismatch() {
        assert_eq!(Lang::Ru.welcome("Retr0", "P-11"), "[Auth] Добро пожаловать, [P-11] Retr0!");
        assert_eq!(Lang::En.welcome("Retr0", ""), "[Auth] Welcome, Retr0!");
        assert!(Lang::Ru.case_mismatch("Retr0").contains("Retr0"));
        assert!(Lang::En.case_mismatch("Retr0").contains("Retr0"));
    }
}
