package monitor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const settingTelegram = "notify.telegram"

var (
	telegramBase  = "https://api.telegram.org"
	telegramToken = regexp.MustCompile(`^[0-9]{5,20}:[A-Za-z0-9_-]{30,100}$`)

	ErrTelegramToken = errors.New("Telegram does not know that token")
	ErrTelegram      = errors.New("Telegram did not accept the message")
)

func ValidTelegram(token string) bool { return telegramToken.MatchString(token) }

// Telegram is a bot and the conversation where it writes.
type Telegram struct {
	Token string `json:"token"`
	Chat  int64  `json:"chat"`
	Name  string `json:"name"` // of the conversation
	Lang  string `json:"lang"`
}
type TelegramChat struct {
	ID   string `json:"id"` // text: JavaScript rounds large numbers
	Name string `json:"name"`
}

// telegram calls the bot. The address holds the token, so its errors are
// replaced before anybody can read them.
func (n *Notifier) telegram(ctx context.Context, token, method string, body, out any) error {
	raw, _ := json.Marshal(body)
	r, e := http.NewRequestWithContext(ctx, http.MethodPost, telegramBase+"/bot"+token+"/"+method, bytes.NewReader(raw))
	if e != nil {
		return ErrTelegram
	}
	r.Header.Set("Content-Type", "application/json")
	res, e := n.Client.Do(r)
	if e != nil {
		return ErrTelegram
	}
	defer res.Body.Close()
	answer, e := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode == 401 || res.StatusCode == 404 {
		return ErrTelegramToken
	}
	if e != nil || res.StatusCode != 200 || out != nil && json.Unmarshal(answer, out) != nil {
		return ErrTelegram
	}
	return nil
}

// TelegramChats lists who wrote to the bot lately, newest first.
func (n *Notifier) TelegramChats(ctx context.Context, token string) ([]TelegramChat, error) {
	var got struct {
		Result []map[string]json.RawMessage
	}
	if e := n.telegram(ctx, token, "getUpdates", map[string]any{"limit": 100}, &got); e != nil {
		return nil, e
	}
	out := []TelegramChat{}
	for _, u := range slices.Backward(got.Result) {
		for _, kind := range []string{"message", "my_chat_member", "channel_post"} {
			var m struct {
				Chat struct {
					ID              int64
					Title, Username string
					First           string `json:"first_name"`
					Last            string `json:"last_name"`
				}
			}
			if u[kind] == nil || json.Unmarshal(u[kind], &m) != nil || m.Chat.ID == 0 {
				continue
			}
			name := strings.TrimSpace(m.Chat.Title + " " + m.Chat.First + " " + m.Chat.Last)
			if m.Chat.Username != "" {
				name = strings.TrimSpace(name + " @" + m.Chat.Username)
			}
			c := TelegramChat{strconv.FormatInt(m.Chat.ID, 10), strings.Map(func(r rune) rune {
				if r < ' ' {
					return -1
				}
				return r
			}, string([]rune(name)[:min(80, len([]rune(name)))]))}
			if !slices.ContainsFunc(out, func(x TelegramChat) bool { return x.ID == c.ID }) {
				out = append(out, c)
			}
		}
	}
	return out, nil
}

// PostTelegram sends plain text: what Discord takes as format is removed.
func (n *Notifier) PostTelegram(ctx context.Context, c Telegram, text string) error {
	text = strings.NewReplacer("**", "", `\_`, "_").Replace(text)
	return n.telegram(ctx, c.Token, "sendMessage", map[string]any{"chat_id": c.Chat, "text": text, "link_preview_options": map[string]bool{"is_disabled": true}}, nil)
}

func (n *Notifier) LoadTelegram(ctx context.Context) (*Telegram, error) {
	sealed, e := n.Store.Setting(ctx, settingTelegram)
	if e != nil || len(sealed) == 0 {
		return nil, e
	}
	raw, e := n.Vault.Open(settingTelegram, sealed)
	if e != nil {
		return nil, e
	}
	var c Telegram
	if e = json.Unmarshal(raw, &c); e != nil || !ValidTelegram(c.Token) || c.Chat == 0 {
		return nil, errors.New("invalid stored bot")
	}
	return &c, nil
}

// SaveTelegram stores the bot, or removes it when c is nil.
func (n *Notifier) SaveTelegram(ctx context.Context, c *Telegram) error {
	if c == nil {
		return n.Store.SetSetting(ctx, settingTelegram, nil)
	}
	raw, e := json.Marshal(c)
	if e != nil {
		return e
	}
	sealed, e := n.Vault.Seal(settingTelegram, raw)
	if e != nil {
		return e
	}
	return n.Store.SetSetting(ctx, settingTelegram, sealed)
}
