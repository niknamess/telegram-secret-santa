package service

import (
	cryptorand "crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	"telegram-secret-santa/internal/domain"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

var ErrParticipantLimitReached = errors.New("participant limit reached")

func (s *SecretSantaBot) enrollParticipant(p *domain.Participant, inviteToken string) (domain.EnrollStatus, error) {
	limit, err := s.Storage.GetParticipantLimit()
	if err != nil {
		return domain.EnrollInvalidInvite, err
	}
	status, err := s.Storage.EnrollParticipant(p, inviteToken, limit)
	if err != nil {
		return domain.EnrollInvalidInvite, err
	}
	if status == domain.EnrollJoined || status == domain.EnrollAlreadyParticipant {
		if err := s.Storage.SaveKnownUser(p); err != nil {
			log.Printf("enrollParticipant: failed to update known user userID=%d: %v", p.UserID, err)
		}
	}
	if status == domain.EnrollJoined {
		if err := s.invalidateGame(); err != nil {
			return status, err
		}
	}
	return status, nil
}

func (s *SecretSantaBot) addParticipant(userID int64, username, fullName string) error {
	p := &domain.Participant{UserID: userID, Username: username, FullName: fullName}
	status, err := s.enrollParticipant(p, "")
	if err != nil {
		return err
	}
	if status == domain.EnrollLimitReached {
		return ErrParticipantLimitReached
	}
	return nil
}

func (s *SecretSantaBot) JoinParticipantByInvite(user *tgbotapi.User, inviteToken string) (domain.EnrollStatus, error) {
	if user == nil || user.ID == 0 {
		return domain.EnrollInvalidInvite, fmt.Errorf("valid Telegram user is required")
	}
	inviteToken = strings.TrimSpace(inviteToken)
	if inviteToken == "" {
		return domain.EnrollInvalidInvite, nil
	}
	return s.enrollParticipant(participantFromUser(user), inviteToken)
}

func generateInviteToken() (string, error) {
	bytes := make([]byte, 16)
	if _, err := cryptorand.Read(bytes); err != nil {
		return "", fmt.Errorf("failed to generate invite token: %w", err)
	}
	return hex.EncodeToString(bytes), nil
}

func (s *SecretSantaBot) formatInviteLink(token string) (string, error) {
	if s.Bot == nil || strings.TrimSpace(s.Bot.Self.UserName) == "" {
		return "", fmt.Errorf("bot username is unavailable")
	}
	if token == "" {
		return "", fmt.Errorf("invite token is empty")
	}
	return fmt.Sprintf("https://t.me/%s?start=%s", s.Bot.Self.UserName, token), nil
}

func (s *SecretSantaBot) inviteLink() (string, error) {
	token, err := s.Storage.GetInviteToken()
	if err != nil {
		return "", err
	}
	if token == "" {
		candidate, err := generateInviteToken()
		if err != nil {
			return "", err
		}
		if _, err := s.Storage.CreateInviteToken(candidate); err != nil {
			return "", err
		}
		token, err = s.Storage.GetInviteToken()
		if err != nil {
			return "", err
		}
	}
	return s.formatInviteLink(token)
}

func (s *SecretSantaBot) rotateInviteLink() (string, error) {
	token, err := generateInviteToken()
	if err != nil {
		return "", err
	}
	if err := s.Storage.SetInviteToken(token); err != nil {
		return "", err
	}
	return s.formatInviteLink(token)
}

func inviteMessage(language Language, link string) string {
	return renderMessage(language, "invite_message", link)
}

func (s *SecretSantaBot) requireAdmin(msg *tgbotapi.Message) bool {
	if s.IsAdmin(msg.From.UserName) {
		return true
	}
	s.sendMessage(msg.Chat.ID, s.t("admin_only"))
	return false
}

func (s *SecretSantaBot) handleStart(msg *tgbotapi.Message) {
	inviteToken := strings.TrimSpace(msg.CommandArguments())
	if inviteToken == "" {
		s.sendHelpMessage(msg)
		return
	}

	status, err := s.JoinParticipantByInvite(msg.From, inviteToken)
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_invite_join", err))
		return
	}
	switch status {
	case domain.EnrollJoined:
		s.sendMessage(msg.Chat.ID, s.t("invite_joined", msg.From.FirstName))
	case domain.EnrollAlreadyParticipant:
		s.sendMessage(msg.Chat.ID, s.t("invite_already"))
	case domain.EnrollLimitReached:
		s.sendMessage(msg.Chat.ID, s.t("limit_reached"))
	default:
		s.sendMessage(msg.Chat.ID, s.t("invite_invalid"))
	}
}

func (s *SecretSantaBot) handleCabinet(msg *tgbotapi.Message) {
	if !s.requireAdmin(msg) {
		return
	}
	count, err := s.Storage.GetParticipantCount()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_participant_count", err))
		return
	}
	limit, err := s.Storage.GetParticipantLimit()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_get_limit", err))
		return
	}
	link, err := s.inviteLink()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_invite_link", err))
		return
	}

	limitText := s.t("unlimited")
	if limit > 0 {
		limitText = strconv.Itoa(limit)
	}
	text := s.t("cabinet_text", count, limitText, link)
	s.sendMessage(msg.Chat.ID, text)
}

func (s *SecretSantaBot) handleSetLimit(msg *tgbotapi.Message) {
	if !s.requireAdmin(msg) {
		return
	}
	args := strings.Fields(msg.CommandArguments())
	if len(args) != 1 {
		s.sendMessage(msg.Chat.ID, s.t("setlimit_usage"))
		return
	}
	limit, err := strconv.Atoi(args[0])
	if err != nil || limit < 0 {
		s.sendMessage(msg.Chat.ID, s.t("setlimit_invalid"))
		return
	}
	if err := s.Storage.SetParticipantLimit(limit); err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_save_limit", err))
		return
	}
	if limit == 0 {
		s.sendMessage(msg.Chat.ID, s.t("limit_removed"))
		return
	}
	s.sendMessage(msg.Chat.ID, s.t("limit_set", limit))
}

func (s *SecretSantaBot) handleInvite(msg *tgbotapi.Message) {
	if !s.requireAdmin(msg) {
		return
	}
	link, err := s.inviteLink()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_invite_link", err))
		return
	}
	s.sendMessage(msg.Chat.ID, inviteMessage(s.Language, link))
}

func (s *SecretSantaBot) handleNewInvite(msg *tgbotapi.Message) {
	if !s.requireAdmin(msg) {
		return
	}
	link, err := s.rotateInviteLink()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_new_invite", err))
		return
	}
	s.sendMessage(msg.Chat.ID, s.t("new_invite_created", inviteMessage(s.Language, link)))
}

func (s *SecretSantaBot) handleInviteAll(msg *tgbotapi.Message) {
	if !s.requireAdmin(msg) {
		return
	}
	link, err := s.inviteLink()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_invite_link", err))
		return
	}
	knownUsers, err := s.Storage.GetAllKnownUsers()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_get_users", err))
		return
	}
	participants, err := s.Storage.GetAllParticipants()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_get_participants", err))
		return
	}

	recipientIDs := make([]int64, 0, len(knownUsers))
	alreadyParticipants := 0
	for userID := range knownUsers {
		if userID == msg.From.ID {
			continue
		}
		if participants[userID] != nil {
			alreadyParticipants++
			continue
		}
		recipientIDs = append(recipientIDs, userID)
	}
	sort.Slice(recipientIDs, func(i, j int) bool { return recipientIDs[i] < recipientIDs[j] })
	if len(recipientIDs) == 0 {
		s.sendMessage(msg.Chat.ID, s.t("inviteall_none"))
		return
	}

	sentCount := 0
	failedCount := 0
	for _, userID := range recipientIDs {
		if _, err := s.Bot.Send(tgbotapi.NewMessage(userID, inviteMessage(s.Language, link))); err != nil {
			failedCount++
			log.Printf("handleInviteAll: failed to send invitation to userID=%d: %v", userID, err)
		} else {
			sentCount++
		}
		time.Sleep(50 * time.Millisecond)
	}

	result := s.t("inviteall_result", sentCount, alreadyParticipants, failedCount)
	s.sendMessage(msg.Chat.ID, result)
}
