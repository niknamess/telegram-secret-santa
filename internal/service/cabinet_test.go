package service

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"telegram-secret-santa/internal/domain"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func inviteTokenFromMessages(t *testing.T, messages []telegramMessage) string {
	t.Helper()
	for i := len(messages) - 1; i >= 0; i-- {
		text := messages[i].Text
		if index := strings.Index(text, "?start="); index >= 0 {
			fields := strings.Fields(text[index+len("?start="):])
			if len(fields) > 0 {
				return fields[0]
			}
		}
	}
	t.Fatal("invite link was not found in outgoing messages")
	return ""
}

func lastTelegramMessage(t *testing.T, fake *fakeTelegramAPI) telegramMessage {
	t.Helper()
	messages := fake.allAttempts()
	if len(messages) == 0 {
		t.Fatal("no outgoing Telegram messages")
	}
	return messages[len(messages)-1]
}

func TestCabinetInviteJoinIsPersistentAndIdempotent(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot, fake := newTestBot(t, storage)
	if err := storage.SetParticipantLimit(2); err != nil {
		t.Fatal(err)
	}

	bot.HandleUpdate(commandUpdate("/cabinet", "admin", 99, 99))
	cabinet := lastTelegramMessage(t, fake)
	if !strings.Contains(cabinet.Text, "Лимит: 2") || !strings.Contains(cabinet.Text, "Участников: 0") {
		t.Fatalf("cabinet shows incorrect state: %q", cabinet.Text)
	}
	token := inviteTokenFromMessages(t, fake.allAttempts())
	if len(token) != 32 {
		t.Fatalf("unexpected invite token length %d", len(token))
	}

	fake.resetAttempts()
	bot.HandleUpdate(commandUpdate("/cabinet", "admin", 99, 99))
	if repeated := inviteTokenFromMessages(t, fake.allAttempts()); repeated != token {
		t.Fatalf("invite token changed between cabinet calls: %q != %q", repeated, token)
	}

	fake.resetAttempts()
	join := commandUpdate("/start "+token, "user1", 1, 1)
	bot.HandleUpdate(join)
	participant, err := storage.GetParticipant(1)
	if err != nil || participant == nil {
		t.Fatalf("invite join did not create participant: participant=%v err=%v", participant, err)
	}
	if response := lastTelegramMessage(t, fake).Text; !strings.Contains(response, "добавлены в игру") {
		t.Fatalf("unexpected invite join response: %q", response)
	}

	fake.resetAttempts()
	bot.HandleUpdate(join)
	count, err := storage.GetParticipantCount()
	if err != nil || count != 1 {
		t.Fatalf("repeated invite join duplicated participant: count=%d err=%v", count, err)
	}
	if response := lastTelegramMessage(t, fake).Text; !strings.Contains(response, "уже участвуете") {
		t.Fatalf("unexpected idempotent join response: %q", response)
	}

	bot.HandleUpdate(commandUpdate("/start "+token, "user2", 2, 2))
	bot.HandleUpdate(commandUpdate("/start "+token, "user3", 3, 3))
	count, err = storage.GetParticipantCount()
	if err != nil || count != 2 {
		t.Fatalf("participant limit was exceeded: count=%d err=%v", count, err)
	}
	participant, err = storage.GetParticipant(3)
	if err != nil || participant != nil {
		t.Fatalf("participant above limit was saved: participant=%v err=%v", participant, err)
	}
	if response := lastTelegramMessage(t, fake).Text; !strings.Contains(response, "лимит участников") {
		t.Fatalf("unexpected limit response: %q", response)
	}

	bot.HandleUpdate(commandUpdate("/start invalid-token", "user4", 4, 4))
	participant, err = storage.GetParticipant(4)
	if err != nil || participant != nil {
		t.Fatalf("invalid invite created participant: participant=%v err=%v", participant, err)
	}
	if response := lastTelegramMessage(t, fake).Text; !strings.Contains(response, "недействительна") {
		t.Fatalf("unexpected invalid invite response: %q", response)
	}
}

func TestNewInviteInvalidatesOldLink(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot, fake := newTestBot(t, storage)

	bot.HandleUpdate(commandUpdate("/invite", "admin", 99, 99))
	oldToken := inviteTokenFromMessages(t, fake.allAttempts())
	bot.HandleUpdate(commandUpdate("/newinvite", "admin", 99, 99))
	newToken := inviteTokenFromMessages(t, fake.allAttempts())
	if oldToken == newToken {
		t.Fatal("invite rotation did not change the token")
	}

	bot.HandleUpdate(commandUpdate("/start "+oldToken, "user1", 1, 1))
	participant, err := storage.GetParticipant(1)
	if err != nil || participant != nil {
		t.Fatalf("old invite was accepted: participant=%v err=%v", participant, err)
	}
	if response := lastTelegramMessage(t, fake).Text; !strings.Contains(response, "недействительна") {
		t.Fatalf("unexpected old invite response: %q", response)
	}

	bot.HandleUpdate(commandUpdate("/start "+newToken, "user1", 1, 1))
	participant, err = storage.GetParticipant(1)
	if err != nil || participant == nil {
		t.Fatalf("new invite was rejected: participant=%v err=%v", participant, err)
	}
}

func TestCabinetCommandsRequireAdmin(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot, fake := newTestBot(t, storage)
	commands := []string{"/cabinet", "/lk", "/setlimit 1", "/invite", "/inviteall", "/newinvite"}

	for _, command := range commands {
		bot.HandleUpdate(commandUpdate(command, "ordinary", 10, 10))
		if response := lastTelegramMessage(t, fake).Text; !strings.Contains(response, "только администраторам") {
			t.Fatalf("%s was available to non-admin: %q", command, response)
		}
	}
	if token, err := storage.GetInviteToken(); err != nil || token != "" {
		t.Fatalf("non-admin command created invite token: token=%q err=%v", token, err)
	}
	if limit, err := storage.GetParticipantLimit(); err != nil || limit != 0 {
		t.Fatalf("non-admin command changed limit: limit=%d err=%v", limit, err)
	}
}

func TestSetLimitValidationAndManualAdd(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot, fake := newTestBot(t, storage)
	for _, command := range []string{"/setlimit", "/setlimit -1", "/setlimit nope", "/setlimit 1 2"} {
		bot.HandleUpdate(commandUpdate(command, "admin", 99, 99))
		if response := lastTelegramMessage(t, fake).Text; !strings.Contains(response, "❌") {
			t.Fatalf("invalid limit command %q succeeded: %q", command, response)
		}
	}

	bot.HandleUpdate(commandUpdate("/setlimit 1", "admin", 99, 99))
	bot.HandleUpdate(commandUpdate("/add", "user1", 1, 1))
	bot.HandleUpdate(commandUpdate("/add", "user2", 2, 2))
	count, err := storage.GetParticipantCount()
	if err != nil || count != 1 {
		t.Fatalf("manual add exceeded limit: count=%d err=%v", count, err)
	}
	if response := lastTelegramMessage(t, fake).Text; !strings.Contains(response, "лимит участников") {
		t.Fatalf("unexpected manual limit response: %q", response)
	}

	bot.HandleUpdate(commandUpdate("/setlimit 0", "admin", 99, 99))
	bot.HandleUpdate(commandUpdate("/add", "user2", 2, 2))
	count, err = storage.GetParticipantCount()
	if err != nil || count != 2 {
		t.Fatalf("unlimited manual add failed: count=%d err=%v", count, err)
	}
}

func TestInviteUsesCurrentGroupChat(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot, fake := newTestBot(t, storage)
	update := commandUpdate("/invite", "admin", 99, -100500)
	update.Message.Chat.Type = "supergroup"

	bot.HandleUpdate(update)
	message := lastTelegramMessage(t, fake)
	if message.ChatID != -100500 {
		t.Fatalf("invite was sent to chat %d instead of group", message.ChatID)
	}
	if !strings.Contains(message.Text, "https://t.me/test_santa_bot?start=") {
		t.Fatalf("group invite does not contain deep link: %q", message.Text)
	}
}

func TestInviteAllSkipsParticipantsAndReportsFailures(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot, fake := newTestBot(t, storage)
	for id := int64(1); id <= 3; id++ {
		if err := storage.SaveKnownUser(testParticipants(id)[id]); err != nil {
			t.Fatal(err)
		}
	}
	if err := storage.SaveParticipant(testParticipants(2)[2]); err != nil {
		t.Fatal(err)
	}
	fake.setFailed(3, true)

	bot.HandleUpdate(commandUpdate("/inviteall", "admin", 99, 99))
	if fake.attemptCount(1) != 1 || fake.attemptCount(2) != 0 || fake.attemptCount(3) != 1 {
		t.Fatalf("unexpected private invite recipients: %+v", fake.allAttempts())
	}
	result := lastTelegramMessage(t, fake)
	if result.ChatID != 99 {
		t.Fatalf("broadcast result was sent to unexpected chat %d", result.ChatID)
	}
	for _, expected := range []string{"Отправлено: 1", "Уже участвуют: 1", "Ошибок: 1"} {
		if !strings.Contains(result.Text, expected) {
			t.Fatalf("broadcast result %q does not contain %q", result.Text, expected)
		}
	}
}

func TestEnrollParticipantIsAtomicUnderConcurrency(t *testing.T) {
	storage, _ := newTestStorage(t)
	if err := storage.SetInviteToken("valid-token"); err != nil {
		t.Fatal(err)
	}
	const (
		totalUsers = 24
		limit      = 5
	)

	start := make(chan struct{})
	statuses := make(chan domain.EnrollStatus, totalUsers)
	errors := make(chan error, totalUsers)
	var wg sync.WaitGroup
	for id := int64(1); id <= totalUsers; id++ {
		wg.Add(1)
		go func(userID int64) {
			defer wg.Done()
			<-start
			status, err := storage.EnrollParticipant(testParticipants(userID)[userID], "valid-token", limit)
			if err != nil {
				errors <- err
				return
			}
			statuses <- status
		}(id)
	}
	close(start)
	wg.Wait()
	close(statuses)
	close(errors)

	for err := range errors {
		t.Errorf("concurrent enrollment failed: %v", err)
	}
	joined := 0
	limited := 0
	for status := range statuses {
		switch status {
		case domain.EnrollJoined:
			joined++
		case domain.EnrollLimitReached:
			limited++
		default:
			t.Errorf("unexpected enrollment status %d", status)
		}
	}
	if joined != limit || limited != totalUsers-limit {
		t.Fatalf("unexpected enrollment results: joined=%d limited=%d", joined, limited)
	}
	count, err := storage.GetParticipantCount()
	if err != nil || count != limit {
		t.Fatalf("atomic participant count: got %d, want %d, err=%v", count, limit, err)
	}
	participants, err := storage.GetAllParticipants()
	if err != nil || len(participants) != limit {
		t.Fatalf("stored participants: got %d, want %d, err=%v", len(participants), limit, err)
	}
}

func TestEnrollParticipantValidatesTokenAndRepeatedUser(t *testing.T) {
	storage, _ := newTestStorage(t)
	if err := storage.SetInviteToken("valid-token"); err != nil {
		t.Fatal(err)
	}
	participant := testParticipants(1)[1]

	status, err := storage.EnrollParticipant(participant, "wrong-token", 1)
	if err != nil || status != domain.EnrollInvalidInvite {
		t.Fatalf("invalid token result: status=%d err=%v", status, err)
	}
	status, err = storage.EnrollParticipant(participant, "valid-token", 1)
	if err != nil || status != domain.EnrollJoined {
		t.Fatalf("first join result: status=%d err=%v", status, err)
	}
	status, err = storage.EnrollParticipant(participant, "valid-token", 1)
	if err != nil || status != domain.EnrollAlreadyParticipant {
		t.Fatalf("repeated join result: status=%d err=%v", status, err)
	}
	count, err := storage.GetParticipantCount()
	if err != nil || count != 1 {
		t.Fatalf("repeated join changed count: count=%d err=%v", count, err)
	}
}

func TestJoinParticipantByInviteRejectsEmptyToken(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot := &SecretSantaBot{Storage: storage}
	status, err := bot.JoinParticipantByInvite(&tgbotapi.User{ID: 1, FirstName: "User"}, "  ")
	if err != nil || status != domain.EnrollInvalidInvite {
		t.Fatalf("empty invite result: status=%d err=%v", status, err)
	}
	count, err := storage.GetParticipantCount()
	if err != nil || count != 0 {
		t.Fatalf("empty invite created participant: count=%d err=%v", count, err)
	}
}

func TestParticipantIndexMigration(t *testing.T) {
	storage, server := newTestStorage(t)
	server.Set("participant:1", `{"UserID":1,"Username":"legacy","FullName":"Legacy User"}`)

	if err := storage.syncParticipantIndex(); err != nil {
		t.Fatal(err)
	}
	count, err := storage.GetParticipantCount()
	if err != nil || count != 1 {
		t.Fatalf("migrated participant count: count=%d err=%v", count, err)
	}
}

func TestInviteJoinInvalidatesExistingGame(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot, fake := newTestBot(t, storage)
	if err := storage.SaveParticipant(testParticipants(1)[1]); err != nil {
		t.Fatal(err)
	}
	if err := storage.ReplaceAssignments(map[int64]int64{1: 2}); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveDelivery(1); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveGameState(true, true); err != nil {
		t.Fatal(err)
	}
	if err := storage.SetInviteToken("valid-token"); err != nil {
		t.Fatal(err)
	}

	bot.HandleUpdate(commandUpdate("/start valid-token", "user2", 2, 2))
	assertGameInvalidated(t, storage)
	if fake.attemptCount(2) != 1 {
		t.Fatalf("invite join did not send confirmation: %+v", fake.allAttempts())
	}
}

func TestInviteLinkRequiresBotUsername(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot := &SecretSantaBot{
		Bot:     &tgbotapi.BotAPI{},
		Storage: storage,
	}
	if _, err := bot.inviteLink(); err == nil {
		t.Fatal("invite link was created without bot username")
	}
}

func TestSetLimitDoesNotRemoveExistingParticipants(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot, _ := newTestBot(t, storage)
	for id := int64(1); id <= 3; id++ {
		if err := storage.SaveParticipant(testParticipants(id)[id]); err != nil {
			t.Fatal(err)
		}
	}

	bot.HandleUpdate(commandUpdate("/setlimit 1", "admin", 99, 99))
	count, err := storage.GetParticipantCount()
	if err != nil || count != 3 {
		t.Fatalf("lowering limit removed participants: count=%d err=%v", count, err)
	}
	status, err := storage.EnrollParticipant(testParticipants(4)[4], "", 1)
	if err != nil || status != domain.EnrollLimitReached {
		t.Fatalf("new participant exceeded lowered limit: status=%d err=%v", status, err)
	}
}

func TestInviteTokenReset(t *testing.T) {
	storage, _ := newTestStorage(t)
	if err := storage.SetInviteToken("token"); err != nil {
		t.Fatal(err)
	}
	if err := storage.SetParticipantLimit(10); err != nil {
		t.Fatal(err)
	}
	if err := storage.ClearAll(); err != nil {
		t.Fatal(err)
	}
	token, err := storage.GetInviteToken()
	if err != nil || token != "" {
		t.Fatalf("invite token survived reset: token=%q err=%v", token, err)
	}
	limit, err := storage.GetParticipantLimit()
	if err != nil || limit != 0 {
		t.Fatalf("participant limit survived reset: limit=%d err=%v", limit, err)
	}
}

func TestInviteMessageContainsNoMarkdownParseMode(t *testing.T) {
	link := "https://t.me/test_santa_bot?start=token"
	message := inviteMessage(LanguageRussian, link)
	if !strings.Contains(message, link) {
		t.Fatalf("invite message lost link: %q", message)
	}
	if strings.Contains(message, fmt.Sprintf("[%s]", link)) {
		t.Fatalf("invite message unexpectedly uses Markdown: %q", message)
	}
}
