// Package monitor samples opted-in servers in the background, checks web
// addresses, and turns lasting problems into alerts.
package monitor

import (
	"fmt"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
)

type key struct{ kind, target string }

// verdict says what a sample proves about a condition. A condition that is
// neither bad enough to open nor good enough to close is not in the result.
type verdict struct {
	open  bool
	value string
}

// tracker counts consecutive samples, so a brief peak does not raise an alert.
type tracker struct {
	streak   map[key]int
	expected map[string]bool // containers seen running
}

func newTracker() *tracker {
	return &tracker{streak: map[key]int{}, expected: map[string]bool{}}
}

// count returns true once the condition has held for enough samples in a row.
func (t *tracker) count(k key, bad bool, enough int) bool {
	if !bad {
		delete(t.streak, k)
		return false
	}
	t.streak[k]++
	return t.streak[k] >= enough
}

// level opens at high after some samples and closes only below low, so a value
// that hovers around the limit does not open and close repeatedly.
func (t *tracker) level(out map[key]verdict, kind string, value, high, low float64, enough int, unit string) {
	k := key{kind: kind}
	if t.count(k, value >= high, enough) {
		out[k] = verdict{true, fmt.Sprintf("%.0f%s", value, unit)}
	} else if value < low {
		out[k] = verdict{}
	}
}

func share(u *model.Usage) (float64, bool) {
	if u == nil || u.Total == 0 {
		return 0, false
	}
	return float64(u.Used) / float64(u.Total) * 100, true
}

// observe evaluates one sample. onPurpose tells whether Kumo stopped a
// container; known lists the container alerts now open.
func (t *tracker) observe(s model.LiveSample, known []key, onPurpose func(name string) bool) map[key]verdict {
	out := map[key]verdict{{kind: model.AlertUnreachable}: {}}
	delete(t.streak, key{kind: model.AlertUnreachable})
	if v, ok := share(s.Metrics.Disk); ok {
		t.level(out, model.AlertDisk, v, 90, 85, 1, "%")
	}
	if v, ok := share(s.Metrics.Memory); ok {
		t.level(out, model.AlertMemory, v, 95, 90, 5, "%")
	}
	if s.Metrics.CPU != nil {
		t.level(out, model.AlertCPU, *s.Metrics.CPU, 95, 80, 10, "%")
	}
	if s.Metrics.Temperature != nil {
		t.level(out, model.AlertHot, *s.Metrics.Temperature, 85, 75, 3, " °C")
	}
	// Only the last run counts: one that works closes the alert.
	told := map[string]bool{}
	for _, x := range s.Metrics.Tasks {
		k := key{model.AlertTask, x.Name}
		told[x.Name] = true
		if x.Code != 0 {
			out[k] = verdict{true, fmt.Sprintf("%d", x.Code)}
		} else if !out[k].open {
			out[k] = verdict{}
		}
	}
	for _, k := range known {
		if k.kind == model.AlertTask && s.Metrics.Tasks != nil && !told[k.target] {
			out[k] = verdict{} // deleted, paused or renamed
		}
	}
	if s.States == nil {
		return out // Docker did not answer; containers are neither fine nor down
	}
	present := map[string]bool{}
	for _, c := range s.States {
		present[c.Name] = true
		down, sick, loop := key{model.AlertDown, c.Name}, key{model.AlertUnhealthy, c.Name}, key{model.AlertRestarting, c.Name}
		active := c.State == "running" || c.State == "paused"
		if active {
			t.expected[c.Name] = true
			out[down] = verdict{}
		}
		// A clean exit (code 0) is how jobs end and how a well-behaved program
		// answers a manual stop. It is not reported.
		failed := (c.State == "exited" || c.State == "dead") && !strings.HasPrefix(c.Status, "Exited (0)")
		if !active && !failed && c.State != "restarting" {
			delete(t.expected, c.Name)
		}
		if t.count(down, failed && t.expected[c.Name], 2) {
			if onPurpose(c.Name) {
				delete(t.expected, c.Name)
				delete(t.streak, down)
			} else {
				out[down] = verdict{true, c.Status}
			}
		}
		if t.count(sick, strings.Contains(c.Status, "(unhealthy)"), 3) {
			out[sick] = verdict{true, c.Status}
		} else if !strings.Contains(c.Status, "(unhealthy)") {
			out[sick] = verdict{}
		}
		if t.count(loop, c.State == "restarting", 3) {
			out[loop] = verdict{true, c.Status}
		} else if active {
			// Between two crashes it looks healthy for a moment.
			out[loop] = verdict{}
		}
	}
	for name := range t.expected {
		if !present[name] {
			delete(t.expected, name)
		}
	}
	for _, k := range known {
		if k.kind != model.AlertTask && k.target != "" && !present[k.target] {
			out[k] = verdict{} // the container was removed
		}
	}
	return out
}

// failed records that the server could not be sampled.
func (t *tracker) failed(reason string) map[key]verdict {
	k := key{kind: model.AlertUnreachable}
	if t.count(k, true, 3) {
		return map[key]verdict{k: {true, reason}}
	}
	return nil
}
