package service

import (
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode"
)

func TestNormalizeLanguage(t *testing.T) {
	for input, expected := range map[string]Language{
		"":     LanguageRussian,
		"ru":   LanguageRussian,
		" RU ": LanguageRussian,
		"en":   LanguageEnglish,
		" EN ": LanguageEnglish,
	} {
		actual, err := NormalizeLanguage(input)
		if err != nil || actual != expected {
			t.Errorf("NormalizeLanguage(%q) = %q, %v; want %q", input, actual, err, expected)
		}
	}
	for _, input := range []string{"de", "english", "ru-RU"} {
		if _, err := NormalizeLanguage(input); err == nil {
			t.Errorf("NormalizeLanguage(%q) accepted an unsupported language", input)
		}
	}
}

func TestMessageDictionariesHaveMatchingKeysAndFormats(t *testing.T) {
	russian := messageDictionaries[LanguageRussian]
	english := messageDictionaries[LanguageEnglish]
	if len(russian) == 0 || len(english) != len(russian) {
		t.Fatalf("dictionary sizes differ: ru=%d en=%d", len(russian), len(english))
	}

	directivePattern := regexp.MustCompile(`%[sdv]`)
	directives := func(template string) []string {
		values := directivePattern.FindAllString(template, -1)
		sort.Strings(values)
		return values
	}
	for key, russianTemplate := range russian {
		englishTemplate, ok := english[key]
		if !ok || strings.TrimSpace(englishTemplate) == "" {
			t.Errorf("English dictionary is missing a non-empty %q entry", key)
			continue
		}
		if strings.TrimSpace(russianTemplate) == "" {
			t.Errorf("Russian dictionary has an empty %q entry", key)
		}
		if !reflect.DeepEqual(directives(russianTemplate), directives(englishTemplate)) {
			t.Errorf("format directives differ for %q: ru=%v en=%v", key, directives(russianTemplate), directives(englishTemplate))
		}
	}
	for key := range english {
		if _, ok := russian[key]; !ok {
			t.Errorf("Russian dictionary is missing %q", key)
		}
	}
}

func TestRenderMessageFallsBackToRussianAndKey(t *testing.T) {
	bot := &SecretSantaBot{}
	if got := bot.t("unknown_command"); !strings.Contains(got, "Неизвестная команда") {
		t.Fatalf("empty language did not use Russian: %q", got)
	}
	if got := renderMessage(LanguageEnglish, "missing_message_key"); got != "missing_message_key" {
		t.Fatalf("missing key fallback = %q", got)
	}
}

func TestEnglishCommandsAndCabinet(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot, fake := newTestBot(t, storage)
	bot.Language = LanguageEnglish

	bot.HandleUpdate(commandUpdate("/unknown", "ordinary", 10, 10))
	if response := lastTelegramMessage(t, fake).Text; !strings.Contains(response, "Unknown command") {
		t.Fatalf("unexpected English unknown-command response: %q", response)
	}

	bot.HandleUpdate(commandUpdate("/add", "ordinary", 10, 10))
	if response := lastTelegramMessage(t, fake).Text; !strings.Contains(response, "You have joined the game") {
		t.Fatalf("unexpected English join response: %q", response)
	}

	bot.HandleUpdate(commandUpdate("/cabinet", "admin", 99, 99))
	response := lastTelegramMessage(t, fake).Text
	for _, expected := range []string{"Organizer dashboard", "Limit: unlimited", "/newinvite"} {
		if !strings.Contains(response, expected) {
			t.Errorf("English cabinet %q does not contain %q", response, expected)
		}
	}
}

func TestEnglishAssignmentIncludesWishAndComments(t *testing.T) {
	storage, _ := newTestStorage(t)
	bot, fake := newTestBot(t, storage)
	bot.Language = LanguageEnglish
	for _, participant := range testParticipants(1, 2) {
		if err := storage.SaveParticipant(participant); err != nil {
			t.Fatal(err)
		}
	}
	if err := storage.SaveWish(2, "A book"); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveComment(2, 1, "Hardcover preferred"); err != nil {
		t.Fatal(err)
	}
	if err := storage.ReplaceAssignments(map[int64]int64{1: 2, 2: 1}); err != nil {
		t.Fatal(err)
	}

	if err := bot.SendAssignment(1); err != nil {
		t.Fatal(err)
	}
	response := lastTelegramMessage(t, fake).Text
	for _, expected := range []string{"You are giving a gift to: User 2", "Recipient's wish:\nA book", "Comments from participants", "Hardcover preferred"} {
		if !strings.Contains(response, expected) {
			t.Errorf("English assignment %q does not contain %q", response, expected)
		}
	}
}

func TestLocalizedFullGameFlow(t *testing.T) {
	for _, language := range []Language{LanguageRussian, LanguageEnglish} {
		t.Run(string(language), func(t *testing.T) {
			storage, _ := newTestStorage(t)
			bot, fake := newTestBot(t, storage)
			bot.Language = language

			bot.HandleUpdate(commandUpdate("/help", "ordinary", 10, 10))
			bot.HandleUpdate(commandUpdate("/help", "admin", 99, 99))
			for id := int64(1); id <= 3; id++ {
				username := fmt.Sprintf("user%d", id)
				bot.HandleUpdate(commandUpdate("/add", username, id, id))
				bot.HandleUpdate(commandUpdate("/wish wish-"+username, username, id, id))
			}
			bot.HandleUpdate(commandUpdate("/comment @user2 hint-2", "user1", 1, 1))
			bot.HandleUpdate(commandUpdate("/restrict @user2", "user1", 1, 1))
			bot.HandleUpdate(commandUpdate("/generate", "admin", 99, 99))
			if err := bot.ValidateAssignments(); err != nil {
				t.Fatalf("generated assignments are invalid: %v", err)
			}

			if language == LanguageEnglish {
				for _, message := range fake.allAttempts() {
					if strings.IndexFunc(message.Text, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) >= 0 {
						t.Errorf("English response contains Cyrillic: %q", message.Text)
					}
				}
			}
			fake.resetAttempts()
			bot.HandleUpdate(commandUpdate("/startgame", "admin", 99, 99))
			for id := int64(1); id <= 3; id++ {
				if count := fake.attemptCount(id); count != 1 {
					t.Fatalf("participant %d received %d assignments, want 1: %+v", id, count, fake.allAttempts())
				}
			}
			if count := fake.attemptCount(99); count != 1 {
				t.Fatalf("admin received %d delivery reports, want 1", count)
			}
			_, started, err := storage.GetGameState()
			if err != nil || !started {
				t.Fatalf("game was not marked as started: started=%t err=%v", started, err)
			}

			bot.HandleUpdate(commandUpdate("/status", "ordinary", 10, 10))
			if language == LanguageEnglish {
				for _, message := range fake.allAttempts() {
					if strings.IndexFunc(message.Text, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) >= 0 {
						t.Errorf("English response contains Cyrillic: %q", message.Text)
					}
				}
			}
			fake.resetAttempts()
			bot.HandleUpdate(commandUpdate("/startgame", "admin", 99, 99))
			for id := int64(1); id <= 3; id++ {
				if count := fake.attemptCount(id); count != 0 {
					t.Fatalf("repeated startgame duplicated assignment for participant %d", id)
				}
			}

			if language == LanguageEnglish {
				for _, message := range fake.allAttempts() {
					if strings.IndexFunc(message.Text, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) >= 0 {
						t.Errorf("English response contains Cyrillic: %q", message.Text)
					}
				}
				report := lastTelegramMessage(t, fake).Text
				if !strings.Contains(report, "Results have already been sent") {
					t.Fatalf("unexpected English repeated-start response: %q", report)
				}
			}
		})
	}
}
