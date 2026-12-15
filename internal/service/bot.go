package service

import (
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"sort"
	"strings"
	"time"

	"telegram-secret-santa/internal/domain"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func escapeMarkdown(text string) string {
	text = strings.ReplaceAll(text, "\\", "\\\\")
	text = strings.ReplaceAll(text, "_", "\\_")
	text = strings.ReplaceAll(text, "*", "\\*")
	text = strings.ReplaceAll(text, "[", "\\[")
	text = strings.ReplaceAll(text, "]", "\\]")
	text = strings.ReplaceAll(text, "(", "\\(")
	text = strings.ReplaceAll(text, ")", "\\)")
	text = strings.ReplaceAll(text, "~", "\\~")
	text = strings.ReplaceAll(text, "`", "\\`")
	text = strings.ReplaceAll(text, ">", "\\>")
	text = strings.ReplaceAll(text, "#", "\\#")
	text = strings.ReplaceAll(text, "+", "\\+")
	text = strings.ReplaceAll(text, "-", "\\-")
	text = strings.ReplaceAll(text, "=", "\\=")
	text = strings.ReplaceAll(text, "|", "\\|")
	text = strings.ReplaceAll(text, "{", "\\{")
	text = strings.ReplaceAll(text, "}", "\\}")
	text = strings.ReplaceAll(text, ".", "\\.")
	text = strings.ReplaceAll(text, "!", "\\!")
	return text
}

type SecretSantaBot struct {
	Bot          *tgbotapi.BotAPI
	Storage      domain.StorageInterface
	Admins       map[string]bool
	TriggerWords []string
	UserTriggers map[int64][]string
	Language     Language
}

func NewSecretSantaBot(token string, admins []string, storage domain.StorageInterface, triggerWords []string, language string) (*SecretSantaBot, error) {
	normalizedLanguage, err := NormalizeLanguage(language)
	if err != nil {
		return nil, err
	}

	client := &telegramHTTPClient{
		client: &http.Client{Timeout: 15 * time.Second},
		token:  token,
	}
	bot, err := tgbotapi.NewBotAPIWithClient(token, tgbotapi.APIEndpoint, client)
	if err != nil {
		return nil, err
	}

	adminMap := make(map[string]bool)
	for _, admin := range admins {
		adminUsername := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(admin), "@"))
		if adminUsername != "" {
			adminMap[adminUsername] = true
		}
	}

	return &SecretSantaBot{
		Bot:          bot,
		Storage:      storage,
		Admins:       adminMap,
		TriggerWords: triggerWords,
		UserTriggers: make(map[int64][]string),
		Language:     normalizedLanguage,
	}, nil
}

func (s *SecretSantaBot) IsAdmin(username string) bool {
	if username == "" {
		return false
	}
	usernameLower := strings.ToLower(strings.TrimPrefix(username, "@"))
	return s.Admins[usernameLower]
}

func participantFromUser(user *tgbotapi.User) *domain.Participant {
	fullName := strings.TrimSpace(strings.TrimSpace(user.FirstName) + " " + strings.TrimSpace(user.LastName))
	return &domain.Participant{UserID: user.ID, Username: user.UserName, FullName: fullName}
}

func (s *SecretSantaBot) invalidateGame() error {
	if err := s.Storage.DeleteAllAssignments(); err != nil {
		return fmt.Errorf("failed to invalidate assignments: %w", err)
	}
	if err := s.Storage.ResetGameState(); err != nil {
		return fmt.Errorf("failed to reset game state: %w", err)
	}
	return nil
}

func (s *SecretSantaBot) AddParticipant(userID int64, username, fullName string) error {
	return s.addParticipant(userID, username, fullName)
}

func (s *SecretSantaBot) SaveUserInfo(user *tgbotapi.User) {
	if user == nil || user.ID == 0 {
		return
	}
	p := participantFromUser(user)
	if err := s.Storage.SaveKnownUser(p); err != nil {
		log.Printf("SaveUserInfo: failed to save known user userID=%d: %v", user.ID, err)
	}

	existing, err := s.Storage.GetParticipant(user.ID)
	if err != nil {
		log.Printf("SaveUserInfo: failed to get participant userID=%d: %v", user.ID, err)
		return
	}
	if existing != nil && (existing.Username != p.Username || existing.FullName != p.FullName) {
		existing.Username = p.Username
		existing.FullName = p.FullName
		if err := s.Storage.SaveParticipant(existing); err != nil {
			log.Printf("SaveUserInfo: failed to update participant userID=%d: %v", user.ID, err)
		}
	}
}

func (s *SecretSantaBot) RemoveParticipant(userID int64) error {
	if err := s.Storage.DeleteParticipant(userID); err != nil {
		return err
	}
	if err := s.Storage.DeleteAllRestrictionsForUser(userID); err != nil {
		return err
	}

	restrictions, _, err := s.Storage.GetAllRestrictions()
	if err != nil {
		return err
	}
	for otherUserID, userRestrictions := range restrictions {
		for forbiddenID := range userRestrictions {
			if forbiddenID == userID {
				if err := s.Storage.DeleteRestriction(otherUserID, userID); err != nil {
					return err
				}
			}
		}
	}

	if err := s.Storage.DeleteWish(userID); err != nil {
		return err
	}
	if err := s.Storage.DeleteAllCommentsForUser(userID); err != nil {
		return err
	}
	return s.invalidateGame()
}

func (s *SecretSantaBot) AddRestriction(userID, forbiddenUserID, creatorID int64) error {
	if err := s.Storage.SaveRestriction(userID, forbiddenUserID, creatorID); err != nil {
		return err
	}
	return s.invalidateGame()
}

func (s *SecretSantaBot) RemoveRestriction(userID, forbiddenUserID int64) error {
	if err := s.Storage.DeleteRestriction(userID, forbiddenUserID); err != nil {
		return err
	}
	return s.invalidateGame()
}

func findAssignments(participantIDs []int64, restrictions map[int64]map[int64]bool) (map[int64]int64, bool) {
	givers := append([]int64(nil), participantIDs...)
	sort.Slice(givers, func(i, j int) bool { return givers[i] < givers[j] })
	rand.Shuffle(len(givers), func(i, j int) { givers[i], givers[j] = givers[j], givers[i] })

	candidates := make(map[int64][]int64, len(participantIDs))
	for _, giverID := range participantIDs {
		for _, receiverID := range participantIDs {
			if giverID == receiverID || restrictions[giverID][receiverID] {
				continue
			}
			candidates[giverID] = append(candidates[giverID], receiverID)
		}
		rand.Shuffle(len(candidates[giverID]), func(i, j int) {
			candidates[giverID][i], candidates[giverID][j] = candidates[giverID][j], candidates[giverID][i]
		})
	}

	assignments := make(map[int64]int64, len(participantIDs))
	matchedGiver := make(map[int64]int64, len(participantIDs))
	var augment func(int64, map[int64]bool) bool
	augment = func(giverID int64, seen map[int64]bool) bool {
		for _, receiverID := range candidates[giverID] {
			if seen[receiverID] {
				continue
			}
			seen[receiverID] = true
			previousGiver, occupied := matchedGiver[receiverID]
			if !occupied || augment(previousGiver, seen) {
				matchedGiver[receiverID] = giverID
				assignments[giverID] = receiverID
				return true
			}
		}
		return false
	}

	for _, giverID := range givers {
		if !augment(giverID, make(map[int64]bool)) {
			return nil, false
		}
	}
	return assignments, true
}

func validateAssignments(participants map[int64]*domain.Participant, restrictions map[int64]map[int64]bool, assignments map[int64]int64) error {
	if len(assignments) != len(participants) {
		return fmt.Errorf("assignment count does not match participant count")
	}
	receivers := make(map[int64]bool, len(assignments))
	for giverID, receiverID := range assignments {
		if participants[giverID] == nil || participants[receiverID] == nil {
			return fmt.Errorf("assignment references an unknown participant")
		}
		if giverID == receiverID {
			return fmt.Errorf("self-assignment detected")
		}
		if restrictions[giverID][receiverID] {
			return fmt.Errorf("assignment violates a restriction")
		}
		if receivers[receiverID] {
			return fmt.Errorf("receiver is assigned more than once")
		}
		receivers[receiverID] = true
	}
	if len(receivers) != len(participants) {
		return fmt.Errorf("not every participant has a giver")
	}
	return nil
}

func (s *SecretSantaBot) GenerateAssignments() error {
	participants, err := s.Storage.GetAllParticipants()
	if err != nil {
		return fmt.Errorf("failed to get participants: %w", err)
	}
	if len(participants) < 2 {
		return fmt.Errorf("at least 2 participants required")
	}
	restrictions, _, err := s.Storage.GetAllRestrictions()
	if err != nil {
		return fmt.Errorf("failed to get restrictions: %w", err)
	}

	participantIDs := make([]int64, 0, len(participants))
	for id := range participants {
		participantIDs = append(participantIDs, id)
	}
	assignments, ok := findAssignments(participantIDs, restrictions)
	if !ok {
		return fmt.Errorf("failed to create assignment with current restrictions")
	}
	if err := validateAssignments(participants, restrictions, assignments); err != nil {
		return fmt.Errorf("generated invalid assignments: %w", err)
	}
	if err := s.Storage.ReplaceAssignments(assignments); err != nil {
		return fmt.Errorf("failed to save assignments: %w", err)
	}
	log.Printf("GenerateAssignments: saved a valid assignment for %d participants", len(participants))
	return nil
}

func (s *SecretSantaBot) ValidateAssignments() error {
	participants, err := s.Storage.GetAllParticipants()
	if err != nil {
		return err
	}
	restrictions, _, err := s.Storage.GetAllRestrictions()
	if err != nil {
		return err
	}
	assignments, err := s.Storage.GetAllAssignments()
	if err != nil {
		return err
	}
	return validateAssignments(participants, restrictions, assignments)
}

func splitTelegramMessage(text string, limit int) []string {
	if limit <= 0 || text == "" {
		return []string{text}
	}

	// Telegram measures text and entity offsets in UTF-16 code units.
	runes := []rune(text)
	chunks := make([]string, 0, (len(runes)/limit)+1)
	for len(runes) > 0 {
		units := 0
		cut := 0
		newlineCut := 0
		for i, r := range runes {
			runeUnits := 1
			if r > 0xFFFF {
				runeUnits = 2
			}
			if units+runeUnits > limit {
				break
			}
			units += runeUnits
			cut = i + 1
			if r == '\n' && units >= limit/2 {
				newlineCut = cut
			}
		}
		if cut == 0 {
			// A single non-BMP rune needs two units; do not split its surrogate pair.
			cut = 1
		}
		if cut < len(runes) && newlineCut > 0 {
			cut = newlineCut
		}
		chunks = append(chunks, string(runes[:cut]))
		runes = runes[cut:]
	}
	return chunks
}

func (s *SecretSantaBot) SendAssignment(userID int64) error {
	receiverID, err := s.Storage.GetAssignment(userID)
	if err != nil {
		return fmt.Errorf("failed to get assignment: %w", err)
	}
	if receiverID == 0 {
		return fmt.Errorf("assignment not found")
	}

	receiver, err := s.Storage.GetParticipant(receiverID)
	if err != nil {
		return fmt.Errorf("failed to get participant: %w", err)
	}
	if receiver == nil {
		return fmt.Errorf("participant not found")
	}

	message := s.t("assignment_header", receiver.FullName)
	if receiver.Username != "" {
		message += fmt.Sprintf(" (@%s)", receiver.Username)
	}

	receiverWish, err := s.Storage.GetWish(receiverID)
	if err != nil {
		return fmt.Errorf("failed to get receiver wish: %w", err)
	}
	if receiverWish != "" {
		message += s.t("assignment_wish", receiverWish)
	}

	comments, err := s.Storage.GetComments(receiverID)
	if err != nil {
		return fmt.Errorf("failed to get receiver comments: %w", err)
	}
	if len(comments) > 0 {
		participants, err := s.Storage.GetAllParticipants()
		if err != nil {
			return fmt.Errorf("failed to get comment authors: %w", err)
		}
		message += s.t("assignment_comments_header")
		authorIDs := make([]int64, 0, len(comments))
		for authorID := range comments {
			authorIDs = append(authorIDs, authorID)
		}
		sort.Slice(authorIDs, func(i, j int) bool { return authorIDs[i] < authorIDs[j] })
		for _, authorID := range authorIDs {
			authorName := s.t("assignment_comment_author", authorID)
			if author := participants[authorID]; author != nil {
				authorName = author.FullName
				if author.Username != "" {
					authorName += " (@" + author.Username + ")"
				}
			}
			message += fmt.Sprintf("\n\n👤 %s:\n%s", authorName, comments[authorID])
		}
	}

	for _, chunk := range splitTelegramMessage(message, 4000) {
		if _, err := s.Bot.Send(tgbotapi.NewMessage(userID, chunk)); err != nil {
			log.Printf("SendAssignment: failed to send message to userID=%d: %v", userID, err)
			return err
		}
	}
	return nil
}

func (s *SecretSantaBot) HandleUpdate(update tgbotapi.Update) {
	msg := update.Message
	if msg == nil {
		return
	}
	if msg.From != nil {
		s.SaveUserInfo(msg.From)
	}
	if msg.IsCommand() {
		s.HandleCommand(update)
		return
	}
	if msg.Text != "" {
		s.CheckTriggerWords(msg)
	}
	if msg.ForwardFrom != nil {
		s.HandleForwardedMessage(msg)
	}
}

func (s *SecretSantaBot) HandleCommand(update tgbotapi.Update) {
	msg := update.Message
	if msg == nil || msg.From == nil {
		return
	}
	command := strings.ToLower(msg.Command())

	switch command {
	case "start":
		s.handleStart(msg)

	case "help":
		s.sendHelpMessage(msg)

	case "cabinet", "lk":
		s.handleCabinet(msg)

	case "setlimit":
		s.handleSetLimit(msg)

	case "invite":
		s.handleInvite(msg)

	case "inviteall":
		s.handleInviteAll(msg)

	case "newinvite":
		s.handleNewInvite(msg)

	case "startgame":
		s.handleSendAssignments(msg)

	case "add":
		s.handleAddParticipant(msg)

	case "adduser":
		s.handleAddUserByUsername(msg)

	case "remove":
		s.handleRemoveParticipant(msg)

	case "list":
		s.handleListParticipants(msg)

	case "restrict":
		s.handleAddRestriction(msg)

	case "unrestrict":
		s.handleRemoveRestriction(msg)

	case "restrictions":
		s.handleListRestrictions(msg)

	case "generate":
		s.handleGenerate(msg)

	case "send":
		s.handleSendAssignments(msg)

	case "reset":
		s.handleReset(msg)

	case "status":
		s.handleStatus(msg)

	case "members":
		s.handleMembersCount(msg)

	case "wish":
		s.handleSetWish(msg)

	case "mywish":
		s.handleGetWish(msg)

	case "deletewish":
		s.handleDeleteWish(msg)

	case "addtrigger":
		s.handleAddTrigger(msg)

	case "addtriggermessage":
		s.handleAddTriggerMessage(msg)

	case "comment":
		s.handleAddComment(msg)

	default:
		s.sendMessage(msg.Chat.ID, s.t("unknown_command"))
	}
}

func (s *SecretSantaBot) sendHelpMessage(msg *tgbotapi.Message) {
	helpKey := "help_user"
	if s.IsAdmin(msg.From.UserName) {
		helpKey = "help_admin"
	}
	helpText := s.t(helpKey)

	response := tgbotapi.NewMessage(msg.Chat.ID, helpText)
	response.ParseMode = "Markdown"
	_, err := s.Bot.Send(response)
	if err != nil {
		log.Printf("Failed to send help message: %v", err)
		responsePlain := tgbotapi.NewMessage(msg.Chat.ID, helpText)
		responsePlain.ParseMode = ""
		s.Bot.Send(responsePlain)
	}
}

func (s *SecretSantaBot) handleAddParticipant(msg *tgbotapi.Message) {
	userID := msg.From.ID
	existing, err := s.Storage.GetParticipant(userID)
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_check_participant", err))
		return
	}
	if existing != nil {
		s.sendMessage(msg.Chat.ID, s.t("already_participating"))
		return
	}
	p := participantFromUser(msg.From)
	if err := s.AddParticipant(userID, p.Username, p.FullName); err != nil {
		s.sendAddParticipantError(msg, err)
		return
	}
	s.sendMessage(msg.Chat.ID, s.t("added_self", p.FullName))
}

func (s *SecretSantaBot) handleAddUserByUsername(msg *tgbotapi.Message) {
	argument := strings.TrimSpace(msg.CommandArguments())
	fields := strings.Fields(argument)
	if len(fields) == 0 {
		s.sendMessage(msg.Chat.ID, s.t("adduser_username_required"))
		return
	}

	username := strings.TrimPrefix(fields[0], "@")
	if username == "" {
		s.sendMessage(msg.Chat.ID, s.t("adduser_username_empty"))
		return
	}

	var targetUser *tgbotapi.User
	for _, entity := range msg.Entities {
		if entity.Type != "text_mention" || entity.User == nil || entity.User.ID == 0 {
			continue
		}
		fullName := participantFromUser(entity.User).FullName
		if strings.EqualFold(entity.User.UserName, username) || strings.EqualFold(fullName, argument) {
			targetUser = entity.User
			break
		}
	}

	knownUserCount := 0
	if targetUser == nil {
		knownUsers, err := s.Storage.GetAllKnownUsers()
		if err != nil {
			s.sendMessage(msg.Chat.ID, s.t("error_find_user", err))
			return
		}
		knownUserCount = len(knownUsers)
		for userID, participant := range knownUsers {
			if participant != nil && strings.EqualFold(participant.Username, username) {
				targetUser = &tgbotapi.User{ID: userID, UserName: participant.Username, FirstName: participant.FullName}
				break
			}
		}
	}

	// Participants created before the known-user registry was introduced remain discoverable.
	if targetUser == nil {
		participants, err := s.Storage.GetAllParticipants()
		if err != nil {
			s.sendMessage(msg.Chat.ID, s.t("error_find_participant", err))
			return
		}
		for userID, participant := range participants {
			if participant != nil && strings.EqualFold(participant.Username, username) {
				targetUser = &tgbotapi.User{ID: userID, UserName: participant.Username, FirstName: participant.FullName}
				break
			}
		}
	}

	if targetUser == nil && (msg.Chat.IsGroup() || msg.Chat.IsSuperGroup()) {
		admins, err := s.Bot.GetChatAdministrators(tgbotapi.ChatAdministratorsConfig{
			ChatConfig: tgbotapi.ChatConfig{ChatID: msg.Chat.ID},
		})
		if err != nil {
			log.Printf("handleAddUserByUsername: failed to get administrators for chatID=%d: %v", msg.Chat.ID, err)
		} else {
			for _, admin := range admins {
				if admin.User != nil && strings.EqualFold(admin.User.UserName, username) {
					targetUser = admin.User
					break
				}
			}
		}
	}

	if targetUser != nil {
		existing, err := s.Storage.GetParticipant(targetUser.ID)
		if err != nil {
			s.sendMessage(msg.Chat.ID, s.t("error_check_participant", err))
			return
		}
		if existing != nil {
			s.sendMessage(msg.Chat.ID, s.t("user_already_participant", username))
			return
		}

		participant := participantFromUser(targetUser)
		if err := s.AddParticipant(participant.UserID, participant.Username, participant.FullName); err != nil {
			s.sendAddParticipantError(msg, err)
			return
		}
		if participant.Username != "" {
			s.sendMessage(msg.Chat.ID, s.t("added_user_username", participant.FullName, participant.Username))
		} else {
			s.sendMessage(msg.Chat.ID, s.t("added_user", participant.FullName))
		}
		return
	}

	if msg.Chat.IsGroup() || msg.Chat.IsSuperGroup() {
		s.sendMessage(msg.Chat.ID, s.t("adduser_not_found_group", username, knownUserCount, username))
	} else {
		s.sendMessage(msg.Chat.ID, s.t("adduser_not_found_private", username))
	}
}

func (s *SecretSantaBot) HandleForwardedMessage(msg *tgbotapi.Message) {
	if msg.ForwardFrom == nil {
		return
	}

	text := strings.ToLower(msg.Text)
	caption := strings.ToLower(msg.Caption)

	hasAddUserCommand := strings.Contains(text, "/adduser") || strings.Contains(caption, "/adduser")

	if !hasAddUserCommand {
		return
	}

	var username string
	if strings.Contains(text, "/adduser") {
		parts := strings.Fields(text)
		for i, part := range parts {
			if part == "/adduser" && i+1 < len(parts) {
				username = strings.TrimPrefix(parts[i+1], "@")
				break
			}
		}
	} else if strings.Contains(caption, "/adduser") {
		parts := strings.Fields(caption)
		for i, part := range parts {
			if part == "/adduser" && i+1 < len(parts) {
				username = strings.TrimPrefix(parts[i+1], "@")
				break
			}
		}
	}

	if username == "" && msg.ForwardFrom.UserName != "" {
		username = msg.ForwardFrom.UserName
	}

	if username == "" {
		return
	}

	forwardedUsername := msg.ForwardFrom.UserName
	if forwardedUsername != "" && !strings.EqualFold(forwardedUsername, username) {
		return
	}

	existing, err := s.Storage.GetParticipant(msg.ForwardFrom.ID)
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_check_participant", err))
		return
	}
	if existing != nil {
		s.sendMessage(msg.Chat.ID, s.t("user_already_participant", username))
		return
	}

	participant := participantFromUser(msg.ForwardFrom)
	if err := s.AddParticipant(participant.UserID, participant.Username, participant.FullName); err != nil {
		s.sendAddParticipantError(msg, err)
		return
	}
	s.sendMessage(msg.Chat.ID, s.t("added_user_username", participant.FullName, username))
}

func (s *SecretSantaBot) handleRemoveParticipant(msg *tgbotapi.Message) {
	userID := msg.From.ID
	existing, err := s.Storage.GetParticipant(userID)
	if err != nil || existing == nil {
		s.sendMessage(msg.Chat.ID, s.t("not_participating"))
		return
	}

	if err := s.RemoveParticipant(userID); err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_remove_participant", err))
		return
	}
	s.sendMessage(msg.Chat.ID, s.t("removed_self"))
}

func (s *SecretSantaBot) handleListParticipants(msg *tgbotapi.Message) {
	participants, err := s.Storage.GetAllParticipants()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_list_participants", err))
		return
	}
	if len(participants) == 0 {
		s.sendMessage(msg.Chat.ID, s.t("no_participants"))
		return
	}

	ids := make([]int64, 0, len(participants))
	for id := range participants {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	var list strings.Builder
	list.WriteString(s.t("participants_header"))
	for i, id := range ids {
		participant := participants[id]
		if participant == nil {
			s.sendMessage(msg.Chat.ID, s.t("participants_list_corrupted"))
			return
		}
		fmt.Fprintf(&list, "%d. %s", i+1, participant.FullName)
		if participant.Username != "" {
			fmt.Fprintf(&list, " (@%s)", participant.Username)
		}
		list.WriteByte('\n')
	}
	s.sendMessage(msg.Chat.ID, list.String())
}

func (s *SecretSantaBot) handleAddRestriction(msg *tgbotapi.Message) {
	userID := msg.From.ID
	existing, err := s.Storage.GetParticipant(userID)
	if err != nil || existing == nil {
		s.sendMessage(msg.Chat.ID, s.t("join_required"))
		return
	}

	text := strings.TrimSpace(msg.CommandArguments())
	if text == "" {
		s.sendMessage(msg.Chat.ID, s.t("restrict_username_required"))
		return
	}

	username := strings.TrimPrefix(text, "@")

	participants, err := s.Storage.GetAllParticipants()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_get_participants", err))
		return
	}

	var forbiddenUserID int64
	found := false
	for id, p := range participants {
		if strings.EqualFold(p.Username, username) {
			forbiddenUserID = id
			found = true
			break
		}
	}

	if !found {
		s.sendMessage(msg.Chat.ID, s.t("user_not_found_participant", username))
		return
	}

	if userID == forbiddenUserID {
		s.sendMessage(msg.Chat.ID, s.t("restrict_self"))
		return
	}

	creatorID := msg.From.ID

	hasRestriction, err := s.Storage.HasRestriction(userID, forbiddenUserID)
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_check_restriction", err))
		return
	}
	if hasRestriction {
		s.sendMessage(msg.Chat.ID, s.t("restriction_exists", username))
		return
	}

	if err := s.AddRestriction(userID, forbiddenUserID, creatorID); err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_add_restriction", err))
		return
	}
	log.Printf("handleAddRestriction: restriction saved to Redis successfully")
	s.sendMessage(msg.Chat.ID, s.t("restriction_added", username))
}

func (s *SecretSantaBot) handleRemoveRestriction(msg *tgbotapi.Message) {
	userID := msg.From.ID
	text := strings.TrimSpace(msg.CommandArguments())
	if text == "" {
		s.sendMessage(msg.Chat.ID, s.t("unrestrict_username_required"))
		return
	}

	username := msg.From.UserName
	isAdmin := s.IsAdmin(username)

	usernameArg := strings.TrimPrefix(text, "@")

	participants, err := s.Storage.GetAllParticipants()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_get_participants", err))
		return
	}

	var forbiddenUserID int64
	found := false
	for id, p := range participants {
		if strings.EqualFold(p.Username, usernameArg) {
			forbiddenUserID = id
			found = true
			break
		}
	}

	if !found {
		s.sendMessage(msg.Chat.ID, s.t("user_not_found", usernameArg))
		return
	}

	if !isAdmin {
		creatorID, err := s.Storage.GetRestrictionCreator(userID, forbiddenUserID)
		if err != nil || creatorID != userID {
			s.sendMessage(msg.Chat.ID, s.t("error_remove_restriction_own"))
			return
		}
	}

	if err := s.RemoveRestriction(userID, forbiddenUserID); err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_remove_restriction", err))
		return
	}
	log.Printf("handleRemoveRestriction: restriction deleted from Redis successfully")
	s.sendMessage(msg.Chat.ID, s.t("restriction_removed", usernameArg))
}

func (s *SecretSantaBot) handleListRestrictions(msg *tgbotapi.Message) {
	userID := msg.From.ID
	isAdmin := s.IsAdmin(msg.From.UserName)

	restrictions, _, err := s.Storage.GetAllRestrictions()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_get_restrictions", err))
		return
	}
	participants, err := s.Storage.GetAllParticipants()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_get_participants", err))
		return
	}

	ownerIDs := make([]int64, 0, len(restrictions))
	if isAdmin {
		for ownerID := range restrictions {
			ownerIDs = append(ownerIDs, ownerID)
		}
		sort.Slice(ownerIDs, func(i, j int) bool { return ownerIDs[i] < ownerIDs[j] })
	} else {
		ownerIDs = append(ownerIDs, userID)
	}

	var list strings.Builder
	list.WriteString(s.t("restrictions_header"))
	hasRestrictions := false
	for _, ownerID := range ownerIDs {
		userRestrictions := restrictions[ownerID]
		if len(userRestrictions) == 0 {
			continue
		}
		owner := participants[ownerID]
		if owner == nil {
			if !isAdmin {
				s.sendMessage(msg.Chat.ID, s.t("restriction_owner_not_found"))
				return
			}
			continue
		}

		forbiddenIDs := make([]int64, 0, len(userRestrictions))
		for forbiddenID := range userRestrictions {
			forbiddenIDs = append(forbiddenIDs, forbiddenID)
		}
		sort.Slice(forbiddenIDs, func(i, j int) bool { return forbiddenIDs[i] < forbiddenIDs[j] })

		var section strings.Builder
		for _, forbiddenID := range forbiddenIDs {
			forbiddenUser := participants[forbiddenID]
			if forbiddenUser == nil {
				continue
			}
			fmt.Fprintf(&section, "  - %s", forbiddenUser.FullName)
			if forbiddenUser.Username != "" {
				fmt.Fprintf(&section, " (@%s)", forbiddenUser.Username)
			}
			section.WriteByte('\n')
		}
		if section.Len() == 0 {
			continue
		}

		ownerName := s.t("restriction_owner_you")
		if isAdmin {
			ownerName = owner.FullName
			if owner.Username != "" {
				ownerName += " (@" + owner.Username + ")"
			}
		}
		fmt.Fprint(&list, s.t("restriction_owner_line", ownerName, section.String()))
		hasRestrictions = true
	}

	if !hasRestrictions {
		if isAdmin {
			s.sendMessage(msg.Chat.ID, s.t("no_restrictions_admin"))
		} else {
			s.sendMessage(msg.Chat.ID, s.t("no_restrictions_user"))
		}
		return
	}
	s.sendMessage(msg.Chat.ID, list.String())
}

func (s *SecretSantaBot) handleGenerate(msg *tgbotapi.Message) {
	username := msg.From.UserName
	if !s.IsAdmin(username) {
		s.sendMessage(msg.Chat.ID, s.t("admin_only"))
		return
	}

	participants, err := s.Storage.GetAllParticipants()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_get_participants", err))
		return
	}

	if len(participants) < 2 {
		s.sendMessage(msg.Chat.ID, s.t("min_participants"))
		return
	}

	err = s.GenerateAssignments()
	if err != nil {
		errorMsg := s.t("generation_error", err)
		s.sendMessage(msg.Chat.ID, errorMsg)
		if msg.Chat.IsGroup() || msg.Chat.IsSuperGroup() {
			s.sendMessage(msg.From.ID, errorMsg)
		}
		return
	}

	s.sendMessage(msg.Chat.ID, s.t("generation_success"))
}

func (s *SecretSantaBot) handleSendAssignments(msg *tgbotapi.Message) {
	if !s.IsAdmin(msg.From.UserName) {
		s.sendMessage(msg.Chat.ID, s.t("admin_only"))
		return
	}

	gameActive, gameStarted, err := s.Storage.GetGameState()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_game_state", err))
		return
	}
	if !gameActive {
		s.sendMessage(msg.Chat.ID, s.t("generate_first"))
		return
	}
	if gameStarted {
		s.sendMessage(msg.Chat.ID, s.t("already_sent"))
		return
	}
	if err := s.ValidateAssignments(); err != nil {
		s.sendMessage(msg.Chat.ID, s.t("invalid_assignments"))
		log.Printf("handleSendAssignments: assignment validation failed: %v", err)
		return
	}

	assignments, err := s.Storage.GetAllAssignments()
	if err != nil || len(assignments) == 0 {
		s.sendMessage(msg.Chat.ID, s.t("assignments_unavailable"))
		return
	}
	deliveries, err := s.Storage.GetAllDeliveries()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_delivery_status", err))
		return
	}

	userIDs := make([]int64, 0, len(assignments))
	for userID := range assignments {
		userIDs = append(userIDs, userID)
	}
	sort.Slice(userIDs, func(i, j int) bool { return userIDs[i] < userIDs[j] })

	successCount := 0
	failedCount := 0
	alreadyDelivered := 0
	for _, userID := range userIDs {
		if deliveries[userID] {
			alreadyDelivered++
			continue
		}
		if err := s.SendAssignment(userID); err != nil {
			failedCount++
			continue
		}
		if err := s.Storage.SaveDelivery(userID); err != nil {
			log.Printf("handleSendAssignments: message sent but delivery marker failed for userID=%d: %v", userID, err)
			failedCount++
			continue
		}
		successCount++
	}

	allDelivered := failedCount == 0 && successCount+alreadyDelivered == len(assignments)
	if err := s.Storage.SaveGameState(true, allDelivered); err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_save_delivery_state", err))
		return
	}

	status := s.t("delivery_success_status")
	closing := s.t("delivery_success_closing")
	if !allDelivered {
		status = s.t("delivery_partial_status")
		closing = s.t("delivery_partial_closing")
	}
	resultMsg := s.t("delivery_result", status, successCount, alreadyDelivered, failedCount, closing)
	s.sendMessage(msg.Chat.ID, resultMsg)
	if msg.Chat.IsGroup() || msg.Chat.IsSuperGroup() {
		s.sendMessage(msg.From.ID, resultMsg)
	}
}

func (s *SecretSantaBot) handleReset(msg *tgbotapi.Message) {
	if !s.IsAdmin(msg.From.UserName) {
		s.sendMessage(msg.Chat.ID, s.t("admin_only"))
		return
	}
	if err := s.Storage.ClearAll(); err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_reset", err))
		return
	}
	s.sendMessage(msg.Chat.ID, s.t("reset_success"))
}

func (s *SecretSantaBot) handleStatus(msg *tgbotapi.Message) {
	participants, err := s.Storage.GetAllParticipants()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_status", err))
		return
	}

	gameActive, gameStarted, err := s.Storage.GetGameState()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_game_state", err))
		return
	}

	gameActiveText := s.t("no")
	if gameActive {
		gameActiveText = s.t("yes")
	}
	gameStartedText := s.t("no")
	if gameStarted {
		gameStartedText = s.t("yes")
	}

	status := s.t("status_markdown",
		len(participants),
		escapeMarkdown(gameActiveText),
		escapeMarkdown(gameStartedText))

	response := tgbotapi.NewMessage(msg.Chat.ID, status)
	response.ParseMode = "MarkdownV2"
	_, err = s.Bot.Send(response)
	if err != nil {
		log.Printf("Failed to send status: %v", err)
		statusPlain := s.t("status_plain", len(participants), gameActiveText, gameStartedText)
		responsePlain := tgbotapi.NewMessage(msg.Chat.ID, statusPlain)
		s.Bot.Send(responsePlain)
	}
}

func (s *SecretSantaBot) handleMembersCount(msg *tgbotapi.Message) {
	if !msg.Chat.IsGroup() && !msg.Chat.IsSuperGroup() {
		s.sendMessage(msg.Chat.ID, s.t("group_only"))
		return
	}

	participants, err := s.Storage.GetAllParticipants()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_get_participants", err))
		return
	}
	knownUsers, err := s.Storage.GetAllKnownUsers()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_known_users", err))
		return
	}

	admins, err := s.Bot.GetChatAdministrators(tgbotapi.ChatAdministratorsConfig{
		ChatConfig: tgbotapi.ChatConfig{ChatID: msg.Chat.ID},
	})
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_get_admins"))
		return
	}
	membersCount, err := s.Bot.GetChatMembersCount(tgbotapi.ChatMemberCountConfig{
		ChatConfig: tgbotapi.ChatConfig{ChatID: msg.Chat.ID},
	})
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_members_count"))
		return
	}

	message := s.t("group_info", membersCount, len(admins), len(knownUsers), len(participants))

	s.sendMessage(msg.Chat.ID, message)
}

func (s *SecretSantaBot) CheckTriggerWords(msg *tgbotapi.Message) {
	if msg == nil || msg.From == nil || msg.IsCommand() {
		return
	}

	text := strings.ToLower(msg.Text)
	sendTriggerResponse := func(triggerWord string) {
		messages, err := s.Storage.GetTriggerMessages(triggerWord)
		if err != nil {
			log.Printf("CheckTriggerWords: failed to load a trigger response for userID=%d", msg.From.ID)
			return
		}
		if len(messages) > 0 {
			s.sendMessage(msg.Chat.ID, messages[rand.Intn(len(messages))])
			return
		}
		s.sendMessage(msg.Chat.ID, s.t("default_trigger_response"))
	}

	allTriggerWords, err := s.Storage.GetAllTriggerWords()
	if err != nil {
		log.Printf("CheckTriggerWords: failed to list trigger words: %v", err)
	} else {
		for _, triggerWord := range allTriggerWords {
			if triggerWord = strings.TrimSpace(triggerWord); triggerWord != "" && strings.Contains(text, strings.ToLower(triggerWord)) {
				sendTriggerResponse(triggerWord)
				return
			}
		}
	}

	for _, triggerWord := range s.TriggerWords {
		if triggerWord = strings.TrimSpace(triggerWord); triggerWord != "" && strings.Contains(text, strings.ToLower(triggerWord)) {
			sendTriggerResponse(triggerWord)
			return
		}
	}

	for _, triggerWord := range s.UserTriggers[msg.From.ID] {
		if triggerWord = strings.TrimSpace(triggerWord); triggerWord != "" && strings.Contains(text, strings.ToLower(triggerWord)) {
			sendTriggerResponse(triggerWord)
			return
		}
	}
}

func (s *SecretSantaBot) handleSetWish(msg *tgbotapi.Message) {
	userID := msg.From.ID
	existing, err := s.Storage.GetParticipant(userID)
	if err != nil || existing == nil {
		s.sendMessage(msg.Chat.ID, s.t("join_required"))
		return
	}

	wish := strings.TrimSpace(msg.CommandArguments())
	if wish == "" {
		currentWish, err := s.Storage.GetWish(userID)
		if err == nil && currentWish != "" {
			s.sendMessage(msg.Chat.ID, s.t("wish_current", currentWish))
		} else {
			s.sendMessage(msg.Chat.ID, s.t("wish_required"))
		}
		return
	}

	if err := s.Storage.SaveWish(userID, wish); err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_save_wish", err))
		return
	}

	s.sendMessage(msg.Chat.ID, s.t("wish_saved", wish))
}

func (s *SecretSantaBot) handleGetWish(msg *tgbotapi.Message) {
	userID := msg.From.ID
	existing, err := s.Storage.GetParticipant(userID)
	if err != nil || existing == nil {
		s.sendMessage(msg.Chat.ID, s.t("join_required"))
		return
	}

	wish, err := s.Storage.GetWish(userID)
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_get_wish", err))
		return
	}

	if wish == "" {
		s.sendMessage(msg.Chat.ID, s.t("wish_empty"))
	} else {
		s.sendMessage(msg.Chat.ID, s.t("wish_value", wish))
	}
}

func (s *SecretSantaBot) handleDeleteWish(msg *tgbotapi.Message) {
	userID := msg.From.ID
	existing, err := s.Storage.GetParticipant(userID)
	if err != nil || existing == nil {
		s.sendMessage(msg.Chat.ID, s.t("join_required"))
		return
	}

	if err := s.Storage.DeleteWish(userID); err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_delete_wish", err))
		return
	}

	s.sendMessage(msg.Chat.ID, s.t("wish_deleted"))
}

func (s *SecretSantaBot) handleAddTrigger(msg *tgbotapi.Message) {
	userID := msg.From.ID
	triggerWord := strings.TrimSpace(msg.CommandArguments())
	if triggerWord == "" {
		s.sendMessage(msg.Chat.ID, s.t("trigger_required"))
		return
	}

	triggerWord = strings.ToLower(triggerWord)

	if s.UserTriggers[userID] == nil {
		s.UserTriggers[userID] = make([]string, 0)
	}

	for _, existing := range s.UserTriggers[userID] {
		if existing == triggerWord {
			s.sendMessage(msg.Chat.ID, s.t("trigger_exists", triggerWord))
			return
		}
	}

	s.UserTriggers[userID] = append(s.UserTriggers[userID], triggerWord)
	s.sendMessage(msg.Chat.ID, s.t("trigger_added", triggerWord))
}

func (s *SecretSantaBot) handleAddTriggerMessage(msg *tgbotapi.Message) {
	args := strings.TrimSpace(msg.CommandArguments())
	if args == "" {
		s.sendMessage(msg.Chat.ID, s.t("trigger_message_required"))
		return
	}

	parts := strings.SplitN(args, "|", 2)
	if len(parts) != 2 {
		s.sendMessage(msg.Chat.ID, s.t("trigger_message_format"))
		return
	}

	triggerWord := strings.ToLower(strings.TrimSpace(parts[0]))
	message := strings.TrimSpace(parts[1])

	if triggerWord == "" || message == "" {
		s.sendMessage(msg.Chat.ID, s.t("trigger_message_empty"))
		return
	}

	if err := s.Storage.SaveTriggerMessage(triggerWord, message); err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_save_trigger_message", err))
		return
	}

	messages, err := s.Storage.GetTriggerMessages(triggerWord)
	if err == nil {
		s.sendMessage(msg.Chat.ID, s.t("trigger_message_saved_count", triggerWord, len(messages), triggerWord))
	} else {
		s.sendMessage(msg.Chat.ID, s.t("trigger_message_saved", triggerWord))
	}
	log.Printf("User %d added a trigger message", msg.From.ID)
}

func (s *SecretSantaBot) handleAddComment(msg *tgbotapi.Message) {
	userID := msg.From.ID
	args := strings.TrimSpace(msg.CommandArguments())
	if args == "" {
		s.sendMessage(msg.Chat.ID, s.t("comment_required"))
		return
	}

	parts := strings.Fields(args)
	if len(parts) < 2 {
		s.sendMessage(msg.Chat.ID, s.t("comment_format"))
		return
	}

	usernameArg := strings.TrimPrefix(parts[0], "@")
	commentText := strings.Join(parts[1:], " ")

	participants, err := s.Storage.GetAllParticipants()
	if err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_get_participants", err))
		return
	}
	if participants[userID] == nil {
		s.sendMessage(msg.Chat.ID, s.t("comment_participants_only"))
		return
	}

	var receiverID int64
	found := false
	for id, p := range participants {
		if p != nil && strings.EqualFold(p.Username, usernameArg) {
			receiverID = id
			found = true
			break
		}
	}

	if !found {
		s.sendMessage(msg.Chat.ID, s.t("user_not_found_participant", usernameArg))
		return
	}

	if userID == receiverID {
		s.sendMessage(msg.Chat.ID, s.t("comment_self"))
		return
	}

	if err := s.Storage.SaveComment(receiverID, userID, commentText); err != nil {
		s.sendMessage(msg.Chat.ID, s.t("error_save_comment", err))
		return
	}

	receiver := participants[receiverID]
	receiverName := receiver.FullName
	if receiver.Username != "" {
		receiverName += " (@" + receiver.Username + ")"
	}

	s.sendMessage(msg.Chat.ID, s.t("comment_added", receiverName, commentText))
}

func (s *SecretSantaBot) sendMessage(chatID int64, text string) {
	for _, chunk := range splitTelegramMessage(text, 4000) {
		if _, err := s.Bot.Send(tgbotapi.NewMessage(chatID, chunk)); err != nil {
			log.Printf("sendMessage: failed to send message to chatID=%d: %v", chatID, err)
			return
		}
	}
}
