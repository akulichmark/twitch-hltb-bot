# Twitch HLTB Bot

Чат-бот для Twitch. По команде `!hltb` отвечает временем прохождения Main Story.

- `!hltb` — текущая категория стрима
- `!hltb Elden Ring` — поиск по названию
- `!hltb re4` или `!hltb бг3` — поиск по короткому алиасу из `internal/aliases/aliases.json`
- `!hltb Resident Evil 2 (1998)` — поиск с годом

В чат уходит только информация о прохождении. Ошибки токена и прочие служебные сообщения пишутся в лог.

## Структура

```text
cmd/bot/              точка входа
internal/bot/         Twitch IRC и ответы в чат
internal/lookup/      поиск времени и сборка ответа
internal/hltb/        HowLongToBeat
internal/igdb/        запасной поиск IGDB
internal/twitch/      Twitch Helix API
internal/cache/       SQLite-кэш
internal/query/       разбор названия игры
internal/config/      настройки из .env
internal/manual/      ручные значения из manual_times.json
internal/aliases/     короткие названия из aliases.json
```

Код приложения лежит в `internal/`, чтобы пакеты нельзя было импортировать извне. Так рекомендует [официальная схема Go-модулей](https://go.dev/doc/modules/layout) для сервисов.

## Настройка

Скопируй `.env.example` в `.env` и заполни значения.

Обязательно:

- `TWITCH_CHANNEL`
- `TWITCH_CLIENT_ID`
- `TWITCH_OAUTH_TOKEN`

`TWITCH_CLIENT_ID` должен быть от того же приложения, которое выдало токен. Если токен берётся на twitchtokengenerator.com, подставь Client ID оттуда.

Необязательно:

- `TWITCH_BOT_NICK` — ник бота, по умолчанию совпадает с каналом
- `TWITCH_CLIENT_SECRET` — нужен только для IGDB и автообновления токена
- `TWITCH_REFRESH_TOKEN` — нужен только вместе с секретом
- `CACHE_TTL_DAYS` — срок жизни найденных игр, по умолчанию 30
- `CACHE_FILE` — путь к SQLite, по умолчанию `cache.db`

`.env` и каталог `data/` в git не попадают.

## Запуск

Стандартный способ — Docker-контейнер. Бот и SQLite работают вместе, отдельная база не нужна.

```bash
docker compose up -d --build
docker compose logs -f
```

Кэш сохраняется в `./data/cache.db`.

Проверка без чата:

```bash
docker compose run --rm --no-deps bot ./twitch-hltb-bot -check "Elden Ring"
docker compose run --rm --no-deps bot ./twitch-hltb-bot -check
```

Остановка:

```bash
docker compose down
```

## Локальный запуск

Нужен Go 1.26+.

```bash
go run ./cmd/bot
go run ./cmd/bot -check "Elden Ring"
go test ./...
```

Сборка Linux-бинарника:

```bash
go build -o twitch-hltb-bot ./cmd/bot
```

## Ручные значения

Если для редкой игры нужно задать часы вручную, добавь запись в `internal/manual/manual_times.json`:

```json
{
  "Some Rare Game": 12.5
}
```

## Алиасы

Короткие названия и сленг лежат в `internal/aliases/aliases.json`. Ключи хранятся без пробелов и знаков, поэтому `gta5` и `gta 5` попадают в одну игру.

```json
{
  "bg3": "Baldur's Gate 3",
  "бг3": "Baldur's Gate 3"
}
```

---

# Twitch HLTB Bot

A Twitch chat bot. The `!hltb` command replies with Main Story completion time.

- `!hltb` — current stream category
- `!hltb Elden Ring` — search by title
- `!hltb re4` or `!hltb бг3` — search by a short alias from `internal/aliases/aliases.json`
- `!hltb Resident Evil 2 (1998)` — search with a year

Chat only receives playtime information. Token errors and other internal messages stay in the logs.

## Layout

```text
cmd/bot/              entry point
internal/bot/         Twitch IRC and chat replies
internal/lookup/      playtime lookup and reply formatting
internal/hltb/        HowLongToBeat
internal/igdb/        IGDB fallback
internal/twitch/      Twitch Helix API
internal/cache/       SQLite cache
internal/query/       game title parsing
internal/config/      settings from .env
internal/manual/      manual values from manual_times.json
internal/aliases/     short titles from aliases.json
```

Application code lives in `internal/` so the packages cannot be imported from outside the module. This follows the [official Go module layout](https://go.dev/doc/modules/layout) for services.

## Setup

Copy `.env.example` to `.env` and fill in the values.

Required:

- `TWITCH_CHANNEL`
- `TWITCH_CLIENT_ID`
- `TWITCH_OAUTH_TOKEN`

`TWITCH_CLIENT_ID` must belong to the same application that issued the token. If the token comes from twitchtokengenerator.com, use the Client ID from that site.

Optional:

- `TWITCH_BOT_NICK` — bot nickname, defaults to the channel name
- `TWITCH_CLIENT_SECRET` — only needed for IGDB and automatic token refresh
- `TWITCH_REFRESH_TOKEN` — only needed together with the secret
- `CACHE_TTL_DAYS` — how long found games stay cached, default 30
- `CACHE_FILE` — SQLite path, default `cache.db`

`.env` and the `data/` directory are not committed to git.

## Run

The standard setup is a Docker container. The bot and SQLite run together, with no separate database.

```bash
docker compose up -d --build
docker compose logs -f
```

The cache is stored in `./data/cache.db`.

Check without joining chat:

```bash
docker compose run --rm --no-deps bot ./twitch-hltb-bot -check "Elden Ring"
docker compose run --rm --no-deps bot ./twitch-hltb-bot -check
```

Stop:

```bash
docker compose down
```

## Local run

Go 1.26+ is required.

```bash
go run ./cmd/bot
go run ./cmd/bot -check "Elden Ring"
go test ./...
```

Build a Linux binary:

```bash
go build -o twitch-hltb-bot ./cmd/bot
```

## Manual times

If a rare game needs a manual hour value, add it to `internal/manual/manual_times.json`:

```json
{
  "Some Rare Game": 12.5
}
```

## Aliases

Short titles and chat slang live in `internal/aliases/aliases.json`. Keys are stored without spaces or punctuation, so `gta5` and `gta 5` resolve to the same game.

```json
{
  "bg3": "Baldur's Gate 3",
  "бг3": "Baldur's Gate 3"
}
```
