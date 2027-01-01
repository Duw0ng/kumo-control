package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
)

var (
	ErrInUse        = errors.New("a container uses it")
	ErrRunning      = errors.New("the container is not stopped")
	ErrBuiltIn      = errors.New("this network belongs to Docker")
	ErrNameMismatch = errors.New("type the exact name")
	ErrResource     = errors.New("it no longer exists")
)

// ChangeResource never forces: Docker's own refusals stand, and what is in use
// is looked up again just before removing. confirm is the name the
// administrator typed. It returns the name of what changed.
func (m SSH) ChangeResource(ctx context.Context, s model.Server, key []byte, c model.ResourceChange, confirm string) (name string, e error) {
	if !s.Control || !c.Valid() {
		return "", errors.New("change not allowed")
	}
	e = m.short(ctx, s, key, func(d *dockerClient) error { name, e = d.change(ctx, c, confirm); return e })
	return name, e
}

func (d *dockerClient) change(ctx context.Context, c model.ResourceChange, confirm string) (string, error) {
	send := func(method, path string, body any) error {
		r, e := d.send(ctx, method, d.api+path, body)
		if r != nil {
			r.Body.Close()
		}
		return e
	}
	if c.Action == "create" {
		body := map[string]any{"Name": c.Name}
		if c.Kind == "volume" {
			// Docker answers success for a volume that already exists.
			r, e := d.request(ctx, http.MethodGet, d.api+"/volumes/"+c.Name)
			if r != nil {
				r.Body.Close()
			}
			var refusal *DockerError
			if e == nil {
				return c.Name, &DockerError{Status: 409, Reason: "volume name already in use"}
			} else if !errors.As(e, &refusal) || refusal.Status != 404 {
				return c.Name, e
			}
		} else {
			body["Internal"], body["CheckDuplicate"] = c.Internal, true
		}
		return c.Name, send(http.MethodPost, "/"+c.Kind+"s/create", body)
	}
	if c.Kind == "container" {
		state, e := d.inspect(ctx, c.ID)
		switch {
		case e != nil:
			return "", e
		case state.Status != "exited" && state.Status != "created" && state.Status != "dead":
			return state.Name, ErrRunning
		case confirm != state.Name:
			return state.Name, ErrNameMismatch
		}
		return state.Name, send(http.MethodDelete, "/containers/"+c.ID, nil) // its volumes stay
	}
	all, e := d.inventory(ctx)
	if e != nil {
		return "", e
	}
	switch c.Kind {
	case "image":
		for _, i := range all.Images {
			if i.ID != c.ID {
				continue
			}
			name := strings.Join(i.Tags, ", ")
			if name == "" {
				name = strings.TrimPrefix(i.ID, "sha256:")[:12]
			}
			if len(i.UsedBy) > 0 {
				return name, ErrInUse
			}
			refs := i.Tags // an image with several names goes one name at a time
			if len(refs) == 0 {
				refs = []string{i.ID}
			}
			for _, ref := range refs {
				if e := send(http.MethodDelete, "/images/"+(&url.URL{Path: ref}).EscapedPath(), nil); e != nil {
					return name, e
				}
			}
			return name, nil
		}
	case "volume":
		for _, v := range all.Volumes {
			if v.Name != c.ID {
				continue
			}
			if len(v.UsedBy) > 0 {
				return v.Name, ErrInUse
			}
			if confirm != v.Name {
				return v.Name, ErrNameMismatch
			}
			return v.Name, send(http.MethodDelete, "/volumes/"+v.Name, nil)
		}
	case "network":
		for _, n := range all.Networks {
			if n.ID != c.ID {
				continue
			}
			if n.BuiltIn {
				return n.Name, ErrBuiltIn
			}
			switch c.Action {
			case "remove":
				if len(n.UsedBy) > 0 {
					return n.Name, ErrInUse
				}
				return n.Name, send(http.MethodDelete, "/networks/"+n.ID, nil)
			case "disconnect":
				if confirm != c.Container {
					return n.Name, ErrNameMismatch
				}
			}
			return n.Name + " " + c.Container, send(http.MethodPost, "/networks/"+n.ID+"/"+c.Action, map[string]any{"Container": c.Container})
		}
	}
	return "", ErrResource
}

func (d *dockerClient) send(ctx context.Context, method, path string, body any) (*http.Response, error) {
	if body == nil {
		return d.request(ctx, method, path)
	}
	raw, e := json.Marshal(body)
	if e != nil {
		return nil, e
	}
	return d.do(ctx, method, path, bytes.NewReader(raw))
}
