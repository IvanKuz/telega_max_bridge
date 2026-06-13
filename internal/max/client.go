// Package max — обёртка над официальным клиентом MAX Bot API.
// Этот пакет предоставляет упрощённый интерфейс для отправки и получения
// сообщений в мессенджере MAX. Мы оборачиваем стороннюю библиотеку
// в свои типы, чтобы остальной код не зависел от конкретной реализации.
// Это паттерн «адаптер» (Adapter pattern).
package max

import (
	// "context" — для управления временем жизни запросов.
	// Каждый запрос к API принимает контекст: если он отменён,
	// запрос тоже отменяется.
	"context"

	// "fmt" — для создания ошибок с понятным описанием.
	"fmt"

	// maxbot — это сторонняя библиотека для работы с MAX Bot API.
	// Мы импортируем её под псевдонимом maxbot, чтобы не путать
	// с нашим собственным пакетом max.
	// В Go можно задать алиас: имя_алиас "путь/к/пакету"
	maxbot "github.com/max-messenger/max-bot-api-client-go"

	// schemes — типы данных MAX API (обновления, сообщения и т.д.).
	"github.com/max-messenger/max-bot-api-client-go/schemes"
)

// Client — наш клиент для работы с MAX API.
// Внутри хранит указатель на объект Api из сторонней библиотеки.
// Мы не «светим» maxbot.Api наружу — другие пакеты работают только с нашим Client.
type Client struct {
	api *maxbot.Api // Внутреннее поле, недоступное извне (строчная буква = приватное)
}

// Message — наша собственная структура сообщения MAX.
// Мы создаём её вместо использования типов из maxbot,
// чтобы остальной код (bridge, main) не зависел от сторонней библиотеки.
type Message struct {
	ID     string // Уникальный идентификатор сообщения в MAX
	Text   string // Текст сообщения
	Sender User   // Информация об отправителе
	ChatID int64  // ID чата, в котором было отправлено сообщение
}

// User — информация о пользователе MAX.
type User struct {
	UserID   int64  // Числовой ID пользователя
	Name     string // Отображаемое имя (например, "Иван Иванов")
	Username string // Имя пользователя (логин, например @ivan)
}

// NewClient — конструктор (фабричная функция) для создания клиента MAX.
// В Go нет классов и конструкторов, поэтому используется соглашение:
// функция NewXxx() создаёт и возвращает указатель на Xxx.
// Принимает токен бота, возвращает (*Client, error).
func NewClient(token string) (*Client, error) {
	// maxbot.New создаёт объект API-клиента, используя токен для авторизации.
	api, err := maxbot.New(token)
	if err != nil {
		// Если токен невалидный или сеть недоступна — возвращаем ошибку.
		return nil, fmt.Errorf("create max bot api: %w", err)
	}

	// Создаём наш Client и возвращаем указатель на него.
	// &Client{...} — это «литерал структуры»: создаёт объект и заполняет поля.
	return &Client{api: api}, nil
}

// SendMessage — отправляет текстовое сообщение в чат MAX.
// ctx — контекст для отмены, chatID — куда отправить, text — что отправить.
// Возвращает отправленное сообщение или ошибку.
func (c *Client) SendMessage(ctx context.Context, chatID int64, text string) (*Message, error) {
	// Создаём объект сообщения с помощью «строителя» (Builder pattern).
	// NewMessage() создаёт пустое сообщение, SetChat() и SetText() заполняют поля.
	// Цепочка вызовов (method chaining) — каждый метод возвращает тот же объект.
	msg := maxbot.NewMessage().
		SetChat(chatID).  // Указываем, в какой чат отправить
		SetText(text)     // Указываем текст сообщения

	// SendWithResult отправляет сообщение и ждёт результат.
	// В отличие от Send(), возвращает данные отправленного сообщения.
	result, err := c.api.Messages.SendWithResult(ctx, msg)
	if err != nil {
		return nil, fmt.Errorf("send message: %w", err)
	}

	// Оборачиваем результат в нашу структуру Message.
	return &Message{
		ID:   result.Body.Mid, // Mid — Message ID от MAX
		Text: text,            // Текст сохраняем как есть
	}, nil
}

// GetUpdates — возвращает канал (channel) с обновлениями от MAX API.
// Канал в Go — это «труба» для передачи данных между горутинами.
// Тип <-chan означает «канал только для чтения» — мы можем только получать из него.
// schemes.UpdateInterface — это интерфейс: обновление может быть разных типов
// (новое сообщение, редактирование, удаление и т.д.).
func (c *Client) GetUpdates(ctx context.Context) <-chan schemes.UpdateInterface {
	return c.api.GetUpdates(ctx)
}

// GetErrors — возвращает канал с ошибками, которые возникают при long polling.
// Long polling может работать часами, и ошибки (таймауты, проблемы сети)
// приходят асинхронно по этому каналу.
func (c *Client) GetErrors() <-chan error {
	return c.api.GetErrors()
}
