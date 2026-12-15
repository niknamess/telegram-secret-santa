package service

import tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

func (s *SecretSantaBot) sendAddParticipantError(msg *tgbotapi.Message, err error) {
	if err == ErrParticipantLimitReached {
		s.sendMessage(msg.Chat.ID, s.t("limit_reached"))
		return
	}
	s.sendMessage(msg.Chat.ID, s.t("error_add_participant", err))
}
