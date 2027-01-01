package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/update"
)

// releaseManifest describes a folder of files. Everything in it comes from the
// code, so that two computers that build the same version make the same text:
// that is what the maintainer compares before signing (docs/releases.md).
func releaseManifest(dir, version, changelog, commit string) error {
	text, e := os.ReadFile(changelog)
	if e != nil {
		return e
	}
	notes, at, e := section(strings.ReplaceAll(string(text), "\r\n", "\n"), version)
	if e != nil {
		return e
	}
	raw, e := update.Describe(dir, version, commit, notes, at)
	if e != nil {
		return e
	}
	return os.WriteFile(filepath.Join(dir, update.ManifestName), raw, 0o644)
}

var day = regexp.MustCompile(`^\D*(\d{4}-\d{2}-\d{2})`)

// section takes one version out of the changelog, with its date.
func section(text, version string) (string, time.Time, error) {
	_, rest, ok := strings.Cut(text, "## ["+version+"]")
	title, rest, _ := strings.Cut(rest, "\n")
	found := day.FindStringSubmatch(title)
	if !ok || found == nil {
		return "", time.Time{}, errors.New("the changelog has no dated section for " + version)
	}
	at, e := time.Parse(time.DateOnly, found[1])
	rest, _, _ = strings.Cut(rest, "\n## [")
	if rest = strings.TrimSpace(rest); len(rest) > 20000 {
		rest = rest[:20000]
	}
	return strings.ToValidUTF8(rest, ""), at, e
}
