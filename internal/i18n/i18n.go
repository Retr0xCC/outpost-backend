package i18n

import (
	"fmt"
	"strings"
)

const (
	LangRU      = "ru"
	LangEN      = "en"
	DefaultLang = LangRU
)

// ResolveLanguage determines the language code based on the Telegram client's language code.
// Falls back to "ru" if code is empty or starts with "ru", otherwise "en".
func ResolveLanguage(tgLangCode string) string {
	code := strings.ToLower(strings.TrimSpace(tgLangCode))
	if strings.HasPrefix(code, "ru") {
		return "ru"
	}
	if code != "" {
		return "en"
	}
	return "ru"
}

// NormalizeLang is an alias for ResolveLanguage for backwards compatibility.
func NormalizeLang(code string) string {
	return ResolveLanguage(code)
}

var translations = map[string]map[string]string{
	LangRU: {
		// Buttons
		"btn_profile":       "👤 Профиль",
		"btn_link":          "🎟 Привязать аккаунт",
		"btn_status":        "📊 Статус сервера",
		"btn_lang":          "🌐 English",
		"btn_language":      "🌐 English",
		"btn_unlink":        "✕ Отвязать аккаунт",
		"btn_login_approve":    "✅ Войти",
		"btn_login_approve_ip": "⏱ Войти и запомнить IP (24ч)",
		"btn_login_deny":       "❌ Отклонить",
		"btn_clear_trusted_ip": "🔒 Сбросить доверенные IP",
		"btn_refresh_group":    "🔄 Обновить группу",
		"btn_push_disable":     "🔕 Отключить Push-вход",
		"btn_push_enable":      "🔔 Включить Push-вход",
		"btn_admin":            "🛡 Админ-панель",
		"btn_auth_orioks":      "🔵 МИЭТ (ОРИОКС)",
		"btn_auth_cu":          "⚫ ЦУ (Central University)",
		"btn_auth_invite":      "🎟 Инвайт-код",

		// Provider selection & CU / Invite flows
		"link_provider_prompt": "Выберите способ верификации аккаунта:\n\n" +
			"• 🔵 <b>МИЭТ (ОРИОКС)</b> — для студентов МИЭТ по логину/паролю или токену\n" +
			"• ⚫ <b>ЦУ (Central University)</b> — одноразовая проверка через <code>bff.cookie</code> LMS\n" +
			"• 🎟 <b>Инвайт-код</b> — по одноразовому коду от администратора",
		"cu_prompt": "<b>Авторизация через ЦУ (Central University)</b>\n\n" +
			"1. Откройте <a href=\"https://my.centraluniversity.ru\">my.centraluniversity.ru</a> и войдите в LMS.\n" +
			"2. Откройте DevTools (<code>F12</code>) → <b>Application</b> (или <b>Storage</b>) → <b>Cookies</b> → <code>https://my.centraluniversity.ru</code>.\n" +
			"3. Скопируйте значение куки <code>bff.cookie</code> и отправьте его сюда.\n\n" +
			"<i>Сообщение удаляется сразу после проверки, а сама кука НЕ сохраняется в базе.</i>",
		"cu_verifying":         "Проверка профиля в LMS Центрального университета...",
		"err_cu_invalid":       "✕ Недействительная или просроченная кука <code>bff.cookie</code>. Обновите страницу LMS и попробуйте снова.",
		"err_cu_not_enrolled":  "✕ В профиле ЦУ не указан год зачисления (нет активного статуса студента).",
		"err_cu_api":           "✕ LMS Центрального университета временно недоступна. Попробуйте позже.",
		"err_cu_twink":         "✕ Этот аккаунт ЦУ уже привязан к другому Telegram-аккаунту.",
		"cu_success_prompt_nick": "Аккаунт ЦУ верифицирован:\n" +
			"• Тег: <code>%s</code>\n\n" +
			"Введите никнейм Minecraft (3–16 символов, латиница, цифры, _):",
		"invite_prompt": "<b>Вход по инвайт-коду</b>\n\n" +
			"Отправьте одноразовый инвайт-код, выданный администратором (например, <code>OUTPOST-XXXX-XXXX</code>):",
		"err_invite_not_found": "✕ Инвайт-код не найден. Проверьте написание или обратитесь к администратору.",
		"err_invite_used":      "✕ Этот инвайт-код уже был использован.",
		"invite_success_prompt_nick": "Инвайт-код активирован!\n" +
			"• Тег: <code>%s</code>\n\n" +
			"Введите никнейм Minecraft (3–16 символов, латиница, цифры, _):",
		"invite_success_no_tag_prompt_nick": "Инвайт-код активирован!\n\n" +
			"Введите никнейм Minecraft (3–16 символов, латиница, цифры, _):",
		"unlink_confirm_prompt_external": "Подтверждение отвязки аккаунта\n\n" +
			"• Доступ к игровому серверу будет заблокирован\n" +
			"• Auth-токен будет аннулирован\n" +
			"• Данные профиля будут удалены из базы\n\n" +
			"Для подтверждения отправьте: `CONFIRM`\n" +
			"Для отмены отправьте `/start`",
		"unlink_success_external": "Аккаунт успешно отвязан.\n\n" +
			"• Данные профиля удалены из базы сервера.\n\n" +
			"Вы можете привязать аккаунт заново в любой момент.",
		"admin_denied": "✕ Недостаточно прав для доступа к админ-панели.",

		// Status strings
		"status_unauthorized":   "Не авторизован",
		"status_not_registered": "Не привязан",

		// Guest menu message
		"guest_welcome": "%s\n\n" +
			"• Статус: Не авторизован\n" +
			"• Telegram ID: <code>%d</code>\n\n" +
			"Используйте меню ниже для привязки аккаунта.",

		// Authorized menu message
		"authorized_welcome": "%s\n\n" +
			"• Группа / тег: <code>%s</code>\n" +
			"• Никнейм: <code>%s</code>\n" +
			"• Auth-токен: <code>%s</code>\n" +
			"• Сервер: <code>%s</code>\n\n" +
			"При входе в игру подтвердите запрос кнопкой в Telegram\n" +
			"или выполните команду:\n" +
			"<code>/auth %s</code>\n\n" +
			"Используйте меню ниже для навигации.",

		// Profile Summary
		"profile_summary": "Профиль игрока\n\n" +
			"• Группа / тег: <code>%s</code>\n" +
			"• Никнейм: <code>%s</code>\n" +
			"• Auth-токен: <code>%s</code>\n" +
			"• Сервер: <code>%s</code>\n" +
			"• Telegram ID: <code>%d</code>\n\n" +
			"Резервная команда для входа:\n" +
			"<code>/auth %s</code>",

		// Server Status
		"status_checking": "Запрос статуса сервера...",
		"status_online_detailed": "Сервер: `%s`\n" +
			"• Статус: Онлайн (%d мс)\n" +
			"• Игроки: %d / %d\n" +
			"• Проверено: %s",
		"status_online_detailed_ver": "Сервер: `%s`\n" +
			"• Статус: Онлайн (%d мс)\n" +
			"• Версия: `%s`\n" +
			"• Игроки: %d / %d\n" +
			"• Проверено: %s",
		"status_online_tcp": "Сервер: `%s`\n" +
			"• Статус: Онлайн (TCP доступен, %d мс)\n" +
			"• Проверено: %s",
		"status_offline": "Сервер: `%s`\n" +
			"• Статус: Офлайн\n" +
			"• Проверено: %s",

		// Language toggle feedback
		"lang_switched": "Язык интерфейса изменен на русский.",

		// Registration & ORIOKS auth
		"already_linked": "Аккаунт уже привязан к никнейму `%s`.",
		"awaiting_nick_prompt": "Верификация подтверждена.\n\n" +
			"Введите никнейм Minecraft (3–16 символов, латиница, цифры, `_`):",
		"orioks_prompt": "Авторизация через ОРИОКС\n\n" +
			"Отправьте учетные данные в формате:\n" +
			"`номер_зачетки:пароль`\n" +
			"(например, `8120843:password`)\n\n" +
			"Либо отправьте существующий 32-значный токен.\n\n" +
			"Сообщение удаляется сразу, временный токен ОРИОКС немедленно отзывается после проверки и в базе не хранится.",

		"orioks_refresh_prompt": "Обновление учебной группы (ОРИОКС)\n\n" +
			"Отправьте `номер_зачетки:пароль` или 32-значный токен от **вашего** аккаунта ОРИОКС.\n" +
			"Никнейм и auth-токен не изменятся; временный ключ ОРИОКС сразу отзывается после проверки.\n\n" +
			"Для отмены отправьте `/start`.",
		"refresh_group_mismatch": "✕ Это другой аккаунт (не совпадает с привязанным к вашему профилю).",
		"refresh_group_success":  "✅ Группа / тег обновлены: <code>%s</code>.\nНовый тег появится в игре при следующем входе.",
		"orioks_revoke_warn":     "\n\n⚠️ <i>Не удалось подтвердить отзыв временного токена в ОРИОКС из-за сбоя API — при необходимости проверьте активные токены в ЛК ОРИОКС.</i>",

		"orioks_verifying":        "Проверка учетных данных в ОРИОКС...",
		"err_invalid_format":      "✕ Неверный формат. Отправьте данные в виде `логин:пароль` или 32-значный токен.",
		"err_invalid_credentials": "✕ Неверный логин или пароль ОРИОКС. Повторите попытку или отправьте /start.",
		"err_token_limit":         "✕ Превышен лимит токенов в ОРИОКС (максимум 8). Отправьте ранее созданный 32-значный токен.",
		"err_invalid_token":       "✕ Недействительный или отозванный токен ОРИОКС.",
		"err_orioks_api":          "✕ Сервис ОРИОКС временно недоступен. Повторите попытку позже.",
		"err_db":                  "✕ Внутренняя ошибка базы данных.",
		"err_twink_detected":      "Данный студенческий билет уже привязан к другому Telegram-аккаунту.",
		"orioks_success_prompt_nick": "Аккаунт верифицирован:\n" +
			"• Группа: <code>%s</code>\n" +
			"• Зачетка: <code>%s</code>\n\n" +
			"Введите никнейм Minecraft (3–16 символов, латиница, цифры, _):",

		// Minecraft Nickname
		"err_nick_format": "✕ Недопустимый никнейм. Разрешены 3–16 символов (латинские буквы, цифры, `_`).",
		"err_nick_taken":  "✕ Никнейм `%s` уже занят. Введите другой никнейм:",
		"registration_complete": "Регистрация завершена\n\n" +
			"• Никнейм: <code>%s</code>\n" +
			"• Auth-токен: <code>%s</code>\n" +
			"• Сервер: <code>%s</code>\n\n" +
			"Подключитесь к серверу и подтвердите вход в Telegram или выполните:\n" +
			"<code>/auth %s</code>",
		"registration_success": "Регистрация завершена\n\n" +
			"• Никнейм: <code>%s</code>\n" +
			"• Auth-токен: <code>%s</code>\n" +
			"• Сервер: <code>%s</code>\n\n" +
			"Подключитесь к серверу и подтвердите вход в Telegram или выполните:\n" +
			"<code>/auth %s</code>",

		// Mojang verification notice & actions
		"mojang_warn_notice":   "Предупреждение\nНикнейм `%s` зарегистрирован в базе данных Mojang/Microsoft.\n\nЕсли эта лицензия вам не принадлежит, рекомендуется выбрать другой никнейм.",
		"btn_mojang_continue":  "✅ Продолжить",
		"btn_mojang_change":    "🔄 Изменить",
		"mojang_prompt_change": "Введите другой никнейм Minecraft (3–16 символов, латиница, цифры, `_`):",

		// Telegram Push Login Confirmation
		"login_push_prompt": "Запрос на вход в игру\n\n" +
			"• Никнейм: <code>%s</code>\n" +
			"• IP: <code>%s</code>\n\n" +
			"Если это вы — подтвердите вход:",
		"login_push_approved":    "✅ Вход для <code>%s</code> подтверждён.",
		"login_push_approved_ip": "✅ Вход для <code>%s</code> подтверждён.\nIP <code>%s</code> запомнен на 24ч.",
		"login_push_denied":      "❌ Вход для <code>%s</code> отклонён (IP заблокирован на 10 мин).",
		"login_push_expired":     "⏱ Запрос на вход уже истёк или обработан.",
		"push_toggled_off":       "🔕 Telegram Push-уведомления отключены. Вход на сервер теперь только по <code>/auth &lt;токен&gt;</code>.",
		"push_toggled_on":        "🔔 Telegram Push-уведомления снова включены.",
		"trusted_ip_cleared":     "🔒 Все доверенные IP-сессии сброшены (%d).",
		"trusted_ip_none":        "Активных доверенных IP-сессий нет.",

		// Unlink flow
		"unlink_not_linked": "✕ Активная привязка аккаунта отсутствует.",
		"unlink_confirm_prompt": "Подтверждение отвязки аккаунта\n\n" +
			"• Доступ к игровому серверу будет заблокирован\n" +
			"• Auth-токен будет аннулирован\n" +
			"• Токен доступа ОРИОКС будет удален\n\n" +
			"Для подтверждения отправьте: `CONFIRM`\n" +
			"Для отмены отправьте `/start`",
		"unlink_progress":   "Аннулирование токена в ОРИОКС...",
		"unlink_err_orioks": "✕ Не удалось аннулировать токен в ОРИОКС. Отвязка аккаунта отменена.",
		"unlink_success": "Аккаунт успешно отвязан.\n\n" +
			"• Токен ОРИОКС аннулирован.\n" +
			"• Данные профиля удалены из базы сервера.\n\n" +
			"Вы можете привязать аккаунт заново в любой момент.",
		"unlink_cancelled":    "✕ Отвязка аккаунта отменена.",
		"err_unknown_command": "Неизвестная команда. Введите /start для открытия меню.",
	},

	LangEN: {
		// Buttons
		"btn_profile":       "👤 Profile",
		"btn_link":          "🎟 Link Account",
		"btn_status":        "📊 Server Status",
		"btn_lang":          "🌐 Русский",
		"btn_language":      "🌐 Русский",
		"btn_unlink":        "✕ Unlink Account",
		"btn_login_approve":    "✅ Approve",
		"btn_login_approve_ip": "⏱ Approve & Remember IP (24h)",
		"btn_login_deny":       "❌ Deny",
		"btn_clear_trusted_ip": "🔒 Clear Trusted IPs",
		"btn_refresh_group":    "🔄 Refresh Group",
		"btn_push_disable":     "🔕 Disable Push Login",
		"btn_push_enable":      "🔔 Enable Push Login",
		"btn_admin":            "🛡 Admin Panel",
		"btn_auth_orioks":      "🔵 MIET (ORIOKS)",
		"btn_auth_cu":          "⚫ Central University (LMS)",
		"btn_auth_invite":      "🎟 Invite Code",

		// Provider selection & CU / Invite flows
		"link_provider_prompt": "Choose your verification method:\n\n" +
			"• 🔵 <b>MIET (ORIOKS)</b> — for MIET students via credentials or 32-char token\n" +
			"• ⚫ <b>Central University</b> — one-time verification via LMS <code>bff.cookie</code>\n" +
			"• 🎟 <b>Invite Code</b> — single-use code issued by an administrator",
		"cu_prompt": "<b>Central University LMS Verification</b>\n\n" +
			"1. Open <a href=\"https://my.centraluniversity.ru\">my.centraluniversity.ru</a> and sign in.\n" +
			"2. Open DevTools (<code>F12</code>) → <b>Application</b> (or <b>Storage</b>) → <b>Cookies</b> → <code>https://my.centraluniversity.ru</code>.\n" +
			"3. Copy the value of <code>bff.cookie</code> and send it here.\n\n" +
			"<i>Your message is deleted immediately and the cookie is NEVER stored in the database.</i>",
		"cu_verifying":         "Verifying profile with Central University LMS...",
		"err_cu_invalid":       "✕ Invalid or expired <code>bff.cookie</code>. Refresh the LMS page and try again.",
		"err_cu_not_enrolled":  "✕ Central University profile has no active enrollment year.",
		"err_cu_api":           "✕ Central University LMS is temporarily unreachable. Please try again later.",
		"err_cu_twink":         "✕ This Central University account is already linked to another Telegram account.",
		"cu_success_prompt_nick": "Central University account verified:\n" +
			"• Tag: <code>%s</code>\n\n" +
			"Enter your Minecraft nickname (3–16 characters, alphanumeric, _):",
		"invite_prompt": "<b>Invite Code Redemption</b>\n\n" +
			"Send the single-use invite code issued by an administrator (e.g. <code>OUTPOST-XXXX-XXXX</code>):",
		"err_invite_not_found": "✕ Invite code not found. Check spelling or contact an administrator.",
		"err_invite_used":      "✕ This invite code has already been used.",
		"invite_success_prompt_nick": "Invite code redeemed!\n" +
			"• Tag: <code>%s</code>\n\n" +
			"Enter your Minecraft nickname (3–16 characters, alphanumeric, _):",
		"invite_success_no_tag_prompt_nick": "Invite code redeemed!\n\n" +
			"Enter your Minecraft nickname (3–16 characters, alphanumeric, _):",
		"unlink_confirm_prompt_external": "Confirm Account Unlinking\n\n" +
			"• Access to the game server will be revoked\n" +
			"• Auth token will be invalidated\n" +
			"• Profile data will be removed from the database\n\n" +
			"To confirm, send: `CONFIRM`\n" +
			"To cancel, send `/start`",
		"unlink_success_external": "Account unlinked successfully.\n\n" +
			"• Profile data removed from server database.\n\n" +
			"You may link your account again at any time.",
		"admin_denied": "✕ You do not have permission to access the admin panel.",

		// Status strings
		"status_unauthorized":   "Unauthorized",
		"status_not_registered": "Not registered",

		// Guest menu message
		"guest_welcome": "%s\n\n" +
			"• Status: Unauthorized\n" +
			"• Telegram ID: <code>%d</code>\n\n" +
			"Use the menu below to link your account.",

		// Authorized menu message
		"authorized_welcome": "%s\n\n" +
			"• Group / Tag: <code>%s</code>\n" +
			"• Nickname: <code>%s</code>\n" +
			"• Auth Token: <code>%s</code>\n" +
			"• Server: <code>%s</code>\n\n" +
			"Approve your login via Telegram push on join,\n" +
			"or run in-game:\n" +
			"<code>/auth %s</code>\n\n" +
			"Use the menu below to navigate.",

		// Profile Summary
		"profile_summary": "Player Profile\n\n" +
			"• Group / Tag: <code>%s</code>\n" +
			"• Nickname: <code>%s</code>\n" +
			"• Auth Token: <code>%s</code>\n" +
			"• Server: <code>%s</code>\n" +
			"• Telegram ID: <code>%d</code>\n\n" +
			"Fallback login command:\n" +
			"<code>/auth %s</code>",

		// Server Status
		"status_checking": "Checking server status...",
		"status_online_detailed": "Server: `%s`\n" +
			"• Status: Online (%d ms)\n" +
			"• Players: %d / %d\n" +
			"• Checked: %s",
		"status_online_detailed_ver": "Server: `%s`\n" +
			"• Status: Online (%d ms)\n" +
			"• Version: `%s`\n" +
			"• Players: %d / %d\n" +
			"• Checked: %s",
		"status_online_tcp": "Server: `%s`\n" +
			"• Status: Online (TCP accessible, %d ms)\n" +
			"• Checked: %s",
		"status_offline": "Server: `%s`\n" +
			"• Status: Offline\n" +
			"• Checked: %s",

		// Language toggle feedback
		"lang_switched": "Interface language switched to English.",

		// Registration & ORIOKS auth
		"already_linked": "Account is already linked to nickname `%s`.",
		"awaiting_nick_prompt": "Verification confirmed.\n\n" +
			"Enter your Minecraft nickname (3–16 characters, alphanumeric, `_`):",
		"orioks_prompt": "ORIOKS Authorization\n\n" +
			"Send your ORIOKS credentials in the format:\n" +
			"`record_book_id:password`\n" +
			"(e.g., `8120843:password`)\n\n" +
			"Or send an existing 32-character token.\n\n" +
			"Your message is deleted immediately; temporary ORIOKS tokens are revoked right after verification and never stored.",

		"orioks_refresh_prompt": "Refresh Study Group (ORIOKS)\n\n" +
			"Send `record_book_id:password` or a 32-character token from **your** ORIOKS account.\n" +
			"Your nickname and auth token remain unchanged; temporary ORIOKS tokens are revoked immediately.\n\n" +
			"Send `/start` to cancel.",
		"refresh_group_mismatch": "✕ This account does not match your linked profile.",
		"refresh_group_success":  "✅ Group / tag updated: <code>%s</code>.\nThe new tag will appear in-game on your next join.",
		"orioks_revoke_warn":     "\n\n⚠️ <i>Could not confirm revocation of the temporary ORIOKS token due to an API glitch — check your active tokens in ORIOKS if needed.</i>",

		"orioks_verifying":        "Verifying credentials with ORIOKS...",
		"err_invalid_format":      "✕ Invalid format. Send credentials as `login:password` or a 32-character token.",
		"err_invalid_credentials": "✕ Invalid ORIOKS login or password. Try again or send /start.",
		"err_token_limit":         "✕ ORIOKS token quota exceeded (maximum 8). Send a previously generated 32-character token.",
		"err_invalid_token":       "✕ Invalid or revoked ORIOKS token.",
		"err_orioks_api":          "✕ ORIOKS service temporarily unavailable. Please try again later.",
		"err_db":                  "✕ Internal database error.",
		"err_twink_detected":      "This student ID is already linked to another Telegram account.",
		"orioks_success_prompt_nick": "Account verified:\n" +
			"• Group: <code>%s</code>\n" +
			"• Record Book: <code>%s</code>\n\n" +
			"Enter your Minecraft nickname (3–16 characters, alphanumeric, _):",

		// Minecraft Nickname
		"err_nick_format": "✕ Invalid nickname. Allowed: 3–16 characters (alphanumeric and `_`).",
		"err_nick_taken":  "✕ Nickname `%s` is already taken. Enter a different nickname:",
		"registration_complete": "Registration complete\n\n" +
			"• Nickname: <code>%s</code>\n" +
			"• Auth Token: <code>%s</code>\n" +
			"• Server: <code>%s</code>\n\n" +
			"Connect to the server and approve in Telegram, or run:\n" +
			"<code>/auth %s</code>",
		"registration_success": "Registration complete\n\n" +
			"• Nickname: <code>%s</code>\n" +
			"• Auth Token: <code>%s</code>\n" +
			"• Server: <code>%s</code>\n\n" +
			"Connect to the server and approve in Telegram, or run:\n" +
			"<code>/auth %s</code>",

		// Mojang verification notice & actions
		"mojang_warn_notice":   "Notice\nNickname `%s` is registered in the Mojang/Microsoft database.\n\nIf you do not own this license, it is recommended to choose a different nickname.",
		"btn_mojang_continue":  "✅ Continue",
		"btn_mojang_change":    "🔄 Change",
		"mojang_prompt_change": "Enter a different Minecraft nickname (3–16 characters, alphanumeric, `_`):",

		// Telegram Push Login Confirmation
		"login_push_prompt": "Game Login Request\n\n" +
			"• Nickname: <code>%s</code>\n" +
			"• IP: <code>%s</code>\n\n" +
			"If this is you, approve the login below:",
		"login_push_approved":    "✅ Login approved for <code>%s</code>.",
		"login_push_approved_ip": "✅ Login approved for <code>%s</code>.\nIP <code>%s</code> remembered for 24h.",
		"login_push_denied":      "❌ Login denied for <code>%s</code> (IP blocked for 10m).",
		"login_push_expired":     "⏱ Login request has expired or was already handled.",
		"push_toggled_off":       "🔕 Telegram Push login disabled. Sign in using <code>/auth &lt;token&gt;</code>.",
		"push_toggled_on":        "🔔 Telegram Push login enabled.",
		"trusted_ip_cleared":     "🔒 Cleared all trusted IP sessions (%d).",
		"trusted_ip_none":        "No active trusted IP sessions found.",

		// Unlink flow
		"unlink_not_linked": "✕ No active account linkage found.",
		"unlink_confirm_prompt": "Confirm Account Unlinking\n\n" +
			"• Access to the game server will be revoked\n" +
			"• Auth token will be invalidated\n" +
			"• ORIOKS token will be revoked\n\n" +
			"To confirm, send: `CONFIRM`\n" +
			"To cancel, send `/start`",
		"unlink_progress":   "Revoking token in ORIOKS...",
		"unlink_err_orioks": "✕ Failed to revoke token in ORIOKS. Unlinking cancelled.",
		"unlink_success": "Account unlinked successfully.\n\n" +
			"• ORIOKS token revoked.\n" +
			"• Profile data removed from server database.\n\n" +
			"You may link your account again at any time.",
		"unlink_cancelled":    "✕ Account unlinking cancelled.",
		"err_unknown_command": "Unknown command. Type /start to open the menu.",
	},
}

// T formats and returns a localized string by key and optional arguments.
func T(lang string, key string, args ...any) string {
	normalized := ResolveLanguage(lang)
	set, ok := translations[normalized]
	if !ok {
		set = translations[DefaultLang]
	}

	msg, ok := set[key]
	if !ok {
		if fallbackSet, exists := translations[DefaultLang]; exists {
			msg, ok = fallbackSet[key]
		}
	}

	if !ok {
		return key
	}

	if len(args) > 0 {
		return fmt.Sprintf(msg, args...)
	}
	return msg
}
