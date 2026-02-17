package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type UserState struct {
	Step     string // "awaiting_name", "awaiting_text"
	FilePath string
}

var userStates sync.Map

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	opts := []bot.Option{
		bot.WithDefaultHandler(handler),
	}

	token := os.Getenv("BOT_TOKEN")
	if token == "" {
		fmt.Println("Set BOT_TOKEN in ENV")
		os.Exit(1)
	}

	b, err := bot.New(token, opts...)
	if err != nil {
		panic(err)
	}

	b.RegisterHandler(bot.HandlerTypeMessageText, "start", bot.MatchTypeCommand, startHandler)

	b.Start(ctx)
}

func handler(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update.CallbackQuery != nil {
		handleCallback(ctx, b, update.CallbackQuery)
		return
	}

	if update.Message == nil {
		return
	}

	userID := update.Message.From.ID
	chatID := update.Message.Chat.ID
	text := update.Message.Text

	val, ok := userStates.Load(userID)
	if !ok {
		b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   "Hello World",
		})
		return
	}

	state := val.(*UserState)

	switch state.Step {
	case "awaiting_name":
		handleAwaitingName(ctx, b, chatID, userID, text, state)
	case "awaiting_text":
		handleAwaitingText(ctx, b, chatID, userID, text, state)
	}
}

func handleCallback(ctx context.Context, b *bot.Bot, query *models.CallbackQuery) {
	b.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{
		CallbackQueryID: query.ID,
	})

	switch query.Data {
	case "create_note":
		userStates.Store(query.From.ID, &UserState{Step: "awaiting_name"})
		b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: query.Message.Message.Chat.ID,
			Text:   "Введите название заметки",
		})
	case "show_list":
		userStates.Store(query.From.ID, &UserState{Step: "awaiting_text"})
	}
}

func handleAwaitingName(ctx context.Context, b *bot.Bot, chatID int64, userID int64, name string, state *UserState) {
	if strings.Contains(name, "..") || strings.Contains(name, "/") || strings.Contains(name, "\\") {
		b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   "Недопустимое имя заметки. Попробуйте другое название",
		})
		return
	}

	dir := fmt.Sprintf("upload/notes/%d", userID)
	filePath := filepath.Join(dir, name+".md")

	if _, err := os.Stat(filePath); err == nil {
		b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   "Заметка с таким именем уже существует. Введите другое название",
		})
		return
	}

	if err := os.MkdirAll(dir, 0755); err != nil {
		b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   "Ошибка создания директории",
		})
		log.Panic(err.Error())
		userStates.Delete(userID)
		return
	}

	if err := os.WriteFile(filePath, []byte{}, 0644); err != nil {
		b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   "Ошибка создания файла",
		})
		userStates.Delete(userID)
		return
	}

	state.Step = "awaiting_text"
	state.FilePath = filePath
	userStates.Store(userID, state)

	b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: chatID,
		Text:   "Отправьте текст заметки",
	})
}

func handleAwaitingText(ctx context.Context, b *bot.Bot, chatID int64, userID int64, text string, state *UserState) {
	if err := os.WriteFile(state.FilePath, []byte(text), 0644); err != nil {
		b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   "Ошибка записи в файл",
		})
		userStates.Delete(userID)
		return
	}

	userStates.Delete(userID)

	noteName := strings.TrimSuffix(filepath.Base(state.FilePath), ".md")
	b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: chatID,
		Text:   fmt.Sprintf("Заметка \"%s\" сохранена", noteName),
	})
}

func startHandler(ctx context.Context, b *bot.Bot, update *models.Update) {
	keyboard := &models.InlineKeyboardMarkup{
		InlineKeyboard: [][]models.InlineKeyboardButton{
			{
				{Text: "Create new note", CallbackData: "create_note"},
				{Text: "Show my notes", CallbackData: "show_list"},
			}, {
				{Text: "Button 3", CallbackData: "button_3"},
			},
		},
	}

	b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:      update.Message.Chat.ID,
		Text:        "Hello World",
		ReplyMarkup: keyboard,
	})
}
