package monitor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
)

const settingDiscord = "notify.discord"

var discordURL = regexp.MustCompile(`^https://(?:discord\.com|discordapp\.com)/api/webhooks/[0-9]{5,30}/[A-Za-z0-9_-]{20,200}$`)

// ValidDiscord accepts only Discord's own webhook addresses, so the setting
// cannot be used to send data anywhere else.
func ValidDiscord(raw string) bool { return discordURL.MatchString(raw) }

type Discord struct {
	URL  string `json:"url"`
	Lang string `json:"lang"`
}

// Notifier sends alert changes to Discord, if configured. The webhook address
// is a secret: whoever has it can post, so it is stored encrypted.
type Notifier struct {
	Store  store.MonitorStore
	Vault  *security.Vault
	Client *http.Client
	queue  chan message
}
type message struct {
	name  string
	alert model.Alert
	open  bool
}

func NewNotifier(db store.MonitorStore, vault *security.Vault) *Notifier {
	return &Notifier{Store: db, Vault: vault, queue: make(chan message, 100), Client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Send never waits: monitoring must not depend on Discord.
func (n *Notifier) Send(name string, a model.Alert, open bool) {
	select {
	case n.queue <- message{name, a, open}:
	default:
		log.Print("notification queue full; the alert is still in Kumo")
	}
}

const settingSilence = "notify.silence"

// Silent returns until when messages are stopped, if they are.
func (n *Notifier) Silent(ctx context.Context) (*time.Time, error) {
	raw, e := n.Store.Setting(ctx, settingSilence)
	if e != nil || len(raw) == 0 {
		return nil, e
	}
	at, e := time.Parse(time.RFC3339, string(raw))
	return &at, e
}
func (n *Notifier) Silence(ctx context.Context, until *time.Time) error {
	if until == nil {
		return n.Store.SetSetting(ctx, settingSilence, nil)
	}
	return n.Store.SetSetting(ctx, settingSilence, []byte(until.Format(time.RFC3339)))
}

// endSilence tells what is still wrong when the time is over, so that nothing
// that started meanwhile goes unnoticed.
func (n *Notifier) endSilence(ctx context.Context) {
	until, e := n.Silent(ctx)
	if e != nil || until == nil || time.Now().Before(*until) || n.Silence(ctx, nil) != nil {
		return
	}
	open, e := n.Store.OpenAlerts(ctx)
	if e != nil {
		return
	}
	for _, a := range open {
		n.Send(a.Target, a, true)
	}
}

func (n *Notifier) run(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			n.endSilence(ctx)
		case m := <-n.queue:
			if until, e := n.Silent(ctx); e == nil && until != nil && time.Now().Before(*until) {
				continue // the alert stays in Kumo, and endSilence tells about it
			}
			// Each channel on its own: one that fails does not stop the other.
			if c, e := n.Load(ctx); e == nil && c != nil {
				n.insist(ctx, "Discord", func() error { return n.Post(ctx, *c, Text(c.Lang, m.name, m.alert, m.open)) })
			}
			if c, e := n.LoadTelegram(ctx); e == nil && c != nil {
				n.insist(ctx, "Telegram", func() error { return n.PostTelegram(ctx, *c, Text(c.Lang, m.name, m.alert, m.open)) })
			}
			if c, e := n.LoadMail(ctx); e == nil && c != nil {
				n.insist(ctx, "Mail", func() error { return n.PostMail(ctx, *c, Text(c.Lang, m.name, m.alert, m.open)) })
			}
		}
	}
}

func (n *Notifier) insist(ctx context.Context, channel string, send func() error) {
	for attempt := range 3 {
		if send() == nil {
			return
		}
		sleep(ctx, time.Duration(attempt+1)*3*time.Second)
	}
	if ctx.Err() == nil {
		log.Print(channel + " notification could not be delivered")
	}
}

func (n *Notifier) Load(ctx context.Context) (*Discord, error) {
	sealed, e := n.Store.Setting(ctx, settingDiscord)
	if e != nil || sealed == nil {
		return nil, e
	}
	raw, e := n.Vault.Open(settingDiscord, sealed)
	if e != nil {
		return nil, e
	}
	var c Discord
	if e = json.Unmarshal(raw, &c); e != nil || !ValidDiscord(c.URL) {
		return nil, errors.New("invalid stored webhook")
	}
	return &c, nil
}

// Save stores the webhook, or removes it when c is nil.
func (n *Notifier) Save(ctx context.Context, c *Discord) error {
	if c == nil {
		return n.Store.SetSetting(ctx, settingDiscord, nil)
	}
	raw, e := json.Marshal(c)
	if e != nil {
		return e
	}
	sealed, e := n.Vault.Seal(settingDiscord, raw)
	if e != nil {
		return e
	}
	return n.Store.SetSetting(ctx, settingDiscord, sealed)
}

// Post reports only whether Discord accepted the text. Its errors would carry
// the secret address, so they are replaced.
func (n *Notifier) Post(ctx context.Context, c Discord, text string) error {
	body, _ := json.Marshal(map[string]any{"content": text, "username": "Kumo Control", "allowed_mentions": map[string]any{"parse": []string{}}})
	r, e := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if e != nil {
		return errors.New("invalid webhook")
	}
	r.Header.Set("Content-Type", "application/json")
	res, e := n.Client.Do(r)
	if e != nil {
		return errors.New("Discord did not answer")
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 64*1024))
	if res.StatusCode/100 != 2 {
		return errors.New("Discord rejected the message")
	}
	return nil
}

var kinds = map[string][3]string{
	model.AlertUnreachable: {"server not reachable", "servidor sin respuesta", "サーバーに接続できません"},
	model.AlertDisk:        {"disk almost full", "disco casi lleno", "ディスクの空きがほとんどありません"},
	model.AlertMemory:      {"memory almost full", "memoria casi llena", "メモリの空きがほとんどありません"},
	model.AlertCPU:         {"CPU at its limit", "CPU al límite", "CPU が上限に達しています"},
	model.AlertHot:         {"processor too hot", "procesador muy caliente", "プロセッサーの温度が高すぎます"},
	model.AlertDown:        {"container down", "contenedor caído", "コンテナが停止しています"},
	model.AlertUnhealthy:   {"container unhealthy", "contenedor con problemas de salud", "コンテナのヘルスチェックが異常です"},
	model.AlertRestarting:  {"container restarting repeatedly", "contenedor reiniciándose sin parar", "コンテナが再起動を繰り返しています"},
	model.AlertWeb:         {"website not working", "la web no funciona", "Web サイトが動いていません"},
	model.AlertCertificate: {"certificate about to expire", "certificado por vencer", "証明書の期限が近づいています"},
	model.AlertBackup:      {"backup failed", "falló la copia de seguridad", "バックアップに失敗しました"},
	model.AlertRestore:     {"a backup could not be restored in a test", "una copia no se pudo restaurar en una prueba", "復元テストに失敗したバックアップがあります"},
	model.AlertOffsite:     {"copies are not reaching the second destination", "las copias no llegan al segundo destino", "コピーが 2 つ目の保存先に届いていません"},
	model.AlertRenewal:     {"renewal is close", "se acerca un vencimiento", "更新期限が近づいています"},
	model.AlertTask:        {"scheduled task failed", "falló una tarea programada", "定期タスクに失敗しました"},
	model.AlertDeploy:      {"automatic update failed", "falló la actualización automática", "自動更新に失敗しました"},
}

var causes = map[string][3]string{
	"dns":         {"name not found", "nombre no encontrado", "名前が見つかりません"},
	"certificate": {"invalid certificate", "certificado no válido", "証明書が無効です"},
	"timeout":     {"no answer in time", "no respondió a tiempo", "時間内に応答がありません"},
	"connection":  {"could not connect", "no se pudo conectar", "接続できませんでした"},
}

// Language returns one that the messages have; English for any other.
func Language(s string) string {
	if s == "es" || s == "ja" {
		return s
	}
	return "en"
}

// Hello is the text that checks a channel.
func Hello(lang string) string {
	switch lang {
	case "es":
		return "✅ Kumo Control: aviso de prueba"
	case "ja":
		return "✅ Kumo Control: テスト通知"
	}
	return "✅ Kumo Control: test notification"
}

func plain(s string) string {
	return strings.NewReplacer("*", "", "_", "\\_", "`", "", "~", "", "|", "", "\n", " ").Replace(s)
}

func Text(lang, name string, a model.Alert, open bool) string {
	i, solved := 0, "solved"
	switch lang {
	case "es":
		i, solved = 1, "resuelto"
	case "ja":
		i, solved = 2, "解決"
	}
	text := "🔴 **" + plain(name) + "** — " + kinds[a.Kind][i]
	if !open {
		text = "🟢 **" + plain(name) + "** — " + solved + ": " + kinds[a.Kind][i]
	}
	if a.Target != "" && a.Target != name {
		text += ": " + plain(a.Target)
	}
	value := a.Value
	if known, ok := causes[value]; ok {
		value = known[i]
	}
	if open && value != "" && a.Kind != model.AlertUnreachable && a.Kind != model.AlertBackup && a.Kind != model.AlertRestore && a.Kind != model.AlertOffsite && a.Kind != model.AlertDeploy {
		text += " (" + plain(value) + ")"
	}
	return text
}
