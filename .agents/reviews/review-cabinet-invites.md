# Review: личный кабинет, лимиты и пригласительные ссылки

- **Дата:** 2026-12-14
- **Метод:** проектные `feature-dev`, `feature-design`, `e2e-process`, `e2e-api`, `acceptance`
- **Итог:** реализован полный вертикальный срез Telegram update → бизнес-правило → Redis → ответ → тесты → README. Автономные проверки проходят; live Telegram и Docker не проверялись.

## Реализованный контракт

| Команда | Роль | Поведение |
|---|---|---|
| `/cabinet`, `/lk` | Администратор | Показывает число участников, лимит, актуальную ссылку и команды управления |
| `/setlimit N` | Администратор | Сохраняет лимит; `0` — без ограничений; уменьшение не удаляет текущих участников |
| `/invite` | Администратор | Отправляет актуальную ссылку в текущий личный/групповой чат |
| `/inviteall` | Администратор | Отправляет ссылку в личные чаты known users, исключая уже участвующих и автора команды; сообщает успехи/ошибки |
| `/newinvite` | Администратор | Атомарно заменяет текущий токен; старые ссылки перестают работать |
| `/start <токен>` | Любой Telegram user | Проверяет токен и добавляет пользователя при наличии места |
| `/start` | Любой Telegram user | Сохраняет прежнее поведение — показывает справку |

Приглашение имеет вид `https://t.me/<bot_username>?start=<32 hex chars>`. Токен создаётся через `crypto/rand`, хранится в Redis и не имеет самостоятельного срока истечения: актуален до `/newinvite` или `/reset`.

## Правила и инварианты

- Идентичность участника — Telegram `int64` user ID; username используется только для отображения/поиска.
- Повторный `/start` с тем же токеном идемпотентен и не создаёт дубликат.
- Пустой, неверный или заменённый токен не создаёт участника.
- Лимит применяется к приглашениям, `/add`, `/adduser` и forwarded-add.
- Проверка токена, существующего участника, лимита и запись выполняются одной Redis Lua-операцией.
- Redis Set `game:participants` используется для точного счётчика; обычные participant JSON остаются источником состава.
- При старте `NewStorage` индекс перестраивается из существующих participant keys для совместимости со старыми данными.
- Добавление по ссылке инвалидирует старое распределение и delivery markers через существующий жизненный цикл.
- `/reset` удаляет `game:participants`, `game:participant_limit`, `game:invite_token` и прежние ключи только этого бота.
- Новых env-переменных нет.

## Изменённые файлы

- `internal/domain/domain.go`: `EnrollStatus` и методы enrollment/лимита/токена в `StorageInterface`.
- `internal/service/enrollment.go`: Redis-ключи, Lua enrollment, индекс, миграция, лимит и токен.
- `internal/service/cabinet.go`: кабинет, deep link, права, ротация и рассылки.
- `internal/service/participant_errors.go`: понятная ошибка лимита во всех способах ручного добавления.
- `internal/service/storage.go`: транзакционное обновление индекса, миграция при старте, очистка новых ключей.
- `internal/service/bot.go`: маршрутизация `/start <токен>` и команд кабинета, справка администратора.
- `internal/service/cabinet_test.go`: контрактные и concurrency tests.
- `internal/service/bot_test.go`: username тестового бота для deep links.
- `README.md`: команды, сценарии, Redis-модель и ограничения Telegram.

## Проверенные сценарии

| Сценарий | Способ | Результат |
|---|---|---|
| Кабинет показывает лимит/счётчик и стабильную ссылку | fake Telegram + miniredis | ✅ PASS |
| Вход по ссылке, повторный вход, лимит | `/start <токен>` через update contract | ✅ PASS |
| Неверный и пустой токен | handler/service negative tests | ✅ PASS |
| `/newinvite`: старая ссылка отклонена, новая принята | fake Telegram + miniredis | ✅ PASS |
| Все команды кабинета недоступны non-admin | role tests | ✅ PASS |
| Неверные аргументы `/setlimit` | contract tests | ✅ PASS |
| Лимит для `/add`, режим unlimited | contract tests | ✅ PASS |
| Уменьшение лимита не удаляет текущих участников | storage + handler | ✅ PASS |
| `/invite` отправляет ссылку именно в групповой чат | fake Telegram chat ID assertion | ✅ PASS |
| `/inviteall`: skip participants, Telegram `403`, фактические счётчики | fake Telegram + miniredis | ✅ PASS |
| 24 одновременных регистрации при лимите 5 | concurrent Lua enrollment | ✅ PASS: joined=5, rejected=19 |
| Повторный enrollment того же user ID | storage test | ✅ PASS |
| Миграция старого participant JSON в индекс | miniredis | ✅ PASS |
| Вход по ссылке инвалидирует игру | existing game + invite join | ✅ PASS |
| `/reset` очищает лимит и invite token | miniredis | ✅ PASS |
| Отсутствие bot username | negative test | ✅ PASS: понятная ошибка |
| Все прежние тесты игры | полный `go test ./...` | ✅ PASS |

## Фактические команды

| Команда | Результат |
|---|---|
| `go test ./... -count=1` | ✅ PASS: `config`, `internal/service`; остальные пакеты компилируются без test files |
| `go vet ./...` | ✅ PASS |
| `go build ./...` | ✅ PASS |
| `git diff --check` | ✅ PASS; только стандартные предупреждения Git LF→CRLF |
| `go test -race ./... -count=1` | ⚠️ НЕ ВЫПОЛНЕНО: `-race requires cgo`; среда без CGO/C-компилятора |
| `docker compose config` | ⚠️ НЕ ВЫПОЛНЕНО: `docker: command not found` |

Реальные Telegram-токен, чаты и пользовательский Redis не использовались. Все HTTP-вызовы выполнялись против локального fake API, Redis — `miniredis`.

## Оставшаяся живая приёмка

1. Получить реальную deep link из `/cabinet`, открыть её в Telegram и подтвердить payload `/start <токен>` на двух тестовых аккаунтах.
2. Проверить `/invite` в личном чате, группе и супергруппе.
3. Проверить `/inviteall`: пользователь, запускавший бота, получает личное приглашение; пользователь без личного диалога попадает в счётчик ошибок.
4. На тестовых аккаунтах проверить лимит, повторный переход, `/newinvite` и старую ссылку.
5. Перезапустить бот на том же изолированном Redis и проверить сохранность лимита, ссылки и состава; проверить миграцию индекса старой БД.
6. В среде с CGO выполнить `go test -race ./...`; в среде с Docker — compose acceptance.

Открытых подтверждённых дефектов в реализованном автономном объёме не осталось. Live Telegram/Docker acceptance не выдаётся за выполненный.
