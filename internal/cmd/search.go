package cmd

import (
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/kdubb1337/radarr-cli/internal/api"
	"github.com/kdubb1337/radarr-cli/internal/output"
)

var searchCmd = &cobra.Command{
	Use:   "search",
	Short: "Trigger downloads by searching for monitored movies",
	Long: `Kick off Radarr searches. These look for monitored movies and send any
matches to your download client — this is how you grab a movie you've already
added but that hasn't been found yet.

Add --wait to block until the search command finishes.`,
}

var (
	flagWait        bool
	flagWaitTimeout time.Duration
)

var searchMovieCmd = &cobra.Command{
	Use:   "movie <movie-id>...",
	Short: "Search for one or more movies by id",
	Args:  cobra.MinimumNArgs(1),
	Example: `  radarr search movie 12
  radarr search movie 12 34 --wait`,
	RunE: func(cmd *cobra.Command, args []string) error {
		ids := make([]int, 0, len(args))
		for _, a := range args {
			id, err := parseID(a, "movie-id")
			if err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return runSearch(cmd, "MoviesSearch", map[string]any{"movieIds": ids}, func(c *api.Client) (*api.Command, error) {
			return c.MoviesSearch(cmd.Context(), ids)
		})
	},
}

var searchMissingCmd = &cobra.Command{
	Use:     "missing",
	Short:   "Search the whole library for monitored, missing movies",
	Args:    cobra.NoArgs,
	Example: `  radarr search missing --wait`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runSearch(cmd, "MissingMoviesSearch", map[string]any{}, func(c *api.Client) (*api.Command, error) {
			return c.MissingMoviesSearch(cmd.Context())
		})
	},
}

// --- command get ------------------------------------------------------------

var commandCmd = &cobra.Command{
	Use:   "command",
	Short: "Inspect background commands (e.g. search jobs)",
}

var commandGetCmd = &cobra.Command{
	Use:     "get <command-id>",
	Short:   "Get the status of a background command",
	Args:    cobra.ExactArgs(1),
	Example: `  radarr command get 84 --json`,
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseID(args[0], "command-id")
		if err != nil {
			return err
		}
		client, err := newClient()
		if err != nil {
			return err
		}
		c, err := client.GetCommand(cmd.Context(), id)
		if err != nil {
			return err
		}
		return output.Emit(c)
	},
}

// runSearch triggers a search command and, when --wait is set, polls until the
// command reaches a terminal state or --wait-timeout elapses.
func runSearch(cmd *cobra.Command, name string, payload map[string]any, trigger func(*api.Client) (*api.Command, error)) error {
	client, err := newClient()
	if err != nil {
		return err
	}
	if flagDryRun {
		body := map[string]any{"name": name}
		for k, v := range payload {
			body[k] = v
		}
		return output.EmitDryRun(map[string]any{"would_post_command": body})
	}

	c, err := trigger(client)
	if err != nil {
		return err
	}
	output.Progress("queued %s (command id %d)", c.Name, c.ID)

	if !flagWait {
		return output.Emit(c)
	}

	deadline := time.Now().Add(flagWaitTimeout)
	interval := 2 * time.Second
	for {
		latest, err := client.GetCommand(cmd.Context(), c.ID)
		if err != nil {
			return err
		}
		if latest.Terminal() {
			if latest.Status == "failed" || latest.Status == "aborted" {
				return output.Errorf(5, "command_"+latest.Status,
					"%s ended with status %q: %s", latest.Name, latest.Status, latest.Message)
			}
			return output.Emit(latest)
		}
		if time.Now().After(deadline) {
			return output.ErrorfHint(124, "wait_timeout",
				"the command is still running; poll it with: radarr command get "+strconv.Itoa(c.ID),
				"timed out after %s waiting for %s (command id %d, status %q)",
				flagWaitTimeout, latest.Name, latest.ID, latest.Status)
		}
		output.Verbose("command %d status=%s; waiting %s", latest.ID, latest.Status, interval)
		time.Sleep(interval)
		if interval < 10*time.Second {
			interval += 2 * time.Second
		}
	}
}

func init() {
	for _, c := range []*cobra.Command{searchMovieCmd, searchMissingCmd} {
		c.Flags().BoolVar(&flagWait, "wait", false, "block until the search command finishes")
		c.Flags().DurationVar(&flagWaitTimeout, "wait-timeout", 120*time.Second, "max time to wait when --wait is set")
	}
	searchCmd.AddCommand(searchMovieCmd, searchMissingCmd)
	commandCmd.AddCommand(commandGetCmd)
	rootCmd.AddCommand(searchCmd, commandCmd)
}
