package model

import "strings"

// Container kinds are guessed from the image name only. They choose a default
// and the tone of the advice; the administrator can always override protection.
const (
	KindDatabase = "database"
	KindGame     = "game"
	KindProxy    = "proxy"
)

var kindWords = map[string]string{
	"postgres": KindDatabase, "postgresql": KindDatabase, "postgis": KindDatabase, "timescaledb": KindDatabase, "pgvector": KindDatabase,
	"mysql": KindDatabase, "mariadb": KindDatabase, "percona": KindDatabase, "mongo": KindDatabase, "mongodb": KindDatabase,
	"redis": KindDatabase, "valkey": KindDatabase, "influxdb": KindDatabase, "elasticsearch": KindDatabase, "opensearch": KindDatabase,
	"cassandra": KindDatabase, "clickhouse": KindDatabase, "couchdb": KindDatabase, "neo4j": KindDatabase, "mssql": KindDatabase,
	"crafty": KindGame, "minecraft": KindGame, "pterodactyl": KindGame, "valheim": KindGame, "terraria": KindGame, "palworld": KindGame, "factorio": KindGame,
	"caddy": KindProxy, "nginx": KindProxy, "traefik": KindProxy, "haproxy": KindProxy, "httpd": KindProxy, "envoy": KindProxy,
}

// Companion tools name the service they talk to but hold none of its data.
var companionWords = map[string]bool{"exporter": true, "express": true, "admin": true, "ui": true, "commander": true, "insight": true, "bot": true, "client": true, "proxy": true}

// ContainerKind returns a known kind, or "" when the image says nothing.
func ContainerKind(image string) string {
	image, _, _ = strings.Cut(strings.ToLower(image), "@")
	parts := strings.Split(image, "/")
	last := len(parts) - 1
	parts[last], _, _ = strings.Cut(parts[last], ":")
	if last > 0 && strings.ContainsAny(parts[0], ".:") {
		parts = parts[1:] // registry host
	}
	// The repository name is the best evidence, its owner comes second.
	for i := len(parts) - 1; i >= 0; i-- {
		words := strings.FieldsFunc(parts[i], func(r rune) bool { return r == '-' || r == '_' || r == '.' })
		kind := ""
		for _, w := range words {
			if companionWords[w] {
				return ""
			}
			if kind == "" {
				kind = kindWords[w]
			}
		}
		if kind != "" {
			return kind
		}
	}
	return ""
}

// IsProtected applies the administrator's choice for this container name, or
// protects databases, game servers and Kumo when nothing was chosen.
func IsProtected(choices map[string]bool, name, image string) bool {
	if choice, ok := choices[name]; ok {
		return choice
	}
	kind := ContainerKind(image)
	return kind == KindDatabase || kind == KindGame || strings.HasPrefix(image, HomeProject+":")
}
