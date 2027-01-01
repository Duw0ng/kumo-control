package remote

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

const (
	labelDepends = "com.docker.compose.depends_on"
	labelOneOff  = "com.docker.compose.oneoff"
)

// dependencies reads "db:service_healthy:false,cache:service_started:true".
func dependencies(label string) map[string]string {
	out := map[string]string{}
	for _, item := range strings.Split(label, ",") {
		parts := strings.Split(strings.TrimSpace(item), ":")
		if parts[0] == "" {
			continue
		}
		out[parts[0]] = "service_started"
		if len(parts) > 1 && parts[1] != "" {
			out[parts[0]] = parts[1]
		}
	}
	return out
}

func (d *dockerClient) project(ctx context.Context, name string) ([]model.ProjectContainer, error) {
	if name == "" {
		return nil, errors.New("project required")
	}
	filter, _ := json.Marshal(map[string][]string{"label": {labelProject + "=" + name}})
	var raw []struct {
		ID     string
		Labels map[string]string
	}
	if e := d.json(ctx, d.api+"/containers/json?all=1&filters="+url.QueryEscape(string(filter)), &raw); e != nil {
		return nil, e
	}
	out := []model.ProjectContainer{}
	for _, c := range raw {
		// Do not depend on the filter alone to decide what may be stopped.
		if ValidContainerID(c.ID) && c.Labels[labelProject] == name {
			out = append(out, model.ProjectContainer{ID: c.ID, Service: cleanReason(c.Labels[labelService]), DependsOn: dependencies(c.Labels[labelDepends]), OneOff: strings.EqualFold(c.Labels[labelOneOff], "true"), Source: composeSource(c.Labels)})
		}
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	failures := make([]error, len(out))
	for i := range out {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			out[i].State, failures[i] = d.inspect(ctx, out[i].ID)
		}()
	}
	wg.Wait()
	return out, errors.Join(failures...)
}

func (m SSH) short(ctx context.Context, s model.Server, key []byte, run func(*dockerClient) error) error {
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
	return run(d)
}

// Project reads the containers of a Compose project with their state.
func (m SSH) Project(ctx context.Context, s model.Server, key []byte, name string) (out []model.ProjectContainer, e error) {
	e = m.short(ctx, s, key, func(d *dockerClient) error { out, e = d.project(ctx, name); return e })
	return out, e
}

// Inventory lists images, volumes and networks. Read-only.
func (m SSH) Inventory(ctx context.Context, s model.Server, key []byte) (out model.Inventory, e error) {
	e = m.short(ctx, s, key, func(d *dockerClient) error { out, e = d.inventory(ctx); return e })
	return out, e
}

// VolumeSizes asks Docker to measure every local volume, which reads the whole
// directory tree of each one and can take minutes.
func (m SSH) VolumeSizes(ctx context.Context, s model.Server, key []byte) (sizes map[string]int64, e error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	e = m.stream(ctx, s, key, func(ctx context.Context, d *dockerClient) error { sizes, e = d.volumeSizes(ctx); return e })
	return sizes, e
}
