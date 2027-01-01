package main

import "testing"

func TestRetentionDays(t *testing.T) {
	for raw, want := range map[string]int{"0": 0, "30": 30, "365": 365} {
		if n, e := retentionDays(raw); e != nil || n != want {
			t.Error(raw, n, e)
		}
	}
	for _, raw := range []string{"", "1", "29", "-5", "abc", "999999"} {
		if _, e := retentionDays(raw); e == nil {
			t.Error("accepted", raw)
		}
	}
}
