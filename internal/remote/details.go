package remote

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
)

const (
	labelProject = "com.docker.compose.project"
	labelService = "com.docker.compose.service"
	labelFiles   = "com.docker.compose.project.config_files"
	labelDir     = "com.docker.compose.project.working_dir"
)

// Docker names anonymous volumes with 64 hexadecimal characters.
var anonymousVolume = regexp.MustCompile("^[a-f0-9]{64}$")

// details reads configuration that explains how a container behaves and where
// its data lives. It only sends a GET and decodes an explicit set of fields.
func (d *dockerClient) details(ctx context.Context, id string) (model.ContainerDetails, error) {
	var out model.ContainerDetails
	if !ValidContainerID(id) {
		return out, errors.New("invalid container ID")
	}
	var spec struct {
		Name, Created string
		Config        struct {
			Image       string
			StopTimeout *int
			Labels      map[string]string
		}
		State struct {
			Status string
			Health *struct{ Status string }
		}
		HostConfig struct {
			Privileged    bool
			RestartPolicy struct{ Name string }
		}
		Mounts []struct {
			Type, Name, Source, Destination string
			RW                              bool
		}
		NetworkSettings struct {
			Networks map[string]*struct{ IPAddress string }
		}
	}
	if e := d.json(ctx, d.api+"/containers/"+id+"/json", &spec); e != nil {
		return out, e
	}
	if spec.State.Status == "" {
		return out, ErrRemote
	}
	labels := spec.Config.Labels
	out = model.ContainerDetails{
		Name: cleanReason(strings.TrimPrefix(spec.Name, "/")), Image: cleanReason(spec.Config.Image), CreatedAt: spec.Created,
		Status: spec.State.Status, RestartPolicy: spec.HostConfig.RestartPolicy.Name, StopTimeout: spec.Config.StopTimeout,
		Privileged: spec.HostConfig.Privileged, Mounts: []model.Mount{}, Networks: []model.Network{}, ComposeFiles: []string{},
		Project: cleanReason(labels[labelProject]), Service: cleanReason(labels[labelService]), ComposeDirectory: cleanReason(labels[labelDir]),
	}
	if out.RestartPolicy == "" {
		out.RestartPolicy = "no"
	}
	if h := spec.State.Health; h != nil && h.Status != "none" {
		out.Health = h.Status
	}
	for _, file := range strings.Split(labels[labelFiles], ",") {
		if file = cleanReason(file); file != "" {
			out.ComposeFiles = append(out.ComposeFiles, file)
		}
	}
	for _, m := range spec.Mounts {
		if strings.HasSuffix(m.Source, "/docker.sock") {
			out.DockerSocket = true
		}
		out.Mounts = append(out.Mounts, model.Mount{Type: m.Type, Name: cleanReason(m.Name), Source: cleanReason(m.Source), Destination: cleanReason(m.Destination), ReadOnly: !m.RW, Anonymous: m.Type == "volume" && anonymousVolume.MatchString(m.Name)})
	}
	sort.Slice(out.Mounts, func(i, j int) bool { return out.Mounts[i].Destination < out.Mounts[j].Destination })
	for name, n := range spec.NetworkSettings.Networks {
		network := model.Network{Name: cleanReason(name)}
		if n != nil {
			network.IP = n.IPAddress
		}
		out.Networks = append(out.Networks, network)
	}
	sort.Slice(out.Networks, func(i, j int) bool { return out.Networks[i].Name < out.Networks[j].Name })
	return out, nil
}

func (SSH) Details(ctx context.Context, s model.Server, key []byte, id string) (model.ContainerDetails, error) {
	if !ValidContainerID(id) {
		return model.ContainerDetails{}, errors.New("invalid container ID")
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return model.ContainerDetails{}, e
	}
	defer c.Close()
	d, e := newDocker(ctx, c.client)
	if e != nil {
		return model.ContainerDetails{}, e
	}
	defer d.close()
	return d.details(ctx, id)
}
