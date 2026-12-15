package service

import (
	"encoding/json"
	"fmt"
	"strconv"

	"telegram-secret-santa/internal/domain"

	"github.com/redis/go-redis/v9"
)

func participantIndexKey() string {
	return "game:participants"
}

func participantLimitKey() string {
	return "game:participant_limit"
}

func inviteTokenKey() string {
	return "game:invite_token"
}

var enrollParticipantScript = redis.NewScript(`
local requestedInvite = ARGV[2]
if requestedInvite ~= '' then
  local currentInvite = redis.call('GET', KEYS[2])
  if not currentInvite or currentInvite ~= requestedInvite then
    return 0
  end
end

if redis.call('EXISTS', KEYS[1]) == 1 then
  redis.call('SADD', KEYS[3], ARGV[1])
  return 1
end

local limit = tonumber(ARGV[3])
if limit > 0 and redis.call('SCARD', KEYS[3]) >= limit then
  return 2
end

redis.call('SET', KEYS[1], ARGV[4])
redis.call('SADD', KEYS[3], ARGV[1])
return 3
`)

func (s *Storage) saveParticipantRecord(p *domain.Participant) error {
	if p == nil || p.UserID == 0 {
		return fmt.Errorf("participant with a non-zero user ID is required")
	}
	data, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("failed to serialize participant: %w", err)
	}
	pipe := s.client.TxPipeline()
	pipe.Set(s.ctx, participantKey(p.UserID), data, 0)
	pipe.SAdd(s.ctx, participantIndexKey(), p.UserID)
	if _, err := pipe.Exec(s.ctx); err != nil {
		return fmt.Errorf("failed to save participant: %w", err)
	}
	return nil
}

func (s *Storage) syncParticipantIndex() error {
	participants, err := s.GetAllParticipants()
	if err != nil {
		return fmt.Errorf("failed to read participants for index migration: %w", err)
	}
	pipe := s.client.TxPipeline()
	pipe.Del(s.ctx, participantIndexKey())
	if len(participants) > 0 {
		ids := make([]interface{}, 0, len(participants))
		for userID := range participants {
			ids = append(ids, userID)
		}
		pipe.SAdd(s.ctx, participantIndexKey(), ids...)
	}
	if _, err := pipe.Exec(s.ctx); err != nil {
		return fmt.Errorf("failed to synchronize participant index: %w", err)
	}
	return nil
}

func (s *Storage) EnrollParticipant(p *domain.Participant, inviteToken string, limit int) (domain.EnrollStatus, error) {
	if p == nil || p.UserID == 0 {
		return domain.EnrollInvalidInvite, fmt.Errorf("participant with a non-zero user ID is required")
	}
	if limit < 0 {
		return domain.EnrollInvalidInvite, fmt.Errorf("participant limit cannot be negative")
	}
	data, err := json.Marshal(p)
	if err != nil {
		return domain.EnrollInvalidInvite, fmt.Errorf("failed to serialize participant: %w", err)
	}

	result, err := enrollParticipantScript.Run(
		s.ctx,
		s.client,
		[]string{participantKey(p.UserID), inviteTokenKey(), participantIndexKey()},
		strconv.FormatInt(p.UserID, 10),
		inviteToken,
		limit,
		data,
	).Int64()
	if err != nil {
		return domain.EnrollInvalidInvite, fmt.Errorf("failed to enroll participant: %w", err)
	}
	switch result {
	case 0:
		return domain.EnrollInvalidInvite, nil
	case 1:
		return domain.EnrollAlreadyParticipant, nil
	case 2:
		return domain.EnrollLimitReached, nil
	case 3:
		return domain.EnrollJoined, nil
	default:
		return domain.EnrollInvalidInvite, fmt.Errorf("unexpected enrollment result %d", result)
	}
}

func (s *Storage) GetParticipantCount() (int, error) {
	count, err := s.client.SCard(s.ctx, participantIndexKey()).Result()
	if err != nil {
		return 0, fmt.Errorf("failed to count participants: %w", err)
	}
	return int(count), nil
}

func (s *Storage) SetParticipantLimit(limit int) error {
	if limit < 0 {
		return fmt.Errorf("participant limit cannot be negative")
	}
	if err := s.client.Set(s.ctx, participantLimitKey(), limit, 0).Err(); err != nil {
		return fmt.Errorf("failed to save participant limit: %w", err)
	}
	return nil
}

func (s *Storage) GetParticipantLimit() (int, error) {
	data, err := s.client.Get(s.ctx, participantLimitKey()).Result()
	if err == redis.Nil {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("failed to get participant limit: %w", err)
	}
	limit, err := strconv.Atoi(data)
	if err != nil || limit < 0 {
		return 0, fmt.Errorf("stored participant limit is invalid")
	}
	return limit, nil
}

func (s *Storage) GetInviteToken() (string, error) {
	token, err := s.client.Get(s.ctx, inviteTokenKey()).Result()
	if err == redis.Nil {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("failed to get invite token: %w", err)
	}
	return token, nil
}

func (s *Storage) CreateInviteToken(token string) (bool, error) {
	if token == "" {
		return false, fmt.Errorf("invite token cannot be empty")
	}
	created, err := s.client.SetNX(s.ctx, inviteTokenKey(), token, 0).Result()
	if err != nil {
		return false, fmt.Errorf("failed to create invite token: %w", err)
	}
	return created, nil
}

func (s *Storage) SetInviteToken(token string) error {
	if token == "" {
		return fmt.Errorf("invite token cannot be empty")
	}
	if err := s.client.Set(s.ctx, inviteTokenKey(), token, 0).Err(); err != nil {
		return fmt.Errorf("failed to replace invite token: %w", err)
	}
	return nil
}
