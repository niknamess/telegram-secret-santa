package service

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestTelegramHTTPClientRedactsTokenFromNetworkError(t *testing.T) {
	token := "123456:super-secret-token"
	client := &telegramHTTPClient{
		client: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("dial tcp 149.154.166.110:443: i/o timeout")
		})},
		token: token,
	}

	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf(tgbotapi.APIEndpoint, token, "getMe"), nil)
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.Do(req)
	if err == nil {
		t.Fatal("expected a network error")
	}
	if strings.Contains(err.Error(), token) {
		t.Fatalf("error exposes the Telegram token: %v", err)
	}
	if !strings.Contains(err.Error(), "bot[REDACTED]/getMe") {
		t.Fatalf("error does not contain the redacted endpoint: %v", err)
	}

	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		t.Fatalf("network error type was not preserved: %T", err)
	}
}

func TestRedactTelegramTokenHandlesEscapedAndRepeatedValues(t *testing.T) {
	token := "123456:super-secret-token"
	input := token + " " + url.QueryEscape(token) + " " + token
	got := redactTelegramToken(input, token)

	if strings.Contains(got, token) || strings.Contains(got, url.QueryEscape(token)) {
		t.Fatalf("redaction left a token behind: %q", got)
	}
	if count := strings.Count(got, redactedTelegramToken); count != 3 {
		t.Fatalf("redacted token count = %d, want 3: %q", count, got)
	}
	if got := redactTelegramToken("unchanged", ""); got != "unchanged" {
		t.Fatalf("empty token changed the message: %q", got)
	}
}
