package model

import "testing"

func TestContainerKind(t *testing.T) {
	for image, want := range map[string]string{
		"postgres:16-alpine":                                    KindDatabase,
		"postgres@sha256:abc":                                   KindDatabase,
		"docker.io/library/redis:7":                             KindDatabase,
		"registry.gitlab.com/crafty-controller/crafty-4:latest": KindGame,
		"itzg/minecraft-server":                                 KindGame,
		"caddy:2-alpine":                                        KindProxy,
		"localhost:5000/my_nginx":                               KindProxy,
		"bitnami/postgres-exporter":                             "",
		"minecraft-bot":                                         "",
		"mongo-express":                                         "",
		"ubuntu-ai-service":                                     "",
		"redis.example.com/shop":                                "",
		"sha256:0123":                                           "",
		"":                                                      "",
	} {
		if got := ContainerKind(image); got != want {
			t.Errorf("%q: got %q want %q", image, got, want)
		}
	}
}

func TestIsProtected(t *testing.T) {
	choices := map[string]bool{"db": false, "web": true}
	if IsProtected(choices, "db", "postgres") || !IsProtected(choices, "web", "caddy") {
		t.Fatal("the administrator's choice must win")
	}
	if !IsProtected(nil, "other", "postgres") || IsProtected(nil, "web", "caddy") {
		t.Fatal("wrong default")
	}
}
