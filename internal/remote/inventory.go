package remote

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func (d *dockerClient) inventory(ctx context.Context) (model.Inventory, error) {
	out := model.Inventory{Images: []model.Image{}, Volumes: []model.Volume{}, Networks: []model.NetworkInfo{}}
	var containers []struct {
		ID, ImageID string
		Names       []string
		Mounts      []struct{ Type, Name string }
		// Keyed by network name.
		NetworkSettings struct{ Networks map[string]struct{} }
	}
	if e := d.json(ctx, d.api+"/containers/json?all=1", &containers); e != nil {
		return out, e
	}
	images, volumes, networks := map[string][]string{}, map[string][]string{}, map[string][]string{}
	for _, c := range containers {
		name := c.ID[:min(12, len(c.ID))]
		if len(c.Names) > 0 {
			name = cleanReason(strings.TrimPrefix(c.Names[0], "/"))
		}
		images[c.ImageID] = append(images[c.ImageID], name)
		for _, m := range c.Mounts {
			// The same volume can be mounted twice in one container.
			if m.Type == "volume" && !slices.Contains(volumes[m.Name], name) {
				volumes[m.Name] = append(volumes[m.Name], name)
			}
		}
		for n := range c.NetworkSettings.Networks {
			networks[n] = append(networks[n], name)
		}
	}
	users := func(m map[string][]string, key string) []string {
		list := append([]string{}, m[key]...)
		sort.Strings(list)
		return list
	}

	var rawImages []struct {
		ID       string `json:"Id"`
		RepoTags []string
		Size     int64
		Created  int64
	}
	if e := d.json(ctx, d.api+"/images/json", &rawImages); e != nil {
		return out, e
	}
	for _, i := range rawImages {
		image := model.Image{ID: cleanReason(i.ID), Tags: []string{}, Size: i.Size, CreatedAt: time.Unix(i.Created, 0).UTC(), UsedBy: users(images, i.ID)}
		for _, tag := range i.RepoTags {
			if tag != "<none>:<none>" {
				image.Tags = append(image.Tags, cleanReason(tag))
			}
		}
		out.Images = append(out.Images, image)
	}
	sort.SliceStable(out.Images, func(i, j int) bool { return out.Images[i].Size > out.Images[j].Size })

	var rawVolumes struct {
		Volumes []struct {
			Name, Driver, CreatedAt string
			Labels                  map[string]string
		}
	}
	if e := d.json(ctx, d.api+"/volumes", &rawVolumes); e != nil {
		return out, e
	}
	for _, v := range rawVolumes.Volumes {
		out.Volumes = append(out.Volumes, model.Volume{Name: cleanReason(v.Name), Driver: cleanReason(v.Driver), CreatedAt: v.CreatedAt, Project: cleanReason(v.Labels[labelProject]), Anonymous: anonymousVolume.MatchString(v.Name), UsedBy: users(volumes, v.Name)})
	}
	sort.Slice(out.Volumes, func(i, j int) bool { return out.Volumes[i].Name < out.Volumes[j].Name })

	var rawNetworks []struct {
		ID       string `json:"Id"`
		Name     string
		Driver   string
		Internal bool
		Labels   map[string]string
	}
	if e := d.json(ctx, d.api+"/networks", &rawNetworks); e != nil {
		return out, e
	}
	for _, n := range rawNetworks {
		out.Networks = append(out.Networks, model.NetworkInfo{ID: cleanReason(n.ID), Name: cleanReason(n.Name), Driver: cleanReason(n.Driver), Internal: n.Internal, BuiltIn: n.Name == "bridge" || n.Name == "host" || n.Name == "none", Project: cleanReason(n.Labels[labelProject]), UsedBy: users(networks, n.Name)})
	}
	sort.Slice(out.Networks, func(i, j int) bool { return out.Networks[i].Name < out.Networks[j].Name })
	return out, nil
}

// volumeSizes leaves out volumes Docker cannot measure. The request uses an API
// version no newer than 1.44, whose response format is the one decoded here.
func (d *dockerClient) volumeSizes(ctx context.Context) (map[string]int64, error) {
	api := d.api
	if minor, e := strconv.Atoi(strings.TrimPrefix(api, "/v1.")); e == nil && minor > 44 {
		api = "/v1.44"
	}
	var raw struct {
		Volumes []struct {
			Name      string
			UsageData *struct{ Size int64 }
		}
	}
	if e := d.json(ctx, api+"/system/df?type=volume", &raw); e != nil {
		return nil, e
	}
	sizes := map[string]int64{}
	for _, v := range raw.Volumes {
		if v.UsageData != nil && v.UsageData.Size >= 0 {
			sizes[cleanReason(v.Name)] = v.UsageData.Size
		}
	}
	return sizes, nil
}
