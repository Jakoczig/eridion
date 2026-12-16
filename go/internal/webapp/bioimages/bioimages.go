// Package bioimages resolves the species photographs the original DAEDALUS
// Biologicals page showed: codex-images.json from the pinned original (a
// verbatim copy of src/service/lib/codex-images.json, kept identical by a
// test). The images are hosted by Canonn, so a display loads them from
// Canonn's storage; callers offer them only while the commander allows
// Canonn reads, and pages fall back to the original placeholder icon.
package bioimages

import (
	_ "embed"
	"encoding/json"
	"net/url"
	"sort"
	"strings"
	"sync"
)

//go:embed codex-images.json
var raw []byte

var (
	once   sync.Once
	byName map[string]string
	names  []string
)

const allowedPrefix = "https://storage.googleapis.com/canonn-downloads/"

func load() {
	byName = map[string]string{}
	var all map[string]string
	if json.Unmarshal(raw, &all) != nil {
		return
	}
	for name, u := range all {
		parsed, err := url.Parse(u)
		if err != nil || !strings.HasPrefix(u, allowedPrefix) || parsed.Scheme != "https" {
			continue
		}
		byName[name] = u
		names = append(names, name)
	}
	sort.Strings(names)
}

// URL returns the image for a variant, else the first variant of the
// species, else the first species of the genus, in the original's order of
// preference ("" when none). Names are the game's localised labels.
func URL(variant, species, genus string) string {
	once.Do(load)
	if u := byName[variant]; variant != "" && u != "" {
		return u
	}
	if species != "" {
		if u := byName[species]; u != "" {
			return u
		}
		for _, n := range names {
			if strings.HasPrefix(n, species+" - ") {
				return byName[n]
			}
		}
	}
	if genus != "" {
		for _, n := range names {
			if strings.HasPrefix(n, genus+" ") {
				return byName[n]
			}
		}
	}
	return ""
}
