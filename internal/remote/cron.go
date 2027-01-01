package remote

import (
	"strconv"
	"strings"
	"time"
)

var (
	cronMacros = map[string]string{"@hourly": "0 * * * *", "@daily": "0 0 * * *", "@midnight": "0 0 * * *", "@weekly": "0 0 * * 0", "@monthly": "0 0 1 * *", "@yearly": "0 0 1 1 *", "@annually": "0 0 1 1 *"}
	cronMonths = []string{"", "jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"}
	cronDays   = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}
)

// cronTime is a schedule of five fields, each one a set of values.
type cronTime struct {
	minute, hour, day, month, week uint64
	anyDay, anyWeek                bool
}

func cronField(text string, low, high int, names []string) (set uint64, ok bool) {
	value := func(s string) (int, bool) {
		for i, n := range names {
			if n != "" && strings.EqualFold(s, n) {
				return i, true
			}
		}
		if s == "" || len(s) > 2 || strings.Trim(s, "0123456789") != "" {
			return 0, false
		}
		n, _ := strconv.Atoi(s)
		return n, n >= low && n <= high
	}
	for _, part := range strings.Split(text, ",") {
		span, by, stepped := strings.Cut(part, "/")
		step := 1
		if stepped {
			n, e := strconv.Atoi(by)
			if e != nil || n < 1 || n > high || strings.Trim(by, "0123456789") != "" {
				return 0, false
			}
			step = n
		}
		a, b := low, high
		if span != "*" {
			from, to, ranged := strings.Cut(span, "-")
			if a, ok = value(from); !ok {
				return 0, false
			}
			b = a
			if ranged {
				if b, ok = value(to); !ok || b < a {
					return 0, false
				}
			} else if stepped {
				return 0, false // each cron reads "5/10" its own way
			}
		}
		for n := a; n <= b; n += step {
			set |= 1 << n
		}
	}
	return set, set != 0
}

func parseCron(text string) (c cronTime, ok bool) {
	if m := cronMacros[strings.ToLower(text)]; m != "" {
		text = m
	}
	f := strings.Fields(text)
	if len(f) != 5 {
		return c, false
	}
	var good [5]bool
	c.minute, good[0] = cronField(f[0], 0, 59, nil)
	c.hour, good[1] = cronField(f[1], 0, 23, nil)
	c.day, good[2] = cronField(f[2], 1, 31, nil)
	c.month, good[3] = cronField(f[3], 1, 12, cronMonths)
	c.week, good[4] = cronField(f[4], 0, 7, cronDays)
	if c.week&(1<<7) != 0 {
		c.week |= 1
	}
	// As cron does: a field that starts with * does not count as chosen.
	c.anyDay, c.anyWeek = f[2][0] == '*', f[4][0] == '*'
	return c, good == [5]bool{true, true, true, true, true}
}

// next finds the first time after t, or the zero time if there is none, like
// for the 31st of February.
func (c cronTime) next(t time.Time) time.Time {
	in := func(set uint64, n int) bool { return set&(1<<n) != 0 }
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	for range 366 * 8 { // the 29th of February may be eight years away
		byDay, byWeek := in(c.day, day.Day()), in(c.week, int(day.Weekday()))
		chosen := byDay && byWeek
		if !c.anyDay && !c.anyWeek {
			chosen = byDay || byWeek
		}
		if chosen && in(c.month, int(day.Month())) {
			for h := range 24 {
				if !in(c.hour, h) {
					continue
				}
				for m := range 60 {
					if !in(c.minute, m) {
						continue
					}
					x := time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, t.Location())
					if x.After(t) && x.Hour() == h {
						return x
					}
				}
			}
		}
		day = time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, t.Location())
	}
	return time.Time{}
}
