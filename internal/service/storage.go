package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"telegram-secret-santa/internal/domain"

	"github.com/redis/go-redis/v9"
)

type Storage struct {
	client *redis.Client
	ctx    context.Context
}

func NewStorage(host, port, password string, db int) (*Storage, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%s", host, port),
		Password: password,
		DB:       db,
	})

	ctx := context.Background()
	if _, err := rdb.Ping(ctx).Result(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("failed to connect to Redis: %w", err)
	}

	storage := &Storage{client: rdb, ctx: ctx}
	if err := storage.syncParticipantIndex(); err != nil {
		_ = rdb.Close()
		return nil, err
	}
	return storage, nil
}

func participantKey(userID int64) string {
	return fmt.Sprintf("participant:%d", userID)
}

func knownUserKey(userID int64) string {
	return fmt.Sprintf("known_user:%d", userID)
}

func restrictionKey(userID, forbiddenUserID int64) string {
	return fmt.Sprintf("restriction:%d:%d", userID, forbiddenUserID)
}

func restrictionCreatorKey(userID, forbiddenUserID int64) string {
	return fmt.Sprintf("restriction_creator:%d:%d", userID, forbiddenUserID)
}

func assignmentKey(giverID int64) string {
	return fmt.Sprintf("assignment:%d", giverID)
}

func deliveryKey(giverID int64) string {
	return fmt.Sprintf("delivery:%d", giverID)
}

func gameStateKey() string {
	return "game:state"
}

func wishKey(userID int64) string {
	return fmt.Sprintf("wish:%d", userID)
}

func triggerMessagesKey(triggerWord string) string {
	return fmt.Sprintf("trigger_messages:%s", triggerWord)
}

func commentKey(receiverID, authorID int64) string {
	return fmt.Sprintf("comment:%d:%d", receiverID, authorID)
}

func (s *Storage) scanKeys(pattern string) ([]string, error) {
	var cursor uint64
	var keys []string
	for {
		batch, next, err := s.client.Scan(s.ctx, cursor, pattern, 100).Result()
		if err != nil {
			return nil, fmt.Errorf("failed to scan Redis keys %q: %w", pattern, err)
		}
		keys = append(keys, batch...)
		cursor = next
		if cursor == 0 {
			return keys, nil
		}
	}
}

func (s *Storage) deleteKeys(keys []string) error {
	const batchSize = 500
	for start := 0; start < len(keys); start += batchSize {
		end := start + batchSize
		if end > len(keys) {
			end = len(keys)
		}
		if err := s.client.Del(s.ctx, keys[start:end]...).Err(); err != nil {
			return fmt.Errorf("failed to delete Redis keys: %w", err)
		}
	}
	return nil
}

func (s *Storage) deleteByPatterns(patterns ...string) error {
	for _, pattern := range patterns {
		keys, err := s.scanKeys(pattern)
		if err != nil {
			return err
		}
		if err := s.deleteKeys(keys); err != nil {
			return err
		}
	}
	return nil
}

func (s *Storage) saveUser(key string, p *domain.Participant) error {
	data, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("failed to serialize user: %w", err)
	}
	return s.client.Set(s.ctx, key, data, 0).Err()
}

func (s *Storage) getUser(key string) (*domain.Participant, error) {
	data, err := s.client.Get(s.ctx, key).Result()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	var p domain.Participant
	if err := json.Unmarshal([]byte(data), &p); err != nil {
		return nil, fmt.Errorf("failed to deserialize user at %q: %w", key, err)
	}
	return &p, nil
}

func (s *Storage) getAllUsers(pattern string) (map[int64]*domain.Participant, error) {
	users := make(map[int64]*domain.Participant)
	keys, err := s.scanKeys(pattern)
	if err != nil {
		return nil, err
	}
	for _, key := range keys {
		p, err := s.getUser(key)
		if err != nil {
			return nil, err
		}
		if p == nil {
			return nil, fmt.Errorf("user at %q disappeared during read", key)
		}
		users[p.UserID] = p
	}
	return users, nil
}

func (s *Storage) SaveParticipant(p *domain.Participant) error {
	return s.saveParticipantRecord(p)
}

func (s *Storage) GetParticipant(userID int64) (*domain.Participant, error) {
	return s.getUser(participantKey(userID))
}

func (s *Storage) GetAllParticipants() (map[int64]*domain.Participant, error) {
	return s.getAllUsers("participant:*")
}

func (s *Storage) DeleteParticipant(userID int64) error {
	pipe := s.client.TxPipeline()
	pipe.Del(s.ctx, participantKey(userID))
	pipe.SRem(s.ctx, participantIndexKey(), userID)
	if _, err := pipe.Exec(s.ctx); err != nil {
		return fmt.Errorf("failed to delete participant: %w", err)
	}
	return nil
}

func (s *Storage) SaveKnownUser(p *domain.Participant) error {
	return s.saveUser(knownUserKey(p.UserID), p)
}

func (s *Storage) GetKnownUser(userID int64) (*domain.Participant, error) {
	return s.getUser(knownUserKey(userID))
}

func (s *Storage) GetAllKnownUsers() (map[int64]*domain.Participant, error) {
	return s.getAllUsers("known_user:*")
}

func (s *Storage) SaveRestriction(userID, forbiddenUserID, creatorID int64) error {
	pipe := s.client.TxPipeline()
	pipe.Set(s.ctx, restrictionKey(userID, forbiddenUserID), "1", 0)
	pipe.Set(s.ctx, restrictionCreatorKey(userID, forbiddenUserID), strconv.FormatInt(creatorID, 10), 0)
	if _, err := pipe.Exec(s.ctx); err != nil {
		return fmt.Errorf("failed to save restriction: %w", err)
	}
	return nil
}

func (s *Storage) HasRestriction(userID, forbiddenUserID int64) (bool, error) {
	exists, err := s.client.Exists(s.ctx, restrictionKey(userID, forbiddenUserID)).Result()
	if err != nil {
		return false, fmt.Errorf("failed to check restriction: %w", err)
	}
	return exists > 0, nil
}

func (s *Storage) GetRestrictionCreator(userID, forbiddenUserID int64) (int64, error) {
	key := restrictionCreatorKey(userID, forbiddenUserID)
	data, err := s.client.Get(s.ctx, key).Result()
	if err == redis.Nil {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("failed to get restriction creator: %w", err)
	}
	creatorID, err := strconv.ParseInt(data, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("failed to parse creator ID at %q: %w", key, err)
	}
	return creatorID, nil
}

func (s *Storage) GetAllRestrictions() (map[int64]map[int64]bool, map[int64]map[int64]int64, error) {
	restrictions := make(map[int64]map[int64]bool)
	creators := make(map[int64]map[int64]int64)
	keys, err := s.scanKeys("restriction:*")
	if err != nil {
		return nil, nil, err
	}
	for _, key := range keys {
		var userID, forbiddenUserID int64
		if _, err := fmt.Sscanf(key, "restriction:%d:%d", &userID, &forbiddenUserID); err != nil {
			return nil, nil, fmt.Errorf("failed to parse restriction key %q: %w", key, err)
		}
		if restrictions[userID] == nil {
			restrictions[userID] = make(map[int64]bool)
		}
		restrictions[userID][forbiddenUserID] = true

		creatorID, err := s.GetRestrictionCreator(userID, forbiddenUserID)
		if err != nil {
			return nil, nil, err
		}
		if creatorID != 0 {
			if creators[userID] == nil {
				creators[userID] = make(map[int64]int64)
			}
			creators[userID][forbiddenUserID] = creatorID
		}
	}
	return restrictions, creators, nil
}

func (s *Storage) DeleteRestriction(userID, forbiddenUserID int64) error {
	if err := s.client.Del(s.ctx, restrictionKey(userID, forbiddenUserID), restrictionCreatorKey(userID, forbiddenUserID)).Err(); err != nil {
		return fmt.Errorf("failed to delete restriction: %w", err)
	}
	return nil
}

func (s *Storage) DeleteAllRestrictionsForUser(userID int64) error {
	return s.deleteByPatterns(
		fmt.Sprintf("restriction:%d:*", userID),
		fmt.Sprintf("restriction_creator:%d:*", userID),
	)
}

func (s *Storage) SaveAssignment(giverID, receiverID int64) error {
	return s.client.Set(s.ctx, assignmentKey(giverID), strconv.FormatInt(receiverID, 10), 0).Err()
}

func (s *Storage) ReplaceAssignments(assignments map[int64]int64) error {
	assignmentKeys, err := s.scanKeys("assignment:*")
	if err != nil {
		return err
	}
	deliveryKeys, err := s.scanKeys("delivery:*")
	if err != nil {
		return err
	}

	pipe := s.client.TxPipeline()
	keys := append(assignmentKeys, deliveryKeys...)
	if len(keys) > 0 {
		pipe.Del(s.ctx, keys...)
	}
	for giverID, receiverID := range assignments {
		pipe.Set(s.ctx, assignmentKey(giverID), strconv.FormatInt(receiverID, 10), 0)
	}
	pipe.Set(s.ctx, gameStateKey(), "true:false", 0)
	if _, err := pipe.Exec(s.ctx); err != nil {
		return fmt.Errorf("failed to replace assignments: %w", err)
	}
	return nil
}

func (s *Storage) GetAssignment(giverID int64) (int64, error) {
	key := assignmentKey(giverID)
	data, err := s.client.Get(s.ctx, key).Result()
	if err == redis.Nil {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("failed to get assignment: %w", err)
	}
	receiverID, err := strconv.ParseInt(data, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("failed to parse receiver ID at %q: %w", key, err)
	}
	return receiverID, nil
}

func (s *Storage) GetAllAssignments() (map[int64]int64, error) {
	assignments := make(map[int64]int64)
	keys, err := s.scanKeys("assignment:*")
	if err != nil {
		return nil, err
	}
	for _, key := range keys {
		var giverID int64
		if _, err := fmt.Sscanf(key, "assignment:%d", &giverID); err != nil {
			return nil, fmt.Errorf("failed to parse assignment key %q: %w", key, err)
		}
		receiverID, err := s.GetAssignment(giverID)
		if err != nil {
			return nil, err
		}
		if receiverID == 0 {
			return nil, fmt.Errorf("assignment at %q disappeared during read", key)
		}
		assignments[giverID] = receiverID
	}
	return assignments, nil
}

func (s *Storage) DeleteAssignment(giverID int64) error {
	return s.client.Del(s.ctx, assignmentKey(giverID), deliveryKey(giverID)).Err()
}

func (s *Storage) DeleteAllAssignments() error {
	return s.deleteByPatterns("assignment:*", "delivery:*")
}

func (s *Storage) SaveDelivery(giverID int64) error {
	if err := s.client.Set(s.ctx, deliveryKey(giverID), "1", 0).Err(); err != nil {
		return fmt.Errorf("failed to save delivery: %w", err)
	}
	return nil
}

func (s *Storage) GetAllDeliveries() (map[int64]bool, error) {
	deliveries := make(map[int64]bool)
	keys, err := s.scanKeys("delivery:*")
	if err != nil {
		return nil, err
	}
	for _, key := range keys {
		var giverID int64
		if _, err := fmt.Sscanf(key, "delivery:%d", &giverID); err != nil {
			return nil, fmt.Errorf("failed to parse delivery key %q: %w", key, err)
		}
		deliveries[giverID] = true
	}
	return deliveries, nil
}

func (s *Storage) SaveGameState(gameActive, gameStarted bool) error {
	data := fmt.Sprintf("%t:%t", gameActive, gameStarted)
	return s.client.Set(s.ctx, gameStateKey(), data, 0).Err()
}

func (s *Storage) GetGameState() (bool, bool, error) {
	data, err := s.client.Get(s.ctx, gameStateKey()).Result()
	if err == redis.Nil {
		return false, false, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("failed to get game state: %w", err)
	}
	var gameActive, gameStarted bool
	if _, err := fmt.Sscanf(data, "%t:%t", &gameActive, &gameStarted); err != nil {
		return false, false, fmt.Errorf("failed to parse game state: %w", err)
	}
	return gameActive, gameStarted, nil
}

func (s *Storage) ResetGameState() error {
	return s.client.Del(s.ctx, gameStateKey()).Err()
}

func (s *Storage) ClearAll() error {
	return s.deleteByPatterns(
		"participant:*",
		"known_user:*",
		"restriction:*",
		"restriction_creator:*",
		"assignment:*",
		"delivery:*",
		"game:state",
		"game:participants",
		"game:participant_limit",
		"game:invite_token",
		"wish:*",
		"trigger_messages:*",
		"comment:*",
	)
}

func (s *Storage) SaveWish(userID int64, wish string) error {
	return s.client.Set(s.ctx, wishKey(userID), wish, 0).Err()
}

func (s *Storage) GetWish(userID int64) (string, error) {
	data, err := s.client.Get(s.ctx, wishKey(userID)).Result()
	if err == redis.Nil {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("failed to get wish: %w", err)
	}
	return data, nil
}

func (s *Storage) DeleteWish(userID int64) error {
	return s.client.Del(s.ctx, wishKey(userID)).Err()
}

func (s *Storage) SaveTriggerMessage(triggerWord, message string) error {
	key := triggerMessagesKey(triggerWord)
	existing, err := s.GetTriggerMessages(triggerWord)
	if err != nil {
		return fmt.Errorf("failed to get existing messages: %w", err)
	}
	for _, msg := range existing {
		if msg == message {
			return nil
		}
	}
	existing = append(existing, message)
	data, err := json.Marshal(existing)
	if err != nil {
		return fmt.Errorf("failed to serialize messages: %w", err)
	}
	return s.client.Set(s.ctx, key, data, 0).Err()
}

func (s *Storage) GetTriggerMessages(triggerWord string) ([]string, error) {
	key := triggerMessagesKey(triggerWord)
	data, err := s.client.Get(s.ctx, key).Result()
	if err == redis.Nil {
		return []string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get trigger messages: %w", err)
	}
	var messages []string
	if err := json.Unmarshal([]byte(data), &messages); err != nil {
		return nil, fmt.Errorf("failed to deserialize trigger messages at %q: %w", key, err)
	}
	return messages, nil
}

func (s *Storage) GetAllTriggerWords() ([]string, error) {
	keys, err := s.scanKeys("trigger_messages:*")
	if err != nil {
		return nil, err
	}
	triggerWords := make([]string, 0, len(keys))
	for _, key := range keys {
		triggerWord := strings.TrimPrefix(key, "trigger_messages:")
		if triggerWord != "" {
			triggerWords = append(triggerWords, triggerWord)
		}
	}
	return triggerWords, nil
}

func (s *Storage) DeleteTriggerMessage(triggerWord, message string) error {
	key := triggerMessagesKey(triggerWord)
	existing, err := s.GetTriggerMessages(triggerWord)
	if err != nil {
		return fmt.Errorf("failed to get existing messages: %w", err)
	}
	updated := make([]string, 0, len(existing))
	for _, msg := range existing {
		if msg != message {
			updated = append(updated, msg)
		}
	}
	if len(updated) == 0 {
		return s.client.Del(s.ctx, key).Err()
	}
	data, err := json.Marshal(updated)
	if err != nil {
		return fmt.Errorf("failed to serialize messages: %w", err)
	}
	return s.client.Set(s.ctx, key, data, 0).Err()
}

func (s *Storage) SaveComment(receiverID, authorID int64, comment string) error {
	return s.client.Set(s.ctx, commentKey(receiverID, authorID), comment, 0).Err()
}

func (s *Storage) GetComments(receiverID int64) (map[int64]string, error) {
	keys, err := s.scanKeys(fmt.Sprintf("comment:%d:*", receiverID))
	if err != nil {
		return nil, err
	}
	comments := make(map[int64]string)
	for _, key := range keys {
		var keyReceiverID, authorID int64
		if _, err := fmt.Sscanf(key, "comment:%d:%d", &keyReceiverID, &authorID); err != nil {
			return nil, fmt.Errorf("failed to parse comment key %q: %w", key, err)
		}
		if keyReceiverID != receiverID {
			return nil, fmt.Errorf("unexpected comment key %q for receiver %d", key, receiverID)
		}
		data, err := s.client.Get(s.ctx, key).Result()
		if err != nil {
			return nil, fmt.Errorf("failed to get comment at %q: %w", key, err)
		}
		comments[authorID] = data
	}
	return comments, nil
}

func (s *Storage) DeleteComment(receiverID, authorID int64) error {
	return s.client.Del(s.ctx, commentKey(receiverID, authorID)).Err()
}

func (s *Storage) DeleteAllCommentsForUser(userID int64) error {
	keys, err := s.scanKeys("comment:*")
	if err != nil {
		return err
	}
	toDelete := make([]string, 0)
	for _, key := range keys {
		var receiverID, authorID int64
		if _, err := fmt.Sscanf(key, "comment:%d:%d", &receiverID, &authorID); err != nil {
			return fmt.Errorf("failed to parse comment key %q: %w", key, err)
		}
		if receiverID == userID || authorID == userID {
			toDelete = append(toDelete, key)
		}
	}
	return s.deleteKeys(toDelete)
}

func (s *Storage) Close() error {
	return s.client.Close()
}
