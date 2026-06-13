// Package config — пакет для загрузки и проверки конфигурации приложения.
// Конфигурация хранится в YAML-файле (например, config.yaml) и содержит
// настройки для Telegram, MAX и правила пересылки сообщений (bridge).
package config

import (
	// "fmt" — пакет для форматирования строк.
	// fmt.Errorf создаёт ошибку с текстом, %w — специальный глагол,
	// который «заворачивает» (wrap) другую ошибку внутрь.
	// Это позволяет сохранить цепочку ошибок: кто вызвал и где сломалось.
	"fmt"

	// "os" — пакет для работы с ОС.
	// os.ReadFile читает весь файл целиком в память (возвращает []byte — срез байтов).
	"os"

	// "gopkg.in/yaml.v3" — библиотека для разбора YAML-файлов.
	// YAML — это формат конфигурационных файлов, более читаемый чем JSON.
	// Пример YAML:
	//   telegram:
	//     api_id: 12345
	//     api_hash: "abcdef"
	// yaml.Unmarshal превращает этот текст в Go-структуру.
	"gopkg.in/yaml.v3"
)

// Config — главная структура конфигурации.
// В Go структуры — это как «объекты» с полями.
// Теги `yaml:"..."` говорят библиотеке yaml, как сопоставить поля YAML-файла
// с полями структуры. Например, `yaml:"telegram"` означает:
// «ищи в YAML блок telegram и положи его данные в это поле».
type Config struct {
	Telegram TelegramConfig `yaml:"telegram"` // Настройки Telegram-клиента
	Max      MaxConfig      `yaml:"max"`      // Настройки MAX-клиента
	Bridge   BridgeConfig   `yaml:"bridge"`   // Настройки моста (правила пересылки)
}

// TelegramConfig — настройки для подключения к Telegram API.
// Чтобы их получить, нужно зайти на https://my.telegram.org,
// создать приложение и скопировать api_id и api_hash.
type TelegramConfig struct {
	APIID       int    `yaml:"api_id"`        // Числовой ID приложения (выдаётся Telegram)
	APIHash     string `yaml:"api_hash"`      // Строковый хеш приложения (секретный ключ)
	SessionFile string `yaml:"session_file"`  // Путь к файлу сессии (хранит данные авторизации)
}

// MaxConfig — настройки для подключения к MAX Bot API.
type MaxConfig struct {
	Token string `yaml:"token"` // Токен бота — секретный ключ для авторизации в MAX API
}

// BridgeConfig — настройки моста: правила пересылки между Telegram и MAX.
type BridgeConfig struct {
	MaxTargetChatID int64      `yaml:"max_target_chat_id"` // ID чата в MAX, куда пересылаются сообщения из Telegram
	Chats           []ChatPair `yaml:"chats"`              // Список пар «имя чата ↔ ID чата в Telegram»
	// []ChatPair — это «срез» (slice). Срез — это динамический массив,
	// его длина может меняться. В отличие от массива [5]ChatPair,
	// где размер фиксирован.
}

// ChatPair — пара, связывающая имя чата с его ID в Telegram.
// Например: {Name: "general", TelegramChatID: -100123456789}
// Это означает: чат с именем "general" в Telegram имеет ID -100123456789.
// Отрицательные ID в Telegram — это группы и каналы, положительные — личные чаты.
type ChatPair struct {
	Name           string `yaml:"name"`             // Человекочитаемое имя чата (используется в командах MAX)
	TelegramChatID int64  `yaml:"telegram_chat_id"` // ID чата в Telegram
}

// Load — функция загрузки конфигурации из файла.
// Принимает путь к файлу (строку), возвращает указатель на Config и ошибку.
// В Go принято возвращать (*Type, error) — указатель и ошибку.
// Если ошибка != nil, значит что-то пошло не так.
func Load(path string) (*Config, error) {
	// Читаем весь файл в память.
	// data будет типа []byte (срез байтов — «массив» байтов переменной длины).
	data, err := os.ReadFile(path)
	if err != nil {
		// Если файл не найден или нет прав — возвращаем ошибку.
		// %w «заворачивает» оригинальную ошибку, чтобы её можно было
		// извлечь потом через errors.Is() или errors.As().
		return nil, fmt.Errorf("read config file: %w", err)
	}

	// Объявляем переменную cfg типа Config (пока пустую).
	var cfg Config

	// yaml.Unmarshal «разбирает» YAML-данные и заполняет структуру cfg.
	// &cfg — это взятие адреса: мы передаём указатель на cfg,
	// чтобы Unmarshal мог изменить её (в Go аргументы передаются по значению,
	// т.е. копируются; чтобы изменить оригинал, нужен указатель).
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	// Проверяем, что все обязательные поля заполнены.
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	// Возвращаем указатель на заполненную конфигурацию.
	// &cfg — Go автоматически «переместит» cfg в кучу (heap),
	// поэтому указатель будет валиден и после выхода из функции.
	// Это называется «escape analysis» — Go сам решает, где хранить переменную.
	return &cfg, nil
}

// Validate — метод проверки конфигурации.
// В Go методы определяются так: func (получатель *Тип) ИмяМетода(аргументы) результат.
// (c *Config) — это «получатель» (receiver): объект, к которому привязан метод.
// Это как this в других языках, но явно указан.
func (c *Config) Validate() error {
	// Проверяем, что api_id задан (не равен нулю).
	// В Go нулевое значение для int — это 0.
	if c.Telegram.APIID == 0 {
		return fmt.Errorf("telegram.api_id is required")
	}
	// Проверяем, что api_hash не пустая строка.
	// Нулевое значение для string — это "" (пустая строка).
	if c.Telegram.APIHash == "" {
		return fmt.Errorf("telegram.api_hash is required")
	}
	// Проверяем, что токен MAX задан.
	if c.Max.Token == "" {
		return fmt.Errorf("max.token is required")
	}
	// Проверяем, что ID целевого чата MAX задан.
	if c.Bridge.MaxTargetChatID == 0 {
		return fmt.Errorf("bridge.max_target_chat_id is required")
	}
	// Проверяем, что список чатов не пустой.
	// len() возвращает длину среза. Для пустого среза len == 0.
	if len(c.Bridge.Chats) == 0 {
		return fmt.Errorf("bridge.chats must have at least one entry")
	}
	// Проверяем каждый чат в списке.
	// i — индекс элемента (0, 1, 2...), chat — сам элемент.
	for i, chat := range c.Bridge.Chats {
		if chat.Name == "" {
			// %d — форматирование числа (подставит значение i).
			return fmt.Errorf("bridge.chats[%d].name is required", i)
		}
		if chat.TelegramChatID == 0 {
			return fmt.Errorf("bridge.chats[%d].telegram_chat_id is required", i)
		}
	}
	// Если все проверки пройдены — возвращаем nil (нет ошибки).
	return nil
}

// FindChatByName — ищет чат по его человекочитаемому имени.
// Возвращает *ChatPair (указатель) — если чат найден,
// или nil — если не найден. nil в Go — это «ничего», нулевой указатель.
func (c *Config) FindChatByName(name string) *ChatPair {
	// Проходим по срезу чатов по индексу.
	// Мы используем i (индекс) вместо range с копией,
	// чтобы вернуть указатель на оригинальный элемент среза, а не на копию.
	for i := range c.Bridge.Chats {
		if c.Bridge.Chats[i].Name == name {
			return &c.Bridge.Chats[i] // & — берём адрес элемента среза
		}
	}
	return nil // Не нашли
}

// FindChatByTelegramID — ищет чат по его ID в Telegram.
// Работает аналогично FindChatByName, но сравнивает по числовому ID.
func (c *Config) FindChatByTelegramID(id int64) *ChatPair {
	for i := range c.Bridge.Chats {
		if c.Bridge.Chats[i].TelegramChatID == id {
			return &c.Bridge.Chats[i]
		}
	}
	return nil
}
