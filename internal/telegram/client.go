// Package telegram — обёртка над библиотекой gotd/td для работы с Telegram API.
// gotd/td — это Go-реализация Telegram-протокола (MTProto).
// В отличие от Bot API, gotd/td работает как полноценный клиент Telegram
// (как приложение на телефоне), а не как бот.
// Это позволяет читать и писать сообщения в любых чатах, где состоит пользователь.
package telegram

import (
	// "context" — для управления временем жизни операций и отмены.
	"context"

	// "fmt" — для создания ошибок.
	"fmt"

	// "log/slog" — для логирования событий.
	"log/slog"

	// "sync" — пакет для синхронизации горутин.
	// В данном файле используется sync.RWMutex — «мьютекс чтения-записи».
	// Он позволяет нескольким горутинам читать данные одновременно,
	// но только одной — записывать. Это как дверь в комнату:
	// много людей могут смотреть через окно (читать), но войти (писать) может только один.
	"sync"

	// Ниже — пакеты из библиотеки gotd/td.
	// session — для сохранения и загрузки сессии Telegram.
	"github.com/gotd/td/session"
	// telegram — основной пакет библиотеки (клиент Telegram).
	"github.com/gotd/td/telegram"
	// message — высокоуровневый пакет для отправки сообщений.
	"github.com/gotd/td/telegram/message"
	// updates — пакет для обработки обновлений и восстановления пропусков (gaps).
	"github.com/gotd/td/telegram/updates"
	// tg — низкоуровневые типы Telegram API (сообщения, чаты, пользователи и т.д.).
	"github.com/gotd/td/tg"
)

// IncomingMessage — структура входящего сообщения из Telegram.
// Это наша внутренняя структура, не зависящая от типов библиотеки gotd.
type IncomingMessage struct {
	ChatID   int64  // ID чата, откуда пришло сообщение
	ChatName string // Человекочитаемое имя чата (из конфигурации)
	Sender   string // Имя отправителя (например, "Иван Иванов")
	Text     string // Текст сообщения
}

// MessageHandler — это тип функции (function type).
// В Go функции — это «значения первого класса»: их можно передавать как аргументы,
// сохранять в переменные и т.д.
// MessageHandler — функция, которая принимает контекст и входящее сообщение.
// Мы используем этот тип как callback: «когда придёт сообщение, вызови эту функцию».
type MessageHandler func(ctx context.Context, msg IncomingMessage)

// Client — наш Telegram-клиент.
type Client struct {
	apiID       int              // ID приложения Telegram (получается на my.telegram.org)
	apiHash     string           // Хеш приложения Telegram (секретный ключ)
	sessionFile string           // Путь к файлу, где хранится сессия (данные авторизации)
	chatIDs     map[int64]string // Карта отслеживаемых чатов: ID → имя
	handler     MessageHandler   // Callback-функция, вызываемая при новом сообщении
	mu          sync.RWMutex     // Мьютекс для безопасного доступа к api из разных горутин
	client      *telegram.Client // Основной клиент библиотеки gotd
	api         *tg.Client       // Низкоуровневый API-клиент для прямых вызовов к Telegram
}

// NewClient — создаёт новый Telegram-клиент.
// Обратите внимание: возвращает *Client (указатель), а не (Client, error).
// Здесь нет ошибки, потому что создание клиента — это просто заполнение полей,
// реальное подключение произойдёт позже в методе Run().
func NewClient(apiID int, apiHash, sessionFile string, chatIDs map[int64]string, handler MessageHandler) *Client {
	// Создаём объект Client и заполняем все поля.
	// Имена полей совпадают с именами параметров, поэтому пишем apiID: apiID.
	return &Client{
		apiID:       apiID,
		apiHash:     apiHash,
		sessionFile: sessionFile,
		chatIDs:     chatIDs,
		handler:     handler,
	}
}

// Run — запускает Telegram-клиент и подключается к серверам Telegram.
// Это блокирующая функция: она работает, пока контекст не будет отменён.
// Внутри происходит: авторизация, запуск обработчика обновлений,
// и ожидание новых сообщений.
func (c *Client) Run(ctx context.Context) error {
	// Создаём диспетчер обновлений.
	// Он «распределяет» входящие обновления по обработчикам:
	// новые сообщения — в OnNewMessage, новые сообщения в каналах — в OnNewChannelMessage.
	dispatcher := tg.NewUpdateDispatcher()

	// Создаём обработчик пропусков (gaps handler).
	// В Telegram протоколе MTProto обновления могут приходить с пропусками
	// (например, из-за потери связи). Gaps handler автоматически
	// запрашивает пропущенные обновления у сервера.
	gaps := updates.New(updates.Config{
		Handler: dispatcher, // Передаём диспетчер как обработчик
	})

	// Регистрируем обработчик новых сообщений в обычных чатах (группах, личках).
	// entities — это информация о пользователях и чатах, связанных с сообщением.
	// update — само обновление с данными нового сообщения.
	dispatcher.OnNewMessage(func(ctx context.Context, entities tg.Entities, update *tg.UpdateNewMessage) error {
		return c.handleNewMessage(ctx, entities, update)
	})

	// Регистрируем обработчик новых сообщений в каналах.
	// Каналы в Telegram — это «односторонние» чаты: пишет админ, остальные читают.
	// Они используют отдельный тип обновления (UpdateNewChannelMessage),
	// поэтому нужен отдельный обработчик.
	dispatcher.OnNewChannelMessage(func(ctx context.Context, entities tg.Entities, update *tg.UpdateNewChannelMessage) error {
		// Оборачиваем UpdateNewChannelMessage в UpdateNewMessage,
		// чтобы переиспользовать один и тот же обработчик handleNewMessage.
		return c.handleNewMessage(ctx, entities, &tg.UpdateNewMessage{
			Message: update.Message,
		})
	})

	// Настраиваем опции Telegram-клиента.
	opts := telegram.Options{
		UpdateHandler: gaps, // Обработчик обновлений (с восстановлением пропусков)
		SessionStorage: &session.FileStorage{
			// Файловое хранилище сессии.
			// Сессия — это данные авторизации (ключи, ID и т.д.).
			// Сохраняя их в файл, мы не должны логиниться заново при каждом запуске.
			Path: c.sessionFile,
		},
	}

	// Создаём Telegram-клиент библиотеки gotd.
	c.client = telegram.NewClient(c.apiID, c.apiHash, opts)

	// Запускаем клиент. Run() блокирует выполнение, пока контекст жив.
	// Второй аргумент — функция, которая вызывается ПОСЛЕ успешного подключения.
	return c.client.Run(ctx, func(ctx context.Context) error {
		// Блокируем мьютекс для записи, пока создаём API-клиент.
		// Это нужно потому, что другие горутины могут пытаться читать c.api
		// (например, при отправке сообщений), и если они прочтут nil — будет паника.
		c.mu.Lock()
		c.api = tg.NewClient(c.client) // Создаём низкоуровневый API-клиент
		c.mu.Unlock()                  // Разблокируем — теперь другие горутины могут читать c.api
		slog.Info("telegram client connected")

		// Получаем информацию о «себе» (текущем авторизованном пользователе).
		// Это нужно для запуска обработчика обновлений.
		self, err := c.client.Self(ctx)
		if err != nil {
			return fmt.Errorf("get self: %w", err)
		}

		// Запускаем обработчик обновлений с восстановлением пропусков.
		// self.ID — ID текущего пользователя.
		// AuthOptions.OnStart — callback, вызываемый при старте обработчика.
		return gaps.Run(ctx, c.api, self.ID, updates.AuthOptions{
			OnStart: func(ctx context.Context) {
				slog.Info("update handler started with gap recovery")
			},
		})
	})
}

// handleNewMessage — внутренний обработчик нового сообщения.
// Вызывается диспетчером обновлений, когда приходит новое сообщение.
func (c *Client) handleNewMessage(ctx context.Context, entities tg.Entities, update *tg.UpdateNewMessage) error {
	// Утверждение типа (type assertion): проверяем, что update.Message — это *tg.Message.
	// В Telegram API Message — это интерфейс, который может быть:
	// - *tg.Message (обычное сообщение)
	// - *tg.MessageService (сервисное сообщение: «Иван присоединился к чату» и т.д.)
	// ok == true, если это обычное сообщение.
	msg, ok := update.Message.(*tg.Message)
	if !ok {
		return nil // Не обычное сообщение — игнорируем
	}

	// msg.Out == true означает, что это ИСХОДЯЩЕЕ сообщение (отправленное нами).
	// Мы не хотим пересылать свои же сообщения, поэтому пропускаем.
	if msg.Out {
		return nil
	}

	// Извлекаем ID чата из PeerID.
	// PeerID — это «ссылка» на чат/пользователя/канал.
	// getChatID — наша вспомогательная функция (определена ниже).
	chatID := getChatID(msg.PeerID)
	if chatID == 0 {
		return nil // Не удалось определить ID чата
	}

	// Проверяем, отслеживаем ли мы этот чат.
	// c.chatIDs[chatID] — обращаемся к карте по ключу.
	// Возвращает два значения: значение и булево (найден ли ключ).
	chatName, tracked := c.chatIDs[chatID]
	if !tracked {
		return nil // Чат не в списке отслеживаемых — игнорируем
	}

	// Извлекаем имя отправителя из entities (коллекция пользователей/чатов/каналов).
	sender := getSenderName(entities, msg.FromID)
	// msg.Message — это текст сообщения (поле называется Message, да, это запутанно).
	text := msg.Message

	// Вызываем callback-функцию, если она задана.
	// Callback передаёт сообщение в bridge для пересылки в MAX.
	if c.handler != nil {
		c.handler(ctx, IncomingMessage{
			ChatID:   chatID,
			ChatName: chatName,
			Sender:   sender,
			Text:     text,
		})
	}

	return nil
}

// SendMessage — отправляет текстовое сообщение в указанный чат Telegram.
// Используется мостом (bridge) для пересылки сообщений из MAX в Telegram.
func (c *Client) SendMessage(ctx context.Context, chatID int64, text string) error {
	// Блокируем мьютекс для чтения (RLock).
	// RLock позволяет нескольким горутинам читать одновременно,
	// но блокирует запись, пока хотя бы один читатель активен.
	c.mu.RLock()
	api := c.api   // Копируем указатель в локальную переменную
	c.mu.RUnlock() // Сразу разблокируем — нам нужен только указатель

	// Если api == nil, значит клиент ещё не подключился (Run() не завершился).
	if api == nil {
		return fmt.Errorf("client not connected")
	}

	// Создаём «отправителя сообщений» — высокоуровневый объект из gotd.
	sender := message.NewSender(api)

	// resolvePeer — наша функция, которая по chatID определяет «peer»
	// (адресата в терминах Telegram API). Telegram использует сложную систему
	// адресации: для каждого типа чата (личный, группа, канал) нужен свой тип peer.
	peer, err := c.resolvePeer(ctx, api, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}

	// Отправляем сообщение.
	// .To(peer) — указываем адресата, .Text(ctx, text) — отправляем текст.
	_, err = sender.To(peer).Text(ctx, text)
	if err != nil {
		return fmt.Errorf("send message: %w", err)
	}

	return nil
}

// resolvePeer — определяет «peer» (адресата) по ID чата.
// В Telegram API разные типы чатов represented (представлены) разными типами:
// - Личный чат → InputPeerUser
// - Обычная группа → InputPeerChat
// - Канал/супергруппа → InputPeerChannel
// Эта функция определяет тип и создаёт нужный объект.
func (c *Client) resolvePeer(ctx context.Context, api *tg.Client, chatID int64) (tg.InputPeerClass, error) {
	// В Telegram ID групп — отрицательные, ID каналов — очень отрицательные
	// (меньше -1000000000000), ID личных чатов — положительные.
	if chatID < 0 {
		// Проверяем, является ли ID каналом (супергруппой).
		if isChannelID(chatID) {
			// Конвертируем «peer ID» канала в «channel ID».
			channelID := toChannelID(chatID)
			// Получаем access hash канала — это секретный ключ,
			// необходимый для обращения к каналу по API.
			accessHash, err := c.getChannelAccessHash(ctx, api, channelID)
			if err != nil {
				return nil, err
			}
			// Возвращаем peer-объект для канала.
			return &tg.InputPeerChannel{
				ChannelID:  channelID,
				AccessHash: accessHash,
			}, nil
		}
		// Если не канал — значит обычная группа.
		// Для обычных групп ID хранится как положительное число,
		// поэтому инвертируем знак: -chatID.
		return &tg.InputPeerChat{
			ChatID: -chatID,
		}, nil
	}

	// Положительный ID — это личный чат (пользователь).
	accessHash, err := c.getUserAccessHash(ctx, api, chatID)
	if err != nil {
		return nil, err
	}
	return &tg.InputPeerUser{
		UserID:     chatID,
		AccessHash: accessHash,
	}, nil
}

// getChannelAccessHash — получает access hash канала через API.
// Access hash — это «доказательство», что мы знаем о канале.
// Без него Telegram API не даст читать/писать в канал.
func (c *Client) getChannelAccessHash(ctx context.Context, api *tg.Client, channelID int64) (int64, error) {
	// Запрашиваем информацию о канале у Telegram.
	// ChannelsGetChannels принимает срез каналов и возвращает их данные.
	result, err := api.ChannelsGetChannels(ctx, []tg.InputChannelClass{
		&tg.InputChannel{
			ChannelID:  channelID,
			AccessHash: 0, // 0 — потому что мы ещё не знаем access hash
		},
	})
	if err != nil {
		return 0, fmt.Errorf("get channel: %w", err)
	}

	// Извлекаем список чатов из результата.
	chats := result.GetChats()
	if len(chats) == 0 {
		return 0, fmt.Errorf("channel not found")
	}

	// Утверждение типа: проверяем, что первый чат — это *tg.Channel.
	// GetChats() возвращает интерфейс, поэтому нужна проверка.
	if ch, ok := chats[0].(*tg.Channel); ok {
		return ch.AccessHash, nil // Возвращаем access hash
	}
	return 0, fmt.Errorf("unexpected chat type")
}

// getUserAccessHash — получает access hash пользователя через API.
// Работает аналогично getChannelAccessHash, но для пользователей.
func (c *Client) getUserAccessHash(ctx context.Context, api *tg.Client, userID int64) (int64, error) {
	// UsersGetUsers запрашивает информацию о пользователях.
	result, err := api.UsersGetUsers(ctx, []tg.InputUserClass{
		&tg.InputUser{
			UserID:     userID,
			AccessHash: 0,
		},
	})
	if err != nil {
		return 0, fmt.Errorf("get user: %w", err)
	}
	if len(result) == 0 {
		return 0, fmt.Errorf("user not found")
	}
	// Проверяем тип и возвращаем access hash.
	if user, ok := result[0].(*tg.User); ok {
		return user.AccessHash, nil
	}
	return 0, fmt.Errorf("unexpected user type")
}

// getChatID — извлекает числовой ID чата из PeerID.
// PeerID — это интерфейс, который может быть одним из:
// - PeerChat (обычная группа)
// - PeerChannel (канал/супергруппа)
// - PeerUser (личный чат)
// Для каждого типа — своя логика извлечения ID.
func getChatID(peer tg.PeerClass) int64 {
	// Type switch — switch по типу значения.
	// p := peer.(type) — p будет иметь конкретный тип в каждой ветке case.
	switch p := peer.(type) {
	case *tg.PeerChat:
		// Для обычных групп возвращаем отрицательный ID (соглашение Telegram).
		return -int64(p.ChatID)
	case *tg.PeerChannel:
		// Для каналов конвертируем channel ID в «peer ID» (отрицательный, с префиксом).
		return toChannelPeerID(int64(p.ChannelID))
	case *tg.PeerUser:
		// Для пользователей ID положительный.
		return int64(p.UserID)
	}
	return 0 // Неизвестный тип
}

// isChannelID — проверяет, является ли ID идентификатором канала.
// В Telegram каналы имеют ID меньше -1000000000000 (это соглашение протокола).
// Обычные группы имеют ID от -1 до примерно -999999999999.
func isChannelID(id int64) bool {
	return id < -1000000000000
}

// toChannelID — конвертирует «peer ID» канала в «channel ID».
// Peer ID канала = -(1000000000000 + channel_id).
// Чтобы получить channel_id, нужно вычесть: -(peer_id + 1000000000000).
func toChannelID(id int64) int64 {
	if id < -1000000000000 {
		return -(id + 1000000000000)
	}
	return -id // Для обычных групп просто инвертируем знак
}

// toChannelPeerID — конвертирует «channel ID» обратно в «peer ID».
// Это обратная операция к toChannelID.
// Формула: peer_id = -(1000000000000 + channel_id)
func toChannelPeerID(channelID int64) int64 {
	return -(1000000000000 + channelID)
}

// getSenderName — извлекает имя отправителя из entities.
// entities — это «справочник» пользователей, чатов и каналов,
// которые упоминаются в сообщении. Telegram присылает его вместе с сообщением.
func getSenderName(entities tg.Entities, fromID tg.PeerClass) string {
	// Если fromID == nil, значит отправитель неизвестен (например, анонимный канал).
	if fromID == nil {
		return "Unknown"
	}

	// Определяем тип отправителя.
	switch p := fromID.(type) {
	case *tg.PeerUser:
		// Отправитель — пользователь. Ищем его в entities.Users по UserID.
		if user, ok := entities.Users[p.UserID]; ok {
			// Собираем полное имя из FirstName и LastName.
			if user.FirstName != "" {
				if user.LastName != "" {
					return user.FirstName + " " + user.LastName
				}
				return user.FirstName
			}
			// Если имени нет — возвращаем username (логин).
			return user.Username
		}
	case *tg.PeerChat:
		// Отправитель — обычный чат (группа). Берём название группы.
		if chat, ok := entities.Chats[p.ChatID]; ok {
			return chat.Title
		}
	case *tg.PeerChannel:
		// Отправитель — канал. Берём название канала.
		if channel, ok := entities.Channels[p.ChannelID]; ok {
			return channel.Title
		}
	}

	return "Unknown" // Не удалось определить отправителя
}
