package storage_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Retr0xCC/outpost-backend/internal/storage"
)

func setupTestDB(t *testing.T) (*storage.Storage, func()) {
	t.Helper()
	tmpDir, err := os.MkdirTemp("", "outpost-storage-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}

	dbPath := filepath.Join(tmpDir, "test.db")
	store, err := storage.New(dbPath)
	if err != nil {
		os.RemoveAll(tmpDir)
		t.Fatalf("failed to init test storage: %v", err)
	}

	cleanup := func() {
		_ = store.Close()
		_ = os.RemoveAll(tmpDir)
	}

	return store, cleanup
}

func TestStorageUserLifecycle(t *testing.T) {
	store, cleanup := setupTestDB(t)
	defer cleanup()

	const tgID int64 = 987654321

	// 1. Initial lookup on empty database
	user, err := store.GetUserByTelegramID(tgID)
	if err != nil {
		t.Fatalf("unexpected error on GetUserByTelegramID: %v", err)
	}
	if user != nil {
		t.Fatalf("expected nil user for unregistered tgID, got %+v", user)
	}

	// 2. Upsert guest user
	if err := store.UpsertTelegramUser(tgID, "en"); err != nil {
		t.Fatalf("failed to upsert guest: %v", err)
	}

	user, err = store.GetUserByTelegramID(tgID)
	if err != nil {
		t.Fatalf("failed to get user: %v", err)
	}
	if user == nil {
		t.Fatal("expected user to exist after upsert")
	}
	if user.Language != "en" {
		t.Errorf("expected language 'en', got %q", user.Language)
	}
	if user.OrioksID.Valid {
		t.Error("expected OrioksID to be invalid for new guest")
	}

	// 3. Link ORIOKS student
	if err := store.LinkOrioksStudent(tgID, "8120843", "orioks-token-32-chars-long1234", "Иванов Иван", "ИКТСС-11"); err != nil {
		t.Fatalf("failed to link orioks student: %v", err)
	}

	user, err = store.GetUserByTelegramID(tgID)
	if err != nil {
		t.Fatalf("failed to get user: %v", err)
	}
	if !user.OrioksID.Valid || user.OrioksID.String != "8120843" {
		t.Errorf("expected OrioksID '8120843', got %v", user.OrioksID)
	}
	if !user.FullName.Valid || user.FullName.String != "Иванов Иван" {
		t.Errorf("expected FullName 'Иванов Иван', got %v", user.FullName)
	}

	// 4. Set Minecraft nickname and auth token
	if err := store.SetMinecraftNick(tgID, "Retr0", "auth-token-secret-12345"); err != nil {
		t.Fatalf("failed to set minecraft nick: %v", err)
	}

	user, err = store.GetUserByTelegramID(tgID)
	if err != nil {
		t.Fatalf("failed to get user: %v", err)
	}
	if !user.MinecraftNick.Valid || user.MinecraftNick.String != "Retr0" {
		t.Errorf("expected nick 'Retr0', got %v", user.MinecraftNick)
	}
	if !user.AuthToken.Valid || user.AuthToken.String != "auth-token-secret-12345" {
		t.Errorf("expected auth token 'auth-token-secret-12345', got %v", user.AuthToken)
	}

	// 5. Subsequent UpsertTelegramUser must NOT wipe existing student, nickname, or auth data
	if err := store.UpsertTelegramUser(tgID, "ru"); err != nil {
		t.Fatalf("upsert on existing user failed: %v", err)
	}

	user, err = store.GetUserByTelegramID(tgID)
	if err != nil {
		t.Fatalf("failed to get user: %v", err)
	}
	if user.Language != "ru" {
		t.Errorf("expected language to update to 'ru', got %q", user.Language)
	}
	if !user.OrioksID.Valid || user.OrioksID.String != "8120843" {
		t.Errorf("expected OrioksID preserved, got %v", user.OrioksID)
	}
	if !user.OrioksToken.Valid || user.OrioksToken.String != "orioks-token-32-chars-long1234" {
		t.Errorf("expected OrioksToken preserved, got %v", user.OrioksToken)
	}
	if !user.FullName.Valid || user.FullName.String != "Иванов Иван" {
		t.Errorf("expected FullName preserved, got %v", user.FullName)
	}
	if !user.StudyGroup.Valid || user.StudyGroup.String != "ИКТСС-11" {
		t.Errorf("expected StudyGroup preserved, got %v", user.StudyGroup)
	}
	if !user.MinecraftNick.Valid || user.MinecraftNick.String != "Retr0" {
		t.Errorf("expected MinecraftNick preserved, got %v", user.MinecraftNick)
	}
	if !user.AuthToken.Valid || user.AuthToken.String != "auth-token-secret-12345" {
		t.Errorf("expected AuthToken preserved, got %v", user.AuthToken)
	}
	if user.Role != "student" {
		t.Errorf("expected Role preserved as 'student', got %q", user.Role)
	}

	// 6. Delete user (unlink)
	if err := store.DeleteUser(tgID); err != nil {
		t.Fatalf("failed to delete user: %v", err)
	}

	user, err = store.GetUserByTelegramID(tgID)
	if err != nil {
		t.Fatalf("error checking deleted user: %v", err)
	}
	if user != nil {
		t.Errorf("expected user to be nil after deletion, got %+v", user)
	}
}

func TestAntiTwinkOrioksUniqueConstraint(t *testing.T) {
	store, cleanup := setupTestDB(t)
	defer cleanup()

	const tgUser1 int64 = 111111111
	const tgUser2 int64 = 222222222
	const sharedOrioksID = "8120843"

	// 1. Check lookup on non-existent orioks_id
	user, err := store.GetUserByOrioksID(sharedOrioksID)
	if err != nil {
		t.Fatalf("unexpected error on GetUserByOrioksID: %v", err)
	}
	if user != nil {
		t.Fatalf("expected nil user for unused orioks_id, got %+v", user)
	}

	// 2. Register first student
	if err := store.UpsertTelegramUser(tgUser1, "ru"); err != nil {
		t.Fatalf("failed to create tgUser1: %v", err)
	}
	if err := store.LinkOrioksStudent(tgUser1, sharedOrioksID, "token-1", "Иван Иванов", "ИКТСС-11"); err != nil {
		t.Fatalf("failed to link student to tgUser1: %v", err)
	}

	// Verify GetUserByOrioksID retrieves tgUser1
	user, err = store.GetUserByOrioksID(sharedOrioksID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user == nil || user.TelegramID != tgUser1 {
		t.Fatalf("expected user with tgID %d, got %+v", tgUser1, user)
	}

	// Verify IsOrioksLinked
	existingTg, linked, err := store.IsOrioksLinked(sharedOrioksID)
	if err != nil || !linked || existingTg != tgUser1 {
		t.Fatalf("IsOrioksLinked = (%d, %v, %v); want (%d, true, nil)", existingTg, linked, err, tgUser1)
	}

	// 3. Register second student (twink attempt)
	if err := store.UpsertTelegramUser(tgUser2, "ru"); err != nil {
		t.Fatalf("failed to create tgUser2: %v", err)
	}

	// Attempting to link the same orioks_id to tgUser2 MUST fail at DB level due to UNIQUE constraint
	err = store.LinkOrioksStudent(tgUser2, sharedOrioksID, "token-2", "Иван Иванов", "ИКТСС-11")
	if err == nil {
		t.Fatal("expected UNIQUE constraint violation when linking same orioks_id to second telegram user, got nil")
	}

	// 4. Test Case-Insensitive Unique Nickname Constraint
	if err := store.SetMinecraftNick(tgUser1, "Retr0", "auth-token-1"); err != nil {
		t.Fatalf("failed to set nick on tgUser1: %v", err)
	}

	taken, err := store.IsNickTaken("retr0") // case-insensitive check
	if err != nil || !taken {
		t.Fatalf("expected IsNickTaken('retr0') = true, got %v, err=%v", taken, err)
	}

	// Direct DB attempt to set duplicate nickname (case-insensitive) on another user MUST fail
	err = store.SetMinecraftNick(tgUser2, "RETR0", "auth-token-2")
	if err == nil {
		t.Fatal("expected UNIQUE constraint violation for duplicate case-insensitive nickname, got nil")
	}
}

func TestGetUserByMinecraftNick(t *testing.T) {
	store, cleanup := setupTestDB(t)
	defer cleanup()

	const tgID int64 = 555555555

	// 1. Query non-existent nick
	u, err := store.GetUserByMinecraftNick("NonExistent")
	if err != nil {
		t.Fatalf("unexpected error querying non-existent nick: %v", err)
	}
	if u != nil {
		t.Fatalf("expected nil user, got %+v", u)
	}

	// 2. Insert user and set nick
	if err := store.UpsertTelegramUser(tgID, "ru"); err != nil {
		t.Fatalf("failed to create user: %v", err)
	}
	if err := store.SetMinecraftNick(tgID, "Steve_Dev", "secret-token-abc"); err != nil {
		t.Fatalf("failed to set nick: %v", err)
	}

	// 3. Exact match
	u, err = store.GetUserByMinecraftNick("Steve_Dev")
	if err != nil {
		t.Fatalf("unexpected error on exact match: %v", err)
	}
	if u == nil || u.TelegramID != tgID {
		t.Fatalf("expected user %d, got %+v", tgID, u)
	}

	// 4. Case-insensitive match
	u, err = store.GetUserByMinecraftNick("steve_dev")
	if err != nil {
		t.Fatalf("unexpected error on lowercase match: %v", err)
	}
	if u == nil || u.TelegramID != tgID {
		t.Fatalf("expected user %d on lowercase match, got %+v", tgID, u)
	}

	u, err = store.GetUserByMinecraftNick("STEVE_DEV")
	if err != nil {
		t.Fatalf("unexpected error on uppercase match: %v", err)
	}
	if u == nil || u.TelegramID != tgID {
		t.Fatalf("expected user %d on uppercase match, got %+v", tgID, u)
	}
}

func TestLinkOrioksStudentUpsertGuarantee(t *testing.T) {
	store, cleanup := setupTestDB(t)
	defer cleanup()

	const tgID int64 = 777777777

	// 1. Ensure user does not exist initially
	user, err := store.GetUserByTelegramID(tgID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user != nil {
		t.Fatalf("expected nil user, got %+v", user)
	}

	// 2. Direct linking of unlinked / never-started user must UPSERT the record
	if err := store.LinkOrioksStudent(tgID, "8120999", "tok-32-chars-guarantee-test123", "Петров Петр", "ИКТСС-12", "en"); err != nil {
		t.Fatalf("failed to link orioks student on fresh user: %v", err)
	}

	user, err = store.GetUserByTelegramID(tgID)
	if err != nil {
		t.Fatalf("failed to get user: %v", err)
	}
	if user == nil {
		t.Fatal("expected user to be created by LinkOrioksStudent UPSERT")
	}
	if user.TelegramID != tgID {
		t.Errorf("expected tgID %d, got %d", tgID, user.TelegramID)
	}
	if user.Language != "en" {
		t.Errorf("expected language 'en', got %q", user.Language)
	}
	if !user.OrioksID.Valid || user.OrioksID.String != "8120999" {
		t.Errorf("expected OrioksID '8120999', got %v", user.OrioksID)
	}
	if !user.FullName.Valid || user.FullName.String != "Петров Петр" {
		t.Errorf("expected FullName 'Петров Петр', got %v", user.FullName)
	}
	if !user.StudyGroup.Valid || user.StudyGroup.String != "ИКТСС-12" {
		t.Errorf("expected StudyGroup 'ИКТСС-12', got %v", user.StudyGroup)
	}

	// 3. Set nickname on the upserted user
	if err := store.SetMinecraftNick(tgID, "Petrov", "auth-token-999"); err != nil {
		t.Fatalf("failed to set nick on upserted user: %v", err)
	}

	user, err = store.GetUserByTelegramID(tgID)
	if err != nil {
		t.Fatalf("failed to get user: %v", err)
	}
	if !user.MinecraftNick.Valid || user.MinecraftNick.String != "Petrov" {
		t.Errorf("expected nick 'Petrov', got %v", user.MinecraftNick)
	}
	if !user.AuthToken.Valid || user.AuthToken.String != "auth-token-999" {
		t.Errorf("expected auth token 'auth-token-999', got %v", user.AuthToken)
	}
}

func TestSetMinecraftNickNonExistentUserFails(t *testing.T) {
	store, cleanup := setupTestDB(t)
	defer cleanup()

	const nonExistentTgID int64 = 404040404

	err := store.SetMinecraftNick(nonExistentTgID, "Ghost", "tok-ghost")
	if err == nil {
		t.Fatal("expected error setting nickname on non-existent user, got nil")
	}
}

func TestVerifyAuthTokenAndExactCase(t *testing.T) {
	store, cleanup := setupTestDB(t)
	defer cleanup()

	const tgID int64 = 888888888
	if err := store.LinkOrioksStudent(tgID, "8121000", "orioks-tok", "Alex Tester", "P-11", "ru"); err != nil {
		t.Fatalf("failed to link: %v", err)
	}
	if err := store.SetMinecraftNick(tgID, "Retr0", "secret-token-123"); err != nil {
		t.Fatalf("failed to set nick: %v", err)
	}

	// Exact nick + valid token -> OK
	u, err := store.VerifyAuthToken("Retr0", "secret-token-123")
	if err != nil || u == nil || u.TelegramID != tgID {
		t.Fatalf("expected valid verification, got user=%+v err=%v", u, err)
	}

	// Wrong case -> NickCaseMismatchError
	_, err = store.VerifyAuthToken("retr0", "secret-token-123")
	var caseErr *storage.NickCaseMismatchError
	if !errors.As(err, &caseErr) || caseErr.Expected != "Retr0" {
		t.Fatalf("expected NickCaseMismatchError(Retr0), got %v", err)
	}

	// Wrong token -> ErrInvalidAuthToken
	_, err = store.VerifyAuthToken("Retr0", "wrong-token")
	if !errors.Is(err, storage.ErrInvalidAuthToken) {
		t.Fatalf("expected ErrInvalidAuthToken, got %v", err)
	}

	// Unregistered nick -> ErrUserNotFound
	_, err = store.VerifyAuthToken("Nobody", "secret-token-123")
	if !errors.Is(err, storage.ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}
}

func TestTrustedSessionsLifecycle(t *testing.T) {
	store, cleanup := setupTestDB(t)
	defer cleanup()

	const nick = "Retr0"
	const ip = "203.0.113.42"

	ok, err := store.IsTrustedSession(nick, ip)
	if err != nil || ok {
		t.Fatalf("expected not trusted initially, got ok=%v err=%v", ok, err)
	}

	// Save active 24h session
	if err := store.SaveTrustedSession(nick, ip, time.Now().Add(24*time.Hour)); err != nil {
		t.Fatalf("failed to save trusted session: %v", err)
	}

	ok, err = store.IsTrustedSession(nick, ip)
	if err != nil || !ok {
		t.Fatalf("expected trusted session to be active, got ok=%v err=%v", ok, err)
	}

	// Different IP must NOT be trusted
	ok, err = store.IsTrustedSession(nick, "198.51.100.7")
	if err != nil || ok {
		t.Fatalf("expected different IP not trusted, got ok=%v err=%v", ok, err)
	}

	cnt, err := store.CountTrustedSessions(nick)
	if err != nil || cnt != 1 {
		t.Fatalf("expected 1 active trusted session, got %d (err=%v)", cnt, err)
	}

	// Clear sessions
	cleared, err := store.ClearTrustedSessions(nick)
	if err != nil || cleared != 1 {
		t.Fatalf("expected 1 cleared session, got %d (err=%v)", cleared, err)
	}

	ok, err = store.IsTrustedSession(nick, ip)
	if err != nil || ok {
		t.Fatalf("expected session cleared, got ok=%v err=%v", ok, err)
	}

	// Expired session must return false
	if err := store.SaveTrustedSession(nick, ip, time.Now().Add(-1*time.Minute)); err != nil {
		t.Fatalf("failed to save expired session: %v", err)
	}
	ok, err = store.IsTrustedSession(nick, ip)
	if err != nil || ok {
		t.Fatalf("expected expired session not trusted, got ok=%v err=%v", ok, err)
	}
}

func TestExternalProvidersInvitesAndAdminQueries(t *testing.T) {
	store, cleanup := setupTestDB(t)
	defer cleanup()

	// 1. Link ORIOKS user and CU user (CU has empty token -> stored as NULL)
	if err := store.LinkOrioksStudent(1001, "8120001", "orioks-tok-1", "Иванов Иван", "ИКТ-21", "ru"); err != nil {
		t.Fatalf("link orioks failed: %v", err)
	}
	if err := store.SetMinecraftNick(1001, "IvanMiet", "auth-1"); err != nil {
		t.Fatalf("set nick 1001 failed: %v", err)
	}

	if err := store.LinkExternalAccount(1002, storage.ProviderCU, "cu:uuid-1234", "", "Петров Пётр", "ЦУ-24", "ru"); err != nil {
		t.Fatalf("link cu failed: %v", err)
	}
	if err := store.SetMinecraftNick(1002, "PetrCU", "auth-2"); err != nil {
		t.Fatalf("set nick 1002 failed: %v", err)
	}

	cuUser, err := store.GetUser(1002)
	if err != nil || cuUser == nil {
		t.Fatalf("failed to fetch CU user: %v", err)
	}
	if cuUser.AuthProvider != storage.ProviderCU {
		t.Errorf("expected provider %q, got %q", storage.ProviderCU, cuUser.AuthProvider)
	}
	if cuUser.OrioksToken.Valid {
		t.Errorf("expected CU user OrioksToken to be NULL, got %v", cuUser.OrioksToken)
	}

	// 2. Create and redeem invite code
	if err := store.CreateInvite("OUTPOST-TEST-1234", "Гость", "Friend Alex", 999); err != nil {
		t.Fatalf("CreateInvite failed: %v", err)
	}
	if err := store.CreateInvite("OUTPOST-DEL-9999", "ЦУ", "Unused", 999); err != nil {
		t.Fatalf("CreateInvite 2 failed: %v", err)
	}

	active, totalInv, err := store.ListActiveInvites(10, 0)
	if err != nil || totalInv != 2 || len(active) != 2 {
		t.Fatalf("expected 2 active invites, got len=%d total=%d err=%v", len(active), totalInv, err)
	}

	// Delete second invite
	deleted, err := store.DeleteInvite("OUTPOST-DEL-9999")
	if err != nil || !deleted {
		t.Fatalf("expected invite deleted, got deleted=%v err=%v", deleted, err)
	}

	// Redeem first invite (case-insensitive)
	inv, err := store.RedeemInvite("outpost-test-1234", 1003, "Alex", "ru")
	if err != nil || inv == nil || inv.Tag != "Гость" {
		t.Fatalf("RedeemInvite failed: inv=%+v err=%v", inv, err)
	}

	// Double-redeem must fail with ErrInviteAlreadyUsed
	_, err = store.RedeemInvite("OUTPOST-TEST-1234", 1004, "Bob", "ru")
	if !errors.Is(err, storage.ErrInviteAlreadyUsed) {
		t.Fatalf("expected ErrInviteAlreadyUsed on second redeem, got %v", err)
	}

	// Non-existent invite -> ErrInviteNotFound
	_, err = store.RedeemInvite("OUTPOST-NOPE-0000", 1004, "Bob", "ru")
	if !errors.Is(err, storage.ErrInviteNotFound) {
		t.Fatalf("expected ErrInviteNotFound, got %v", err)
	}

	// 3. Update user tag/group
	if err := store.UpdateUserGroup(1003, "Друг"); err != nil {
		t.Fatalf("UpdateUserGroup failed: %v", err)
	}
	u3, err := store.GetUser(1003)
	if err != nil || u3 == nil || u3.StudyGroup.String != "Друг" {
		t.Fatalf("expected updated group 'Друг', got %+v err=%v", u3, err)
	}

	// 4. Stats, ListUsers, SearchUsers
	stats, err := store.GetStats()
	if err != nil {
		t.Fatalf("GetStats failed: %v", err)
	}
	if stats.TotalLinked != 3 || stats.OrioksCount != 1 || stats.CUCount != 1 || stats.InviteCount != 1 || stats.ActiveInvites != 0 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	users, total, err := store.ListUsers(2, 0)
	if err != nil || total != 3 || len(users) != 2 {
		t.Fatalf("ListUsers page 0 unexpected: len=%d total=%d err=%v", len(users), total, err)
	}

	found, err := store.SearchUsers("PetrCU", 5)
	if err != nil || len(found) != 1 || found[0].TelegramID != 1002 {
		t.Fatalf("SearchUsers('PetrCU') unexpected: %+v err=%v", found, err)
	}
}
