package main

import (
	"encoding/json"
	"log"
	"os"
	"regexp"
)

// App is something the owner can open remotely. Only apps on this list can be
// launched: the dashboard sends an id, never a path, so a compromised account
// cannot run arbitrary programs.
type App struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Path string   `json:"path"`
	Args []string `json:"args,omitempty"`
}

type AppInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var validAppID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)

// loadApps returns the built-in apps plus any in apps.json, e.g.
//
//	[{"id": "spotify", "name": "Spotify", "path": "C:\\Users\\me\\AppData\\Roaming\\Spotify\\Spotify.exe"}]
func loadApps(p Paths, builtin []App) []App {
	apps := append([]App(nil), builtin...)
	b, err := os.ReadFile(p.Apps)
	if err != nil {
		return apps
	}
	var extra []App
	if err := json.Unmarshal(b, &extra); err != nil {
		log.Printf("ignoring %s: %v", p.Apps, err)
		return apps
	}
	seen := map[string]bool{}
	for _, a := range apps {
		seen[a.ID] = true
	}
	for _, a := range extra {
		if !validAppID.MatchString(a.ID) || a.Path == "" || a.Name == "" || seen[a.ID] {
			log.Printf("ignoring app entry %+v (needs unique lowercase id, name and path)", a)
			continue
		}
		seen[a.ID] = true
		apps = append(apps, a)
	}
	return apps
}

func appInfos(apps []App) []AppInfo {
	out := make([]AppInfo, 0, len(apps))
	for _, a := range apps {
		out = append(out, AppInfo{ID: a.ID, Name: a.Name})
	}
	return out
}
