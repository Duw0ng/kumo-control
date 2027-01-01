package remote

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

// ErrGone means the followed container no longer exists.
var ErrGone = errors.New("container removed")

// States reported while following logs.
const (
	LogsWaiting = "waiting" // the container stopped; waiting for it to start
	LogsResumed = "resumed"
)

func (SSH) stream(ctx context.Context, s model.Server, key []byte, run func(context.Context, *dockerClient) error) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	c, e := connect(ctx, s, key)
	if e != nil {
		return e
	}
	defer c.Close()
	d, e := newDocker(ctx, c.client)
	if e != nil {
		return e
	}
	defer d.close()
	go keepAlive(ctx, c)
	return run(ctx, d)
}

// WatchUsage samples the server and every running container until ctx ends or
// emit fails. One SSH connection serves the whole watch.
func (SSH) WatchUsage(ctx context.Context, s model.Server, key []byte, every time.Duration, emit func(model.LiveSample) error) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	c, e := connect(ctx, s, key)
	if e != nil {
		return e
	}
	defer c.Close()
	go keepAlive(ctx, c)
	host := func() (model.Metrics, error) {
		out, e := c.command(metricCommand)
		return parseMetrics(out), e
	}
	d, e := newDocker(ctx, c.client)
	if e != nil {
		d = nil // a server without Docker still has its own numbers
	} else {
		defer d.close()
	}
	return watchUsage(ctx, d, host, every, emit)
}

// FollowLogs sends the last lines and then new output as it appears. When the
// container stops it waits, and continues with the next run.
func (m SSH) FollowLogs(ctx context.Context, s model.Server, key []byte, id string, out func([]byte) error, state func(string) error) error {
	if !ValidContainerID(id) {
		return errors.New("invalid container ID")
	}
	return m.stream(ctx, s, key, func(ctx context.Context, d *dockerClient) error {
		return d.followLogs(ctx, id, 3*time.Second, out, state)
	})
}

func pause(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

type cpuCounter struct{ used, system uint64 }

func watchUsage(ctx context.Context, d *dockerClient, host func() (model.Metrics, error), every time.Duration, emit func(model.LiveSample) error) error {
	previous := map[string]cpuCounter{}
	wait := min(every, time.Second) // the second sample already gives CPU
	var network *model.Traffic
	for {
		metrics, e := host()
		if e != nil {
			return e
		}
		// The whole time since the last sample says more than an instant.
		if longer := metrics.Network.Since(network); longer != nil {
			metrics.Network = longer
		}
		network = metrics.Network
		sample := model.LiveSample{Metrics: metrics}
		if d != nil {
			if sample.Containers, sample.States, previous, e = d.usage(ctx, previous); e != nil {
				return e
			}
		}
		if e = emit(sample); e != nil {
			return e
		}
		if e = pause(ctx, wait); e != nil {
			return e
		}
		wait = every
	}
}

func (d *dockerClient) usage(ctx context.Context, previous map[string]cpuCounter) ([]model.ContainerUsage, []model.ContainerBrief, map[string]cpuCounter, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var all []struct {
		ID, State, Status string
		Names             []string
	}
	if e := d.json(ctx, d.api+"/containers/json?all=1", &all); e != nil {
		return nil, nil, nil, e
	}
	states := []model.ContainerBrief{}
	usage, counters := []model.ContainerUsage{}, map[string]cpuCounter{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for _, c := range all {
		if !ValidContainerID(c.ID) {
			continue
		}
		brief := model.ContainerBrief{ID: c.ID, State: c.State, Status: cleanReason(c.Status)}
		if len(c.Names) > 0 {
			brief.Name = cleanReason(strings.TrimPrefix(c.Names[0], "/"))
		}
		states = append(states, brief)
		if c.State != "running" && c.State != "paused" && c.State != "restarting" {
			continue
		}
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			var raw rawStats
			// one-shot skips the second sample Docker would wait for.
			if d.json(ctx, d.api+"/containers/"+c.ID+"/stats?stream=false&one-shot=true", &raw) != nil {
				return // it may have stopped since the list; the next round tells
			}
			now := cpuCounter{raw.CPU.Usage.Total, raw.CPU.System}
			if now.system == 0 {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			usage = append(usage, model.ContainerUsage{ID: c.ID, CPU: cpuShare(previous[c.ID], now), Memory: raw.memory(), Limit: raw.Memory.Limit})
			counters[c.ID] = now
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, nil, nil, ErrTimeout
	}
	return usage, states, counters, nil
}

type rawStats struct {
	CPU struct {
		Usage struct {
			Total uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		System uint64 `json:"system_cpu_usage"`
	} `json:"cpu_stats"`
	Memory struct {
		Usage uint64            `json:"usage"`
		Limit uint64            `json:"limit"`
		Stats map[string]uint64 `json:"stats"`
	} `json:"memory_stats"`
}

// memory matches `docker stats`: file cache the kernel can drop at any time is
// not counted. The first name is cgroup v1, the second cgroup v2.
func (r rawStats) memory() uint64 {
	for _, name := range []string{"total_inactive_file", "inactive_file"} {
		if cache, ok := r.Memory.Stats[name]; ok {
			if cache < r.Memory.Usage {
				return r.Memory.Usage - cache
			}
			break
		}
	}
	return r.Memory.Usage
}

// cpuShare compares accumulated counters. A restart resets them, so a counter
// that went backwards gives no value instead of a wrong one.
func cpuShare(before, now cpuCounter) *float64 {
	if before.system == 0 || now.system <= before.system || now.used < before.used {
		return nil
	}
	share := min(float64(now.used-before.used)/float64(now.system-before.system)*100, 100)
	return &share
}

func (d *dockerClient) followLogs(ctx context.Context, id string, poll time.Duration, out func([]byte) error, state func(string) error) error {
	var spec struct{ Config struct{ Tty bool } }
	if e := d.json(ctx, d.api+"/containers/"+id+"/json", &spec); e != nil {
		return gone(e)
	}
	current, e := d.inspect(ctx, id)
	if e != nil {
		return gone(e)
	}
	query := url.Values{"stdout": {"1"}, "stderr": {"1"}, "timestamps": {"1"}, "follow": {"1"}, "tail": {"200"}}
	for {
		if e = d.copyLogs(ctx, id, query, spec.Config.Tty, out); e != nil {
			return gone(e)
		}
		// Docker ended the stream: normally because the container stopped.
		stalled, told := 0, false
		for {
			if e = pause(ctx, poll); e != nil {
				return e
			}
			next, e := d.inspect(ctx, id)
			if e != nil {
				return gone(e)
			}
			if next.StartedAt != current.StartedAt {
				current = next
				break
			}
			if next.Running {
				// Same run, no stream. Allow for the moment between the end of
				// the output and the state change, then report the loss.
				if stalled++; stalled > 2 {
					return ErrRemote
				}
				continue
			}
			if !told {
				told = true
				if e = state(LogsWaiting); e != nil {
					return e
				}
			}
		}
		if e = state(LogsResumed); e != nil {
			return e
		}
		query.Set("tail", "all")
		query.Set("since", current.StartedAt)
		if started, e := time.Parse(time.RFC3339Nano, current.StartedAt); e == nil {
			// Whole seconds: the first lines can be slightly older than StartedAt.
			// Every line carries its time, so a client can drop repeated ones.
			query.Set("since", strconv.FormatInt(started.Unix(), 10))
		}
	}
}

func gone(e error) error {
	var refusal *DockerError
	if errors.As(e, &refusal) && refusal.Status == http.StatusNotFound {
		return ErrGone
	}
	return e
}

func (d *dockerClient) copyLogs(ctx context.Context, id string, query url.Values, tty bool, out func([]byte) error) error {
	r, e := d.request(ctx, http.MethodGet, d.api+"/containers/"+id+"/logs?"+query.Encode())
	if e != nil {
		return e
	}
	if r == nil {
		return ErrRemote
	}
	defer r.Body.Close()
	var source io.Reader = r.Body
	if !tty {
		source = &demuxReader{r: r.Body}
	}
	buffer := make([]byte, 32*1024)
	for {
		n, e := source.Read(buffer)
		if n > 0 {
			if we := out(buffer[:n]); we != nil {
				return we
			}
		}
		if errors.Is(e, io.EOF) {
			return nil
		}
		if e != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return ErrRemote
		}
	}
}

// demuxReader removes Docker's 8-byte frame headers from a live stream.
type demuxReader struct {
	r    io.Reader
	left uint32
}

func (m *demuxReader) Read(p []byte) (int, error) {
	for m.left == 0 {
		var h [8]byte
		if _, e := io.ReadFull(m.r, h[:]); e != nil {
			return 0, e // io.EOF only between frames
		}
		if h[0] != 1 && h[0] != 2 || h[1] != 0 || h[2] != 0 || h[3] != 0 {
			return 0, errors.New("invalid Docker log stream")
		}
		m.left = binary.BigEndian.Uint32(h[4:])
	}
	if uint32(len(p)) > m.left {
		p = p[:m.left]
	}
	n, e := m.r.Read(p)
	m.left -= uint32(n)
	if e == io.EOF && m.left > 0 {
		e = io.ErrUnexpectedEOF
	}
	return n, e
}
