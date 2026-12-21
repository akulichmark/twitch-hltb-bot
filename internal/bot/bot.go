// Package bot подключается к Twitch IRC и отвечает на команду !hltb.
package bot

import (
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"twitch-hltb-bot/internal/config"
	"twitch-hltb-bot/internal/lookup"
	"twitch-hltb-bot/internal/twitch"
)

type Bot struct {
	cfg     config.Config
	api     *twitch.API
	lookup  *lookup.Service
	writeMu sync.Mutex
}

func New(cfg config.Config, api *twitch.API, lookupService *lookup.Service) *Bot {
	return &Bot{
		cfg:    cfg,
		api:    api,
		lookup: lookupService,
	}
}

func (b *Bot) CheckOnce(query string) error {
	if query != "" {
		reply := b.lookup.Message("", query)
		fmt.Printf("query=%q reply=%s\n", query, reply)
		return nil
	}

	id, err := b.api.BroadcasterID()
	if err != nil {
		return err
	}
	channel, err := b.api.CurrentChannel()
	if err != nil {
		return err
	}
	reply := b.lookup.Message(channel.GameID, channel.GameName)
	fmt.Printf("channel_id=%s game_id=%s game=%q reply=%s\n", id, channel.GameID, channel.GameName, reply)
	return nil
}

func (b *Bot) Run() error {
	id, err := b.api.BroadcasterID()
	if err != nil {
		return err
	}
	log.Printf("Подключен канал %s (ID: %s)", b.cfg.Channel, id)

	for {
		if err := b.serveIRC(); err != nil {
			if strings.Contains(err.Error(), "authentication failed") {
				if refreshErr := b.api.RefreshUserToken(); refreshErr != nil {
					log.Printf("OAuth-токен недействителен, обнови TWITCH_OAUTH_TOKEN в .env")
				} else {
					log.Printf("OAuth-токен обновлён")
					continue
				}
			}
			log.Printf("Сбой соединения: %v", err)
		}
		log.Printf("Переподключение через %d сек...", b.cfg.ReconnectSec)
		time.Sleep(time.Duration(b.cfg.ReconnectSec) * time.Second)
	}
}

func (b *Bot) serveIRC() error {
	conn, _, err := websocket.DefaultDialer.Dial("wss://irc-ws.chat.twitch.tv:443", nil)
	if err != nil {
		return err
	}
	defer conn.Close()

	if err := b.send(conn, "CAP REQ :twitch.tv/tags twitch.tv/commands"); err != nil {
		return err
	}
	if err := b.send(conn, "PASS "+b.cfg.IRCToken()); err != nil {
		return err
	}
	if err := b.send(conn, "NICK "+b.cfg.BotNick); err != nil {
		return err
	}
	if err := b.send(conn, "JOIN #"+b.cfg.Channel); err != nil {
		return err
	}
	log.Printf("Бот вошёл в чат #%s", b.cfg.Channel)

	for {
		_, payload, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(payload), "\r\n") {
			if line == "" {
				continue
			}
			if strings.HasPrefix(line, "PING") {
				if err := b.send(conn, strings.Replace(line, "PING", "PONG", 1)); err != nil {
					return err
				}
				continue
			}
			if strings.Contains(line, "Login authentication failed") {
				return fmt.Errorf("authentication failed")
			}
			b.handleLine(conn, line)
		}
	}
}

func (b *Bot) handleLine(conn *websocket.Conn, line string) {
	msg, ok := parsePRIVMSG(line)
	if !ok {
		return
	}
	query, ok := ParseCommand(msg.Text, b.cfg.Command)
	if !ok {
		return
	}
	msg.Query = query

	go b.replyToCommand(conn, msg)
}

func (b *Bot) replyToCommand(conn *websocket.Conn, msg chatMessage) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("Сбой обработки команды от %s: %v", msg.Sender, rec)
		}
	}()

	log.Printf("Команда %s от %s", b.cfg.Command, msg.Sender)

	reply := lookup.NotFoundReply
	if msg.Query != "" {
		log.Printf("Поиск игры по запросу: %q", msg.Query)
		reply = b.lookup.Message("", msg.Query)
	} else {
		channel, err := b.api.CurrentChannel()
		if err != nil {
			log.Printf("Не удалось получить категорию: %v", err)
		} else {
			log.Printf("Текущая категория: '%s' (%s)", channel.GameName, channel.GameID)
			reply = b.lookup.Message(channel.GameID, channel.GameName)
		}
	}

	if reply == "" {
		log.Printf("Ответ для %s пропущен", msg.Sender)
		return
	}

	safe, ok := ChatSafeReply(reply)
	if !ok {
		log.Printf("Ответ для %s скрыт: в чат уходит только информация HLTB", msg.Sender)
		return
	}

	log.Printf("Ответ для %s: %s", msg.Sender, safe)
	_ = b.reply(conn, msg.ID, safe)
}

func (b *Bot) reply(conn *websocket.Conn, parentID, text string) error {
	safe, ok := ChatSafeReply(text)
	if !ok {
		return nil
	}
	if parentID != "" {
		return b.send(conn, fmt.Sprintf("@reply-parent-msg-id=%s PRIVMSG #%s :%s", parentID, b.cfg.Channel, safe))
	}
	return b.send(conn, fmt.Sprintf("PRIVMSG #%s :%s", b.cfg.Channel, safe))
}

func ChatSafeReply(text string) (string, bool) {
	clean := strings.Join(strings.Fields(strings.ReplaceAll(text, "\n", " ")), " ")
	if clean == "" || chatReplyHasSensitive(clean) {
		return "", false
	}
	if clean == lookup.NotFoundReply {
		return clean, true
	}
	if strings.HasPrefix(clean, "hesRight ") && strings.Contains(clean, " ⏳ Main Story ") && strings.HasSuffix(clean, " ч.") {
		return clean, true
	}
	if strings.HasPrefix(clean, "🎮 ") && strings.HasSuffix(clean, " - нет данных") {
		return clean, true
	}
	return "", false
}

func chatReplyHasSensitive(text string) bool {
	lower := strings.ToLower(text)
	blocked := []string{
		"oauth", "token", "secret", "bearer", "authorization", "refresh",
		"twitch_client", "client_id", "client_secret", "access_token",
		"expired", "протух", "недействител", "unauthorized", "forbidden",
	}
	for _, word := range blocked {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

func (b *Bot) send(conn *websocket.Conn, line string) error {
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	return conn.WriteMessage(websocket.TextMessage, []byte(line+"\r\n"))
}

type chatMessage struct {
	ID     string
	Sender string
	Text   string
	Query  string
}

func ParseCommand(text, command string) (string, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", false
	}
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.EqualFold(fields[0], command) {
		return "", false
	}
	return strings.TrimSpace(strings.TrimPrefix(text, fields[0])), true
}

func parsePRIVMSG(line string) (chatMessage, bool) {
	tags := map[string]string{}
	rest := line
	if strings.HasPrefix(line, "@") {
		parts := strings.SplitN(line, " ", 2)
		if len(parts) != 2 {
			return chatMessage{}, false
		}
		for _, item := range strings.Split(strings.TrimPrefix(parts[0], "@"), ";") {
			key, value, found := strings.Cut(item, "=")
			if found {
				tags[key] = value
			}
		}
		rest = parts[1]
	}

	if !strings.HasPrefix(rest, ":") {
		return chatMessage{}, false
	}
	prefixAndCmd, text, found := strings.Cut(rest, " :")
	if !found {
		return chatMessage{}, false
	}
	fields := strings.Fields(prefixAndCmd)
	if len(fields) < 3 || fields[1] != "PRIVMSG" {
		return chatMessage{}, false
	}

	sender := strings.TrimPrefix(fields[0], ":")
	if nick, _, ok := strings.Cut(sender, "!"); ok {
		sender = nick
	}
	if display := tags["display-name"]; display != "" {
		sender = display
	}

	return chatMessage{
		ID:     tags["id"],
		Sender: sender,
		Text:   text,
	}, true
}
