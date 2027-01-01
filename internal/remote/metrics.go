package remote

import (
	"github.com/Duw0ng/kumo-control/internal/model"
	"strconv"
	"strings"
	"time"
)

func sections(input string) map[string]string {
	out := map[string]string{}
	var key string
	for _, line := range strings.Split(input, "\n") {
		if strings.HasPrefix(line, "@") {
			key = strings.TrimPrefix(line, "@")
			continue
		}
		if key != "" {
			out[key] += line + "\n"
		}
	}
	return out
}
func cpu(s string) (total, idle uint64, ok bool) {
	f := strings.Fields(s)
	if len(f) < 5 || f[0] != "cpu" {
		return 0, 0, false
	}
	// guest and guest_nice are already included in user and nice.
	for i := 1; i < len(f) && i <= 8; i++ {
		n, e := strconv.ParseUint(f[i], 10, 64)
		if e != nil {
			return 0, 0, false
		}
		total += n
		if i == 4 || i == 5 {
			idle += n
		}
	}
	return total, idle, true
}
func parseMetrics(input string) model.Metrics {
	p := sections(input)
	m := model.Metrics{Hostname: strings.TrimSpace(p["hostname"]), OS: "Linux", SampledAt: time.Now().UTC()}
	for _, l := range strings.Split(p["os"], "\n") {
		if strings.HasPrefix(l, "PRETTY_NAME=") {
			m.OS = strings.Trim(strings.TrimPrefix(l, "PRETTY_NAME="), "\"")
			break
		}
	}
	m.Cores, _ = strconv.Atoi(strings.TrimSpace(p["cores"]))
	a, ai, ao := cpu(p["cpu1"])
	b, bi, bo := cpu(p["cpu2"])
	if ao && bo && b > a && bi >= ai && bi-ai <= b-a {
		v := 100 * (1 - float64(bi-ai)/float64(b-a))
		m.CPU = &v
	}
	values := map[string]uint64{}
	for _, l := range strings.Split(p["mem"], "\n") {
		f := strings.Fields(l)
		if len(f) >= 2 {
			if n, e := strconv.ParseUint(f[1], 10, 64); e == nil {
				values[strings.TrimSuffix(f[0], ":")] = n
			}
		}
	}
	total, tok := values["MemTotal"]
	avail, aok := values["MemAvailable"]
	if tok && aok && total > 0 && avail <= total {
		m.Memory = &model.Usage{Used: (total - avail) * 1024, Total: total * 1024}
	}
	lines := strings.Split(strings.TrimSpace(p["disk"]), "\n")
	if len(lines) >= 2 {
		f := strings.Fields(lines[len(lines)-1])
		if len(f) >= 6 {
			total, e1 := strconv.ParseUint(f[1], 10, 64)
			used, e2 := strconv.ParseUint(f[2], 10, 64)
			if e1 == nil && e2 == nil && total > 0 && used <= total {
				m.Disk = &model.Usage{Used: used * 1024, Total: total * 1024}
			}
		}
	}
	if f := strings.Fields(p["uptime"]); len(f) > 0 {
		if u, e := strconv.ParseFloat(f[0], 64); e == nil && u >= 0 && u < 1e12 {
			m.Uptime = &u
		}
	}
	m.Temperature = temperature(p["temp"])
	states, asked := p["tasks"]
	m.Tasks = taskStates(states, asked)
	if after := traffic(p["net2"]); after != nil {
		m.Network = after.Since(traffic(p["net1"]))
	}
	return m
}

// temperature prefers the sensors of the processor; a board without them may
// still have one for the case.
func temperature(s string) *float64 {
	var processor, any float64
	for _, line := range strings.Split(s, "\n") {
		i := strings.LastIndexByte(line, ' ')
		if i < 0 {
			continue
		}
		milli, e := strconv.ParseFloat(line[i+1:], 64)
		degrees := milli / 1000
		if e != nil || degrees < 5 || degrees > 130 { // sensors not connected
			continue
		}
		any = max(any, degrees)
		name := strings.ToLower(line[:i])
		for _, word := range []string{"cpu", "x86_pkg", "coretemp", "k10temp", "zenpower", "soc"} {
			if strings.Contains(name, word) {
				processor = max(processor, degrees)
			}
		}
	}
	if processor == 0 {
		processor = any
	}
	if processor == 0 {
		return nil
	}
	return &processor
}

// traffic adds the real cards, or takes the way out when there are none.
func traffic(s string) *model.Traffic {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	up := strings.Fields(lines[0])
	if len(up) == 0 {
		return nil
	}
	var t model.Traffic
	var e error
	if t.At, e = strconv.ParseFloat(up[0], 64); e != nil {
		return nil
	}
	found := false
	for _, line := range lines[1:] {
		f := strings.Fields(line)
		if len(f) == 3 && f[0] == "route" && !found {
			f = f[1:]
		}
		if len(f) != 2 {
			continue
		}
		in, e1 := strconv.ParseFloat(f[0], 64)
		out, e2 := strconv.ParseFloat(f[1], 64)
		if e1 == nil && e2 == nil {
			t.In, t.Out, found = t.In+in, t.Out+out, true
		}
	}
	if !found {
		return nil
	}
	return &t
}
