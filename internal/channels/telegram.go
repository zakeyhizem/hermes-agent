package channels

import (
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type TelegramManager struct {
	mu      sync.RWMutex
	bot     *tgbotapi.BotAPI
	token   string
	handler MessageHandler
	stopCh  chan struct{}
	running bool
}

func NewTelegramManager() *TelegramManager {
	return &TelegramManager{}
}

func (tm *TelegramManager) SetHandler(h MessageHandler) {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.handler = h
}

func (tm *TelegramManager) IsRunning() bool {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.running
}

func (tm *TelegramManager) Start(token string) error {
	tm.mu.Lock()
	if tm.running {
		tm.mu.Unlock()
		tm.Stop()
		tm.mu.Lock()
	}

	bot, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		tm.mu.Unlock()
		return fmt.Errorf("failed to init telegram bot: %w", err)
	}

	tm.bot = bot
	tm.token = token
	tm.stopCh = make(chan struct{})
	tm.running = true
	tm.mu.Unlock()

	go tm.pollUpdates()
	return nil
}

func (tm *TelegramManager) Stop() {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	if !tm.running {
		return
	}
	close(tm.stopCh)
	tm.running = false
	if tm.bot != nil {
		tm.bot.StopReceivingUpdates()
		tm.bot = nil
	}
}

func (tm *TelegramManager) pollUpdates() {
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 30

	tm.mu.RLock()
	bot := tm.bot
	tm.mu.RUnlock()

	if bot == nil {
		return
	}

	updates := bot.GetUpdatesChan(u)

	for {
		select {
		case <-tm.stopCh:
			return
		case update, ok := <-updates:
			if !ok {
				return
			}
			if update.Message == nil || update.Message.Text == "" {
				continue
			}

			senderID := strconv.FormatInt(update.Message.Chat.ID, 10)
			msgText := update.Message.Text

			tm.mu.RLock()
			handler := tm.handler
			tm.mu.RUnlock()

			if handler != nil {
				go func(chatID int64, sID, text string) {
					// 1. Send initial typing status
					action := tgbotapi.NewChatAction(chatID, tgbotapi.ChatTyping)
					_, _ = bot.Send(action)

					// Keep sending typing status every 4s while LLM / DB processes
					stopTyping := make(chan struct{})
					go func() {
						ticker := time.NewTicker(4 * time.Second)
						defer ticker.Stop()
						for {
							select {
							case <-stopTyping:
								return
							case <-ticker.C:
								_, _ = bot.Send(action)
							}
						}
					}()

					reply := handler(sID, text)
					close(stopTyping)

					if reply != "" {
						exportFiles := FindExportFiles(reply)
						cleanReply := CleanExportLinks(reply)

						if strings.TrimSpace(cleanReply) != "" {
							msg := tgbotapi.NewMessage(chatID, cleanReply)
							_, err := bot.Send(msg)
							if err != nil {
								log.Printf("[Telegram] Failed to send message to %d: %v", chatID, err)
							}
						}

						// Automatically deliver any generated export files directly to the chat
						for _, f := range exportFiles {
							log.Printf("[Telegram] Delivering exported document directly to %d: %s", chatID, f.Path)
							doc := tgbotapi.NewDocument(chatID, tgbotapi.FilePath(f.Path))
							if f.Title != "" {
								doc.Caption = f.Title
							} else {
								doc.Caption = f.FileName
							}
							if _, err := bot.Send(doc); err != nil {
								log.Printf("[Telegram] Failed to send document %s: %v", f.Path, err)
							}
						}
					}
				}(update.Message.Chat.ID, senderID, msgText)
			}
		}
	}
}

func (tm *TelegramManager) SendDocument(chatIDStr string, filePath string, caption string) error {
	tm.mu.RLock()
	bot := tm.bot
	tm.mu.RUnlock()

	if bot == nil {
		return fmt.Errorf("telegram bot is not running")
	}

	chatID, err := strconv.ParseInt(chatIDStr, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid chat id '%s': %w", chatIDStr, err)
	}

	doc := tgbotapi.NewDocument(chatID, tgbotapi.FilePath(filePath))
	if caption != "" {
		doc.Caption = caption
	}
	_, err = bot.Send(doc)
	return err
}

func (tm *TelegramManager) SendMessage(chatIDStr string, text string) error {
	tm.mu.RLock()
	bot := tm.bot
	tm.mu.RUnlock()

	if bot == nil {
		return fmt.Errorf("telegram bot is not running")
	}

	chatID, err := strconv.ParseInt(chatIDStr, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid chat id '%s': %w", chatIDStr, err)
	}

	msg := tgbotapi.NewMessage(chatID, text)
	_, err = bot.Send(msg)
	return err
}
