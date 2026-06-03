package cmd

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/kdubb1337/radarr-cli/internal/api"
	"github.com/kdubb1337/radarr-cli/internal/output"
)

// newClient builds an API client from the resolved profile, mapping the
// missing-credentials case to a 4-exit error (already emitted by api.New).
func newClient() (*api.Client, error) {
	return api.New()
}

// exitCode is an error that carries only a process exit code, with no message to
// emit. Used to signal partial-failure exits (e.g. a batch add where some items
// failed) after the per-item output + errors have already been written, so
// main.go sets a non-zero code without printing a second envelope.
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit status %d", int(e)) }
func (e exitCode) ExitCode() int { return int(e) }

// waitForCommand polls a background command until it reaches a terminal state or
// timeout elapses. The returned bool reports a timeout (the command is still
// running server-side); a non-nil error is only a transport/API failure. Callers
// decide whether a timeout is fatal (search: yes/124) or soft (add: keep going).
func waitForCommand(ctx context.Context, client *api.Client, id int, timeout time.Duration) (*api.Command, bool, error) {
	deadline := time.Now().Add(timeout)
	interval := 2 * time.Second
	for {
		latest, err := client.GetCommand(ctx, id)
		if err != nil {
			return nil, false, err
		}
		if latest.Terminal() {
			return latest, false, nil
		}
		if time.Now().After(deadline) {
			return latest, true, nil
		}
		output.Verbose("command %d status=%s; waiting %s", latest.ID, latest.Status, interval)
		time.Sleep(interval)
		if interval < 10*time.Second {
			interval += 2 * time.Second
		}
	}
}

// parseTargetToken turns one add target token into a lookup term + known tmdb id.
// "tmdb:NNN" yields an exact-match id; anything else is treated as a title/term.
func parseTargetToken(s string) addTarget {
	s = strings.TrimSpace(s)
	if rest, ok := strings.CutPrefix(s, "tmdb:"); ok {
		if id, err := strconv.Atoi(strings.TrimSpace(rest)); err == nil {
			return addTarget{term: s, tmdbID: id}
		}
	}
	return addTarget{term: s}
}

// parseID parses a positional integer id argument, returning a usage error.
func parseID(s, what string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, output.Errorf(2, "bad_id", "%s must be an integer id (got %q)", what, s)
	}
	return n, nil
}

// movieSummary projects a full Movie into the bounded view list commands emit.
func movieSummary(m api.Movie) map[string]any {
	out := map[string]any{
		"id":        m.ID,
		"title":     m.Title,
		"year":      m.Year,
		"status":    m.Status,
		"monitored": m.Monitored,
		"has_file":  m.HasFile,
		"tmdb_id":   m.TmdbID,
		"path":      m.Path,
		"studio":    m.Studio,
	}
	if len(m.Genres) > 0 {
		out["genres"] = m.Genres
	}
	if m.SizeOnDisk > 0 {
		out["size_gb"] = roundGB(m.SizeOnDisk)
	}
	return out
}

// roundGB converts a byte count to gibibytes rounded to one decimal place.
func roundGB(bytes int64) float64 {
	g := float64(bytes) / (1024 * 1024 * 1024)
	return float64(int64(g*10+0.5)) / 10
}
