# telega_max

Мост для двусторонней пересылки сообщений между Telegram и мессенджером MAX.

Сообщения из отслеживаемых чатов Telegram пересылаются в указанный чат MAX. Сообщения из MAX в формате `/имя_чата текст` пересылаются в соответствующий чат Telegram.

## Требования

- Go 1.26+
- Telegram API credentials (получить на [my.telegram.org](https://my.telegram.org))
- MAX Bot API токен

## Конфигурация

Создайте `config.yaml`:

```yaml
telegram:
  api_id: 123456
  api_hash: "your_api_hash_here"
  session_file: "session.dat"

max:
  token: "your_max_bot_token_here"

bridge:
  max_target_chat_id: 123456789
  chats:
    - name: "dev_team"
      telegram_chat_id: -1001234567890
    - name: "news_channel"
      telegram_chat_id: -1009876543210
```

## Сборка

```bash
# Обычная сборка
go build -o telega_max ./cmd/telega_max

# Сборка через Makefile
make build


```

## Запуск

```bash
# С конфигом по умолчанию (config.yaml)
./telega_max

# С указанием пути к конфигу
./telega_max -config=/path/to/config.yaml

# Через Makefile
make run
```

При первом запуске потребуется авторизация в Telegram (номер телефона и код).

## Кросс-компиляция

```bash
# Linux amd64
GOOS=linux GOARCH=amd64 go build -o telega_max ./cmd/telega_max

# Linux arm64
GOOS=linux GOARCH=arm64 go build -o telega_max ./cmd/telega_max

# macOS amd64
GOOS=darwin GOARCH=amd64 go build -o telega_max ./cmd/telega_max

# macOS arm64 (Apple Silicon)
GOOS=darwin GOARCH=arm64 go build -o telega_max ./cmd/telega_max

# Windows
GOOS=windows GOARCH=amd64 go build -o telega_max.exe ./cmd/telega_max
```

## Тестирование

```bash
# Запуск всех тестов
go test ./...

# С подробным выводом
go test -v ./...

# С покрытием
go test -cover ./...

# С покрытием и отчётом в HTML
go test -coverprofile=coverage.out ./... && go tool cover -html=coverage.out

# Через Makefile
make test
make test-cover
```

## Линтер

Используется [golangci-lint](https://golangci-lint.run/) — агрегатор линтеров.

```bash
# Установка golangci-lint
go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest

# Запуск линтера
golangci-lint run ./...

# Через Makefile
make lint
```

## Форматирование и проверки

```bash
# Форматирование кода
gofmt -w .

# Проверка форматирования (без изменений)
gofmt -l .

# Проверка go vet (статический анализ)
go vet ./...

# Проверка зависимостей
go mod verify

# Удаление неиспользуемых зависимостей
go mod tidy

# Через Makefile
make fmt
make vet
make tidy
```

## Все команды Makefile

```bash
make build        # Сборка бинарника
make run          # Запуск
make test         # Тесты
make test-cover   # Тесты с покрытием
make lint         # Линтер
make fmt          # Форматирование
make vet          # go vet
make tidy         # go mod tidy
make clean        # Удаление бинарника и артефактов
make check        # fmt + vet + lint + test (полная проверка)
```

## Структура проекта

```
.
├── cmd/telega_max/       # Точка входа
│   └── main.go
├── internal/             # Внутренние пакеты (не для внешнего использования)
│   ├── bridge/           # Логика пересылки сообщений
│   │   └── bridge.go
│   ├── config/           # Загрузка и валидация конфигурации
│   │   └── config.go
│   ├── max/              # Клиент MAX Bot API
│   │   └── client.go
│   └── telegram/         # Клиент Telegram (gotd/td)
│       └── client.go
├── config.yaml           # Пример конфигурации
├── go.mod                # Зависимости
├── go.sum                # Контрольные суммы зависимостей
├── Makefile              # Команды сборки, тестов, линтера
├── .golangci.yml         # Конфигурация линтера
└── README.md
```

---

## Техническая справка

### `make check` — полная проверка перед коммитом

Запускает 4 этапа последовательно. Если один падает — остальные не выполняются:

| # | Команда | Что делает |
|---|---------|------------|
| 1 | `gofmt -w .` | Форматирует код по стандарту Go (отступы, пробелы, скобки). Перезаписывает файлы. |
| 2 | `go vet ./...` | Статический анализ от Go: неверные форматы `printf`, shadowing переменных, подозрительные присваивания. |
| 3 | `golangci-lint run ./...` | Запускает ~50+ линтеров за один проход (см. ниже). |
| 4 | `go test -v ./...` | Запускает все тесты во всех пакетах с подробным выводом. |

### `golangci-lint` — что это и зачем

[golangci-lint](https://golangci-lint.run/) — агрегатор линтеров для Go. Вместо того чтобы ставить и запускать каждый линтер отдельно, он запускает их все за один вызов и показывает все проблемы в одном списке.

**Установка:**

```bash
go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
```

**Запуск:**

```bash
golangci-lint run ./...
```

- `run` — команда «запустить проверку»
- `./...` — проверить все пакеты рекурсивно от текущей директории

**Линтеры, включённые в проекте** (настройка в `.golangci.yml`):

| Линтер | Что ищет |
|--------|----------|
| `errcheck` | Необработанные ошибки — когда `err` возвращена, но проигнорирована |
| `govet` | Подозрительный код: неверные форматы `printf`, shadowing переменных |
| `staticcheck` | Мёртвый код, неэффективные паттерны, устаревшие API |
| `gosimple` | Код, который можно упростить |
| `ineffassign` | Переменные, которым присвоено значение, но оно не используется |
| `unused` | Неиспользуемые функции, типы, переменные, константы |
| `gofmt` | Код не отформатирован по стандарту Go |
| `goimports` | Импорт-блоки не отсортированы правильно |
| `misspell` | Опечатки в английских словах (в комментариях и строках) |
| `revive` | Плохие практики: пустые блоки, лишние `else`, проблемы с именованием |

**Конфигурация** (`.golangci.yml`):

- `timeout: 5m` — максимальное время работы 5 минут
- `govet.shadow: true` — дополнительно проверяет shadowing (когда внутренняя переменная перекрывает внешнюю)
- `misspell.locale: US` — проверяет орфографию по американскому английскому
- `revive.exported: disabled` — не ругается на отсутствие комментариев к экспортируемым функциям

### `go vet` — встроенный статический анализ

Входит в стандартную поставку Go, не требует установки. Находит ошибки, которые компилятор пропускает:

- `fmt.Printf("%d", "строка")` — неверный тип аргумента
- `x := x` — переменная ссылается сама на себя
- Недостижимый код после `return`
- Подозрительные операции с `copy` и `append`

### `gofmt` — форматирование кода

Стандартный форматтер Go. Приводит весь код к единому стилю:

- Отступы табуляцией (не пробелами)
- Выравнивание полей в структурах
- Порядок импортов (стандартные → сторонние → внутренние)
- Убирает лишние пустые строки

`gofmt -w .` — перезаписывает файлы. `gofmt -l .` — только показывает файлы, которые нужно отформатировать (не меняет).
