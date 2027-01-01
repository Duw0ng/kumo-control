package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/Duw0ng/kumo-control/internal/monitor"
)

func telegramError(w http.ResponseWriter, e error) {
	if errors.Is(e, monitor.ErrTelegramToken) {
		failCode(w, 400, "telegram_token", monitor.ErrTelegramToken.Error())
		return
	}
	failCode(w, 502, "telegram_failed", monitor.ErrTelegram.Error())
}

// telegramChats helps to find the number of the conversation, which Telegram
// does not show anywhere.
func (a *API) telegramChats(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !monitor.ValidTelegram(b.Token) {
		telegramError(w, monitor.ErrTelegramToken)
		return
	}
	list, e := a.notifier.TelegramChats(r.Context(), b.Token)
	if e != nil {
		telegramError(w, e)
		return
	}
	respond(w, 200, list)
}

func (a *API) setTelegram(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Token string `json:"token"` // empty removes it
		Chat  string `json:"chat"`
		Name  string `json:"name"`
		Lang  string `json:"lang"`
	}
	if !decode(w, r, &b) {
		return
	}
	if b.Token == "" {
		a.audited(w, r, "notifications.disable", "", "telegram", func(ctx context.Context) error { return a.notifier.SaveTelegram(ctx, nil) }, map[string]string{"telegram": ""})
		return
	}
	chat, e := strconv.ParseInt(b.Chat, 10, 64)
	if !monitor.ValidTelegram(b.Token) || e != nil || chat == 0 || len(b.Name) > 400 {
		telegramError(w, monitor.ErrTelegramToken)
		return
	}
	if b.Lang != "es" {
		b.Lang = "en"
	}
	if b.Name == "" {
		b.Name = b.Chat
	}
	c := monitor.Telegram{Token: b.Token, Chat: chat, Name: b.Name, Lang: b.Lang}
	if e = a.notifier.PostTelegram(r.Context(), c, telegramHello(c.Lang)); e != nil { // nothing is saved if it cannot write
		telegramError(w, e)
		return
	}
	a.audited(w, r, "notifications.enable", "", "telegram", func(ctx context.Context) error { return a.notifier.SaveTelegram(ctx, &c) }, map[string]string{"telegram": c.Name})
}

func telegramHello(lang string) string {
	if lang == "es" {
		return "✅ Kumo Control: aviso de prueba"
	}
	return "✅ Kumo Control: test notification"
}

func (a *API) testTelegram(w http.ResponseWriter, r *http.Request) {
	c, e := a.notifier.LoadTelegram(r.Context())
	if e != nil || c == nil {
		failCode(w, 409, "webhook_missing", "Connect a bot first")
		return
	}
	if e = a.notifier.PostTelegram(r.Context(), *c, telegramHello(c.Lang)); e != nil {
		telegramError(w, e)
		return
	}
	respond(w, 200, map[string]bool{"sent": true})
}
