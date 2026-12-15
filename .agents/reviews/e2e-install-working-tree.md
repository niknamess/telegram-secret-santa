# Проверка distroless-установки Telegram-бота

- **Дата:** 2026-12-15
- **Scope:** `Dockerfile`, `docker-compose.yml`, инструкция Proxmox в `README.md`
- **Целевой runtime:** `gcr.io/distroless/static-debian12:nonroot`
- **Платформа сборки приложения:** `linux/amd64`, `CGO_ENABLED=0`

## Изменения

- Alpine runtime бота заменён на distroless static Debian 12.
- Бинарник собирается с `-trimpath` и `-ldflags="-s -w"`; поддержаны `TARGETOS`/`TARGETARCH`.
- Процесс запускается от `nonroot:nonroot` через `ENTRYPOINT`.
- В Compose добавлены `read_only`, `cap_drop: ALL` и `no-new-privileges`.
- Redis опубликован только на `127.0.0.1:6378`; внутри Compose бот использует `redis:6379`.
- README описывает запуск в VM Proxmox, обновление без потери named volume и отсутствие shell в distroless.

## Проверки

| Проверка | Результат |
|---|---|
| `go test ./... -count=1` | ✅ PASS |
| `go vet ./...` | ✅ PASS |
| `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath ./...` | ✅ PASS |
| YAML parse `docker-compose.yml` | ✅ PASS |
| Проверка `read_only`, `cap_drop`, loopback Redis | ✅ PASS |
| `git diff --check`, `git diff --cached --check` | ✅ PASS; только предупреждения LF→CRLF |
| `docker compose config` | ⚠️ НЕ ВЫПОЛНЕНО: Docker CLI отсутствует |
| `docker build` и запуск distroless | ⚠️ НЕ ВЫПОЛНЕНО: Docker CLI отсутствует |
| Redis restart/AOF persistence | Не изменялись; живой стенд не запускался |

## Ограничения

Distroless включает CA certificates, timezone data и пользователя `nonroot`, но не shell. Живые проверки HTTPS к Telegram, pull базового образа, runtime user и read-only filesystem нужно выполнить на VM Proxmox с Docker:

```bash
docker compose up -d --build
docker compose ps
docker compose logs -f bot
```

Обновление бота: `docker compose up -d --build bot`. Не использовать `down -v`, если `redis-data` нужно сохранить.

Формат Redis и игровые данные не менялись; риск миграции/отката данных не добавлен. Новых процессов или контейнеров не создано, пользовательские ресурсы не останавливались. Файл `telegram-secret-santa-deploy.tar.gz` агент не создавал и не изменял.
