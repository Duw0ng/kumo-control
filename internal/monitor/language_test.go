package monitor

import (
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func TestEveryAlertHasThreeLanguages(t *testing.T) {
	for kind, texts := range kinds {
		for i, text := range texts {
			if text == "" {
				t.Errorf("%s has no text %d", kind, i)
			}
		}
	}
	a := model.Alert{Kind: model.AlertWeb, Target: "https://example.com", Value: "dns"}
	if got := Text("ja", "web", a, true); !strings.Contains(got, "名前が見つかりません") {
		t.Fatal(got)
	}
	if got := Text("ja", "web", a, false); !strings.Contains(got, "解決") {
		t.Fatal(got)
	}
	if Language("ja") != "ja" || Language("xx") != "en" {
		t.Fatal("languages")
	}
}
