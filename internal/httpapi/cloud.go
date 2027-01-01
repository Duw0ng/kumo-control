package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/oracle"
	"github.com/Duw0ng/kumo-control/internal/remote"
)

const settingOracle = "cloud.oracle"

func cloudError(w http.ResponseWriter, e error) {
	for known, x := range map[error]struct {
		status int
		code   string
	}{
		oracle.ErrConfig: {400, "oracle_config"}, oracle.ErrKey: {400, "oracle_key"}, oracle.ErrPair: {400, "oracle_pair"},
		oracle.ErrLogin: {409, "oracle_login"}, oracle.ErrDenied: {409, "oracle_denied"}, oracle.ErrBusy: {429, "oracle_busy"},
		oracle.ErrChanged: {409, "oracle_changed"}, oracle.ErrOffline: {502, "oracle_offline"}, oracle.ErrRejected: {502, "oracle_rejected"},
		oracle.ErrNotHere: {404, "oracle_not_here"}, oracle.ErrFull: {409, "oracle_full"}, oracle.ErrNotOurs: {409, "oracle_not_ours"}, oracle.ErrSSH: {409, "firewall_ssh"},
	} {
		if errors.Is(e, known) {
			failCode(w, x.status, x.code, known.Error())
			return
		}
	}
	failCode(w, 500, "internal_error", "Could not reach the account")
}

// oracleClient returns nil when no account is connected.
func (a *API) oracleClient(ctx context.Context) (*oracle.Client, error) {
	raw, e := a.db.Setting(ctx, settingOracle)
	if e != nil || len(raw) == 0 {
		return nil, e
	}
	plain, e := a.vault.Open(settingOracle, raw)
	if e != nil {
		return nil, e
	}
	defer clear(plain)
	var account oracle.Account
	if e = json.Unmarshal(plain, &account); e != nil {
		return nil, e
	}
	return oracle.New(account)
}

// setOracle connects an account that can open ports, or forgets it.
func (a *API) setOracle(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Config   string `json:"config"`
		Key      string `json:"key"`
		Password string `json:"password"`
		Confirm  bool   `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	if b.Config == "" {
		a.audited(w, r, "cloud.disconnect", "", "oracle", func(ctx context.Context) error { return a.db.SetSetting(ctx, settingOracle, nil) }, map[string]bool{"connected": false})
		return
	}
	account, e := oracle.Parse(b.Config, b.Key)
	if e != nil {
		cloudError(w, e)
		return
	}
	if !a.auth.reauthenticate(w, r, b.Password) {
		return
	}
	client, e := oracle.New(account)
	if e == nil {
		e = client.Check(r.Context())
	}
	if e != nil {
		cloudError(w, e)
		return
	}
	plain, e := json.Marshal(account)
	if e != nil {
		cloudError(w, e)
		return
	}
	defer clear(plain)
	sealed, e := a.vault.Seal(settingOracle, plain)
	if e != nil {
		cloudError(w, e)
		return
	}
	a.audited(w, r, "cloud.connect", "", "oracle", func(ctx context.Context) error { return a.db.SetSetting(ctx, settingOracle, sealed) }, map[string]bool{"connected": true})
}

type cloudAnswer struct {
	Provider string            `json:"provider"` // empty: none connected
	Rules    []model.CloudRule `json:"rules"`
}

func (a *API) cloudRules(w http.ResponseWriter, r *http.Request) {
	s, ok := a.get(w, r)
	if !ok {
		return
	}
	client, e := a.oracleClient(r.Context())
	if e != nil {
		cloudError(w, e)
		return
	}
	if client == nil {
		respond(w, 200, cloudAnswer{Rules: []model.CloudRule{}})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 22*time.Second)
	defer cancel()
	rules, e := client.Rules(ctx, s.Host)
	if e != nil {
		cloudError(w, e)
		return
	}
	respond(w, 200, cloudAnswer{"oracle", rules})
}

func (a *API) changeCloud(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Open *struct {
			Port  string `json:"port"`
			Proto string `json:"proto"`
			From  string `json:"from"`
		} `json:"open"`
		Close   string `json:"close"` // ID of a rule made by Kumo
		Confirm bool   `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm || (b.Open == nil) == (b.Close == "") || len(b.Close) > 100 {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	action, target := "cloud.close", b.Close
	var open model.FirewallRule
	if b.Open != nil {
		open = model.FirewallRule{Port: b.Open.Port, Proto: b.Open.Proto, From: b.Open.From}
		if remote.ValidOpening(open) != nil {
			failCode(w, 400, "firewall_rule", remote.ErrFirewallRule.Error())
			return
		}
		action, target = "cloud.open", open.Port+"/"+open.Proto+" "+open.From
	}
	s, ok := a.get(w, r)
	if !ok {
		return
	}
	if !s.Control {
		a.audit(r.Context(), action, s.ID, target, "denied")
		failCode(w, 403, "control_disabled", "Container control is disabled for this server")
		return
	}
	client, e := a.oracleClient(r.Context())
	if e != nil || client == nil {
		failCode(w, 409, "oracle_missing", "No account is connected")
		return
	}
	if !a.begin(w, r, action, s.ID, target) {
		return
	}
	// Closing the browser does not interrupt it halfway.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 28*time.Second)
	defer cancel()
	var rules []model.CloudRule
	if b.Open != nil {
		rules, e = client.Open(ctx, s.Host, open)
	} else {
		rules, e = client.Close(ctx, s.Host, b.Close, s.Port)
	}
	result := "ok"
	if e != nil {
		result = "failed"
	}
	if !a.finish(w, r, action, s.ID, target, result) {
		return
	}
	if e != nil {
		cloudError(w, e)
		return
	}
	respond(w, 200, cloudAnswer{"oracle", rules})
}
