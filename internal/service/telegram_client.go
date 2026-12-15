package service

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

const redactedTelegramToken = "[REDACTED]"

// telegramHTTPClient prevents Telegram credentials in request URLs from
// reaching logs through errors returned by net/http or the Telegram library.
type telegramHTTPClient struct {
	client *http.Client
	token  string
}

func (c *telegramHTTPClient) Do(req *http.Request) (*http.Response, error) {
	resp, err := c.client.Do(req)
	if err != nil {
		return resp, sanitizeTelegramError(err, c.token)
	}
	return resp, nil
}

func sanitizeTelegramError(err error, token string) error {
	if err == nil || token == "" {
		return err
	}

	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		sanitized := *urlErr
		sanitized.URL = redactTelegramToken(sanitized.URL, token)
		if sanitized.Err != nil && strings.Contains(sanitized.Err.Error(), token) {
			sanitized.Err = errors.New(redactTelegramToken(sanitized.Err.Error(), token))
		}
		return &sanitized
	}

	return errors.New(redactTelegramToken(err.Error(), token))
}

func redactTelegramToken(value, token string) string {
	if token == "" {
		return value
	}

	for _, candidate := range []string{token, url.PathEscape(token), url.QueryEscape(token)} {
		value = strings.ReplaceAll(value, candidate, redactedTelegramToken)
	}
	return value
}
