package monitor

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
)

func TestTelegram(t *testing.T) {
	token := "12345678:" + strings.Repeat("aB-_", 9)
	var last string
	bot := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		last = string(b)
		switch r.URL.Path {
		case "/bot" + token + "/getUpdates":
			io.WriteString(w, `{"ok":true,"result":[{"update_id":1,"message":{"text":"hi","chat":{"id":7,"first_name":"Ana","username":"ana"}}},{"update_id":2,"my_chat_member":{"chat":{"id":-1001234567890123,"title":"Team"}}},{"update_id":3,"message":{"chat":{"id":7,"first_name":"Ana","username":"ana"}}},{"update_id":4,"poll":{}}]}`)
		case "/bot" + token + "/sendMessage":
			io.WriteString(w, `{"ok":true,"result":{}}`)
		default:
			w.WriteHeader(401)
		}
	}))
	defer bot.Close()
	old := telegramBase
	telegramBase = bot.URL
	defer func() { telegramBase = old }()
	vault, _ := security.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	db := &keyed{memory: &memory{}, values: map[string][]byte{}}
	n := NewNotifier(db, vault)
	ctx := context.Background()
	list, e := n.TelegramChats(ctx, token)
	if e != nil || len(list) != 2 || list[0] != (TelegramChat{"7", "Ana @ana"}) || list[1] != (TelegramChat{"-1001234567890123", "Team"}) {
		t.Fatalf("%+v %v", list, e)
	}
	if _, e = n.TelegramChats(ctx, token+"x"); !errors.Is(e, ErrTelegramToken) || strings.Contains(e.Error(), token) {
		t.Fatal(e)
	}
	c := Telegram{Token: token, Chat: 7, Name: "Ana", Lang: "es"}
	if e = n.SaveTelegram(ctx, &c); e != nil || strings.Contains(string(db.values[settingTelegram]), token) {
		t.Fatal("token not encrypted", e)
	}
	if got, e := n.LoadTelegram(ctx); e != nil || *got != c {
		t.Fatal(got, e)
	}
	if e = n.PostTelegram(ctx, c, Text("es", "VM", model.Alert{Kind: model.AlertDown, Target: "crafty_container"}, true)); e != nil || !strings.Contains(last, "VM — contenedor caído: crafty_container") || !strings.Contains(last, `"chat_id":7`) {
		t.Fatal(last, e)
	}
	bot.Close()
	if e = n.PostTelegram(ctx, c, "x"); e == nil || strings.Contains(e.Error(), token) {
		t.Fatal(e)
	}
	for raw, want := range map[string]bool{token: true, "x": false, token + "/../x": false, "1:" + strings.Repeat("a", 35): false} {
		if ValidTelegram(raw) != want {
			t.Error(raw)
		}
	}
}
