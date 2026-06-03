// Package config implements file-backed credential + profile persistence for
// the radarr CLI. A "profile" is a connection to one Radarr instance: its base
// URL plus its API key. Most users have a single instance ("default"); the
// multi-profile machinery is here for people running more than one (e.g. a 4K
// instance alongside a 1080p one).
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Profile is a single Radarr connection. Both fields are required for any API
// call; an empty value triggers a 4-exit (auth) error at client construction.
type Profile struct {
	URL                        string `json:"url"`     // base URL, e.g. http://localhost:7878
	APIKey                     string `json:"api_key"` // Settings -> General -> Security -> API Key
	DefaultQualityProfile      string `json:"default_quality_profile,omitempty"`
	DefaultRootFolder          string `json:"default_root_folder,omitempty"`
	DefaultMinimumAvailability string `json:"default_minimum_availability,omitempty"`
}

// File is the on-disk shape of ~/.radarr/config.json.
type File struct {
	Active   string             `json:"active"`
	Profiles map[string]Profile `json:"profiles"`
}

// Resolved holds the connection chosen for this invocation, after applying the
// precedence rules in Resolve. Name is the profile it came from ("" when the
// connection was assembled purely from env vars / flags with no saved profile).
type Resolved struct {
	Name    string
	Profile Profile
	// Source records where each field ultimately came from, for `doctor`.
	URLSource    string
	APIKeySource string
}

// resolved is the package-global set by Resolve in PersistentPreRunE and read by
// the API client + doctor. Single invocation, single value — no locking needed.
var resolved Resolved

// Dir returns ~/.radarr, honoring $RADARR_CONFIG_DIR for tests/sandboxes.
func Dir() string {
	if d := os.Getenv("RADARR_CONFIG_DIR"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".radarr"
	}
	return filepath.Join(home, ".radarr")
}

// Path returns the absolute path to the config file.
func Path() string { return filepath.Join(Dir(), "config.json") }

// Load reads the config file. A missing file is not an error — it returns an
// empty File so first-run commands work.
func Load() (*File, error) {
	f := &File{Profiles: map[string]Profile{}}
	b, err := os.ReadFile(Path())
	if err != nil {
		if os.IsNotExist(err) {
			return f, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(b, f); err != nil {
		return nil, fmt.Errorf("config file %s is not valid JSON: %w", Path(), err)
	}
	if f.Profiles == nil {
		f.Profiles = map[string]Profile{}
	}
	return f, nil
}

// Save writes the config file atomically with mode 0600 (parent dir 0700).
func Save(f *File) error {
	dir := Dir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, Path())
}

// SetProfile creates or updates a named profile. If the file had no active
// profile yet, this one becomes active (so the first `auth add` is usable
// immediately without a separate `profile use`).
func SetProfile(f *File, name string, p Profile) {
	if f.Profiles == nil {
		f.Profiles = map[string]Profile{}
	}
	f.Profiles[name] = p
	if f.Active == "" {
		f.Active = name
	}
}

// DeleteProfile removes a profile. If it was active, the active pointer falls
// back to the alphabetically-first remaining profile (or "").
func DeleteProfile(f *File, name string) bool {
	if _, ok := f.Profiles[name]; !ok {
		return false
	}
	delete(f.Profiles, name)
	if f.Active == name {
		f.Active = ""
		names := ProfileNames(f)
		if len(names) > 0 {
			f.Active = names[0]
		}
	}
	return true
}

// ProfileNames returns the saved profile names, sorted.
func ProfileNames(f *File) []string {
	names := make([]string, 0, len(f.Profiles))
	for n := range f.Profiles {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Resolve applies precedence and stores the result for Resolved() to read:
//
//	--profile flag  (highest)
//	  > --account flag (alias for profile name; scaffold compatibility)
//	  > $RADARR_URL / $RADARR_API_KEY per-field env overrides
//	  > active profile (config "active")
//	  > profile named "default"
//
// A missing config file or unknown profile name is NOT a hard error here — the
// command may not need credentials (e.g. `auth add`, `--help`). The 4-exit is
// raised later by api.New() when a command actually needs a connection.
func Resolve(profileFlag, accountFlag string) error {
	f, err := Load()
	if err != nil {
		return err
	}

	name := firstNonEmpty(profileFlag, accountFlag, f.Active, "default")

	r := Resolved{Name: name}
	if p, ok := f.Profiles[name]; ok {
		r.Profile = p
		r.URLSource = "profile:" + name
		r.APIKeySource = "profile:" + name
	} else {
		// Name didn't resolve to a saved profile; only env can supply creds.
		r.Name = ""
	}

	if v := os.Getenv("RADARR_URL"); v != "" {
		r.Profile.URL = v
		r.URLSource = "env:RADARR_URL"
	}
	if v := os.Getenv("RADARR_API_KEY"); v != "" {
		r.Profile.APIKey = v
		r.APIKeySource = "env:RADARR_API_KEY"
	}

	r.Profile.URL = strings.TrimRight(strings.TrimSpace(r.Profile.URL), "/")
	resolved = r
	return nil
}

// Active returns the connection resolved for this invocation.
func Active() Resolved { return resolved }

// Redact masks an API key to "…<last-4>" for any read/display path. Radarr keys
// are 32-char hex strings with no prefix, so there is nothing to keep but the tail.
func Redact(key string) string {
	if key == "" {
		return ""
	}
	if len(key) <= 4 {
		return "…" + key
	}
	return "…" + key[len(key)-4:]
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
