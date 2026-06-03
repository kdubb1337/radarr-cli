package api

import (
	"strconv"
	"strings"
)

// Movie is the subset of Radarr's movie object this CLI surfaces. Radarr
// returns many more fields; `movie get --full` exposes them, but for typed
// access we model the ones agents actually use.
type Movie struct {
	ID                  int      `json:"id"`
	Title               string   `json:"title"`
	OriginalTitle       string   `json:"originalTitle,omitempty"`
	SortTitle           string   `json:"sortTitle,omitempty"`
	Year                int      `json:"year,omitempty"`
	Status              string   `json:"status,omitempty"` // tba | announced | inCinemas | released | deleted
	Overview            string   `json:"overview,omitempty"`
	Studio              string   `json:"studio,omitempty"`
	Monitored           bool     `json:"monitored"`
	MinimumAvailability string   `json:"minimumAvailability,omitempty"` // announced | inCinemas | released
	TmdbID              int      `json:"tmdbId,omitempty"`
	ImdbID              string   `json:"imdbId,omitempty"`
	TitleSlug           string   `json:"titleSlug,omitempty"`
	Path                string   `json:"path,omitempty"`
	RootFolderPath      string   `json:"rootFolderPath,omitempty"`
	QualityProfileID    int      `json:"qualityProfileId,omitempty"`
	Runtime             int      `json:"runtime,omitempty"`
	Genres              []string `json:"genres,omitempty"`
	HasFile             bool     `json:"hasFile"`
	MovieFileID         int      `json:"movieFileId,omitempty"`
	SizeOnDisk          int64    `json:"sizeOnDisk,omitempty"`
}

// Command is the response shape from POST /command and GET /command/{id}.
type Command struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Status   string `json:"status"` // queued | started | completed | failed | aborted
	Result   string `json:"result,omitempty"`
	Message  string `json:"message,omitempty"`
	Queued   string `json:"queued,omitempty"`
	Started  string `json:"started,omitempty"`
	Ended    string `json:"ended,omitempty"`
	Duration string `json:"duration,omitempty"`
}

// Terminal reports whether the command has reached a final state.
func (c Command) Terminal() bool {
	switch c.Status {
	case "completed", "failed", "aborted":
		return true
	}
	return false
}

// QualityProfile is a Radarr quality profile (needed to add a movie).
type QualityProfile struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// RootFolder is a configured library root (needed to add a movie).
type RootFolder struct {
	ID         int    `json:"id"`
	Path       string `json:"path"`
	Accessible bool   `json:"accessible"`
	FreeSpace  int64  `json:"freeSpace"`
}

// SystemStatus is the subset of GET /system/status used by `doctor`.
type SystemStatus struct {
	AppName        string `json:"appName"`
	InstanceName   string `json:"instanceName"`
	Version        string `json:"version"`
	Branch         string `json:"branch"`
	RuntimeName    string `json:"runtimeName"`
	OsName         string `json:"osName"`
	Authentication string `json:"authentication"`
}

// MajorVersion parses the leading integer of Version (e.g. "5.3.6.8612" -> 5).
// Returns 0 when the version is empty or unparseable.
func (s SystemStatus) MajorVersion() int {
	v := strings.TrimSpace(s.Version)
	if v == "" {
		return 0
	}
	if i := strings.IndexByte(v, '.'); i >= 0 {
		v = v[:i]
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0
	}
	return n
}

// ValidMinimumAvailability are the accepted minimumAvailability values Radarr
// honors when adding a movie. Surfaced so the add path can fail closed with the
// valid set named.
var ValidMinimumAvailability = []string{"announced", "inCinemas", "released"}
