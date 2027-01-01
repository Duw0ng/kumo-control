package remote

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"golang.org/x/crypto/ssh"
)

var idPattern = regexp.MustCompile("^[a-f0-9]{64}$")
var versionPattern = regexp.MustCompile(`^1\.[0-9]{1,3}$`)

func ValidContainerID(s string) bool { return idPattern.MatchString(s) }
func validAction(a string) bool {
	return a == "start" || a == "stop" || a == "restart" || a == "pause" || a == "unpause"
}

type dockerClient struct {
	http         *http.Client
	transport    *http.Transport
	api, version string
}

func newDocker(ctx context.Context, sshClient *ssh.Client) (*dockerClient, error) {
	tr := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		// OpenSSH direct-streamlocal channel; no TCP Docker port and no remote shell.
		return sshClient.Dial("unix", "/var/run/docker.sock")
	}}
	d := &dockerClient{http: &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, transport: tr}
	var ver struct {
		APIVersion string
		Version    string
	}
	probe, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if e := d.json(probe, "/version", &ver); e != nil {
		d.close()
		if errors.Is(e, ErrDocker) && socketDenied(sshClient) {
			return nil, ErrDockerDenied
		}
		return nil, e
	}
	if !versionPattern.MatchString(ver.APIVersion) {
		d.close()
		return nil, ErrDocker
	}
	d.api = "/v" + ver.APIVersion
	d.version = ver.Version
	return d, nil
}

// socketDenied asks the host why the socket could not be opened. OpenSSH only
// reports a generic "open failed", which hides the most common setup mistake:
// an SSH account without permission on the Docker socket. Read-only check.
func socketDenied(client *ssh.Client) bool {
	session, e := client.NewSession()
	if e != nil {
		return false
	}
	defer session.Close()
	out, e := session.Output("test -S /var/run/docker.sock && ! test -w /var/run/docker.sock && echo denied")
	return e == nil && strings.TrimSpace(string(out)) == "denied"
}
func (d *dockerClient) close() { d.transport.CloseIdleConnections() }
func (d *dockerClient) request(ctx context.Context, method, path string) (*http.Response, error) {
	return d.do(ctx, method, path, nil)
}
func (d *dockerClient) do(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	req, e := http.NewRequestWithContext(ctx, method, "http://docker"+path, body)
	if e != nil {
		return nil, ErrRemote
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, e := d.http.Do(req)
	if e != nil {
		if timedOut(ctx, e) {
			return nil, ErrTimeout
		}
		reason := strings.ToLower(e.Error())
		if strings.Contains(reason, "permission denied") || strings.Contains(reason, "administratively prohibited") {
			return nil, ErrDockerDenied
		}
		return nil, ErrDocker
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		if resp.StatusCode == 304 {
			return nil, nil
		}
		var body struct{ Message string }
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		_ = json.Unmarshal(raw, &body)
		return nil, &DockerError{Status: resp.StatusCode, Reason: cleanReason(body.Message)}
	}
	return resp, nil
}
func (d *dockerClient) json(ctx context.Context, path string, target any) error {
	r, e := d.request(ctx, http.MethodGet, path)
	if e != nil {
		return e
	}
	if r == nil {
		return ErrRemote
	}
	defer r.Body.Close()
	b, e := io.ReadAll(io.LimitReader(r.Body, 8*1024*1024+1))
	if e != nil || len(b) > 8*1024*1024 {
		return ErrRemote
	}
	if e = json.Unmarshal(b, target); e != nil {
		return ErrRemote
	}
	return nil
}
func (d *dockerClient) containers(ctx context.Context) ([]model.Container, error) {
	var raw []struct {
		ID                   string
		Names                []string
		Image, State, Status string
		Ports                []rawPort
		Labels               map[string]string
	}
	if e := d.json(ctx, d.api+"/containers/json?all=1", &raw); e != nil {
		return nil, e
	}
	list := []model.Container{}
	for _, c := range raw {
		if !ValidContainerID(c.ID) {
			continue
		}
		name := c.ID[:12]
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		bindings := groupPorts(c.Ports)
		list = append(list, model.Container{ID: c.ID, Name: name, Image: c.Image, State: c.State, Status: c.Status, Ports: legacyPorts(bindings), PortBindings: bindings, Project: cleanReason(c.Labels[labelProject]), Service: cleanReason(c.Labels[labelService])})
	}
	return list, nil
}
func (d *dockerClient) action(ctx context.Context, id, action string) error {
	if !ValidContainerID(id) || !validAction(action) {
		return errors.New("invalid action")
	}
	path := d.api + "/containers/" + id + "/" + action
	// Never send a t override: Docker honors the container StopTimeout.
	r, e := d.request(ctx, http.MethodPost, path)
	if r != nil {
		r.Body.Close()
	}
	return e
}
func (d *dockerClient) logs(ctx context.Context, id string) (string, error) {
	var spec struct{ Config struct{ Tty bool } }
	if e := d.json(ctx, d.api+"/containers/"+id+"/json", &spec); e != nil {
		return "", e
	}
	r, e := d.request(ctx, http.MethodGet, d.api+"/containers/"+id+"/logs?stdout=1&stderr=1&timestamps=1&tail=200")
	if e != nil {
		return "", e
	}
	if r == nil {
		return "", ErrRemote
	}
	defer r.Body.Close()
	const max = 1024 * 1024
	b, e := io.ReadAll(io.LimitReader(r.Body, max+1))
	if e != nil {
		return "", ErrRemote
	}
	truncated := len(b) > max
	if truncated {
		b = b[:max]
	}
	var result string
	if spec.Config.Tty {
		result = string(b)
	} else {
		result, e = demux(b, truncated)
		if e != nil {
			return "", e
		}
	}
	if truncated {
		result += "\n[output limited to 1 MiB]"
	}
	return strings.ToValidUTF8(result, "�"), nil
}
func demux(b []byte, truncated bool) (string, error) {
	var out strings.Builder
	for len(b) > 0 {
		if len(b) < 8 {
			if truncated {
				break
			}
			return "", errors.New("invalid Docker log frame")
		}
		if b[0] != 1 && b[0] != 2 || b[1] != 0 || b[2] != 0 || b[3] != 0 {
			return "", errors.New("invalid Docker log stream")
		}
		n := int(binary.BigEndian.Uint32(b[4:8]))
		b = b[8:]
		if n > len(b) {
			if truncated {
				out.Write(b)
				break
			}
			return "", errors.New("incomplete Docker log frame")
		}
		out.Write(b[:n])
		b = b[n:]
	}
	return out.String(), nil
}

func (d *dockerClient) inspect(ctx context.Context, id string) (model.ContainerState, error) {
	var spec struct {
		Name   string
		Config struct {
			Image       string
			StopTimeout *int
		}
		State struct {
			Status                      string
			Running, Paused, Restarting bool
			StartedAt                   string
			ExitCode                    int
			OOMKilled                   bool
			Health                      *struct{ Status string }
		}
	}
	if !ValidContainerID(id) {
		return model.ContainerState{}, errors.New("invalid container ID")
	}
	if e := d.json(ctx, d.api+"/containers/"+id+"/json", &spec); e != nil {
		return model.ContainerState{}, e
	}
	if spec.State.Status == "" {
		return model.ContainerState{}, ErrRemote
	}
	health := ""
	if h := spec.State.Health; h != nil && h.Status != "none" {
		health = h.Status
	}
	return model.ContainerState{Health: health, Name: cleanReason(strings.TrimPrefix(spec.Name, "/")), Image: spec.Config.Image, StopTimeout: spec.Config.StopTimeout, Status: spec.State.Status, Running: spec.State.Running, Paused: spec.State.Paused, Restarting: spec.State.Restarting, StartedAt: spec.State.StartedAt, ExitCode: spec.State.ExitCode, OOMKilled: spec.State.OOMKilled}, nil
}
