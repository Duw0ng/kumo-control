package model

import (
	"regexp"
	"strings"
	"time"
)

const AlertRenewal = "renewal_due"

// Asset is something the administrator pays for or must renew.
type Asset struct {
	ID        string     `json:"id"`
	Kind      string     `json:"kind"` // domain, server, other
	Name      string     `json:"name"`
	Provider  string     `json:"provider"`
	Cost      float64    `json:"cost"`
	Currency  string     `json:"currency"`
	Months    int        `json:"months"`   // between payments; 0: once
	RenewsOn  string     `json:"renewsOn"` // date, empty when unknown
	Auto      bool       `json:"auto"`     // the provider renews it by itself
	Notice    int        `json:"notice"`   // days before
	ServerID  string     `json:"serverId"`
	URL       string     `json:"url"`
	Note      string     `json:"note"`
	Anchor    int        `json:"-"`         // day of the month, kept through short months
	CheckedAt *time.Time `json:"checkedAt"` // the registry answered with its date
	TriedAt   *time.Time `json:"-"`
}

const day = "2006-01-02"

var (
	currency   = regexp.MustCompile(`^[A-Z]{3}$`)
	domainName = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$`)
)

func clean(s string, limit int) bool {
	return len(s) <= limit && !strings.ContainsAny(s, "\x00\r\n")
}

func (a *Asset) Valid() bool {
	a.Name, a.Provider, a.Currency = strings.TrimSpace(a.Name), strings.TrimSpace(a.Provider), strings.ToUpper(a.Currency)
	if a.Kind == "domain" {
		a.Name = strings.ToLower(a.Name)
		if len(a.Name) > 253 || !domainName.MatchString(a.Name) {
			return false
		}
	}
	a.Anchor = 0
	if a.RenewsOn != "" {
		at, e := time.Parse(day, a.RenewsOn)
		if e != nil || at.Year() < 2000 || at.Year() > 2200 {
			return false
		}
		a.Anchor = at.Day()
	}
	return (a.Kind == "domain" || a.Kind == "server" || a.Kind == "other") && a.Name != "" && clean(a.Name, 253) && clean(a.Provider, 100) && clean(a.Note, 1000) &&
		a.Cost >= 0 && a.Cost < 1e9 && (a.Cost == 0 || currency.MatchString(a.Currency)) && a.Months >= 0 && a.Months <= 120 && a.Notice >= 1 && a.Notice <= 180 &&
		clean(a.URL, 500) && (a.URL == "" || strings.HasPrefix(a.URL, "https://"))
}

// Days until the renewal, counted in whole days of the calendar.
func (a Asset) Days(now time.Time) (int, bool) {
	at, e := time.Parse(day, a.RenewsOn)
	if e != nil {
		return 0, false
	}
	y, m, d := now.Date()
	return int(at.Sub(time.Date(y, m, d, 0, 0, 0, 0, time.UTC)).Hours() / 24), true
}

// Due tells whether the administrator should hear about it. Something that
// renews by itself only matters when that did not happen in time.
func (a Asset) Due(now time.Time) bool {
	days, ok := a.Days(now)
	if !ok {
		return false
	}
	if a.Auto {
		return a.CheckedAt != nil && days <= 3
	}
	return days <= a.Notice
}

// Next is the date of the following payment.
func (a Asset) Next() string {
	at, e := time.Parse(day, a.RenewsOn)
	if e != nil || a.Months == 0 {
		return a.RenewsOn
	}
	first := time.Date(at.Year(), at.Month()+time.Month(a.Months), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(max(a.Anchor, at.Day()), last)-1).Format(day)
}
