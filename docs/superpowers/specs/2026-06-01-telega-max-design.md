# Telega Max Design

## Overview

Шлюз между Telegram и MAX для двусторонней пересылки сообщений.

**Поток данных:**
- **Telegram → MAX**: сообщения из нескольких Telegram-чатов → один MAX-чат с пометкой источника
- **MAX → Telegram**: сообщения из MAX в Telegram с указанием целевого чата через `/chatname текст`

## Architecture

Монолитное Go-приложение с двумя горутинами:
- **Goroutine 1**: MTProto клиент (userbot) слушает входящие сообщения из Telegram-чатов
- **Goroutine 2**: MAX Long Polling получает сообщения из MAX

Bridge-компонент маршрутизирует сообщения между ними.

```
┌─────────────────────────────────────────────┐
│              telega_max (Go)                │
│                                             │
│  ┌───────────────┐    ┌─────────────────┐  │
│  │ Telegram      │    │ MAX             │  │
│  │ MTProto       │    │ Long Polling    │  │
│  │ Client        │    │ Client          │  │
│  │ (userbot)     │    │ (REST API)      │  │
│  └───────┬───────┘    └───────┬─────────┘  │
│          │                    │             │
│          ▼                    ▼             │
│  ┌──────────────────────────────────────┐  │
│  │           Bridge (router)            │  │
│  │  - TG→MAX: format + send to 1 chat  │  │
│  │  - MAX→TG: parse /chatname + send   │  │
│  └──────────────────────────────────────┘  │
│                                             │
│  ┌──────────────────────────────────────┐  │
│  │         Config (YAML)                │  │
│  └──────────────────────────────────────┘  │
└─────────────────────────────────────────────┘
```

## Project Structure

```
telega_max/
├── cmd/
│   └── telega_max/
│       └── main.go          # точка входа, инициализация
├── internal/
│   ├── config/
│   │   └── config.go        # загрузка и валидация конфига
│   ├── telegram/
│   │   └── client.go        # MTProto userbot, слушает чаты
│   ├── max/
│   │   └── client.go        # REST клиент + Long Polling
│   └── bridge/
│       └── bridge.go        # маршрутизация TG↔MAX
├── config.yaml              # конфигурация
├── go.mod
└── go.sum
```

## Config (config.yaml)

```yaml
telegram:
  api_id: 123456
  api_hash: "your_api_hash"
  session_file: "session.dat"

max:
  token: "your_max_bot_token"

bridge:
  max_target_chat_id: 123456789   # один чат в MAX куда всё летит
  chats:
    - name: "dev_team"
      telegram_chat_id: -1001234567890
    - name: "news_channel"
      telegram_chat_id: -1009876543210
```

## Data Flow

### Telegram → MAX
1. MTProto клиент получает сообщение из отслеживаемого чата
2. Bridge форматирует: `[dev_team] Иван: Привет всем!`
3. Отправляется POST `/messages` в один MAX-чат

### MAX → Telegram
1. Long Polling получает сообщение из MAX
2. Bridge парсит `/dev_team текст сообщения`
3. Ищет `dev_team` в конфиге, находит `telegram_chat_id`
4. Отправляет текст через MTProto в нужный Telegram-чат

## Libraries

- **Telegram MTProto**: `github.com/gotd/td`
- **MAX API**: стандартный `net/http` + `encoding/json`
- **Конфиг**: `gopkg.in/yaml.v3`
- **Логирование**: `log/slog`

## Error Handling

- При падении одной из горутин — graceful shutdown через `errgroup` + `context`
- Ретраи при `429` (rate limit) от MAX API
- Логирование всех ошибок через `slog`


Запуск:
go run ./cmd/telega_max -config config.yaml
Что нужно сделать:
1. Получить api_id и api_hash на https://my.telegram.org
2. Создать бота в MAX и получить токен
3. Заполнить config.yaml реальными значениями
4. При первом запуске Telegram попросит авторизацию (номер телефона + код)
