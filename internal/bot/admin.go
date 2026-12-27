package bot

import (
	"crypto/rand"
	"fmt"
	"html"
	"log"
	"math/big"
	"strconv"
	"strings"

	"github.com/Retr0xCC/outpost-backend/internal/i18n"
	"github.com/Retr0xCC/outpost-backend/internal/storage"
	tele "gopkg.in/telebot.v3"
)

const (
	adminUsersPerPage   = 8
	adminInvitesPerPage = 8
	inviteAlphabet      = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

func (s *Service) registerAdminHandlers() {
	s.bot.Handle(&tele.Btn{Unique: "adm_home"}, s.handleAdminHomeCb)
	s.bot.Handle(&tele.Btn{Unique: "adm_users"}, s.handleAdminUsersCb)
	s.bot.Handle(&tele.Btn{Unique: "adm_user"}, s.handleAdminUserCardCb)
	s.bot.Handle(&tele.Btn{Unique: "adm_u_tag"}, s.handleAdminEditTagPromptCb)
	s.bot.Handle(&tele.Btn{Unique: "adm_u_ip"}, s.handleAdminClearUserIPCb)
	s.bot.Handle(&tele.Btn{Unique: "adm_u_del"}, s.handleAdminDeleteUserConfirmCb)
	s.bot.Handle(&tele.Btn{Unique: "adm_u_del_ok"}, s.handleAdminDeleteUserExecCb)
	s.bot.Handle(&tele.Btn{Unique: "adm_search"}, s.handleAdminSearchPromptCb)
	s.bot.Handle(&tele.Btn{Unique: "adm_invites"}, s.handleAdminInvitesCb)
	s.bot.Handle(&tele.Btn{Unique: "adm_inv_new"}, s.handleAdminNewInviteMenuCb)
	s.bot.Handle(&tele.Btn{Unique: "adm_inv_pre"}, s.handleAdminPresetInviteCb)
	s.bot.Handle(&tele.Btn{Unique: "adm_inv_custom"}, s.handleAdminCustomInvitePromptCb)
	s.bot.Handle(&tele.Btn{Unique: "adm_inv_del"}, s.handleAdminDeleteInviteCb)
}

func (s *Service) setAdminEditTarget(adminID, targetTgID int64) {
	s.stateMutex.Lock()
	defer s.stateMutex.Unlock()
	s.adminEditTarget[adminID] = targetTgID
}

func (s *Service) getAdminEditTarget(adminID int64) (int64, bool) {
	s.stateMutex.RLock()
	defer s.stateMutex.RUnlock()
	v, ok := s.adminEditTarget[adminID]
	return v, ok
}

func (s *Service) requireAdmin(c tele.Context, isCallback bool) bool {
	if isCallback {
		_ = c.Respond()
	}
	tgID := c.Sender().ID
	if !s.cfg.IsAdmin(tgID) {
		lang := s.getLanguage(tgID, c.Sender().LanguageCode)
		_ = c.Send(i18n.T(lang, "admin_denied"))
		return false
	}
	return true
}

func providerLabel(provider string) string {
	switch provider {
	case storage.ProviderOrioks:
		return "🔵 МИЭТ"
	case storage.ProviderCU:
		return "⚫ ЦУ"
	case storage.ProviderInvite:
		return "🎟 Инвайт"
	default:
		return provider
	}
}

func generateInviteCode() (string, error) {
	max := big.NewInt(int64(len(inviteAlphabet)))
	part := func(n int) (string, error) {
		buf := make([]byte, n)
		for i := range buf {
			num, err := rand.Int(rand.Reader, max)
			if err != nil {
				return "", err
			}
			buf[i] = inviteAlphabet[num.Int64()]
		}
		return string(buf), nil
	}
	p1, err := part(4)
	if err != nil {
		return "", err
	}
	p2, err := part(4)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("OUTPOST-%s-%s", p1, p2), nil
}

func (s *Service) createUniqueInvite(tag, note string, createdBy int64) (string, error) {
	const maxAttempts = 5
	var lastErr error
	for range maxAttempts {
		code, err := generateInviteCode()
		if err != nil {
			return "", err
		}
		if err := s.store.CreateInvite(code, tag, note, createdBy); err != nil {
			lastErr = err
			continue
		}
		return code, nil
	}
	return "", lastErr
}

func (s *Service) buildAdminHome() (string, *tele.ReplyMarkup, error) {
	stats, err := s.store.GetStats()
	if err != nil {
		return "", nil, err
	}

	text := fmt.Sprintf(
		"🛡 <b>Админ-панель Outpost</b>\n\n"+
			"• Всего привязано игроков: <b>%d</b>\n"+
			"  ├ 🔵 МИЭТ (ОРИОКС): <b>%d</b>\n"+
			"  ├ ⚫ ЦУ (LMS): <b>%d</b>\n"+
			"  └ 🎟 По инвайтам: <b>%d</b>\n"+
			"• Активных инвайт-кодов: <b>%d</b>",
		stats.TotalLinked,
		stats.OrioksCount,
		stats.CUCount,
		stats.InviteCount,
		stats.ActiveInvites,
	)

	menu := &tele.ReplyMarkup{}
	btnUsers := menu.Data(fmt.Sprintf("👥 Игроки (%d)", stats.TotalLinked), "adm_users", "0")
	btnSearch := menu.Data("🔍 Поиск игрока", "adm_search")
	btnInvites := menu.Data(fmt.Sprintf("🎟 Инвайты (%d)", stats.ActiveInvites), "adm_invites", "0")
	btnNewInvite := menu.Data("➕ Создать инвайт", "adm_inv_new")
	menu.Inline(
		menu.Row(btnUsers, btnSearch),
		menu.Row(btnInvites, btnNewInvite),
	)
	return text, menu, nil
}

func (s *Service) handleAdminPanel(c tele.Context) error {
	if !s.requireAdmin(c, false) {
		return nil
	}
	s.setState(c.Sender().ID, StateNone)
	text, menu, err := s.buildAdminHome()
	if err != nil {
		log.Printf("[ERROR] Admin stats failed: %v", err)
		return c.Send("✕ Ошибка загрузки статистики.")
	}
	return c.Send(text, menu, tele.ModeHTML)
}

func (s *Service) handleAdminHomeCb(c tele.Context) error {
	if !s.requireAdmin(c, true) {
		return nil
	}
	s.setState(c.Sender().ID, StateNone)
	text, menu, err := s.buildAdminHome()
	if err != nil {
		log.Printf("[ERROR] Admin stats failed: %v", err)
		return c.Edit("✕ Ошибка загрузки статистики.")
	}
	return c.Edit(text, menu, tele.ModeHTML)
}

func (s *Service) handleAdminUsersCb(c tele.Context) error {
	if !s.requireAdmin(c, true) {
		return nil
	}
	s.setState(c.Sender().ID, StateNone)

	page, _ := strconv.Atoi(strings.TrimSpace(c.Data()))
	if page < 0 {
		page = 0
	}

	users, total, err := s.store.ListUsers(adminUsersPerPage, page*adminUsersPerPage)
	if err != nil {
		log.Printf("[ERROR] Admin ListUsers failed: %v", err)
		return c.Edit("✕ Ошибка загрузки списка игроков.")
	}

	totalPages := (total + adminUsersPerPage - 1) / adminUsersPerPage
	if totalPages == 0 {
		totalPages = 1
	}
	if page >= totalPages {
		page = totalPages - 1
	}

	text := fmt.Sprintf("👥 <b>Список игроков</b> (стр. %d/%d, всего %d)\n\nНажмите на игрока для управления:", page+1, totalPages, total)
	if len(users) == 0 {
		text = "👥 <b>Список игроков</b>\n\nПока нет ни одного привязанного аккаунта."
	}

	menu := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, len(users)+2)
	for _, u := range users {
		nick := "(без ника)"
		if u.MinecraftNick.Valid && u.MinecraftNick.String != "" {
			nick = u.MinecraftNick.String
		}
		tag := ""
		if u.StudyGroup.Valid && strings.TrimSpace(u.StudyGroup.String) != "" {
			tag = fmt.Sprintf("[%s] ", strings.TrimSpace(u.StudyGroup.String))
		}
		label := fmt.Sprintf("%s%s · %s", tag, nick, providerLabel(u.AuthProvider))
		rows = append(rows, menu.Row(menu.Data(label, "adm_user", strconv.FormatInt(u.TelegramID, 10))))
	}

	var nav []tele.Btn
	if page > 0 {
		nav = append(nav, menu.Data("⬅️ Назад", "adm_users", strconv.Itoa(page-1)))
	}
	if page+1 < totalPages {
		nav = append(nav, menu.Data("Вперёд ➡️", "adm_users", strconv.Itoa(page+1)))
	}
	if len(nav) > 0 {
		rows = append(rows, menu.Row(nav...))
	}
	rows = append(rows, menu.Row(
		menu.Data("🔍 Поиск", "adm_search"),
		menu.Data("🏠 Главная", "adm_home"),
	))
	menu.Inline(rows...)
	return c.Edit(text, menu, tele.ModeHTML)
}

func (s *Service) buildUserCard(targetTgID int64) (string, *tele.ReplyMarkup, error) {
	u, err := s.store.GetUser(targetTgID)
	if err != nil {
		return "", nil, err
	}
	if u == nil {
		menu := &tele.ReplyMarkup{}
		menu.Inline(menu.Row(menu.Data("🔙 К списку", "adm_users", "0")))
		return "Игрок не найден (возможно, уже удалён).", menu, nil
	}

	nick := "—"
	trustedCount := 0
	if u.MinecraftNick.Valid && u.MinecraftNick.String != "" {
		nick = u.MinecraftNick.String
		trustedCount, _ = s.store.CountTrustedSessions(nick)
	}
	extID := "—"
	if u.OrioksID.Valid && u.OrioksID.String != "" {
		extID = u.OrioksID.String
	}

	text := fmt.Sprintf(
		"👤 <b>Карточка игрока</b>\n\n"+
			"• Ник: <code>%s</code>\n"+
			"• Группа / тег: <code>%s</code>\n"+
			"• Источник: <b>%s</b>\n"+
			"• External ID: <code>%s</code>\n"+
			"• Telegram ID: <code>%d</code>\n"+
			"• Доверенных IP (24ч): <b>%d</b>",
		html.EscapeString(nick),
		html.EscapeString(displayGroup(u.StudyGroup.String)),
		html.EscapeString(providerLabel(u.AuthProvider)),
		html.EscapeString(extID),
		u.TelegramID,
		trustedCount,
	)

	idStr := strconv.FormatInt(u.TelegramID, 10)
	menu := &tele.ReplyMarkup{}
	menu.Inline(
		menu.Row(menu.Data("🏷 Изменить тег/группу", "adm_u_tag", idStr)),
		menu.Row(menu.Data("🔒 Сбросить доверенные IP", "adm_u_ip", idStr)),
		menu.Row(menu.Data("🗑 Удалить игрока", "adm_u_del", idStr)),
		menu.Row(menu.Data("🔙 К списку", "adm_users", "0"), menu.Data("🏠 Главная", "adm_home")),
	)
	return text, menu, nil
}

func (s *Service) handleAdminUserCardCb(c tele.Context) error {
	if !s.requireAdmin(c, true) {
		return nil
	}
	targetID, err := strconv.ParseInt(strings.TrimSpace(c.Data()), 10, 64)
	if err != nil {
		return c.Edit("✕ Некорректный ID игрока.")
	}
	text, menu, err := s.buildUserCard(targetID)
	if err != nil {
		log.Printf("[ERROR] Admin GetUser(%d) failed: %v", targetID, err)
		return c.Edit("✕ Ошибка загрузки профиля.")
	}
	return c.Edit(text, menu, tele.ModeHTML)
}

func (s *Service) handleAdminEditTagPromptCb(c tele.Context) error {
	if !s.requireAdmin(c, true) {
		return nil
	}
	targetID, err := strconv.ParseInt(strings.TrimSpace(c.Data()), 10, 64)
	if err != nil {
		return c.Edit("✕ Некорректный ID игрока.")
	}
	adminID := c.Sender().ID
	s.setAdminEditTarget(adminID, targetID)
	s.setState(adminID, StateAdminEditTag)

	menu := &tele.ReplyMarkup{}
	menu.Inline(menu.Row(menu.Data("✕ Отмена", "adm_user", strconv.FormatInt(targetID, 10))))
	return c.Edit(
		fmt.Sprintf(
			"🏷 <b>Изменение тега / группы</b> для <code>%d</code>\n\n"+
				"Отправьте новый тег текстом (например, <code>ЦУ-25</code>, <code>ИКТ-21</code>, <code>Гость</code>).\n"+
				"Отправьте <code>-</code>, чтобы убрать тег.\n\n"+
				"<i>Новый тег применится в игре при следующем перезаходе игрока.</i>",
			targetID,
		),
		menu,
		tele.ModeHTML,
	)
}

func (s *Service) processAdminEditTag(c tele.Context, adminID int64, input string) error {
	if !s.cfg.IsAdmin(adminID) {
		s.setState(adminID, StateNone)
		return nil
	}
	targetID, ok := s.getAdminEditTarget(adminID)
	s.setState(adminID, StateNone)
	if !ok {
		return c.Send("✕ Цель редактирования не найдена.")
	}

	newTag := strings.TrimSpace(input)
	if newTag == "-" {
		newTag = ""
	}
	if len([]rune(newTag)) > 24 {
		return c.Send("✕ Тег слишком длинный (максимум 24 символа).")
	}

	if err := s.store.UpdateUserGroup(targetID, newTag); err != nil {
		log.Printf("[ERROR] UpdateUserGroup(%d) failed: %v", targetID, err)
		return c.Send("✕ Не удалось обновить тег игрока.")
	}

	text, menu, err := s.buildUserCard(targetID)
	if err != nil {
		return c.Send("✅ Тег обновлён.")
	}
	return c.Send("✅ Тег обновлён.\n\n"+text, menu, tele.ModeHTML)
}

func (s *Service) handleAdminClearUserIPCb(c tele.Context) error {
	if !s.requireAdmin(c, true) {
		return nil
	}
	targetID, err := strconv.ParseInt(strings.TrimSpace(c.Data()), 10, 64)
	if err != nil {
		return c.Edit("✕ Некорректный ID игрока.")
	}
	u, err := s.store.GetUser(targetID)
	if err != nil || u == nil {
		return c.Edit("✕ Игрок не найден.")
	}
	var cleared int64
	if u.MinecraftNick.Valid && u.MinecraftNick.String != "" {
		cleared, _ = s.store.ClearTrustedSessions(u.MinecraftNick.String)
	}
	text, menu, err := s.buildUserCard(targetID)
	if err != nil {
		return c.Edit(fmt.Sprintf("🔒 Сброшено доверенных IP: %d", cleared))
	}
	return c.Edit(fmt.Sprintf("🔒 Сброшено доверенных IP: <b>%d</b>\n\n%s", cleared, text), menu, tele.ModeHTML)
}

func (s *Service) handleAdminDeleteUserConfirmCb(c tele.Context) error {
	if !s.requireAdmin(c, true) {
		return nil
	}
	targetID, err := strconv.ParseInt(strings.TrimSpace(c.Data()), 10, 64)
	if err != nil {
		return c.Edit("✕ Некорректный ID игрока.")
	}
	u, err := s.store.GetUser(targetID)
	if err != nil || u == nil {
		return c.Edit("✕ Игрок не найден.")
	}

	idStr := strconv.FormatInt(targetID, 10)
	menu := &tele.ReplyMarkup{}
	menu.Inline(
		menu.Row(
			menu.Data("⚠️ Да, удалить", "adm_u_del_ok", idStr),
			menu.Data("✕ Отмена", "adm_user", idStr),
		),
	)
	return c.Edit(
		fmt.Sprintf(
			"⚠️ <b>Подтверждение удаления</b>\n\n"+
				"Удалить игрока <code>%s</code> (TG: <code>%d</code>, тег: <code>%s</code>) из базы?\n"+
				"Доступ к серверу будет отозван, ник и Telegram ID освободятся.",
			html.EscapeString(u.MinecraftNick.String),
			u.TelegramID,
			html.EscapeString(displayGroup(u.StudyGroup.String)),
		),
		menu,
		tele.ModeHTML,
	)
}

func (s *Service) handleAdminDeleteUserExecCb(c tele.Context) error {
	if !s.requireAdmin(c, true) {
		return nil
	}
	targetID, err := strconv.ParseInt(strings.TrimSpace(c.Data()), 10, 64)
	if err != nil {
		return c.Edit("✕ Некорректный ID игрока.")
	}

	u, _ := s.store.GetUser(targetID)
	if err := s.store.DeleteUser(targetID); err != nil {
		log.Printf("[ERROR] Admin DeleteUser(%d) failed: %v", targetID, err)
		return c.Edit("✕ Ошибка при удалении игрока.")
	}
	if s.logins != nil && u != nil && u.MinecraftNick.Valid {
		s.logins.ClearNickPending(u.MinecraftNick.String)
	}

	menu := &tele.ReplyMarkup{}
	menu.Inline(
		menu.Row(menu.Data("👥 К списку игроков", "adm_users", "0"), menu.Data("🏠 Главная", "adm_home")),
	)
	return c.Edit(fmt.Sprintf("✅ Игрок <code>%d</code> удалён из базы.", targetID), menu, tele.ModeHTML)
}

func (s *Service) handleAdminSearchPromptCb(c tele.Context) error {
	if !s.requireAdmin(c, true) {
		return nil
	}
	s.setState(c.Sender().ID, StateAdminSearch)
	menu := &tele.ReplyMarkup{}
	menu.Inline(menu.Row(menu.Data("✕ Отмена", "adm_home")))
	return c.Edit(
		"🔍 <b>Поиск игрока</b>\n\nОтправьте ник Minecraft, группу/тег или Telegram ID:",
		menu,
		tele.ModeHTML,
	)
}

func (s *Service) processAdminSearch(c tele.Context, adminID int64, query string) error {
	if !s.cfg.IsAdmin(adminID) {
		s.setState(adminID, StateNone)
		return nil
	}
	s.setState(adminID, StateNone)

	users, err := s.store.SearchUsers(query, 10)
	if err != nil {
		log.Printf("[ERROR] Admin SearchUsers failed: %v", err)
		return c.Send("✕ Ошибка поиска.")
	}

	menu := &tele.ReplyMarkup{}
	if len(users) == 0 {
		menu.Inline(menu.Row(menu.Data("🔍 Искать ещё", "adm_search"), menu.Data("🏠 Главная", "adm_home")))
		return c.Send(fmt.Sprintf("По запросу <code>%s</code> ничего не найдено.", html.EscapeString(query)), menu, tele.ModeHTML)
	}

	rows := make([]tele.Row, 0, len(users)+1)
	for _, u := range users {
		nick := "(без ника)"
		if u.MinecraftNick.Valid && u.MinecraftNick.String != "" {
			nick = u.MinecraftNick.String
		}
		label := fmt.Sprintf("[%s] %s · %s", displayGroup(u.StudyGroup.String), nick, providerLabel(u.AuthProvider))
		rows = append(rows, menu.Row(menu.Data(label, "adm_user", strconv.FormatInt(u.TelegramID, 10))))
	}
	rows = append(rows, menu.Row(menu.Data("🔍 Искать ещё", "adm_search"), menu.Data("🏠 Главная", "adm_home")))
	menu.Inline(rows...)
	return c.Send(
		fmt.Sprintf("🔍 Найдено по запросу <code>%s</code>: <b>%d</b>", html.EscapeString(query), len(users)),
		menu,
		tele.ModeHTML,
	)
}

func (s *Service) handleAdminInvitesCb(c tele.Context) error {
	if !s.requireAdmin(c, true) {
		return nil
	}
	s.setState(c.Sender().ID, StateNone)

	page, _ := strconv.Atoi(strings.TrimSpace(c.Data()))
	if page < 0 {
		page = 0
	}

	invites, total, err := s.store.ListActiveInvites(adminInvitesPerPage, page*adminInvitesPerPage)
	if err != nil {
		log.Printf("[ERROR] ListActiveInvites failed: %v", err)
		return c.Edit("✕ Ошибка загрузки инвайтов.")
	}

	totalPages := (total + adminInvitesPerPage - 1) / adminInvitesPerPage
	if totalPages == 0 {
		totalPages = 1
	}

	var b strings.Builder
	fmt.Fprintf(&b, "🎟 <b>Активные инвайт-коды</b> (стр. %d/%d, всего %d)\n\n", page+1, totalPages, total)
	if len(invites) == 0 {
		b.WriteString("Нет неиспользованных кодов.")
	} else {
		for _, inv := range invites {
			note := ""
			if inv.Note != "" {
				note = " — " + html.EscapeString(inv.Note)
			}
			fmt.Fprintf(&b, "• <code>%s</code> [%s]%s\n", html.EscapeString(inv.Code), html.EscapeString(displayGroup(inv.Tag)), note)
		}
		b.WriteString("\nНажмите на код ниже, чтобы отозвать его:")
	}

	menu := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, len(invites)+2)
	for _, inv := range invites {
		label := fmt.Sprintf("❌ Отозвать %s [%s]", inv.Code, displayGroup(inv.Tag))
		rows = append(rows, menu.Row(menu.Data(label, "adm_inv_del", inv.Code)))
	}

	var nav []tele.Btn
	if page > 0 {
		nav = append(nav, menu.Data("⬅️ Назад", "adm_invites", strconv.Itoa(page-1)))
	}
	if page+1 < totalPages {
		nav = append(nav, menu.Data("Вперёд ➡️", "adm_invites", strconv.Itoa(page+1)))
	}
	if len(nav) > 0 {
		rows = append(rows, menu.Row(nav...))
	}
	rows = append(rows, menu.Row(
		menu.Data("➕ Создать инвайт", "adm_inv_new"),
		menu.Data("🏠 Главная", "adm_home"),
	))
	menu.Inline(rows...)
	return c.Edit(b.String(), menu, tele.ModeHTML)
}

func (s *Service) handleAdminNewInviteMenuCb(c tele.Context) error {
	if !s.requireAdmin(c, true) {
		return nil
	}
	s.setState(c.Sender().ID, StateNone)
	menu := &tele.ReplyMarkup{}
	menu.Inline(
		menu.Row(
			menu.Data("🔵 МИЭТ", "adm_inv_pre", "miet"),
			menu.Data("⚫ ЦУ", "adm_inv_pre", "cu"),
		),
		menu.Row(
			menu.Data("🔘 Безработный", "adm_inv_pre", "unemployed"),
		),
		menu.Row(menu.Data("✏️ Свой тег и заметка", "adm_inv_custom")),
		menu.Row(menu.Data("🔙 К инвайтам", "adm_invites", "0"), menu.Data("🏠 Главная", "adm_home")),
	)
	return c.Edit(
		"➕ <b>Создание одноразового инвайт-кода</b>\n\n"+
			"Выберите категорию (тег в игре):\n"+
			"• 🔵 <b>МИЭТ</b> — синий тег <code>[МИЭТ]</code>\n"+
			"• ⚫ <b>ЦУ</b> — чёрный тег <code>[ЦУ]</code>\n"+
			"• 🔘 <b>Безработный</b> — серый тег <code>[Безработный]</code>",
		menu,
		tele.ModeHTML,
	)
}

func (s *Service) handleAdminPresetInviteCb(c tele.Context) error {
	if !s.requireAdmin(c, true) {
		return nil
	}
	var tag string
	switch strings.TrimSpace(c.Data()) {
	case "miet":
		tag = "МИЭТ"
	case "cu":
		tag = "ЦУ"
	case "unemployed":
		tag = "Безработный"
	default:
		tag = "Безработный"
	}

	code, err := s.createUniqueInvite(tag, "", c.Sender().ID)
	if err != nil {
		log.Printf("[ERROR] CreateInvite failed: %v", err)
		return c.Edit("✕ Не удалось создать инвайт-код.")
	}

	menu := &tele.ReplyMarkup{}
	menu.Inline(
		menu.Row(menu.Data("➕ Создать ещё", "adm_inv_new"), menu.Data("🎟 Список", "adm_invites", "0")),
		menu.Row(menu.Data("🏠 Главная", "adm_home")),
	)
	return c.Edit(
		fmt.Sprintf(
			"✅ <b>Инвайт-код создан</b>\n\n"+
				"• Код: <code>%s</code>\n"+
				"• Тег: <code>%s</code>\n\n"+
				"Передайте этот код игроку — он введёт его в боте через «Привязать аккаунт» → «Инвайт-код».",
			html.EscapeString(code),
			html.EscapeString(displayGroup(tag)),
		),
		menu,
		tele.ModeHTML,
	)
}

func (s *Service) handleAdminCustomInvitePromptCb(c tele.Context) error {
	if !s.requireAdmin(c, true) {
		return nil
	}
	s.setState(c.Sender().ID, StateAdminCustomInvite)
	menu := &tele.ReplyMarkup{}
	menu.Inline(menu.Row(menu.Data("✕ Отмена", "adm_inv_new")))
	return c.Edit(
		"✏️ <b>Инвайт со своим тегом</b>\n\n"+
			"Отправьте сообщение в формате:\n"+
			"<code>Тег</code> или <code>Тег | Заметка</code>\n\n"+
			"Примеры:\n"+
			"• <code>ЦУ-25 | Алексей</code>\n"+
			"• <code>Друг</code>\n"+
			"• <code>- | Без тега</code>",
		menu,
		tele.ModeHTML,
	)
}

func (s *Service) processAdminCustomInvite(c tele.Context, adminID int64, input string) error {
	if !s.cfg.IsAdmin(adminID) {
		s.setState(adminID, StateNone)
		return nil
	}
	s.setState(adminID, StateNone)

	var tag, note string
	if parts := strings.SplitN(input, "|", 2); len(parts) == 2 {
		tag = strings.TrimSpace(parts[0])
		note = strings.TrimSpace(parts[1])
	} else {
		tag = strings.TrimSpace(input)
	}
	if tag == "-" {
		tag = ""
	}
	if len([]rune(tag)) > 24 {
		return c.Send("✕ Тег слишком длинный (максимум 24 символа).")
	}

	code, err := s.createUniqueInvite(tag, note, adminID)
	if err != nil {
		log.Printf("[ERROR] CreateInvite(custom) failed: %v", err)
		return c.Send("✕ Не удалось создать инвайт-код.")
	}

	noteLine := ""
	if note != "" {
		noteLine = fmt.Sprintf("\n• Заметка: %s", html.EscapeString(note))
	}
	menu := &tele.ReplyMarkup{}
	menu.Inline(
		menu.Row(menu.Data("➕ Создать ещё", "adm_inv_new"), menu.Data("🎟 Список", "adm_invites", "0")),
		menu.Row(menu.Data("🏠 Главная", "adm_home")),
	)
	return c.Send(
		fmt.Sprintf(
			"✅ <b>Инвайт-код создан</b>\n\n• Код: <code>%s</code>\n• Тег: <code>%s</code>%s",
			html.EscapeString(code),
			html.EscapeString(displayGroup(tag)),
			noteLine,
		),
		menu,
		tele.ModeHTML,
	)
}

func (s *Service) handleAdminDeleteInviteCb(c tele.Context) error {
	if !s.requireAdmin(c, true) {
		return nil
	}
	code := strings.TrimSpace(c.Data())
	deleted, err := s.store.DeleteInvite(code)
	if err != nil {
		log.Printf("[ERROR] DeleteInvite(%s) failed: %v", code, err)
		return c.Edit("✕ Ошибка при отзыве инвайт-кода.")
	}
	status := "Инвайт-код уже использован или не найден."
	if deleted {
		status = fmt.Sprintf("✅ Инвайт-код <code>%s</code> отозван.", html.EscapeString(code))
	}
	menu := &tele.ReplyMarkup{}
	menu.Inline(
		menu.Row(menu.Data("🎟 К инвайтам", "adm_invites", "0"), menu.Data("🏠 Главная", "adm_home")),
	)
	return c.Edit(status, menu, tele.ModeHTML)
}
