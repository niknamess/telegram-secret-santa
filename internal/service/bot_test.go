package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"

	"telegram-secret-santa/internal/domain"

	"github.com/alicebob/miniredis/v2"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/redis/go-redis/v9"
)

type telegramMessage struct {
	ChatID int64
	Text   string
}

type fakeTelegramAPI struct {
	server *httptest.Server

	mu          sync.Mutex
	attempts    []telegramMessage
	failedChats map[int64]bool
}

func newFakeTelegramAPI(t *testing.T) *fakeTelegramAPI {
	t.Helper()
	fake := &fakeTelegramAPI{failedChats: make(map[int64]bool)}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/sendMessage") {
			http.Error(w, "unexpected test API method", http.StatusNotFound)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		chatID, err := strconv.ParseInt(r.Form.Get("chat_id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid chat_id", http.StatusBadRequest)
			return
		}
		message := telegramMessage{ChatID: chatID, Text: r.Form.Get("text")}

		fake.mu.Lock()
		fake.attempts = append(fake.attempts, message)
		failed := fake.failedChats[chatID]
		fake.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if failed {
			fmt.Fprint(w, `{"ok":false,"error_code":403,"description":"blocked by test"}`)
			return
		}
		fmt.Fprintf(w, `{"ok":true,"result":{"message_id":1,"chat":{"id":%d,"type":"private"}}}`, chatID)
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *fakeTelegramAPI) setFailed(chatID int64, failed bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failedChats[chatID] = failed
}

func (f *fakeTelegramAPI) resetAttempts() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts = nil
}

func (f *fakeTelegramAPI) attemptCount(chatID int64) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, message := range f.attempts {
		if message.ChatID == chatID {
			count++
		}
	}
	return count
}

func (f *fakeTelegramAPI) allAttempts() []telegramMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]telegramMessage(nil), f.attempts...)
}

func newTestStorage(t *testing.T) (*Storage, *miniredis.Miniredis) {
	t.Helper()
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	storage := &Storage{client: client, ctx: context.Background()}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close test Redis client: %v", err)
		}
	})
	return storage, server
}

func newTestBot(t *testing.T, storage domain.StorageInterface) (*SecretSantaBot, *fakeTelegramAPI) {
	t.Helper()
	fake := newFakeTelegramAPI(t)
	api := &tgbotapi.BotAPI{
		Token:  "test-token",
		Client: fake.server.Client(),
		Self:   tgbotapi.User{ID: 1000, UserName: "test_santa_bot"},
	}
	api.SetAPIEndpoint(fake.server.URL + "/bot%s/%s")
	return &SecretSantaBot{
		Bot:          api,
		Storage:      storage,
		Admins:       map[string]bool{"admin": true},
		UserTriggers: make(map[int64][]string),
	}, fake
}

func commandUpdate(text, username string, userID, chatID int64) tgbotapi.Update {
	command := strings.Fields(text)[0]
	return tgbotapi.Update{Message: &tgbotapi.Message{
		From: &tgbotapi.User{ID: userID, UserName: username, FirstName: "Test"},
		Chat: &tgbotapi.Chat{ID: chatID, Type: "private"},
		Text: text,
		Entities: []tgbotapi.MessageEntity{{
			Type:   "bot_command",
			Offset: 0,
			Length: len(command),
		}},
	}}
}

func testParticipants(ids ...int64) map[int64]*domain.Participant {
	participants := make(map[int64]*domain.Participant, len(ids))
	for _, id := range ids {
		participants[id] = &domain.Participant{UserID: id, Username: fmt.Sprintf("user%d", id), FullName: fmt.Sprintf("User %d", id)}
	}
	return participants
}

func TestFindAssignmentsAlwaysFindsValidMatching(t *testing.T) {
	tests := []struct {
		name         string
		participants map[int64]*domain.Participant
		restrictions map[int64]map[int64]bool
	}{
		{name: "two participants", participants: testParticipants(1, 2)},
		{name: "three participants", participants: testParticipants(1, 2, 3)},
		{
			name:         "valid matching with restrictions",
			participants: testParticipants(1, 2, 3, 4),
			restrictions: map[int64]map[int64]bool{
				1: {2: true, 3: true},
				2: {1: true},
				3: {4: true},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ids := make([]int64, 0, len(tt.participants))
			for id := range tt.participants {
				ids = append(ids, id)
			}
			for attempt := 0; attempt < 100; attempt++ {
				assignments, ok := findAssignments(ids, tt.restrictions)
				if !ok {
					t.Fatal("valid matching was not found")
				}
				if err := validateAssignments(tt.participants, tt.restrictions, assignments); err != nil {
					t.Fatalf("invalid matching on attempt %d: %v", attempt, err)
				}
			}
		})
	}
}

func TestFindAssignmentsRejectsImpossibleMatching(t *testing.T) {
	participants := []int64{1, 2}
	restrictions := map[int64]map[int64]bool{
		1: {2: true},
		2: {1: true},
	}
	for attempt := 0; attempt < 20; attempt++ {
		if assignments, ok := findAssignments(participants, restrictions); ok || assignments != nil {
			t.Fatalf("impossible matching returned assignments: %v", assignments)
		}
	}
}

func TestValidateAssignments(t *testing.T) {
	participants := testParticipants(1, 2, 3)
	valid := map[int64]int64{1: 2, 2: 3, 3: 1}
	if err := validateAssignments(participants, nil, valid); err != nil {
		t.Fatalf("valid assignments rejected: %v", err)
	}

	tests := []struct {
		name         string
		assignments  map[int64]int64
		restrictions map[int64]map[int64]bool
	}{
		{name: "missing giver", assignments: map[int64]int64{1: 2, 2: 3}},
		{name: "unknown receiver", assignments: map[int64]int64{1: 2, 2: 3, 3: 4}},
		{name: "self assignment", assignments: map[int64]int64{1: 1, 2: 3, 3: 2}},
		{name: "duplicate receiver", assignments: map[int64]int64{1: 2, 2: 2, 3: 1}},
		{name: "restricted receiver", assignments: valid, restrictions: map[int64]map[int64]bool{1: {2: true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateAssignments(participants, tt.restrictions, tt.assignments); err == nil {
				t.Fatal("invalid assignments were accepted")
			}
		})
	}
}

func TestSaveUserInfoDoesNotJoinGame(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot := &SecretSantaBot{Storage: storage}
	user := &tgbotapi.User{ID: 42, UserName: "known", FirstName: "Known", LastName: "User"}

	bot.SaveUserInfo(user)
	known, err := storage.GetKnownUser(user.ID)
	if err != nil || known == nil {
		t.Fatalf("known user was not saved: known=%v err=%v", known, err)
	}
	participant, err := storage.GetParticipant(user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if participant != nil {
		t.Fatal("writing to the bot automatically created a participant")
	}

	if err := storage.SaveParticipant(&domain.Participant{UserID: user.ID, Username: "old", FullName: "Old Name"}); err != nil {
		t.Fatal(err)
	}
	bot.SaveUserInfo(user)
	participant, err = storage.GetParticipant(user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if participant == nil || participant.Username != "known" || participant.FullName != "Known User" {
		t.Fatalf("existing participant was not updated: %+v", participant)
	}
}

func TestResetRequiresAdmin(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot, _ := newTestBot(t, storage)
	if err := storage.SaveParticipant(testParticipants(1)[1]); err != nil {
		t.Fatal(err)
	}

	bot.HandleUpdate(commandUpdate("/reset", "ordinary", 10, 10))
	participant, err := storage.GetParticipant(1)
	if err != nil || participant == nil {
		t.Fatalf("non-admin reset deleted data: participant=%v err=%v", participant, err)
	}

	bot.HandleUpdate(commandUpdate("/reset", "admin", 99, 99))
	participant, err = storage.GetParticipant(1)
	if err != nil {
		t.Fatal(err)
	}
	if participant != nil {
		t.Fatal("admin reset did not clear game data")
	}
}

func TestCommentRequiresParticipant(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot, fake := newTestBot(t, storage)
	if err := storage.SaveParticipant(testParticipants(2)[2]); err != nil {
		t.Fatal(err)
	}

	bot.HandleUpdate(commandUpdate("/comment @user2 private hint", "outsider", 10, 10))
	comments, err := storage.GetComments(2)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 0 {
		t.Fatalf("outsider comment was saved: %v", comments)
	}
	attempts := fake.allAttempts()
	if len(attempts) != 1 || !strings.Contains(attempts[0].Text, "Только участники") {
		t.Fatalf("unexpected rejection response: %+v", attempts)
	}
}

func TestHandleUpdateDoesNotRunTriggersForCommands(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot, fake := newTestBot(t, storage)
	if err := storage.SaveTriggerMessage("unknown", "trigger fired"); err != nil {
		t.Fatal(err)
	}
	update := commandUpdate("/unknown", "ordinary", 10, 10)

	bot.HandleUpdate(update)
	attempts := fake.allAttempts()
	if len(attempts) != 1 || !strings.Contains(attempts[0].Text, "Неизвестная команда") {
		t.Fatalf("command was not handled exclusively as a command: %+v", attempts)
	}

	fake.resetAttempts()
	bot.CheckTriggerWords(update.Message)
	if count := len(fake.allAttempts()); count != 0 {
		t.Fatalf("direct trigger check processed a command: %d messages", count)
	}
}

func TestHandleUpdateRunsTriggerForOrdinaryText(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot, fake := newTestBot(t, storage)
	if err := storage.SaveTriggerMessage("hello", "trigger fired"); err != nil {
		t.Fatal(err)
	}
	update := tgbotapi.Update{Message: &tgbotapi.Message{
		From: &tgbotapi.User{ID: 10, UserName: "ordinary", FirstName: "Test"},
		Chat: &tgbotapi.Chat{ID: 10, Type: "private"},
		Text: "hello santa",
	}}

	bot.HandleUpdate(update)
	attempts := fake.allAttempts()
	if len(attempts) != 1 || attempts[0].Text != "trigger fired" {
		t.Fatalf("ordinary text did not produce the configured response: %+v", attempts)
	}
}

func TestSendAssignmentsRetriesOnlyFailedRecipients(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot, fake := newTestBot(t, storage)
	for _, participant := range testParticipants(1, 2) {
		if err := storage.SaveParticipant(participant); err != nil {
			t.Fatal(err)
		}
	}
	if err := storage.ReplaceAssignments(map[int64]int64{1: 2, 2: 1}); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveGameState(true, false); err != nil {
		t.Fatal(err)
	}
	fake.setFailed(2, true)
	update := commandUpdate("/startgame", "admin", 99, 99)

	bot.HandleUpdate(update)
	_, started, err := storage.GetGameState()
	if err != nil {
		t.Fatal(err)
	}
	if started {
		t.Fatal("partial delivery marked the game as started")
	}
	deliveries, err := storage.GetAllDeliveries()
	if err != nil {
		t.Fatal(err)
	}
	if !deliveries[1] || deliveries[2] {
		t.Fatalf("incorrect delivery markers after partial failure: %v", deliveries)
	}
	if fake.attemptCount(1) != 1 || fake.attemptCount(2) != 1 {
		t.Fatalf("unexpected first delivery attempts: %+v", fake.allAttempts())
	}

	fake.setFailed(2, false)
	fake.resetAttempts()
	bot.HandleUpdate(update)
	_, started, err = storage.GetGameState()
	if err != nil {
		t.Fatal(err)
	}
	if !started {
		t.Fatal("successful retry did not mark the game as started")
	}
	if fake.attemptCount(1) != 0 || fake.attemptCount(2) != 1 {
		t.Fatalf("retry duplicated delivery or skipped failed recipient: %+v", fake.allAttempts())
	}

	fake.resetAttempts()
	bot.HandleUpdate(update)
	if fake.attemptCount(1) != 0 || fake.attemptCount(2) != 0 {
		t.Fatalf("completed game sent duplicate assignments: %+v", fake.allAttempts())
	}
	if fake.attemptCount(99) != 1 {
		t.Fatalf("completed game did not report its status exactly once: %+v", fake.allAttempts())
	}
}

func TestListParticipantsSplitsLongPlainTextList(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot, fake := newTestBot(t, storage)
	for id := int64(1); id <= 220; id++ {
		participant := &domain.Participant{
			UserID:   id,
			Username: fmt.Sprintf("user%d", id),
			FullName: fmt.Sprintf("Participant [%03d] *name* 🙂", id),
		}
		if err := storage.SaveParticipant(participant); err != nil {
			t.Fatal(err)
		}
	}

	bot.HandleUpdate(commandUpdate("/list", "ordinary", 99, 99))
	attempts := fake.allAttempts()
	if len(attempts) < 2 {
		t.Fatalf("long participant list was not split: %d message(s)", len(attempts))
	}
	var combined strings.Builder
	for i, message := range attempts {
		if message.ChatID != 99 {
			t.Fatalf("list was sent to unexpected chat: %+v", message)
		}
		if got := len(utf16.Encode([]rune(message.Text))); got > 4000 {
			t.Fatalf("message %d has %d UTF-16 units", i, got)
		}
		combined.WriteString(message.Text)
	}
	text := combined.String()
	if !strings.Contains(text, "1. Participant [001] *name* 🙂") || !strings.Contains(text, "220. Participant [220] *name* 🙂") {
		t.Fatalf("sorted list boundaries are missing or Markdown was changed: %q", text)
	}
}

func TestSplitTelegramMessagePreservesUnicodeAndLimits(t *testing.T) {
	text := strings.Repeat("abc🙂\n", 30) + "конец"
	const limit = 20
	chunks := splitTelegramMessage(text, limit)
	if len(chunks) < 2 {
		t.Fatal("long text was not split")
	}
	if strings.Join(chunks, "") != text {
		t.Fatal("splitting changed the text")
	}
	for i, chunk := range chunks {
		if got := len(utf16.Encode([]rune(chunk))); got > limit {
			t.Fatalf("chunk %d has %d UTF-16 units, limit %d", i, got, limit)
		}
		if strings.ContainsRune(chunk, '\uFFFD') {
			t.Fatalf("chunk %d contains a broken surrogate pair", i)
		}
	}
	if chunks := splitTelegramMessage("one\ntwo", 100); len(chunks) != 1 {
		t.Fatalf("short text was unnecessarily split: %q", chunks)
	}
}

func TestParticipantAndRestrictionChangesInvalidateGame(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot := &SecretSantaBot{Storage: storage}
	if err := storage.ReplaceAssignments(map[int64]int64{1: 2, 2: 1}); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveDelivery(1); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveGameState(true, true); err != nil {
		t.Fatal(err)
	}

	if err := bot.AddParticipant(3, "user3", "User 3"); err != nil {
		t.Fatal(err)
	}
	assertGameInvalidated(t, storage)

	if err := storage.ReplaceAssignments(map[int64]int64{1: 2, 2: 1}); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveGameState(true, false); err != nil {
		t.Fatal(err)
	}
	if err := bot.AddRestriction(1, 2, 1); err != nil {
		t.Fatal(err)
	}
	assertGameInvalidated(t, storage)
}

func assertGameInvalidated(t *testing.T, storage *Storage) {
	t.Helper()
	assignments, err := storage.GetAllAssignments()
	if err != nil {
		t.Fatal(err)
	}
	if len(assignments) != 0 {
		t.Fatalf("stale assignments remain: %v", assignments)
	}
	deliveries, err := storage.GetAllDeliveries()
	if err != nil {
		t.Fatal(err)
	}
	if len(deliveries) != 0 {
		t.Fatalf("stale delivery markers remain: %v", deliveries)
	}
	active, started, err := storage.GetGameState()
	if err != nil {
		t.Fatal(err)
	}
	if active || started {
		t.Fatalf("game state was not reset: active=%t started=%t", active, started)
	}
}

func TestRemoveParticipantDeletesRelatedData(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot := &SecretSantaBot{Storage: storage}
	for _, participant := range testParticipants(1, 2, 3) {
		if err := storage.SaveParticipant(participant); err != nil {
			t.Fatal(err)
		}
	}
	for _, restriction := range [][3]int64{{1, 2, 1}, {2, 1, 2}, {3, 1, 3}, {3, 2, 3}} {
		if err := storage.SaveRestriction(restriction[0], restriction[1], restriction[2]); err != nil {
			t.Fatal(err)
		}
	}
	if err := storage.SaveWish(1, "removed wish"); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveWish(2, "retained wish"); err != nil {
		t.Fatal(err)
	}
	for _, comment := range [][2]int64{{1, 2}, {2, 1}, {2, 3}, {3, 2}} {
		if err := storage.SaveComment(comment[0], comment[1], "test comment"); err != nil {
			t.Fatal(err)
		}
	}
	if err := storage.ReplaceAssignments(map[int64]int64{1: 2, 2: 3, 3: 1}); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveGameState(true, false); err != nil {
		t.Fatal(err)
	}

	if err := bot.RemoveParticipant(1); err != nil {
		t.Fatal(err)
	}
	participant, err := storage.GetParticipant(1)
	if err != nil || participant != nil {
		t.Fatalf("participant was not deleted: participant=%v err=%v", participant, err)
	}
	for _, restriction := range [][2]int64{{1, 2}, {2, 1}, {3, 1}} {
		exists, err := storage.HasRestriction(restriction[0], restriction[1])
		if err != nil || exists {
			t.Fatalf("related restriction %v remains: exists=%t err=%v", restriction, exists, err)
		}
	}
	exists, err := storage.HasRestriction(3, 2)
	if err != nil || !exists {
		t.Fatalf("unrelated restriction was deleted: exists=%t err=%v", exists, err)
	}
	wish, err := storage.GetWish(1)
	if err != nil || wish != "" {
		t.Fatalf("removed participant wish remains: %q, %v", wish, err)
	}
	wish, err = storage.GetWish(2)
	if err != nil || wish != "retained wish" {
		t.Fatalf("unrelated wish was changed: %q, %v", wish, err)
	}
	comments, err := storage.GetComments(1)
	if err != nil || len(comments) != 0 {
		t.Fatalf("comments for removed participant remain: %v, %v", comments, err)
	}
	comments, err = storage.GetComments(2)
	if err != nil {
		t.Fatal(err)
	}
	if _, found := comments[1]; found {
		t.Fatal("comment authored by removed participant remains")
	}
	if _, found := comments[3]; !found {
		t.Fatal("unrelated comment was deleted")
	}
	assertGameInvalidated(t, storage)
}
