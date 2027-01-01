package remote

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func testDocker(t *testing.T, h http.HandlerFunc) *dockerClient {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("mutation sent: %s", r.Method)
		}
		h(w, r)
	}))
	t.Cleanup(s.Close)
	return &dockerClient{api: "/v1.47", http: &http.Client{Transport: rewriteTransport{strings.TrimPrefix(s.URL, "http://")}}}
}

func frame(text string) string {
	h := make([]byte, 8)
	h[0] = 1
	binary.BigEndian.PutUint32(h[4:], uint32(len(text)))
	return string(h) + text
}

func TestWatchUsage(t *testing.T) {
	busy, stopping := strings.Repeat("a", 64), strings.Repeat("b", 64)
	var round atomic.Uint64
	d := testDocker(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/containers/json"):
			round.Add(1)
			fmt.Fprintf(w, `[{"Id":%q,"State":"running"},{"Id":%q,"State":"running"},{"Id":"../bad","State":"running"}]`, busy, stopping)
		case strings.Contains(r.URL.Path, stopping):
			w.WriteHeader(404)
		default:
			if r.URL.Query().Get("stream") != "false" {
				t.Error("stats must not stream")
			}
			n := round.Load()
			fmt.Fprintf(w, `{"cpu_stats":{"cpu_usage":{"total_usage":%d},"system_cpu_usage":%d},"memory_stats":{"usage":1000,"limit":4000,"stats":{"inactive_file":300}}}`, n*25, n*100)
		}
	})
	enough := errors.New("enough")
	var got [][]model.ContainerUsage
	host := func() (model.Metrics, error) { return model.Metrics{Cores: 2}, nil }
	e := watchUsage(context.Background(), d, host, time.Millisecond, func(u model.LiveSample) error {
		if u.Metrics.Cores != 2 {
			t.Error("server metrics missing")
		}
		if got = append(got, u.Containers); len(got) == 2 {
			return enough
		}
		return nil
	})
	if !errors.Is(e, enough) || len(got[0]) != 1 || len(got[1]) != 1 {
		t.Fatal(got, e)
	}
	if got[0][0].CPU != nil || got[1][0].CPU == nil || *got[1][0].CPU != 25 {
		t.Fatalf("CPU needs two samples: %+v %+v", got[0][0], got[1][0])
	}
	if got[1][0].Memory != 700 || got[1][0].Limit != 4000 {
		t.Fatalf("%+v", got[1][0])
	}
}

func TestCPUShareAfterRestart(t *testing.T) {
	if cpuShare(cpuCounter{500, 1000}, cpuCounter{10, 1100}) != nil || cpuShare(cpuCounter{5, 100}, cpuCounter{5, 100}) != nil {
		t.Fatal("reset or repeated counters must give no value")
	}
}

func TestFollowLogsContinuesAfterRestart(t *testing.T) {
	id := strings.Repeat("a", 64)
	var logs, inspections atomic.Int32
	d := testDocker(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/logs") {
			q := r.URL.Query()
			switch logs.Add(1) {
			case 1:
				if q.Get("tail") != "200" || q.Get("follow") != "1" || q.Get("since") != "" {
					t.Error(q)
				}
				io.WriteString(w, frame("first run\n"))
			case 2:
				if q.Get("since") != "1767225660" || q.Get("tail") != "all" {
					t.Error("old lines would be repeated:", q)
				}
				io.WriteString(w, frame("second run\n"))
			default:
				w.WriteHeader(404)
			}
			return
		}
		// Two reads at the start, then: still running, stopped twice, new run.
		n := inspections.Add(1)
		status, started := "running", "2026-01-01T00:00:00Z"
		if n == 4 || n == 5 {
			status = "exited"
		}
		if n > 5 {
			started = "2026-01-01T00:01:00.5Z"
		}
		if n > 6 {
			w.WriteHeader(404)
			return
		}
		fmt.Fprintf(w, `{"Name":"/x","State":{"Status":%q,"Running":%t,"StartedAt":%q}}`, status, status == "running", started)
	})
	var text strings.Builder
	e := d.followLogs(context.Background(), id, time.Millisecond, func(b []byte) error { text.Write(b); return nil }, func(s string) error { text.WriteString("[" + s + "]"); return nil })
	if !errors.Is(e, ErrGone) || text.String() != "first run\n[waiting][resumed]second run\n" {
		t.Fatalf("%q %v", text.String(), e)
	}
}

func TestFollowLogsReportsLostStream(t *testing.T) {
	d := testDocker(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/logs") {
			io.WriteString(w, `{"Name":"/x","State":{"Status":"running","Running":true,"StartedAt":"same"}}`)
		}
	})
	e := d.followLogs(context.Background(), strings.Repeat("a", 64), time.Millisecond, func([]byte) error { return nil }, func(string) error { return nil })
	if !errors.Is(e, ErrRemote) {
		t.Fatal(e)
	}
}

func TestDemuxReader(t *testing.T) {
	stream := frame("hola ") + frame("") + frame("ñandú\n")
	got, e := io.ReadAll(&demuxReader{r: iotest.OneByteReader(strings.NewReader(stream))})
	if e != nil || string(got) != "hola ñandú\n" {
		t.Fatal(string(got), e)
	}
	if _, e = io.ReadAll(&demuxReader{r: strings.NewReader(stream[:10])}); !errors.Is(e, io.ErrUnexpectedEOF) {
		t.Fatal("cut frame accepted", e)
	}
	if _, e = io.ReadAll(&demuxReader{r: strings.NewReader("plain text without headers")}); e == nil {
		t.Fatal("invalid header accepted")
	}
}
