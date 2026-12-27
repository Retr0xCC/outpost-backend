package bot

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Retr0xCC/outpost-backend/internal/api"
	"github.com/Retr0xCC/outpost-backend/internal/config"
	"github.com/Retr0xCC/outpost-backend/internal/cu"
	"github.com/Retr0xCC/outpost-backend/internal/i18n"
	"github.com/Retr0xCC/outpost-backend/internal/mcstatus"
	"github.com/Retr0xCC/outpost-backend/internal/mojang"
	"github.com/Retr0xCC/outpost-backend/internal/orioks"
	"github.com/Retr0xCC/outpost-backend/internal/storage"
	tele "gopkg.in/telebot.v3"
	"gopkg.in/telebot.v3/middleware"
)

type UserState int

const (
	StateNone UserState = iota
	StateAwaitingOrioksAuth
	StateAwaitingOrioksRefresh
	StateAwaitingCUAuth
	StateAwaitingCURefresh
	StateAwaitingInviteCode
	StateAwaitingMinecraftNick
	StateAwaitingMojangConfirmation
	StateAwaitingUnlinkConfirmation
	StateAdminSearch
	StateAdminEditTag
	StateAdminCustomInvite
)

var (
	nickRegex              = regexp.MustCompile(`^[a-zA-Z0-9_]{3,16}$`)
	errInvalidOrioksFormat = errors.New("invalid orioks input format")
)

type Service struct {
	bot             *tele.Bot
	cfg             *config.Config
	store           *storage.Storage
	monitor         *mcstatus.StatusMonitor
	logins          *api.LoginManager
	orioks          *orioks.Client
	cu              *cu.Client
	stateMutex      sync.RWMutex
	userStates      map[int64]UserState
	candidateNicks  map[int64]string
	adminEditTarget map[int64]int64
	langMutex       sync.RWMutex
	userLanguages   map[int64]string
}

func New(cfg *config.Config, store *storage.Storage, monitor *mcstatus.StatusMonitor, logins *api.LoginManager) (*Service, error) {
	pref := tele.Settings{
		Token:  cfg.TelegramToken,
		Poller: &tele.LongPoller{Timeout: 10 * time.Second},
	}

	b, err := tele.NewBot(pref)
	if err != nil {
		return nil, err
	}

	if cfg.AppEnv == "development" {
		b.Use(middleware.Logger())
	}
	b.Use(middleware.Recover())

	svc := &Service{
		bot:             b,
		cfg:             cfg,
		store:           store,
		monitor:         monitor,
		logins:          logins,
		orioks:          orioks.NewClient(),
		cu:              cu.NewClient(),
		userStates:      make(map[int64]UserState),
		candidateNicks:  make(map[int64]string),
		adminEditTarget: make(map[int64]int64),
		userLanguages:   make(map[int64]string),
	}

	svc.registerHandlers()
	return svc, nil
}

// SendLoginPrompt implements api.PushNotifier by sending an interactive Approve/Deny prompt
// to the account owner's Telegram chat.
func (s *Service) SendLoginPrompt(tgID int64, requestID, nick, ip, lang string) error {
	resolvedLang := i18n.ResolveLanguage(lang)
	msg := i18n.T(
		resolvedLang,
		"login_push_prompt",
		html.EscapeString(nick),
		html.EscapeString(ip),
	)

	inlineMenu := &tele.ReplyMarkup{}
	btnApprove := inlineMenu.Data(i18n.T(resolvedLang, "btn_login_approve"), "btn_login_approve", requestID)
	btnDeny := inlineMenu.Data(i18n.T(resolvedLang, "btn_login_deny"), "btn_login_deny", requestID)
	if ip != "" && ip != "unknown" {
		btnApproveIP := inlineMenu.Data(i18n.T(resolvedLang, "btn_login_approve_ip"), "btn_login_approve_ip", requestID)
		inlineMenu.Inline(
			inlineMenu.Row(btnApprove, btnDeny),
			inlineMenu.Row(btnApproveIP),
		)
	} else {
		inlineMenu.Inline(inlineMenu.Row(btnApprove, btnDeny))
	}

	_, err := s.bot.Send(&tele.User{ID: tgID}, msg, inlineMenu, tele.ModeHTML)
	return err
}

func (s *Service) setState(userID int64, state UserState) {
	s.stateMutex.Lock()
	defer s.stateMutex.Unlock()
	s.userStates[userID] = state
	if state == StateNone {
		delete(s.candidateNicks, userID)
		delete(s.adminEditTarget, userID)
	}
}

func (s *Service) getState(userID int64) UserState {
	s.stateMutex.RLock()
	defer s.stateMutex.RUnlock()
	return s.userStates[userID]
}

func (s *Service) setCandidateNick(userID int64, nick string) {
	s.stateMutex.Lock()
	defer s.stateMutex.Unlock()
	s.candidateNicks[userID] = nick
}

func (s *Service) getCandidateNick(userID int64) string {
	s.stateMutex.RLock()
	defer s.stateMutex.RUnlock()
	return s.candidateNicks[userID]
}

func (s *Service) clearCandidateNick(userID int64) {
	s.stateMutex.Lock()
	defer s.stateMutex.Unlock()
	delete(s.candidateNicks, userID)
}

func (s *Service) getLanguage(tgID int64, senderLang string) string {
	user, err := s.store.GetUser(tgID)
	if err == nil && user != nil && user.Language != "" {
		s.langMutex.Lock()
		s.userLanguages[tgID] = user.Language
		s.langMutex.Unlock()
		return user.Language
	}

	s.langMutex.RLock()
	lang, ok := s.userLanguages[tgID]
	s.langMutex.RUnlock()
	if ok && lang != "" {
		return lang
	}

	resolved := i18n.ResolveLanguage(senderLang)
	s.langMutex.Lock()
	s.userLanguages[tgID] = resolved
	s.langMutex.Unlock()
	return resolved
}

func (s *Service) setLanguage(tgID int64, lang string) {
	s.langMutex.Lock()
	s.userLanguages[tgID] = lang
	s.langMutex.Unlock()
	_ = s.store.UpdateUserLanguage(tgID, lang)
}

func displayGroup(g string) string {
	g = strings.TrimSpace(g)
	if g == "" {
		return "—"
	}
	return g
}

func (s *Service) getMenu(lang string, user *storage.User, tgID int64) (*tele.ReplyMarkup, string) {
	menu := &tele.ReplyMarkup{ResizeKeyboard: true}
	btnStatus := menu.Text(i18n.T(lang, "btn_status"))
	btnLang := menu.Text(i18n.T(lang, "btn_lang"))
	isAdmin := s.cfg.IsAdmin(tgID)

	if user != nil && user.OrioksID.Valid && user.MinecraftNick.Valid {
		btnProfile := menu.Text(i18n.T(lang, "btn_profile"))

		if isAdmin {
			btnAdmin := menu.Text(i18n.T(lang, "btn_admin"))
			menu.Reply(
				menu.Row(btnProfile, btnStatus),
				menu.Row(btnAdmin, btnLang),
			)
		} else {
			menu.Reply(
				menu.Row(btnProfile, btnStatus),
				menu.Row(btnLang),
			)
		}

		text := i18n.T(
			lang,
			"authorized_welcome",
			html.EscapeString(s.cfg.BrandName),
			html.EscapeString(displayGroup(user.StudyGroup.String)),
			html.EscapeString(user.MinecraftNick.String),
			html.EscapeString(user.AuthToken.String),
			html.EscapeString(s.cfg.ServerAddress),
			html.EscapeString(user.AuthToken.String),
		)
		return menu, text
	}

	btnLink := menu.Text(i18n.T(lang, "btn_link"))

	if isAdmin {
		btnAdmin := menu.Text(i18n.T(lang, "btn_admin"))
		menu.Reply(
			menu.Row(btnLink),
			menu.Row(btnStatus, btnLang),
			menu.Row(btnAdmin),
		)
	} else {
		menu.Reply(
			menu.Row(btnLink),
			menu.Row(btnStatus, btnLang),
		)
	}

	text := i18n.T(
		lang,
		"guest_welcome",
		html.EscapeString(s.cfg.BrandName),
		tgID,
	)
	return menu, text
}

func (s *Service) registerHandlers() {
	s.bot.Handle("/start", s.handleStart)
	s.bot.Handle("/profile", s.handleProfile)
	s.bot.Handle("/lang", s.handleLanguageToggle)
	s.bot.Handle("/language", s.handleLanguageToggle)
	s.bot.Handle("/status", s.handleServerStatus)
	s.bot.Handle("/link", s.handleLinkAccount)
	s.bot.Handle("/unlink", s.handleUnlinkPrompt)
	s.bot.Handle("/admin", s.handleAdminPanel)
	s.bot.Handle(tele.OnText, s.handleText)
	s.bot.Handle(&tele.Btn{Unique: "btn_auth_orioks"}, s.handleChooseOrioks)
	s.bot.Handle(&tele.Btn{Unique: "btn_auth_cu"}, s.handleChooseCU)
	s.bot.Handle(&tele.Btn{Unique: "btn_auth_invite"}, s.handleChooseInvite)
	s.bot.Handle(&tele.Btn{Unique: "btn_action_unlink"}, s.handleInlineUnlink)
	s.bot.Handle(&tele.Btn{Unique: "btn_refresh_group"}, s.handleRefreshGroupPrompt)
	s.bot.Handle(&tele.Btn{Unique: "btn_clear_trusted_ip"}, s.handleClearTrustedIPs)
	s.bot.Handle(&tele.Btn{Unique: "btn_toggle_push"}, s.handleTogglePush)
	s.bot.Handle(&tele.Btn{Unique: "btn_disable_push"}, s.handleDisablePushQuick)
	s.bot.Handle(&tele.Btn{Unique: "btn_confirm_mojang_nick"}, s.handleConfirmMojangNick)
	s.bot.Handle(&tele.Btn{Unique: "btn_cancel_mojang_nick"}, s.handleCancelMojangNick)
	s.bot.Handle(&tele.Btn{Unique: "btn_login_approve"}, s.handleLoginApprove)
	s.bot.Handle(&tele.Btn{Unique: "btn_login_approve_ip"}, s.handleLoginApproveRememberIP)
	s.bot.Handle(&tele.Btn{Unique: "btn_login_deny"}, s.handleLoginDeny)
	s.registerAdminHandlers()
}

func (s *Service) handleLoginApprove(c tele.Context) error {
	return s.handleLoginDecision(c, true, false)
}

func (s *Service) handleLoginApproveRememberIP(c tele.Context) error {
	return s.handleLoginDecision(c, true, true)
}

func (s *Service) handleLoginDeny(c tele.Context) error {
	return s.handleLoginDecision(c, false, false)
}

func (s *Service) handleLoginDecision(c tele.Context, approve, rememberIP bool) error {
	_ = c.Respond()
	tgID := c.Sender().ID
	lang := s.getLanguage(tgID, c.Sender().LanguageCode)
	reqID := strings.TrimSpace(c.Data())

	if s.logins == nil || reqID == "" {
		return c.Edit(i18n.T(lang, "login_push_expired"), tele.ModeHTML)
	}

	resolved, ok := s.logins.Resolve(reqID, tgID, approve)
	if !ok {
		return c.Edit(i18n.T(lang, "login_push_expired"), tele.ModeHTML)
	}

	if approve {
		if rememberIP && resolved.IP != "" && resolved.IP != "unknown" {
			if err := s.store.SaveTrustedSession(resolved.Nick, resolved.IP, time.Now().Add(24*time.Hour)); err != nil {
				log.Printf("[WARN] Failed to save trusted IP session for %s: %v", resolved.Nick, err)
			} else {
				return c.Edit(
					i18n.T(lang, "login_push_approved_ip", html.EscapeString(resolved.Nick), html.EscapeString(resolved.IP)),
					tele.ModeHTML,
				)
			}
		}
		return c.Edit(i18n.T(lang, "login_push_approved", html.EscapeString(resolved.Nick)), tele.ModeHTML)
	}
	muteMenu := &tele.ReplyMarkup{}
	muteMenu.Inline(muteMenu.Row(muteMenu.Data(i18n.T(lang, "btn_push_disable"), "btn_disable_push")))
	return c.Edit(i18n.T(lang, "login_push_denied", html.EscapeString(resolved.Nick)), muteMenu, tele.ModeHTML)
}

func (s *Service) handleTogglePush(c tele.Context) error {
	_ = c.Respond()
	tgID := c.Sender().ID
	lang := s.getLanguage(tgID, c.Sender().LanguageCode)

	user, err := s.store.GetUser(tgID)
	if err != nil || user == nil || !user.MinecraftNick.Valid {
		return c.Send(i18n.T(lang, "status_unauthorized"))
	}

	next := !user.PushEnabled
	if err := s.store.SetPushEnabled(tgID, next); err != nil {
		log.Printf("[ERROR] SetPushEnabled(%d) failed: %v", tgID, err)
		return c.Send(i18n.T(lang, "err_db"))
	}
	if next {
		return c.Send(i18n.T(lang, "push_toggled_on"), tele.ModeHTML)
	}
	return c.Send(i18n.T(lang, "push_toggled_off"), tele.ModeHTML)
}

func (s *Service) handleDisablePushQuick(c tele.Context) error {
	_ = c.Respond()
	tgID := c.Sender().ID
	lang := s.getLanguage(tgID, c.Sender().LanguageCode)

	if err := s.store.SetPushEnabled(tgID, false); err != nil {
		log.Printf("[ERROR] Quick SetPushEnabled(%d, false) failed: %v", tgID, err)
		return c.Send(i18n.T(lang, "err_db"))
	}
	return c.Edit(i18n.T(lang, "push_toggled_off"), tele.ModeHTML)
}

func (s *Service) handleClearTrustedIPs(c tele.Context) error {
	_ = c.Respond()
	tgID := c.Sender().ID
	lang := s.getLanguage(tgID, c.Sender().LanguageCode)

	user, err := s.store.GetUser(tgID)
	if err != nil || user == nil || !user.MinecraftNick.Valid {
		return c.Send(i18n.T(lang, "status_unauthorized"))
	}

	cleared, err := s.store.ClearTrustedSessions(user.MinecraftNick.String)
	if err != nil {
		log.Printf("[ERROR] Failed to clear trusted sessions for %s: %v", user.MinecraftNick.String, err)
		return c.Send(i18n.T(lang, "err_db"))
	}
	if cleared == 0 {
		return c.Send(i18n.T(lang, "trusted_ip_none"))
	}
	return c.Send(i18n.T(lang, "trusted_ip_cleared", cleared))
}

func (s *Service) handleStart(c tele.Context) error {
	tgID := c.Sender().ID
	s.setState(tgID, StateNone)

	user, err := s.store.GetUserByTelegramID(tgID)
	if err != nil {
		log.Printf("[ERROR] Failed to fetch user %d: %v", tgID, err)
		lang := s.getLanguage(tgID, c.Sender().LanguageCode)
		return c.Send(i18n.T(lang, "err_db"))
	}

	lang := s.getLanguage(tgID, c.Sender().LanguageCode)

	if user == nil {
		if err := s.store.UpsertTelegramUser(tgID, lang); err != nil {
			log.Printf("[ERROR] Failed to upsert user %d: %v", tgID, err)
			return c.Send(i18n.T(lang, "err_db"))
		}
		menu, text := s.getMenu(lang, nil, tgID)
		return c.Send(text, menu, tele.ModeHTML)
	}

	if user.OrioksID.Valid && !user.MinecraftNick.Valid {
		s.setState(tgID, StateAwaitingMinecraftNick)
		guestMenu, _ := s.getMenu(lang, user, tgID)
		prompt := i18n.T(
			lang,
			"orioks_success_prompt_nick",
			html.EscapeString(displayGroup(user.StudyGroup.String)),
			html.EscapeString(user.OrioksID.String),
		)
		return c.Send(prompt, guestMenu, tele.ModeHTML)
	}

	menu, text := s.getMenu(lang, user, tgID)
	return c.Send(text, menu, tele.ModeHTML)
}

func (s *Service) handleProfile(c tele.Context) error {
	tgID := c.Sender().ID
	lang := s.getLanguage(tgID, c.Sender().LanguageCode)

	user, err := s.store.GetUser(tgID)
	if err != nil || user == nil || !user.OrioksID.Valid || !user.MinecraftNick.Valid {
		return c.Send(i18n.T(lang, "status_unauthorized"))
	}

	text := i18n.T(
		lang,
		"profile_summary",
		html.EscapeString(displayGroup(user.StudyGroup.String)),
		html.EscapeString(user.MinecraftNick.String),
		html.EscapeString(user.AuthToken.String),
		html.EscapeString(s.cfg.ServerAddress),
		tgID,
		html.EscapeString(user.AuthToken.String),
	)

	inlineMenu := &tele.ReplyMarkup{}
	pushBtnKey := "btn_push_disable"
	if !user.PushEnabled {
		pushBtnKey = "btn_push_enable"
	}
	rows := make([]tele.Row, 0, 4)
	if user.AuthProvider == storage.ProviderOrioks || user.AuthProvider == storage.ProviderCU {
		rows = append(rows, inlineMenu.Row(inlineMenu.Data(i18n.T(lang, "btn_refresh_group"), "btn_refresh_group")))
	}
	rows = append(rows, inlineMenu.Row(inlineMenu.Data(i18n.T(lang, pushBtnKey), "btn_toggle_push")))
	if cnt, err := s.store.CountTrustedSessions(user.MinecraftNick.String); err == nil && cnt > 0 {
		rows = append(rows, inlineMenu.Row(inlineMenu.Data(i18n.T(lang, "btn_clear_trusted_ip"), "btn_clear_trusted_ip")))
	}
	rows = append(rows, inlineMenu.Row(inlineMenu.Data(i18n.T(lang, "btn_unlink"), "btn_action_unlink")))
	inlineMenu.Inline(rows...)

	return c.Send(text, inlineMenu, tele.ModeHTML)
}

func (s *Service) handleRefreshGroupPrompt(c tele.Context) error {
	_ = c.Respond()
	tgID := c.Sender().ID
	lang := s.getLanguage(tgID, c.Sender().LanguageCode)

	user, err := s.store.GetUser(tgID)
	if err != nil || user == nil || !user.OrioksID.Valid || !user.MinecraftNick.Valid {
		return c.Send(i18n.T(lang, "status_unauthorized"))
	}

	switch user.AuthProvider {
	case storage.ProviderOrioks:
		s.setState(tgID, StateAwaitingOrioksRefresh)
		return c.Send(i18n.T(lang, "orioks_refresh_prompt"), tele.ModeMarkdown)
	case storage.ProviderCU:
		s.setState(tgID, StateAwaitingCURefresh)
		return c.Send(i18n.T(lang, "cu_prompt"), tele.ModeHTML, tele.NoPreview)
	default:
		return nil
	}
}

func (s *Service) handleInlineUnlink(c tele.Context) error {
	_ = c.Respond()
	return s.handleUnlinkPrompt(c)
}

func (s *Service) handleConfirmMojangNick(c tele.Context) error {
	_ = c.Respond()
	tgID := c.Sender().ID
	lang := s.getLanguage(tgID, c.Sender().LanguageCode)

	if s.getState(tgID) != StateAwaitingMojangConfirmation {
		return nil
	}

	nick := s.getCandidateNick(tgID)
	if nick == "" {
		s.setState(tgID, StateAwaitingMinecraftNick)
		return c.Send(i18n.T(lang, "awaiting_nick_prompt"), tele.ModeMarkdown)
	}

	existingUser, err := s.store.GetUserByMinecraftNick(nick)
	if err != nil {
		log.Printf("[ERROR] Nick check failed during confirmation: %v", err)
		return c.Send(i18n.T(lang, "err_db"))
	}
	if existingUser != nil {
		s.clearCandidateNick(tgID)
		s.setState(tgID, StateAwaitingMinecraftNick)
		return c.Send(i18n.T(lang, "err_nick_taken", nick), tele.ModeMarkdown)
	}

	_ = c.Delete()
	return s.completeRegistration(c, tgID, nick, lang)
}

func (s *Service) handleCancelMojangNick(c tele.Context) error {
	_ = c.Respond()
	tgID := c.Sender().ID
	lang := s.getLanguage(tgID, c.Sender().LanguageCode)

	s.clearCandidateNick(tgID)
	s.setState(tgID, StateAwaitingMinecraftNick)

	_ = c.Delete()
	return c.Send(i18n.T(lang, "mojang_prompt_change"), tele.ModeMarkdown)
}

func (s *Service) handleLanguageToggle(c tele.Context) error {
	tgID := c.Sender().ID
	currLang := s.getLanguage(tgID, c.Sender().LanguageCode)

	newLang := i18n.LangEN
	if currLang == i18n.LangEN {
		newLang = i18n.LangRU
	}

	s.setLanguage(tgID, newLang)

	user, _ := s.store.GetUser(tgID)
	menu, welcomeText := s.getMenu(newLang, user, tgID)

	feedback := i18n.T(newLang, "lang_switched")
	msg := fmt.Sprintf("%s\n\n%s", feedback, welcomeText)
	return c.Send(msg, menu, tele.ModeHTML)
}

func formatTimeAgo(d time.Duration, lang string) string {
	secs := int(d.Seconds())
	if secs < 0 {
		secs = 0
	}
	if secs < 60 {
		if lang == "ru" {
			return fmt.Sprintf("%dс назад", secs)
		}
		return fmt.Sprintf("%ds ago", secs)
	}
	mins := secs / 60
	if lang == "ru" {
		return fmt.Sprintf("%dм назад", mins)
	}
	return fmt.Sprintf("%dm ago", mins)
}

func (s *Service) handleServerStatus(c tele.Context) error {
	tgID := c.Sender().ID
	lang := s.getLanguage(tgID, c.Sender().LanguageCode)

	status := s.monitor.GetStatus()
	timeAgo := formatTimeAgo(time.Since(status.LastChecked), lang)

	if !status.Online {
		return c.Send(
			i18n.T(lang, "status_offline", s.cfg.ServerAddress, timeAgo),
			tele.ModeMarkdown,
		)
	}

	if status.HasDetails {
		if status.Version != "" {
			return c.Send(
				i18n.T(lang, "status_online_detailed_ver", status.Address, status.LatencyMs, status.Version, status.PlayersOnline, status.PlayersMax, timeAgo),
				tele.ModeMarkdown,
			)
		}
		return c.Send(
			i18n.T(lang, "status_online_detailed", status.Address, status.LatencyMs, status.PlayersOnline, status.PlayersMax, timeAgo),
			tele.ModeMarkdown,
		)
	}

	return c.Send(
		i18n.T(lang, "status_online_tcp", status.Address, status.LatencyMs, timeAgo),
		tele.ModeMarkdown,
	)
}

func (s *Service) handleLinkAccount(c tele.Context) error {
	tgID := c.Sender().ID
	lang := s.getLanguage(tgID, c.Sender().LanguageCode)

	user, _ := s.store.GetUser(tgID)
	if user != nil && user.OrioksID.Valid {
		if !user.MinecraftNick.Valid {
			s.setState(tgID, StateAwaitingMinecraftNick)
			return c.Send(i18n.T(lang, "awaiting_nick_prompt"), tele.ModeMarkdown)
		}
		return c.Send(i18n.T(lang, "already_linked", user.MinecraftNick.String), tele.ModeMarkdown)
	}

	s.setState(tgID, StateNone)
	inlineMenu := &tele.ReplyMarkup{}
	btnOrioks := inlineMenu.Data(i18n.T(lang, "btn_auth_orioks"), "btn_auth_orioks")
	btnCU := inlineMenu.Data(i18n.T(lang, "btn_auth_cu"), "btn_auth_cu")
	btnInvite := inlineMenu.Data(i18n.T(lang, "btn_auth_invite"), "btn_auth_invite")
	inlineMenu.Inline(
		inlineMenu.Row(btnOrioks),
		inlineMenu.Row(btnCU),
		inlineMenu.Row(btnInvite),
	)
	return c.Send(i18n.T(lang, "link_provider_prompt"), inlineMenu, tele.ModeHTML)
}

func (s *Service) handleChooseOrioks(c tele.Context) error {
	_ = c.Respond()
	tgID := c.Sender().ID
	lang := s.getLanguage(tgID, c.Sender().LanguageCode)
	s.setState(tgID, StateAwaitingOrioksAuth)
	return c.Send(i18n.T(lang, "orioks_prompt"), tele.ModeMarkdown)
}

func (s *Service) handleChooseCU(c tele.Context) error {
	_ = c.Respond()
	tgID := c.Sender().ID
	lang := s.getLanguage(tgID, c.Sender().LanguageCode)
	s.setState(tgID, StateAwaitingCUAuth)
	return c.Send(i18n.T(lang, "cu_prompt"), tele.ModeHTML, tele.NoPreview)
}

func (s *Service) handleChooseInvite(c tele.Context) error {
	_ = c.Respond()
	tgID := c.Sender().ID
	lang := s.getLanguage(tgID, c.Sender().LanguageCode)
	s.setState(tgID, StateAwaitingInviteCode)
	return c.Send(i18n.T(lang, "invite_prompt"), tele.ModeHTML)
}

func (s *Service) handleUnlinkPrompt(c tele.Context) error {
	tgID := c.Sender().ID
	lang := s.getLanguage(tgID, c.Sender().LanguageCode)

	user, _ := s.store.GetUser(tgID)
	if user == nil || !user.OrioksID.Valid {
		return c.Send(i18n.T(lang, "unlink_not_linked"))
	}

	s.setState(tgID, StateAwaitingUnlinkConfirmation)
	if user.OrioksToken.Valid && user.OrioksToken.String != "" {
		return c.Send(i18n.T(lang, "unlink_confirm_prompt"), tele.ModeMarkdown)
	}
	return c.Send(i18n.T(lang, "unlink_confirm_prompt_external"), tele.ModeMarkdown)
}

func (s *Service) handleText(c tele.Context) error {
	tgID := c.Sender().ID
	text := strings.TrimSpace(c.Text())
	currentState := s.getState(tgID)
	lang := s.getLanguage(tgID, c.Sender().LanguageCode)

	switch text {
	case i18n.T("ru", "btn_profile"), i18n.T("en", "btn_profile"), "👤 Profile", "👤 Профиль", "Profile", "Профиль", "/profile":
		return s.handleProfile(c)
	case i18n.T("ru", "btn_link"), i18n.T("en", "btn_link"), "🎟 Link Account", "🎟 Привязать аккаунт", "Link Account", "Привязать аккаунт", "/link":
		return s.handleLinkAccount(c)
	case i18n.T("ru", "btn_status"), i18n.T("en", "btn_status"), "📊 Server Status", "📊 Статус сервера", "Server Status", "Статус сервера", "/status":
		return s.handleServerStatus(c)
	case i18n.T("ru", "btn_lang"), i18n.T("en", "btn_lang"), i18n.T("ru", "btn_language"), i18n.T("en", "btn_language"),
		"🌐 English", "🌐 Русский", "English", "Русский", "🌐 Language", "🌐 Язык", "/lang", "/language":
		return s.handleLanguageToggle(c)
	case i18n.T("ru", "btn_unlink"), i18n.T("en", "btn_unlink"), "✕ Unlink Account", "✕ Отвязать аккаунт", "✕ Unlink", "✕ Отвязать", "Unlink", "Отвязать", "/unlink":
		return s.handleUnlinkPrompt(c)
	case i18n.T("ru", "btn_admin"), i18n.T("en", "btn_admin"), "/admin":
		return s.handleAdminPanel(c)
	}

	switch currentState {
	case StateAwaitingOrioksAuth:
		// Instantly delete message with credentials for security
		_ = c.Delete()
		return s.processOrioksInput(c, tgID, text, lang)
	case StateAwaitingOrioksRefresh:
		_ = c.Delete()
		return s.processOrioksRefresh(c, tgID, text, lang)
	case StateAwaitingCUAuth:
		// Instantly delete message with bff.cookie for security
		_ = c.Delete()
		return s.processCUInput(c, tgID, text, lang)
	case StateAwaitingCURefresh:
		_ = c.Delete()
		return s.processCURefresh(c, tgID, text, lang)
	case StateAwaitingInviteCode:
		return s.processInviteInput(c, tgID, text, lang)
	case StateAwaitingMinecraftNick, StateAwaitingMojangConfirmation:
		return s.processMinecraftNickInput(c, tgID, text, lang)
	case StateAwaitingUnlinkConfirmation:
		upper := strings.ToUpper(text)
		if upper == "CONFIRM" || upper == "ДА" || upper == "YES" {
			return s.processUnlink(c, tgID, lang)
		}
		s.setState(tgID, StateNone)
		user, _ := s.store.GetUser(tgID)
		menu, _ := s.getMenu(lang, user, tgID)
		return c.Send(i18n.T(lang, "unlink_cancelled"), menu)
	case StateAdminSearch:
		return s.processAdminSearch(c, tgID, text)
	case StateAdminEditTag:
		return s.processAdminEditTag(c, tgID, text)
	case StateAdminCustomInvite:
		return s.processAdminCustomInvite(c, tgID, text)
	default:
		return c.Send(i18n.T(lang, "err_unknown_command"))
	}
}

func (s *Service) processCUInput(c tele.Context, tgID int64, input, lang string) error {
	statusMsg, _ := s.bot.Send(c.Recipient(), i18n.T(lang, "cu_verifying"))
	student, err := s.cu.GetStudentProfile(input)
	if statusMsg != nil {
		_ = s.bot.Delete(statusMsg)
	}

	if err != nil {
		if errors.Is(err, cu.ErrInvalidCookie) {
			return c.Send(i18n.T(lang, "err_cu_invalid"), tele.ModeHTML)
		}
		if errors.Is(err, cu.ErrNotEnrolled) {
			return c.Send(i18n.T(lang, "err_cu_not_enrolled"), tele.ModeHTML)
		}
		log.Printf("[ERROR] Central University LMS request failed: %v", err)
		return c.Send(i18n.T(lang, "err_cu_api"))
	}

	externalID := student.ExternalID()
	existingUser, err := s.store.GetUserByOrioksID(externalID)
	if err != nil {
		log.Printf("[ERROR] Storage check failed for CU ID %s: %v", externalID, err)
		return c.Send(i18n.T(lang, "err_db"))
	}
	if existingUser != nil && existingUser.TelegramID != tgID {
		s.setState(tgID, StateNone)
		return c.Send(i18n.T(lang, "err_cu_twink"))
	}

	fullName := student.FullName()
	tag := student.StudyGroupTag()
	// Ephemeral bff.cookie is intentionally NOT stored (empty token -> NULL in SQLite)
	if err := s.store.LinkExternalAccount(tgID, storage.ProviderCU, externalID, "", fullName, tag, lang); err != nil {
		log.Printf("[ERROR] Failed to save CU student: %v", err)
		return c.Send(i18n.T(lang, "err_db"))
	}

	s.setState(tgID, StateAwaitingMinecraftNick)
	return c.Send(
		i18n.T(lang, "cu_success_prompt_nick", html.EscapeString(tag)),
		tele.ModeHTML,
	)
}

func (s *Service) processInviteInput(c tele.Context, tgID int64, code, lang string) error {
	senderName := strings.TrimSpace(c.Sender().FirstName + " " + c.Sender().LastName)
	if senderName == "" && c.Sender().Username != "" {
		senderName = "@" + c.Sender().Username
	}

	inv, err := s.store.RedeemInvite(code, tgID, senderName, lang)
	if err != nil {
		if errors.Is(err, storage.ErrInviteNotFound) {
			return c.Send(i18n.T(lang, "err_invite_not_found"))
		}
		if errors.Is(err, storage.ErrInviteAlreadyUsed) {
			return c.Send(i18n.T(lang, "err_invite_used"))
		}
		log.Printf("[ERROR] Failed to redeem invite code for user %d: %v", tgID, err)
		return c.Send(i18n.T(lang, "err_db"))
	}

	s.setState(tgID, StateAwaitingMinecraftNick)
	if inv.Tag != "" {
		return c.Send(
			i18n.T(lang, "invite_success_prompt_nick", html.EscapeString(inv.Tag)),
			tele.ModeHTML,
		)
	}
	return c.Send(i18n.T(lang, "invite_success_no_tag_prompt_nick"), tele.ModeHTML)
}

func (s *Service) verifyOrioksEphemeral(input string) (student *orioks.Student, revokeWarn bool, err error) {
	var token string
	var isNewToken bool

	if len(input) == 32 && !strings.Contains(input, ":") {
		token = input
	} else if strings.Contains(input, ":") {
		parts := strings.SplitN(input, ":", 2)
		login := strings.TrimSpace(parts[0])
		password := strings.TrimSpace(parts[1])
		if login == "" || password == "" {
			return nil, false, errInvalidOrioksFormat
		}
		token, err = s.orioks.Authenticate(login, password)
		if err != nil {
			return nil, false, err
		}
		isNewToken = true
	} else {
		return nil, false, errInvalidOrioksFormat
	}

	// Strictly revoke any newly minted token synchronously with retries and active 401 probe
	// so we never leak slots from the student's 8-token ORIOKS quota.
	// User-supplied 32-char tokens are never revoked and never persisted.
	defer func() {
		if !isNewToken || token == "" {
			return
		}
		if revErr := s.orioks.RevokeTokenWithRetry(token, 3); revErr != nil {
			log.Printf("[WARN] Failed to confirm ephemeral ORIOKS token revocation after 3 attempts: %v", revErr)
			revokeWarn = true
		}
	}()

	student, err = s.orioks.GetStudentProfile(token)
	if err != nil {
		return nil, false, err
	}
	return student, false, nil
}

func (s *Service) sendOrioksError(c tele.Context, lang string, err error) error {
	if errors.Is(err, errInvalidOrioksFormat) {
		return c.Send(i18n.T(lang, "err_invalid_format"))
	}
	if errors.Is(err, orioks.ErrInvalidCredentials) {
		return c.Send(i18n.T(lang, "err_invalid_credentials"))
	}
	if errors.Is(err, orioks.ErrTokenLimitExceeded) {
		return c.Send(i18n.T(lang, "err_token_limit"), tele.ModeMarkdown)
	}
	if errors.Is(err, orioks.ErrInvalidToken) {
		return c.Send(i18n.T(lang, "err_invalid_token"))
	}
	log.Printf("[ERROR] ORIOKS request failed: %v", err)
	return c.Send(i18n.T(lang, "err_orioks_api"))
}

func (s *Service) processOrioksInput(c tele.Context, tgID int64, input, lang string) error {
	statusMsg, _ := s.bot.Send(c.Recipient(), i18n.T(lang, "orioks_verifying"))
	student, revokeWarn, err := s.verifyOrioksEphemeral(input)
	if statusMsg != nil {
		_ = s.bot.Delete(statusMsg)
	}
	if err != nil {
		return s.sendOrioksError(c, lang, err)
	}

	recordID := student.GetRecordBookString()

	existingUser, err := s.store.GetUserByOrioksID(recordID)
	if err != nil {
		log.Printf("[ERROR] Storage check failed for orioks ID %s: %v", recordID, err)
		return c.Send(i18n.T(lang, "err_db"))
	}
	if existingUser != nil && existingUser.TelegramID != tgID {
		s.setState(tgID, StateNone)
		return c.Send(i18n.T(lang, "err_twink_detected"))
	}

	// Never store ORIOKS tokens in SQLite (empty string -> NULL)
	if err := s.store.LinkOrioksStudent(tgID, recordID, "", student.FullName, student.Group, lang); err != nil {
		log.Printf("[ERROR] Failed to save student: %v", err)
		return c.Send(i18n.T(lang, "err_db"))
	}

	s.setState(tgID, StateAwaitingMinecraftNick)
	reply := i18n.T(
		lang,
		"orioks_success_prompt_nick",
		html.EscapeString(student.Group),
		html.EscapeString(recordID),
	)
	if revokeWarn {
		reply += i18n.T(lang, "orioks_revoke_warn")
	}
	return c.Send(reply, tele.ModeHTML)
}

func (s *Service) processOrioksRefresh(c tele.Context, tgID int64, input, lang string) error {
	user, err := s.store.GetUser(tgID)
	if err != nil || user == nil || !user.OrioksID.Valid {
		s.setState(tgID, StateNone)
		return c.Send(i18n.T(lang, "status_unauthorized"))
	}

	statusMsg, _ := s.bot.Send(c.Recipient(), i18n.T(lang, "orioks_verifying"))
	student, revokeWarn, err := s.verifyOrioksEphemeral(input)
	if statusMsg != nil {
		_ = s.bot.Delete(statusMsg)
	}
	if err != nil {
		return s.sendOrioksError(c, lang, err)
	}

	if student.GetRecordBookString() != user.OrioksID.String {
		s.setState(tgID, StateNone)
		return c.Send(i18n.T(lang, "refresh_group_mismatch"))
	}

	if err := s.store.UpdateUserGroup(tgID, student.Group); err != nil {
		log.Printf("[ERROR] UpdateUserGroup(%d) failed: %v", tgID, err)
		s.setState(tgID, StateNone)
		return c.Send(i18n.T(lang, "err_db"))
	}

	// Clean up any legacy persisted ORIOKS token from older versions to free student's quota
	if user.OrioksToken.Valid && user.OrioksToken.String != "" {
		if revErr := s.orioks.RevokeTokenWithRetry(user.OrioksToken.String, 3); revErr == nil {
			_ = s.store.ClearOrioksToken(tgID)
		}
	}

	s.setState(tgID, StateNone)
	reply := i18n.T(lang, "refresh_group_success", html.EscapeString(student.Group))
	if revokeWarn {
		reply += i18n.T(lang, "orioks_revoke_warn")
	}
	return c.Send(reply, tele.ModeHTML)
}

func (s *Service) processCURefresh(c tele.Context, tgID int64, input, lang string) error {
	user, err := s.store.GetUser(tgID)
	if err != nil || user == nil || !user.OrioksID.Valid {
		s.setState(tgID, StateNone)
		return c.Send(i18n.T(lang, "status_unauthorized"))
	}

	statusMsg, _ := s.bot.Send(c.Recipient(), i18n.T(lang, "cu_verifying"))
	student, err := s.cu.GetStudentProfile(input)
	if statusMsg != nil {
		_ = s.bot.Delete(statusMsg)
	}
	if err != nil {
		if errors.Is(err, cu.ErrInvalidCookie) {
			return c.Send(i18n.T(lang, "err_cu_invalid"), tele.ModeHTML)
		}
		if errors.Is(err, cu.ErrNotEnrolled) {
			return c.Send(i18n.T(lang, "err_cu_not_enrolled"), tele.ModeHTML)
		}
		log.Printf("[ERROR] Central University LMS refresh failed: %v", err)
		return c.Send(i18n.T(lang, "err_cu_api"))
	}

	if student.ExternalID() != user.OrioksID.String {
		s.setState(tgID, StateNone)
		return c.Send(i18n.T(lang, "refresh_group_mismatch"))
	}

	tag := student.StudyGroupTag()
	if err := s.store.UpdateUserGroup(tgID, tag); err != nil {
		log.Printf("[ERROR] UpdateUserGroup(%d) failed: %v", tgID, err)
		s.setState(tgID, StateNone)
		return c.Send(i18n.T(lang, "err_db"))
	}

	s.setState(tgID, StateNone)
	return c.Send(i18n.T(lang, "refresh_group_success", html.EscapeString(tag)), tele.ModeHTML)
}

func (s *Service) processMinecraftNickInput(c tele.Context, tgID int64, nick, lang string) error {
	if !nickRegex.MatchString(nick) {
		return c.Send(i18n.T(lang, "err_nick_format"))
	}

	existingUser, err := s.store.GetUserByMinecraftNick(nick)
	if err != nil {
		log.Printf("[ERROR] Local SQLite nick check failed for %q: %v", nick, err)
		return c.Send(i18n.T(lang, "err_db"))
	}
	if existingUser != nil {
		return c.Send(i18n.T(lang, "err_nick_taken", nick), tele.ModeMarkdown)
	}

	exists, err := mojang.CheckNickname(nick)
	if err != nil {
		log.Printf("[WARN] Mojang check failed for %q, failing open: %v", nick, err)
	}

	if !exists {
		return s.completeRegistration(c, tgID, nick, lang)
	}

	s.setCandidateNick(tgID, nick)
	s.setState(tgID, StateAwaitingMojangConfirmation)

	inlineMenu := &tele.ReplyMarkup{}
	btnConfirm := inlineMenu.Data(i18n.T(lang, "btn_mojang_continue"), "btn_confirm_mojang_nick")
	btnCancel := inlineMenu.Data(i18n.T(lang, "btn_mojang_change"), "btn_cancel_mojang_nick")
	inlineMenu.Inline(inlineMenu.Row(btnConfirm, btnCancel))

	advisoryMsg := i18n.T(lang, "mojang_warn_notice", nick)
	return c.Send(advisoryMsg, inlineMenu, tele.ModeMarkdown)
}

func (s *Service) completeRegistration(c tele.Context, tgID int64, nick, lang string) error {
	tokenBytes := make([]byte, 16)
	_, _ = rand.Read(tokenBytes)
	authToken := hex.EncodeToString(tokenBytes)

	if err := s.store.SetMinecraftNick(tgID, nick, authToken); err != nil {
		log.Printf("[ERROR] Failed to save nickname: %v", err)
		return c.Send(i18n.T(lang, "err_db"))
	}

	s.setState(tgID, StateNone)
	s.clearCandidateNick(tgID)

	updatedUser, err := s.store.GetUserByTelegramID(tgID)
	if err != nil || updatedUser == nil {
		log.Printf("[ERROR] Failed to fetch updated user %d: %v", tgID, err)
		return c.Send(i18n.T(lang, "err_db"))
	}

	menu, _ := s.getMenu(lang, updatedUser, tgID)

	ticketMsg := i18n.T(
		lang,
		"registration_complete",
		html.EscapeString(nick),
		html.EscapeString(authToken),
		html.EscapeString(s.cfg.ServerAddress),
		html.EscapeString(authToken),
	)
	return c.Send(ticketMsg, menu, tele.ModeHTML)
}

func (s *Service) processUnlink(c tele.Context, tgID int64, lang string) error {
	user, err := s.store.GetUser(tgID)
	if err != nil || user == nil {
		s.setState(tgID, StateNone)
		return c.Send(i18n.T(lang, "unlink_not_linked"))
	}

	hadOrioksToken := user.OrioksToken.Valid && user.OrioksToken.String != ""
	if hadOrioksToken {
		_ = c.Send(i18n.T(lang, "unlink_progress"))
		if err := s.orioks.RevokeTokenWithRetry(user.OrioksToken.String, 3); err != nil {
			log.Printf("[ERROR] Strict token revocation failed for user %d: %v", tgID, err)
			s.setState(tgID, StateNone)
			return c.Send(i18n.T(lang, "unlink_err_orioks"))
		}
		log.Printf("[INFO] Verified: token for user %d is dead in ORIOKS", tgID)
	}

	if err := s.store.DeleteUser(tgID); err != nil {
		log.Printf("[ERROR] Failed to delete user %d from db: %v", tgID, err)
		return c.Send(i18n.T(lang, "err_db"))
	}

	if s.logins != nil && user.MinecraftNick.Valid {
		s.logins.ClearNickPending(user.MinecraftNick.String)
	}

	s.setState(tgID, StateNone)

	guestMenu, _ := s.getMenu(lang, nil, tgID)

	msgKey := "unlink_success_external"
	if hadOrioksToken {
		msgKey = "unlink_success"
	}
	return c.Send(
		i18n.T(lang, msgKey),
		guestMenu,
		tele.ModeMarkdown,
	)
}

func (s *Service) Start() {
	s.bot.Start()
}

func (s *Service) Stop() {
	s.bot.Stop()
}
