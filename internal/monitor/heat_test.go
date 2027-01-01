package monitor

import (
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func TestHeat(t *testing.T) {
	w := newTracker()
	see := func(degrees float64) (verdict, bool) {
		s := model.LiveSample{}
		if degrees > 0 {
			s.Metrics.Temperature = &degrees
		}
		v, ok := w.observe(s, nil, nil)[key{kind: model.AlertHot}]
		return v, ok
	}
	for i, x := range []struct {
		degrees   float64
		said, bad bool
	}{{0, false, false}, {60, true, false}, {90, false, false}, {91, false, false}, {92, true, true}, {80, false, false}, {74, true, false}} {
		v, ok := see(x.degrees)
		if ok != x.said || v.open != x.bad || v.open && v.value != "92 °C" {
			t.Errorf("%d: %+v %v", i, v, ok)
		}
	}
}

func TestTaskAlerts(t *testing.T) {
	w := newTracker()
	k := key{model.AlertTask, "copy"}
	see := func(known []key, states []model.TaskState) (verdict, bool) {
		s := model.LiveSample{States: []model.ContainerBrief{}}
		s.Metrics.Tasks = states
		v, ok := w.observe(s, known, nil)[k]
		return v, ok
	}
	if v, ok := see(nil, []model.TaskState{{Name: "copy", Code: 3}}); !ok || !v.open || v.value != "3" {
		t.Error(v, ok)
	}
	if v, ok := see([]key{k}, []model.TaskState{{Name: "copy"}}); !ok || v.open {
		t.Error("it works again", v, ok)
	}
	if v, ok := see([]key{k}, []model.TaskState{}); !ok || v.open {
		t.Error("deleted", v, ok)
	}
	if _, ok := see([]key{k}, nil); ok {
		t.Error("decided without having asked")
	}
}
