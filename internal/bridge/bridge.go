// Package bridge — «мост» между Telegram и MAX.
// Этот пакет отвечает за пересылку сообщений:
// - Из Telegram → в MAX (форматирует и отправляет)
// - Из MAX → в Telegram (парсит команды и отправляет в нужный чат)
// Мост не знает деталей работы API — он использует клиенты из пакетов max и telegram.
package bridge

import (
	// "context" — для управления временем жизни запросов.
	"context"

	// "fmt" — для форматирования строк (создания текста сообщения).
	"fmt"

	// "log/slog" — для логирования событий пересылки.
	"log/slog"

	// "strings" — пакет для работы со строками: поиск префиксов, разбиение и т.д.
	"strings"

	// Внутренние пакеты проекта.
	"github.com/ikuzovov/telega_max/internal/config"
	"github.com/ikuzovov/telega_max/internal/max"
	"github.com/ikuzovov/telega_max/internal/telegram"
)

// Bridge — объект-мост, который пересылает сообщения между мессенджерами.
// Хранит ссылки на конфигурацию и оба клиента.
type Bridge struct {
	cfg       *config.Config   // Конфигурация (настройки чатов, токены и т.д.)
	maxClient *max.Client      // Клиент для отправки/получения сообщений в MAX
	tgClient  *telegram.Client // Клиент для отправки/получения сообщений в Telegram
}

// New — конструктор моста.
// Создаёт объект Bridge и заполняет его поля.
// tgClient может быть nil при создании — добавим позже через SetTelegramClient.
func New(cfg *config.Config, maxClient *max.Client, tgClient *telegram.Client) *Bridge {
	return &Bridge{
		cfg:       cfg,
		maxClient: maxClient,
		tgClient:  tgClient,
	}
}

// SetTelegramClient — устанавливает Telegram-клиент после его создания.
// Этот метод нужен из-за циклической зависимости при инициализации:
// 1. Мосту нужен Telegram-клиент для отправки сообщений.
// 2. Telegram-клиенту нужен мост (его callback) для получения сообщений.
// Поэтому сначала создаём мост с nil, потом создаём клиент, потом «вставляем» его в мост.
func (b *Bridge) SetTelegramClient(tgClient *telegram.Client) {
	b.tgClient = tgClient
}

// HandleTelegramMessage — обрабатывает входящее сообщение из Telegram.
// Форматирует его и пересылает в целевой чат MAX.
func (b *Bridge) HandleTelegramMessage(ctx context.Context, msg telegram.IncomingMessage) {
	// Форматируем сообщение: [имя_чата] отправитель: текст
	// fmt.Sprintf — как printf, но возвращает строку вместо вывода в терминал.
	// %s — подставить строку.
	formatted := fmt.Sprintf("[%s] %s: %s", msg.ChatName, msg.Sender, msg.Text)

	// Отправляем отформатированное сообщение в целевой чат MAX.
	// b.cfg.Bridge.MaxTargetChatID — ID чата MAX из конфигурации.
	_, err := b.maxClient.SendMessage(ctx, b.cfg.Bridge.MaxTargetChatID, formatted)
	if err != nil {
		// Если отправка не удалась — логируем ошибку и выходим.
		// Мы НЕ паникуем, потому что одна неудачная пересылка не должна
		// ломать всё приложение.
		slog.Error("failed to send message to MAX", "error", err)
		return
	}

	// Логируем успешную пересылку.
	slog.Info("message forwarded to MAX", "chat", msg.ChatName, "sender", msg.Sender)
}

// HandleMaxMessage — обрабатывает входящее сообщение из MAX.
// Парсит команду вида /имя_чата текст_сообщения и пересылает текст
// в соответствующий чат Telegram.
//
// Формат команды: /chatname Hello, world!
// Где chatname — имя чата из конфигурации, а "Hello, world!" — текст для пересылки.
func (b *Bridge) HandleMaxMessage(ctx context.Context, msg max.Message) {
	// Пытаемся разобрать текст сообщения.
	// parseMessage возвращает: имя чата, текст сообщения, и флаг «получилось ли».
	chatName, text, ok := parseMessage(msg.Text)
	if !ok {
		// Сообщение не соответствует формату команды — игнорируем.
		slog.Debug("message does not match /chatname format", "text", msg.Text)
		return
	}

	// Ищем чат в конфигурации по имени.
	chat := b.cfg.FindChatByName(chatName)
	if chat == nil {
		// Имя чата не найдено в конфигурации — логируем предупреждение.
		slog.Warn("unknown chat name", "name", chatName)
		return
	}

	// Отправляем сообщение в найденный чат Telegram.
	err := b.tgClient.SendMessage(ctx, chat.TelegramChatID, text)
	if err != nil {
		slog.Error("failed to send message to Telegram", "error", err, "chat", chatName)
		return
	}

	slog.Info("message forwarded to Telegram", "chat", chatName)
}

// parseMessage — разбирает текст сообщения и извлекает команду и текст.
// Ожидаемый формат: /chatname текст сообщения
//
// Возвращает три значения (в Go можно возвращать несколько значений из функции):
// - chatName: имя чата (без слеша)
// - message: текст сообщения
// - ok: удалось ли разобрать (false если формат неверный)
//
// Именованные возвращаемые значения — это особенность Go.
// В сигнатуре функции объявляются имена: (chatName, message string, ok bool),
// и можно писать просто return без указания значений (но мы указываем явно для ясности).
func parseMessage(text string) (chatName, message string, ok bool) {
	// Проверяем, что сообщение начинается с "/".
	// strings.HasPrefix возвращает true, если строка начинается с указанного префикса.
	if !strings.HasPrefix(text, "/") {
		return "", "", false
	}

	// Разбиваем строку на 2 части по первому пробелу.
	// strings.SplitN(text, " ", 2) — «разрежь text по пробелу, максимум на 2 части».
	// Например: "/general Привет всем" → ["/general", "Привет всем"]
	// Если пробела нет, вернётся срез из одного элемента.
	parts := strings.SplitN(text, " ", 2)
	if len(parts) < 2 {
		// Нет пробела после команды — значит текста сообщения нет.
		return "", "", false
	}

	// Убираем слеш из имени чата: "/general" → "general".
	chatName = strings.TrimPrefix(parts[0], "/")
	// Вторая часть — это текст сообщения.
	message = parts[1]

	// Проверяем, что и имя чата, и текст не пустые.
	if chatName == "" || message == "" {
		return "", "", false
	}

	return chatName, message, true
}
