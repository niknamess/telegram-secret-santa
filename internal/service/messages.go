package service

import (
	"fmt"
	"strings"
)

type Language string

const (
	LanguageRussian Language = "ru"
	LanguageEnglish Language = "en"
)

type messageDictionary map[string]string

func NormalizeLanguage(value string) (Language, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", string(LanguageRussian):
		return LanguageRussian, nil
	case string(LanguageEnglish):
		return LanguageEnglish, nil
	default:
		return "", fmt.Errorf("BOT_LANGUAGE must be ru or en, got %q", value)
	}
}

func renderMessage(language Language, key string, args ...interface{}) string {
	dictionary, ok := messageDictionaries[language]
	if !ok {
		dictionary = messageDictionaries[LanguageRussian]
	}
	template, ok := dictionary[key]
	if !ok {
		template = messageDictionaries[LanguageRussian][key]
	}
	if template == "" {
		return key
	}
	if len(args) > 0 {
		return fmt.Sprintf(template, args...)
	}
	return template
}

func (s *SecretSantaBot) t(key string, args ...interface{}) string {
	return renderMessage(s.Language, key, args...)
}

var messageDictionaries = map[Language]messageDictionary{
	LanguageRussian: {
		"assignment_header":            "🎅 Тайный Санта назначен!\n\nВы дарите подарок: %s",
		"assignment_wish":              "\n\n💝 Желание получателя:\n%s",
		"assignment_comments_header":   "\n\n💬 Комментарии от участников:",
		"assignment_comment_author":    "Участник (ID: %d)",
		"unknown_command":              "Неизвестная команда. Используйте /help для списка команд.",
		"error_check_participant":      "❌ Ошибка проверки участника: %v",
		"already_participating":        "ℹ️ Вы уже участвуете в игре.",
		"added_self":                   "✅ Вы добавлены в игру, %s!",
		"adduser_username_required":    "❌ Укажите username пользователя. Пример: /adduser @username",
		"adduser_username_empty":       "❌ Укажите непустой username или выберите пользователя через упоминание.",
		"error_find_user":              "❌ Ошибка поиска пользователя: %v",
		"error_find_participant":       "❌ Ошибка поиска участника: %v",
		"user_already_participant":     "❌ Пользователь @%s уже участвует в игре.",
		"added_user_username":          "✅ Пользователь %s (@%s) добавлен в игру!",
		"added_user":                   "✅ Пользователь %s добавлен в игру!",
		"adduser_not_found_group":      "❌ Не удалось найти пользователя @%s в группе.\n\nСохранено ботом: %d пользователей.\n\nTelegram Bot API не позволяет получить список всех участников группы.\n\nКак добавить участника:\n1. Начните печатать @%s и выберите пользователя из предложенного списка.\n2. Попросите пользователя написать любое сообщение в группе, затем повторите команду.\n3. Перешлите любое сообщение от этого пользователя боту.\n\nИспользуйте /members, чтобы посмотреть статистику группы.",
		"adduser_not_found_private":    "❌ Не удалось найти пользователя @%s.\n\nПерешлите любое сообщение от этого пользователя боту или попросите его написать боту /add.",
		"not_participating":            "❌ Вы не участвуете в игре.",
		"error_remove_participant":     "❌ Ошибка при удалении: %v",
		"removed_self":                 "✅ Вы удалены из игры.",
		"error_list_participants":      "❌ Ошибка получения списка участников: %v",
		"no_participants":              "📝 Участников пока нет.",
		"participants_header":          "📝 Участники:\n\n",
		"participants_list_corrupted":  "❌ Список участников повреждён. Попробуйте повторить позже.",
		"join_required":                "❌ Сначала добавьте себя в игру через /add",
		"restrict_username_required":   "❌ Укажите username пользователя. Пример: /restrict @username",
		"error_get_participants":       "❌ Ошибка получения участников: %v",
		"user_not_found_participant":   "❌ Пользователь @%s не найден среди участников.",
		"restrict_self":                "❌ Нельзя добавить ограничение на самого себя.",
		"error_check_restriction":      "❌ Ошибка проверки ограничения: %v",
		"restriction_exists":           "ℹ️ Ограничение уже существует: вы не получите @%s",
		"error_add_restriction":        "❌ Ошибка при добавлении ограничения: %v",
		"restriction_added":            "✅ Ограничение добавлено и сохранено: вы не получите @%s",
		"unrestrict_username_required": "❌ Укажите username пользователя. Пример: /unrestrict @username",
		"user_not_found":               "❌ Пользователь @%s не найден.",
		"error_remove_restriction_own": "❌ Вы можете удалить только свои ограничения. Администраторы могут удалять любые ограничения.",
		"error_remove_restriction":     "❌ Ошибка при удалении ограничения: %v",
		"restriction_removed":          "✅ Ограничение удалено для @%s",
		"error_get_restrictions":       "❌ Ошибка получения ограничений: %v",
		"restrictions_header":          "📋 Ограничения:\n\n",
		"restriction_owner_not_found":  "❌ Ошибка: вы не найдены среди участников.",
		"restriction_owner_you":        "Вы",
		"restriction_owner_line":       "%s не получит:\n%s\n",
		"no_restrictions_admin":        "📋 Ограничений нет.",
		"no_restrictions_user":         "📋 У вас нет ограничений.",
		"admin_only":                   "❌ Эта команда доступна только администраторам.",
		"min_participants":             "❌ Нужно минимум 2 участника для игры.",
		"generation_error":             "❌ Ошибка при генерации распределения:\n\n%v\n\nВозможные причины:\n• Слишком много ограничений.\n• Невозможно создать валидное распределение с текущими ограничениями.\n\nПопробуйте уменьшить количество ограничений или изменить их.",
		"generation_success":           "✅ Распределение успешно создано! Используйте /startgame чтобы начать игру и отправить результаты участникам.",
		"error_game_state":             "❌ Ошибка получения состояния игры: %v",
		"generate_first":               "❌ Сначала создайте распределение через /generate",
		"already_sent":                 "ℹ️ Результаты уже отправлены всем участникам. Повторная рассылка не выполняется.",
		"invalid_assignments":          "❌ Распределение устарело или повреждено. Создайте новое через /generate.",
		"assignments_unavailable":      "❌ Не удалось получить распределение. Создайте новое через /generate.",
		"error_delivery_status":        "❌ Ошибка получения статуса доставки: %v",
		"error_save_delivery_state":    "❌ Ошибка сохранения состояния доставки: %v",
		"delivery_success_status":      "✅ Игра начата!",
		"delivery_success_closing":     "Все участники получили информацию о своих получателях.",
		"delivery_partial_status":      "⚠️ Рассылка завершена с ошибками.",
		"delivery_partial_closing":     "Не все участники получили результаты. Повторите /startgame после устранения ошибок: отправка будет выполнена только недоставленным.",
		"delivery_result":              "%s\n\nОтправлено сейчас: %d\nДоставлено ранее: %d\nОшибок: %d\n\n%s",
		"error_reset":                  "❌ Ошибка при сбросе игры: %v",
		"reset_success":                "🔄 Игра сброшена. Можно начинать заново!",
		"error_status":                 "❌ Ошибка получения статуса: %v",
		"yes":                          "✅ Да",
		"no":                           "❌ Нет",
		"status_markdown":              "📊 *Статус игры:*\n\nУчастников: %d\nРаспределение создано: %s\nРезультаты отправлены: %s",
		"status_plain":                 "📊 Статус игры:\n\nУчастников: %d\nРаспределение создано: %s\nРезультаты отправлены: %s",
		"group_only":                   "❌ Эта команда работает только в группах.",
		"error_known_users":            "❌ Ошибка получения сохранённых пользователей: %v",
		"error_get_admins":             "❌ Не удалось получить администраторов группы.",
		"error_members_count":          "❌ Не удалось получить число участников группы.",
		"group_info":                   "📊 Информация о группе:\n\nУчастников в группе: %d\nАдминистраторов: %d\nСохранено ботом: %d пользователей\nУчаствует в игре: %d",
		"default_trigger_response":     "💩 Санта проклинает тебя на понос и желает дерьмового нового года! 💩",
		"wish_current":                 "💝 Ваше текущее желание:\n\n%s\n\nЧтобы изменить, используйте: /wish новое желание",
		"wish_required":                "❌ Укажите ваше желание. Пример: /wish Хочу получить книгу",
		"error_save_wish":              "❌ Ошибка при сохранении желания: %v",
		"wish_saved":                   "✅ Ваше желание сохранено:\n\n%s\n\nВы можете изменить его в любой момент, используя /wish новое желание",
		"error_get_wish":               "❌ Ошибка при получении желания: %v",
		"wish_empty":                   "💝 У вас пока нет сохраненного желания.\n\nИспользуйте /wish ваше желание чтобы добавить его.",
		"wish_value":                   "💝 Ваше желание:\n\n%s",
		"error_delete_wish":            "❌ Ошибка при удалении желания: %v",
		"wish_deleted":                 "✅ Ваше желание удалено.",
		"trigger_required":             "❌ Укажите слово-триггер. Пример: /addtrigger плохое_слово",
		"trigger_exists":               "ℹ️ Слово '%s' уже добавлено в ваши триггеры",
		"trigger_added":                "✅ Слово-триггер '%s' добавлено! Теперь при упоминании этого слова бот отправит специальное сообщение.",
		"trigger_message_required":     "❌ Укажите триггерное слово и сообщение. Пример: /addtriggermessage слово|Сообщение для отправки",
		"trigger_message_format":       "❌ Неверный формат. Используйте: /addtriggermessage слово|Сообщение для отправки\n\nПример: /addtriggermessage мат|💩 Санта проклинает тебя!",
		"trigger_message_empty":        "❌ Триггерное слово и сообщение не могут быть пустыми.",
		"error_save_trigger_message":   "❌ Ошибка при сохранении сообщения: %v",
		"trigger_message_saved_count":  "✅ Сообщение добавлено к триггеру '%s'!\n\nВсего сообщений для этого триггера: %d\n\nПри обнаружении слова '%s' бот случайным образом выберет одно из сообщений.",
		"trigger_message_saved":        "✅ Сообщение добавлено к триггеру '%s'!",
		"comment_required":             "❌ Укажите участника и комментарий. Пример: /comment @username Текст комментария",
		"comment_format":               "❌ Неверный формат. Используйте: /comment @username Текст комментария",
		"comment_participants_only":    "❌ Только участники игры могут добавлять комментарии.",
		"comment_self":                 "❌ Нельзя добавить комментарий для самого себя.",
		"error_save_comment":           "❌ Ошибка при сохранении комментария: %v",
		"comment_added":                "✅ Комментарий добавлен для %s!\n\n💬 Ваш комментарий:\n%s",
		"invite_message":               "🎅 Вас приглашают в игру «Тайный Санта»!\n\nПерейдите по актуальной ссылке и нажмите «Start», чтобы автоматически добавиться в игру:\n\n%s",
		"error_invite_join":            "❌ Ошибка при добавлении по приглашению: %v",
		"invite_joined":                "✅ Вы добавлены в игру, %s!\n\nТеперь можно указать желание через /wish.",
		"invite_already":               "ℹ️ Вы уже участвуете в игре. Повторное добавление не требуется.",
		"limit_reached":                "❌ Достигнут лимит участников. Свяжитесь с организатором игры.",
		"invite_invalid":               "❌ Эта ссылка больше недействительна. Попросите организатора отправить актуальное приглашение.",
		"error_participant_count":      "❌ Ошибка получения числа участников: %v",
		"error_get_limit":              "❌ Ошибка получения лимита: %v",
		"error_invite_link":            "❌ Не удалось получить ссылку приглашения: %v",
		"unlimited":                    "без ограничений",
		"cabinet_text":                 "🎛 Личный кабинет организатора\n\nУчастников: %d\nЛимит: %s\n\n🔗 Актуальная ссылка:\n%s\n\nКоманды:\n/setlimit N — установить лимит (0 — без ограничений)\n/invite — отправить ссылку в текущий чат\n/inviteall — разослать ссылку известным боту пользователям в личные сообщения\n/newinvite — создать новую ссылку и отключить прежние",
		"setlimit_usage":               "❌ Используйте: /setlimit N\nНапример: /setlimit 25. Значение 0 снимает ограничение.",
		"setlimit_invalid":             "❌ Лимит должен быть целым числом не меньше 0. Пример: /setlimit 25",
		"error_save_limit":             "❌ Ошибка сохранения лимита: %v",
		"limit_removed":                "✅ Ограничение на количество участников снято.",
		"limit_set":                    "✅ Лимит участников установлен: %d.\n\nТекущие участники сохранены; уменьшение лимита никого не удаляет автоматически.",
		"error_new_invite":             "❌ Не удалось создать новую ссылку: %v",
		"new_invite_created":           "✅ Новая ссылка создана. Прежние ссылки больше недействительны.\n\n%s",
		"error_get_users":              "❌ Ошибка получения пользователей: %v",
		"inviteall_none":               "ℹ️ Нет новых пользователей для личной рассылки. Можно отправить ссылку в текущий чат через /invite.",
		"inviteall_result":             "📨 Рассылка приглашений завершена.\n\nОтправлено: %d\nУже участвуют: %d\nОшибок: %d\n\nБот не может начать личный диалог с пользователем, который никогда его не запускал. Для таких пользователей отправьте ссылку в общий чат через /invite.",
		"error_add_participant":        "❌ Ошибка при добавлении: %v",
		"help_admin": `🎅 *Бот для Тайного Санты*

*Команды для всех:*

/add - Добавить себя в игру
/adduser @username - Добавить участника по username (в группах - через упоминание, в личке - перешлите сообщение от пользователя)
/remove - Удалить себя из игры
/list - Список участников
/restrict @username - Добавить ограничение (вы не получите этого человека)
/unrestrict @username - Удалить ограничение (только свои или админ может удалять любые)
/restrictions - Показать все ограничения
/status - Показать статус игры
/members - Показать количество участников в группе (только в группах)
/wish текст - Указать или изменить желание (что вы хотите получить от тайного санта)
/mywish - Показать ваше текущее желание
/deletewish - Удалить ваше желание
/addtrigger слово - Добавить слово-триггер (при упоминании этого слова бот отправит специальное сообщение)
/addtriggermessage слово|сообщение - Добавить сообщение к триггерному слову (сообщения выбираются случайно)
/comment @username текст - Добавить комментарий/подсказку для участника (что нужно дарить)

*Команды для администраторов:*

/cabinet или /lk - Личный кабинет организатора: состав, лимит и актуальная ссылка
/setlimit N - Установить лимит участников (0 - без ограничений)
/invite - Отправить пригласительную ссылку в текущий чат
/inviteall - Разослать ссылку известным боту пользователям в личные сообщения
/newinvite - Создать новую ссылку и отключить прежние
/generate - Сгенерировать распределение
/startgame или /send - Начать игру (отправить всем участникам их получателей)
/reset - Сбросить игру

*Пример использования:*
1. Участники добавляются через /add
2. Устанавливаются ограничения через /restrict @username
3. Участники указывают желания через /wish
4. Администратор генерирует распределение через /generate
5. Администратор начинает игру через /startgame`,
		"help_user": `🎅 *Бот для Тайного Санты*

*Команды:*

/add - Добавить себя в игру
/adduser @username - Добавить участника по username (в группах - через упоминание, в личке - перешлите сообщение от пользователя)
/remove - Удалить себя из игры
/list - Список участников
/restrict @username - Добавить ограничение (вы не получите этого человека)
/unrestrict @username - Удалить ограничение (только свои или админ может удалять любые)
/restrictions - Показать все ограничения
/status - Показать статус игры
/members - Показать количество участников в группе (только в группах)
/wish текст - Указать или изменить желание (что вы хотите получить от тайного санта)
/mywish - Показать ваше текущее желание
/deletewish - Удалить ваше желание
/addtrigger слово - Добавить слово-триггер (при упоминании этого слова бот отправит специальное сообщение)
/addtriggermessage слово|сообщение - Добавить сообщение к триггерному слову (сообщения выбираются случайно)
/comment @username текст - Добавить комментарий/подсказку для участника (что нужно дарить)

*Пример использования:*
1. Участники добавляются через /add
2. Устанавливаются ограничения через /restrict @username
3. Участники указывают желания через /wish
4. Администратор генерирует распределение
5. Администратор начинает игру`,
	},
	LanguageEnglish: {
		"assignment_header":            "🎅 Your Secret Santa assignment is here!\n\nYou are giving a gift to: %s",
		"assignment_wish":              "\n\n💝 Recipient's wish:\n%s",
		"assignment_comments_header":   "\n\n💬 Comments from participants:",
		"assignment_comment_author":    "Participant (ID: %d)",
		"unknown_command":              "Unknown command. Use /help to see the available commands.",
		"error_check_participant":      "❌ Failed to check participant: %v",
		"already_participating":        "ℹ️ You are already in the game.",
		"added_self":                   "✅ You have joined the game, %s!",
		"adduser_username_required":    "❌ Enter a username. Example: /adduser @username",
		"adduser_username_empty":       "❌ Enter a non-empty username or select a user through a mention.",
		"error_find_user":              "❌ Failed to find user: %v",
		"error_find_participant":       "❌ Failed to find participant: %v",
		"user_already_participant":     "❌ User @%s is already in the game.",
		"added_user_username":          "✅ User %s (@%s) has joined the game!",
		"added_user":                   "✅ User %s has joined the game!",
		"adduser_not_found_group":      "❌ Could not find user @%s in the group.\n\nUsers known to the bot: %d.\n\nThe Telegram Bot API does not provide a full group member list.\n\nHow to add the participant:\n1. Start typing @%s and select the user from the suggestions.\n2. Ask the user to post any message in the group, then run the command again.\n3. Forward any message from that user to the bot.\n\nUse /members to view group statistics.",
		"adduser_not_found_private":    "❌ Could not find user @%s.\n\nForward any message from this user to the bot or ask them to send /add to the bot.",
		"not_participating":            "❌ You are not in the game.",
		"error_remove_participant":     "❌ Failed to remove participant: %v",
		"removed_self":                 "✅ You have left the game.",
		"error_list_participants":      "❌ Failed to get the participant list: %v",
		"no_participants":              "📝 There are no participants yet.",
		"participants_header":          "📝 Participants:\n\n",
		"participants_list_corrupted":  "❌ The participant list is corrupted. Please try again later.",
		"join_required":                "❌ Join the game first with /add",
		"restrict_username_required":   "❌ Enter a username. Example: /restrict @username",
		"error_get_participants":       "❌ Failed to get participants: %v",
		"user_not_found_participant":   "❌ User @%s was not found among the participants.",
		"restrict_self":                "❌ You cannot add a restriction for yourself.",
		"error_check_restriction":      "❌ Failed to check restriction: %v",
		"restriction_exists":           "ℹ️ Restriction already exists: you will not get @%s",
		"error_add_restriction":        "❌ Failed to add restriction: %v",
		"restriction_added":            "✅ Restriction added and saved: you will not get @%s",
		"unrestrict_username_required": "❌ Enter a username. Example: /unrestrict @username",
		"user_not_found":               "❌ User @%s was not found.",
		"error_remove_restriction_own": "❌ You can only remove your own restrictions. Administrators can remove any restriction.",
		"error_remove_restriction":     "❌ Failed to remove restriction: %v",
		"restriction_removed":          "✅ Restriction removed for @%s",
		"error_get_restrictions":       "❌ Failed to get restrictions: %v",
		"restrictions_header":          "📋 Restrictions:\n\n",
		"restriction_owner_not_found":  "❌ Error: you were not found among the participants.",
		"restriction_owner_you":        "You",
		"restriction_owner_line":       "%s will not get:\n%s\n",
		"no_restrictions_admin":        "📋 There are no restrictions.",
		"no_restrictions_user":         "📋 You have no restrictions.",
		"admin_only":                   "❌ This command is available to administrators only.",
		"min_participants":             "❌ At least 2 participants are required.",
		"generation_error":             "❌ Failed to generate assignments:\n\n%v\n\nPossible reasons:\n• Too many restrictions.\n• No valid assignment exists with the current restrictions.\n\nTry removing or changing some restrictions.",
		"generation_success":           "✅ Assignments created successfully! Use /startgame to start the game and send them to participants.",
		"error_game_state":             "❌ Failed to get game state: %v",
		"generate_first":               "❌ Create assignments first with /generate",
		"already_sent":                 "ℹ️ Results have already been sent to all participants. They will not be sent again.",
		"invalid_assignments":          "❌ The assignments are outdated or corrupted. Create new ones with /generate.",
		"assignments_unavailable":      "❌ Could not retrieve assignments. Create new ones with /generate.",
		"error_delivery_status":        "❌ Failed to get delivery status: %v",
		"error_save_delivery_state":    "❌ Failed to save delivery state: %v",
		"delivery_success_status":      "✅ The game has started!",
		"delivery_success_closing":     "All participants have received their recipients.",
		"delivery_partial_status":      "⚠️ Delivery finished with errors.",
		"delivery_partial_closing":     "Not all participants received their results. Run /startgame again after fixing the errors: only undelivered results will be sent.",
		"delivery_result":              "%s\n\nSent now: %d\nPreviously delivered: %d\nErrors: %d\n\n%s",
		"error_reset":                  "❌ Failed to reset the game: %v",
		"reset_success":                "🔄 The game has been reset. You can start over!",
		"error_status":                 "❌ Failed to get status: %v",
		"yes":                          "✅ Yes",
		"no":                           "❌ No",
		"status_markdown":              "📊 *Game status:*\n\nParticipants: %d\nAssignments created: %s\nResults sent: %s",
		"status_plain":                 "📊 Game status:\n\nParticipants: %d\nAssignments created: %s\nResults sent: %s",
		"group_only":                   "❌ This command only works in groups.",
		"error_known_users":            "❌ Failed to get known users: %v",
		"error_get_admins":             "❌ Failed to get group administrators.",
		"error_members_count":          "❌ Failed to get the group member count.",
		"group_info":                   "📊 Group information:\n\nGroup members: %d\nAdministrators: %d\nUsers known to the bot: %d\nGame participants: %d",
		"default_trigger_response":     "💩 Santa curses you and wishes you a lousy New Year! 💩",
		"wish_current":                 "💝 Your current wish:\n\n%s\n\nTo change it, use: /wish new wish",
		"wish_required":                "❌ Enter your wish. Example: /wish I would like a book",
		"error_save_wish":              "❌ Failed to save wish: %v",
		"wish_saved":                   "✅ Your wish has been saved:\n\n%s\n\nYou can change it at any time with /wish new wish",
		"error_get_wish":               "❌ Failed to get wish: %v",
		"wish_empty":                   "💝 You have not saved a wish yet.\n\nUse /wish your wish to add one.",
		"wish_value":                   "💝 Your wish:\n\n%s",
		"error_delete_wish":            "❌ Failed to delete wish: %v",
		"wish_deleted":                 "✅ Your wish has been deleted.",
		"trigger_required":             "❌ Enter a trigger word. Example: /addtrigger bad_word",
		"trigger_exists":               "ℹ️ The word '%s' is already in your triggers",
		"trigger_added":                "✅ Trigger word '%s' added! The bot will now send a special message when it sees this word.",
		"trigger_message_required":     "❌ Enter a trigger word and message. Example: /addtriggermessage word|Message to send",
		"trigger_message_format":       "❌ Invalid format. Use: /addtriggermessage word|Message to send\n\nExample: /addtriggermessage santa|🎅 Hello Santa!",
		"trigger_message_empty":        "❌ The trigger word and message cannot be empty.",
		"error_save_trigger_message":   "❌ Failed to save message: %v",
		"trigger_message_saved_count":  "✅ Message added to trigger '%s'!\n\nTotal messages for this trigger: %d\n\nWhen the bot sees '%s', it will randomly select one of these messages.",
		"trigger_message_saved":        "✅ Message added to trigger '%s'!",
		"comment_required":             "❌ Enter a participant and comment. Example: /comment @username Comment text",
		"comment_format":               "❌ Invalid format. Use: /comment @username Comment text",
		"comment_participants_only":    "❌ Only game participants can add comments.",
		"comment_self":                 "❌ You cannot add a comment for yourself.",
		"error_save_comment":           "❌ Failed to save comment: %v",
		"comment_added":                "✅ Comment added for %s!\n\n💬 Your comment:\n%s",
		"invite_message":               "🎅 You are invited to a Secret Santa game!\n\nOpen the current link and press “Start” to join automatically:\n\n%s",
		"error_invite_join":            "❌ Failed to join by invitation: %v",
		"invite_joined":                "✅ You have joined the game, %s!\n\nYou can now add a wish with /wish.",
		"invite_already":               "ℹ️ You are already in the game. There is no need to join again.",
		"limit_reached":                "❌ The participant limit has been reached. Contact the game organizer.",
		"invite_invalid":               "❌ This link is no longer valid. Ask the organizer for a current invitation.",
		"error_participant_count":      "❌ Failed to get the participant count: %v",
		"error_get_limit":              "❌ Failed to get the participant limit: %v",
		"error_invite_link":            "❌ Failed to get the invitation link: %v",
		"unlimited":                    "unlimited",
		"cabinet_text":                 "🎛 Organizer dashboard\n\nParticipants: %d\nLimit: %s\n\n🔗 Current link:\n%s\n\nCommands:\n/setlimit N — set the limit (0 — unlimited)\n/invite — send the link to the current chat\n/inviteall — send the link to known users in private messages\n/newinvite — create a new link and invalidate previous links",
		"setlimit_usage":               "❌ Use: /setlimit N\nFor example: /setlimit 25. A value of 0 removes the limit.",
		"setlimit_invalid":             "❌ The limit must be an integer greater than or equal to 0. Example: /setlimit 25",
		"error_save_limit":             "❌ Failed to save limit: %v",
		"limit_removed":                "✅ The participant limit has been removed.",
		"limit_set":                    "✅ Participant limit set to %d.\n\nCurrent participants are kept; lowering the limit does not remove anyone automatically.",
		"error_new_invite":             "❌ Failed to create a new link: %v",
		"new_invite_created":           "✅ A new link has been created. Previous links are no longer valid.\n\n%s",
		"error_get_users":              "❌ Failed to get users: %v",
		"inviteall_none":               "ℹ️ There are no new users for a private broadcast. You can send the link to the current chat with /invite.",
		"inviteall_result":             "📨 Invitation broadcast finished.\n\nSent: %d\nAlready participating: %d\nErrors: %d\n\nThe bot cannot start a private chat with a user who has never started it. For those users, send the link to a group chat with /invite.",
		"error_add_participant":        "❌ Failed to add participant: %v",
		"help_admin": `🎅 *Secret Santa Bot*

*Commands for everyone:*

/add - Join the game
/adduser @username - Add a participant by username (use a mention in groups; forward a user message in a private chat)
/remove - Leave the game
/list - Show participants
/restrict @username - Add a restriction (you will not get this person)
/unrestrict @username - Remove a restriction (your own; administrators can remove any)
/restrictions - Show restrictions
/status - Show game status
/members - Show group member statistics (groups only)
/wish text - Set or change your gift wish
/mywish - Show your current wish
/deletewish - Delete your wish
/addtrigger word - Add a trigger word (the bot sends a special message when it sees the word)
/addtriggermessage word|message - Add a message to a trigger word (messages are selected randomly)
/comment @username text - Add a gift hint for a participant

*Administrator commands:*

/cabinet or /lk - Organizer dashboard: participants, limit, and current invitation link
/setlimit N - Set the participant limit (0 - unlimited)
/invite - Send an invitation link to the current chat
/inviteall - Send the link to known users in private messages
/newinvite - Create a new link and invalidate previous links
/generate - Generate assignments
/startgame or /send - Start the game (send each participant their recipient)
/reset - Reset the game

*Example:*
1. Participants join with /add
2. Restrictions are set with /restrict @username
3. Participants add wishes with /wish
4. An administrator generates assignments with /generate
5. An administrator starts the game with /startgame`,
		"help_user": `🎅 *Secret Santa Bot*

*Commands:*

/add - Join the game
/adduser @username - Add a participant by username (use a mention in groups; forward a user message in a private chat)
/remove - Leave the game
/list - Show participants
/restrict @username - Add a restriction (you will not get this person)
/unrestrict @username - Remove a restriction (your own; administrators can remove any)
/restrictions - Show restrictions
/status - Show game status
/members - Show group member statistics (groups only)
/wish text - Set or change your gift wish
/mywish - Show your current wish
/deletewish - Delete your wish
/addtrigger word - Add a trigger word (the bot sends a special message when it sees the word)
/addtriggermessage word|message - Add a message to a trigger word (messages are selected randomly)
/comment @username text - Add a gift hint for a participant

*Example:*
1. Participants join with /add
2. Restrictions are set with /restrict @username
3. Participants add wishes with /wish
4. An administrator generates assignments
5. An administrator starts the game`,
	},
}
