package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/monitor"
)

func mailError(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, monitor.ErrMailInvalid):
		failCode(w, 400, "mail_invalid", monitor.ErrMailInvalid.Error())
	case errors.Is(e, monitor.ErrMailLogin):
		failCode(w, 502, "mail_login", monitor.ErrMailLogin.Error())
	case errors.Is(e, monitor.ErrMailRefused):
		failCode(w, 502, "mail_refused", monitor.ErrMailRefused.Error())
	default:
		failCode(w, 502, "mail_reach", monitor.ErrMailReach.Error())
	}
}

// setMail saves the account only after it could send a message with it.
func (a *API) setMail(w http.ResponseWriter, r *http.Request) {
	var c monitor.Mail
	if !decode(w, r, &c) {
		return
	}
	if c.Host == "" { // removes it
		a.audited(w, r, "notifications.disable", "", "mail", func(ctx context.Context) error { return a.notifier.SaveMail(ctx, nil) }, map[string]string{"mail": ""})
		return
	}
	c.Lang = monitor.Language(c.Lang)
	if !monitor.ValidMail(c) {
		mailError(w, monitor.ErrMailInvalid)
		return
	}
	if e := a.notifier.PostMail(r.Context(), c, monitor.Hello(c.Lang)); e != nil {
		mailError(w, e)
		return
	}
	a.audited(w, r, "notifications.enable", "", "mail", func(ctx context.Context) error { return a.notifier.SaveMail(ctx, &c) }, map[string]string{"mail": strings.Join(c.To, ", ")})
}

func (a *API) testMail(w http.ResponseWriter, r *http.Request) {
	c, e := a.notifier.LoadMail(r.Context())
	if e != nil || c == nil {
		failCode(w, 409, "webhook_missing", "Connect a mail account first")
		return
	}
	if e = a.notifier.PostMail(r.Context(), *c, monitor.Hello(c.Lang)); e != nil {
		mailError(w, e)
		return
	}
	respond(w, 200, map[string]bool{"sent": true})
}
