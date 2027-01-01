package remote

import (
	"errors"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func TestJoinPlan(t *testing.T) {
	make := func(project, service, files string, networks ...string) proxyContainer {
		c := proxyContainer{ID: project + service, Names: []string{"/" + project + "-" + service + "-1"}, State: "running"}
		c.Labels = map[string]string{labelProject: project, labelService: service, labelConfigFiles: files}
		c.NetworkSettings.Networks = map[string]struct{ Gateway string }{}
		for _, n := range networks {
			c.NetworkSettings.Networks[n] = struct{ Gateway string }{}
		}
		return c
	}
	const one, two = "/x/compose.yaml", "/x/compose.yaml,/x/compose.override.yaml"
	caddy := make("web", "caddy", one, "other", "web_default")
	for name, c := range map[string]struct {
		others []proxyContainer
		want   error
	}{
		"free":              {[]proxyContainer{make("web", "page", one, "web_default")}, nil},
		"same service":      {[]proxyContainer{make("web", "app", one, "web_default")}, ErrJoinNames},
		"another network":   {[]proxyContainer{make("web", "app", one, "elsewhere")}, nil},
		"joined single":     {[]proxyContainer{make("blog", "app", two, "web_default")}, nil},
		"joined, two parts": {[]proxyContainer{make("blog", "app", two, "web_default"), make("blog", "db", two, "blog_default")}, ErrJoinNames},
		"my second service": {[]proxyContainer{make("mine", "db", one, "mine_default"), make("web", "db", one, "web_default")}, ErrJoinNames},
	} {
		p := proxy{Proxy: model.Proxy{Ready: true}, unit: &caddy, all: append([]proxyContainer{caddy, make("mine", "app", one, "mine_default")}, c.others...)}
		_, network, defaults, e := p.joinPlan("mine-app-1")
		if !errors.Is(e, c.want) || e == nil && (network != "web_default" || !defaults) {
			t.Error(name, network, defaults, e)
		}
	}
	host := caddy
	host.HostConfig.NetworkMode = "host"
	if _, _, _, e := (&proxy{Proxy: model.Proxy{Ready: true}, unit: &host}).joinPlan("x"); !errors.Is(e, ErrJoinNetwork) {
		t.Error(e)
	}
	text := overrideText("web_default", []string{"b", "a", "a"}, true)
	if m := joinMark.FindStringSubmatch(text); m == nil || m[1] != "web_default" || m[2] != "a,b" {
		t.Error(text)
	}
}

func TestSameSource(t *testing.T) {
	src := func(files ...string) model.ComposeSource {
		return model.ComposeSource{Dir: "/x", Files: files, EnvFiles: []string{}}
	}
	old, now := src("/x/compose.yaml"), src("/x/compose.yaml", "/x/compose.override.yaml")
	for _, pair := range [][2]model.ComposeSource{{old, now}, {now, old}, {now, now}} {
		if got, ok := sameSource(pair[0], pair[1]); !ok || len(got.Files) != 2 {
			t.Error(pair, got, ok)
		}
	}
	for _, other := range []model.ComposeSource{src("/y/compose.yaml"), src("/x/compose.yaml", "/x/prod.yaml"), src("/x/compose.yaml", "/y/compose.override.yaml")} {
		if _, ok := sameSource(old, other); ok {
			t.Error(other)
		}
	}
}
