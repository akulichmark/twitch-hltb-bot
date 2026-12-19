# AGENTS.md

Instructions for coding agents working in this repository.  
Инструкции для агентов, которые работают с этим репозиторием.

---

## English

### What this project is

Twitch chat bot written in Go. Viewers type `!hltb` or `!hltb <game>` and the bot replies with Main Story hours.

Lookup order:

1. `internal/manual/manual_times.json`
2. short aliases from `internal/aliases/aliases.json` such as `re4` and `bg3`
3. SQLite cache
4. fuzzy match against `games` + Twitch top titles
5. HowLongToBeat
6. IGDB, only if `TWITCH_CLIENT_SECRET` is set

HLTB is the preferred source. IGDB is a fallback.

### Layout

Keep the current Go layout:

- `cmd/bot/` — entry point only
- `internal/` — all application packages
- do not move packages back to the repository root
- do not export internal packages

### Chat safety

Chat replies must contain only HLTB-related information.

Allowed replies:

- `hesRight <title> ⏳ Main Story <hours> ч.`
- `🎮 Игры нет в базах`
- `🎮 <title> - нет данных`

Never send to Twitch chat:

- tokens, secrets, OAuth, Client ID, refresh errors
- messages that a token expired
- stack traces, HTTP status codes, API error bodies
- HowLongToBeat or IGDB links

`internal/bot.ChatSafeReply` is the last filter before IRC. Keep it strict. If a reply is not on the allowlist, drop it and log locally.

### Secrets

- never commit `.env`
- never print tokens or secrets in chat, README examples, or commit messages
- `TWITCH_CLIENT_ID`, `TWITCH_CHANNEL`, and `TWITCH_OAUTH_TOKEN` are required
- `TWITCH_CLIENT_SECRET` and `TWITCH_REFRESH_TOKEN` are optional
- Client ID must match the application that issued the token

### Cache and Docker

- Docker container is the standard way to run the bot
- local Linux build with `go build -o twitch-hltb-bot ./cmd/bot` is allowed
- do not add Windows `.exe` builds
- cache is SQLite in one process, not a second database container
- start with `docker compose up -d --build`
- persist cache in `./data/cache.db`
- use `modernc.org/sqlite` so the image build does not need CGO
- keep `SetMaxOpenConns(1)`
- cache keys are case-insensitive and ignore extra spaces
- garbage queries such as `12345` or `???` must not be stored

### Behavior to preserve

- anyone in chat can use `!hltb` with no per-user or global command cooldown
- `!hltb` without arguments uses the current Twitch category
- ignored categories such as `Just Chatting` return `🎮 Игры нет в базах`
- year in the query must stay distinct: `Resident Evil 2` and `Resident Evil 2 (1998)` are different lookups
- replies go as Twitch IRC replies to the command message

### How to verify

```bash
go test ./...
go run ./cmd/bot -check "Elden Ring"
docker compose up -d --build
docker compose logs -f
docker compose run --rm --no-deps bot ./twitch-hltb-bot -check "Elden Ring"
```

After behavior changes, rebuild the container.

### Do not

- commit `.env`, `data/`, or `cache.db`
- add Windows `.exe` build instructions
- add a second container just for SQLite
- put operational or security text into chat replies
- make `TWITCH_CLIENT_SECRET` required again
- restore the old JSON cache as the primary store

---

## Русский

### Что это за проект

Чат-бот для Twitch на Go. Зритель пишет `!hltb` или `!hltb <игра>`, бот отвечает временем Main Story.

Порядок поиска:

1. `internal/manual/manual_times.json`
2. короткие алиасы из `internal/aliases/aliases.json` вроде `re4` и `bg3`
3. SQLite-кэш
4. нечёткий поиск по `games` и топу Twitch
5. HowLongToBeat
6. IGDB, только если задан `TWITCH_CLIENT_SECRET`

Основной источник — HLTB. IGDB используется как запасной вариант.

### Структура

Сохраняй текущую раскладку Go:

- `cmd/bot/` — только точка входа
- `internal/` — все пакеты приложения
- не возвращай пакеты в корень репозитория
- не экспортируй internal-пакеты наружу

### Безопасность чата

В чат должна уходить только информация, связанная с HLTB.

Разрешённые ответы:

- `hesRight <название> ⏳ Main Story <часы> ч.`
- `🎮 Игры нет в базах`
- `🎮 <название> - нет данных`

Нельзя писать в Twitch-чат:

- токены, секреты, OAuth, Client ID, ошибки обновления токена
- сообщения о том, что токен протух
- стектрейсы, HTTP-коды, тела ошибок API
- ссылки на HowLongToBeat или IGDB

Последний фильтр перед IRC — `internal/bot.ChatSafeReply`. Держи его строгим. Если ответ не из белого списка, не отправляй его и пиши только в лог.

### Секреты

- никогда не коммить `.env`
- не печатай токены и секреты в чат, примеры README или сообщения коммитов
- обязательны `TWITCH_CLIENT_ID`, `TWITCH_CHANNEL` и `TWITCH_OAUTH_TOKEN`
- `TWITCH_CLIENT_SECRET` и `TWITCH_REFRESH_TOKEN` необязательны
- Client ID должен быть от того же приложения, которое выдало токен

### Кэш и Docker

- стандартный запуск бота — Docker-контейнер
- локальная Linux-сборка `go build -o twitch-hltb-bot ./cmd/bot` допустима
- не добавляй Windows-сборку `.exe`
- кэш — SQLite внутри одного процесса, отдельный контейнер с БД не нужен
- запуск: `docker compose up -d --build`
- кэш хранится в `./data/cache.db`
- используй `modernc.org/sqlite`, чтобы сборка образа не требовала CGO
- оставляй `SetMaxOpenConns(1)`
- ключи кэша не зависят от регистра и лишних пробелов
- мусорные запросы вроде `12345` или `???` в базу не пишутся

### Поведение, которое нужно сохранять

- любой зритель может вызвать `!hltb` без кулдауна на пользователя или на весь чат
- `!hltb` без аргументов берёт текущую категорию Twitch
- игнорируемые категории вроде `Just Chatting` отвечают `🎮 Игры нет в базах`
- год в запросе должен различаться: `Resident Evil 2` и `Resident Evil 2 (1998)` — разные поиски
- ответ уходит Twitch IRC reply на сообщение с командой

### Как проверять

```bash
go test ./...
go run ./cmd/bot -check "Elden Ring"
docker compose up -d --build
docker compose logs -f
docker compose run --rm --no-deps bot ./twitch-hltb-bot -check "Elden Ring"
```

После изменений поведения пересобери контейнер.

### Нельзя

- коммитить `.env`, `data/` или `cache.db`
- добавлять инструкции по Windows-сборке `.exe`
- поднимать второй контейнер только ради SQLite
- писать в чат служебный или security-текст
- снова делать `TWITCH_CLIENT_SECRET` обязательным
- возвращать старый JSON-кэш как основное хранилище
