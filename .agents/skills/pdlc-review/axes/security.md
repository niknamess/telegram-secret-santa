# Ось: безопасность и приватность

Только конкретно опасное или эксплуатируемое: назови актёра, вход и путь к вреду.

## Проверять

- Проверки администратора и владельца: обход через username/case/empty username, чужие `/unrestrict`, `/reset`, `/generate`, `/startgame`.
- IDOR: подмена user ID/username и получение чужого назначения, wish или comments.
- Приватность Secret Santa: пары в группе, логах, ошибках и чужих личных сообщениях.
- Секреты: токен в URL/логах/report/image, `.env` в git/Docker context, Redis password.
- Markdown/injection: пользовательские full name, wish, comment, trigger word/message, username с parse mode.
- Доверенные границы: Telegram entities/forward data, Redis JSON и числовые поля без проверки.
- Небезопасная randomness там, где она влияет на секретность; предсказуемость не путай с обычной функциональной случайностью.
- Dependencies/Docker: новый источник, unpinned image/dependency, секреты на build stage.
- DoS только при конкретном векторе: неограниченный текст/список/updates, дорогой Redis `KEYS`, длинная синхронная рассылка.

## Не отмечать

- Абстрактное «добавь валидацию» без последствия.
- Теоретический XSS/SQL/SSRF в проекте без соответствующего пути.
- Hardening неизменённого кода.
