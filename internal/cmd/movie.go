package cmd

import (
	"bufio"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/kdubb1337/radarr-cli/internal/api"
	"github.com/kdubb1337/radarr-cli/internal/config"
	"github.com/kdubb1337/radarr-cli/internal/output"
)

var movieCmd = &cobra.Command{
	Use:   "movie",
	Short: "Inspect and manage the movie library",
}

// --- movie list -------------------------------------------------------------

var (
	flagMovieQuery     string
	flagMovieMonitored bool
	flagMovieFull      bool
)

var movieListCmd = &cobra.Command{
	Use:   "list",
	Short: "List the movies in your library",
	Long: `List every movie in the library (bounded, summary fields by default).

Use --query to filter by title substring, --monitored to show only monitored
movies, and --full to emit the complete Radarr objects instead of the summary.`,
	Example: `  radarr movie list --json
  radarr movie list --query dune
  radarr movie list --monitored --json`,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := newClient()
		if err != nil {
			return err
		}
		all, err := client.ListMovies(cmd.Context())
		if err != nil {
			return err
		}
		q := strings.ToLower(strings.TrimSpace(flagMovieQuery))
		filtered := make([]api.Movie, 0, len(all))
		for _, m := range all {
			if q != "" && !strings.Contains(strings.ToLower(m.Title), q) {
				continue
			}
			if flagMovieMonitored && !m.Monitored {
				continue
			}
			filtered = append(filtered, m)
		}
		if flagMovieFull {
			return output.Emit(filtered)
		}
		rows := make([]map[string]any, len(filtered))
		for i, m := range filtered {
			rows[i] = movieSummary(m)
		}
		return output.Emit(rows)
	},
}

// --- movie get --------------------------------------------------------------

var movieGetCmd = &cobra.Command{
	Use:   "get <movie-id>",
	Short: "Get one movie by its Radarr id",
	Args:  cobra.ExactArgs(1),
	Example: `  radarr movie get 12 --json
  radarr movie get 12 --compact`,
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseID(args[0], "movie-id")
		if err != nil {
			return err
		}
		client, err := newClient()
		if err != nil {
			return err
		}
		m, err := client.GetMovie(cmd.Context(), id)
		if err != nil {
			return err
		}
		return output.Emit(m)
	},
}

// --- movie lookup -----------------------------------------------------------

var movieLookupCmd = &cobra.Command{
	Use:   "lookup <term>",
	Short: "Search the metadata provider for movies to add",
	Long: `Search for movies you can add. The term may be a title, "tmdb:NNN", or
"imdb:ttNNN". Results show the tmdb_id you can pass to 'movie add'.`,
	Args: cobra.MinimumNArgs(1),
	Example: `  radarr movie lookup "dune part two"
  radarr movie lookup tmdb:693134 --json`,
	RunE: func(cmd *cobra.Command, args []string) error {
		term := strings.Join(args, " ")
		client, err := newClient()
		if err != nil {
			return err
		}
		_, summaries, err := client.LookupMovie(cmd.Context(), term)
		if err != nil {
			return err
		}
		rows := make([]map[string]any, len(summaries))
		for i, m := range summaries {
			rows[i] = map[string]any{
				"title":   m.Title,
				"year":    m.Year,
				"status":  m.Status,
				"tmdb_id": m.TmdbID,
				"studio":  m.Studio,
			}
		}
		return output.Emit(rows)
	},
}

// --- movie add --------------------------------------------------------------

var (
	flagAddTMDB        []int
	flagAddQualityProf string
	flagAddRootFolder  string
	flagAddMinAvail    string
	flagAddMonitored   bool
	flagAddSearch      bool
	flagAddWait        bool
	flagAddWaitTimeout time.Duration
)

// addTarget is one movie to add. tmdbID > 0 (from --tmdb-id or a "tmdb:N" stdin
// token) enables exact disambiguation; otherwise term is a free-text title that
// must resolve unambiguously.
type addTarget struct {
	term   string
	tmdbID int
}

func (t addTarget) label() string {
	if t.tmdbID > 0 {
		return "tmdb:" + strconv.Itoa(t.tmdbID)
	}
	return t.term
}

var movieAddCmd = &cobra.Command{
	Use:   "add [term]",
	Short: "Add one or more movies and grab them via the download client",
	Long: `Add a movie and, by default, start searching for it right away.

Identify the movie by title (positional), by --tmdb-id (repeatable, for batch
adds), or by piping "tmdb:NNN" / title tokens on stdin with a "-" argument.

--quality-profile and --root-folder accept an id or a name/path; if your
instance has exactly one — or you've saved a default with 'radarr config set' —
it is chosen automatically.

--minimum-availability controls how early Radarr considers a movie grabbable
(announced | inCinemas | released; default: the saved config default, else
Radarr's own default). With --search (default true) the add is followed by a
movie search; add --wait to block until that search finishes. Always try
--dry-run first.`,
	Args: cobra.ArbitraryArgs,
	Example: `  radarr movie add "dune part two" --dry-run
  radarr movie add --tmdb-id 693134 --quality-profile HD-1080p --root-folder /movies
  radarr movie add --tmdb-id 693134 --tmdb-id 872585 --wait
  printf 'tmdb:693134\ntmdb:872585\n' | radarr movie add -`,
	RunE: runMovieAdd,
}

func runMovieAdd(cmd *cobra.Command, args []string) error {
	if flagAddMinAvail != "" && !validMinAvail(flagAddMinAvail) {
		return output.ErrorfEnum(9, "bad_minimum_availability", api.ValidMinimumAvailability,
			"--minimum-availability %q is not valid", flagAddMinAvail)
	}
	targets, err := collectAddTargets(cmd, args)
	if err != nil {
		return err
	}

	client, err := newClient()
	if err != nil {
		return err
	}
	ctx := cmd.Context()

	// Resolve the connection-wide add settings once for the whole batch.
	qpID, err := resolveQualityProfile(ctx, client, flagAddQualityProf)
	if err != nil {
		return err
	}
	rootPath, err := resolveRootFolder(ctx, client, flagAddRootFolder)
	if err != nil {
		return err
	}
	minAvail := flagAddMinAvail
	if minAvail == "" {
		minAvail = config.Active().Profile.DefaultMinimumAvailability
	}

	batch := len(targets) > 1
	results := make([]any, 0, len(targets))
	failures := 0
	for _, t := range targets {
		res, addErr := addOneMovie(ctx, client, t, qpID, rootPath, minAvail)
		if addErr != nil {
			if !batch {
				return addErr // single add: propagate the typed error + exit code
			}
			// Batch: the per-item error envelope is already on stderr; record a
			// marker in the output array and keep going.
			failures++
			results = append(results, map[string]any{"target": t.label(), "ok": false})
			continue
		}
		results = append(results, res)
	}

	if !batch {
		return output.Emit(results[0])
	}
	if err := output.Emit(results); err != nil {
		return err
	}
	output.Progress("batch add: %d ok, %d failed", len(targets)-failures, failures)
	if failures > 0 {
		return exitCode(1) // non-zero exit without a second stderr envelope
	}
	return nil
}

// collectAddTargets builds the list of movies to add from --tmdb-id flags, a "-"
// stdin list, or a single positional title term.
func collectAddTargets(cmd *cobra.Command, args []string) ([]addTarget, error) {
	if len(flagAddTMDB) > 0 {
		if len(args) > 0 {
			return nil, output.Errorf(2, "conflicting_target",
				"pass either --tmdb-id or a title term, not both")
		}
		targets := make([]addTarget, len(flagAddTMDB))
		for i, id := range flagAddTMDB {
			targets[i] = addTarget{term: "tmdb:" + strconv.Itoa(id), tmdbID: id}
		}
		return targets, nil
	}
	if len(args) == 1 && args[0] == "-" {
		var targets []addTarget
		sc := bufio.NewScanner(cmd.InOrStdin())
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			targets = append(targets, parseTargetToken(line))
		}
		if err := sc.Err(); err != nil {
			return nil, output.Errorf(1, "stdin_read", "reading stdin: %v", err)
		}
		if len(targets) == 0 {
			return nil, output.Errorf(2, "no_target", "no movie ids/terms on stdin")
		}
		return targets, nil
	}
	term := strings.TrimSpace(strings.Join(args, " "))
	if term == "" {
		return nil, output.Errorf(2, "no_target", "provide a title argument, --tmdb-id, or '-' to read stdin")
	}
	return []addTarget{parseTargetToken(term)}, nil
}

// addOneMovie resolves one target to a lookup result, adds it, and (when
// --search) queues a movie search. In --dry-run it returns the would-add plan
// without writing. The returned value is the emit payload.
func addOneMovie(ctx context.Context, client *api.Client, t addTarget, qpID int, rootPath, minAvail string) (any, error) {
	raw, summaries, err := client.LookupMovie(ctx, t.term)
	if err != nil {
		return nil, err
	}
	idx, err := pickLookupResult(summaries, t.tmdbID, t.term)
	if err != nil {
		return nil, err
	}
	chosen := summaries[idx]

	if flagDryRun {
		return map[string]any{
			"would_add": map[string]any{
				"title":                chosen.Title,
				"year":                 chosen.Year,
				"tmdb_id":              chosen.TmdbID,
				"quality_profile":      qpID,
				"root_folder":          rootPath,
				"minimum_availability": minAvail,
				"monitored":            flagAddMonitored,
				"search_on_add":        flagAddSearch,
				"wait":                 flagAddWait,
			},
		}, nil
	}

	params := api.AddMovieParams{
		QualityProfileID:    qpID,
		RootFolderPath:      rootPath,
		MinimumAvailability: minAvail,
		Monitored:           flagAddMonitored,
		AddOptions: api.AddOptions{
			// The grab is done by an explicit MoviesSearch below so the result
			// payload can report the queued command id and --wait can poll it.
			SearchForMovie: false,
		},
	}

	added, err := client.AddMovie(ctx, raw[idx], params)
	if err != nil {
		return nil, err
	}
	result := movieSummary(*added)

	if !flagAddSearch {
		output.Progress("added %q (id %d); search skipped", added.Title, added.ID)
		return result, nil
	}

	sc, err := client.MoviesSearch(ctx, []int{added.ID})
	if err != nil {
		// The movie was added; surface the search failure but don't lose the add.
		output.Progress("added %q (id %d); search could NOT be queued: %v", added.Title, added.ID, err)
		result["search_status"] = "not_queued"
		return result, nil
	}
	output.Progress("added %q (id %d); queued search (command %d)", added.Title, added.ID, sc.ID)
	result["search_command_id"] = sc.ID
	result["search_status"] = sc.Status

	if flagAddWait {
		final, timedOut, werr := waitForCommand(ctx, client, sc.ID, flagAddWaitTimeout)
		if werr != nil {
			return nil, werr
		}
		if timedOut {
			output.Progress("search still running; poll: radarr command get %d", sc.ID)
			result["search_status"] = "running"
		} else {
			result["search_status"] = final.Status
		}
	}
	return result, nil
}

// --- movie delete -----------------------------------------------------------

var flagDeleteFiles bool

var movieDeleteCmd = &cobra.Command{
	Use:   "delete <movie-id>",
	Short: "Remove a movie from the library",
	Args:  cobra.ExactArgs(1),
	Example: `  radarr movie delete 12 --force
  radarr movie delete 12 --delete-files --force`,
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseID(args[0], "movie-id")
		if err != nil {
			return err
		}
		if !flagForce && !flagYes {
			return output.ErrorfHint(2, "needs_force",
				"re-run with --force to confirm",
				"deleting movie %d requires --force", id)
		}
		client, err := newClient()
		if err != nil {
			return err
		}
		if flagDryRun {
			return output.EmitDryRun(map[string]any{
				"would_delete": id,
				"delete_files": flagDeleteFiles,
			})
		}
		if err := client.DeleteMovie(cmd.Context(), id, flagDeleteFiles); err != nil {
			return err
		}
		return output.Emit(map[string]any{
			"deleted":      id,
			"delete_files": flagDeleteFiles,
		})
	},
}

// --- shared resolution helpers ----------------------------------------------

func validMinAvail(v string) bool {
	for _, m := range api.ValidMinimumAvailability {
		if m == v {
			return true
		}
	}
	return false
}

// pickLookupResult chooses which lookup result to add. With a known tmdb id it
// matches exactly. For a free-text title it accepts a single result, or a unique
// exact title match among several; otherwise it FAILS CLOSED with the candidate
// list rather than silently grabbing the first (often a same-named remake) — the
// agent re-runs with the right --tmdb-id.
func pickLookupResult(summaries []api.Movie, tmdbID int, term string) (int, error) {
	if len(summaries) == 0 {
		return 0, output.Errorf(3, "no_match", "no movie found for %q", term)
	}
	if tmdbID > 0 {
		for i, m := range summaries {
			if m.TmdbID == tmdbID {
				return i, nil
			}
		}
		return 0, output.Errorf(3, "no_match", "no lookup result with tmdb id %d", tmdbID)
	}
	if len(summaries) == 1 {
		return 0, nil
	}
	// Several candidates: accept only a unique exact (case-insensitive) title hit.
	wanted := strings.ToLower(strings.TrimSpace(term))
	exact, hits := 0, 0
	for i, m := range summaries {
		if strings.ToLower(strings.TrimSpace(m.Title)) == wanted {
			exact, hits = i, hits+1
		}
	}
	if hits == 1 {
		return exact, nil
	}
	return 0, ambiguousMatchError(term, summaries)
}

// ambiguousMatchError returns a 2-exit usage error whose hint lists the top
// candidates (tmdb id + year + studio) so the caller can pick one.
func ambiguousMatchError(term string, summaries []api.Movie) error {
	const max = 10
	lines := make([]string, 0, max+1)
	for i, m := range summaries {
		if i == max {
			lines = append(lines, fmt.Sprintf("  …and %d more", len(summaries)-max))
			break
		}
		studio := m.Studio
		if studio == "" {
			studio = "?"
		}
		lines = append(lines, fmt.Sprintf("  --tmdb-id %d  %s (%d) [%s]", m.TmdbID, m.Title, m.Year, studio))
	}
	return output.ErrorfHint(2, "ambiguous_match",
		"re-run with one of:\n"+strings.Join(lines, "\n"),
		"%q matched %d movies; specify --tmdb-id", term, len(summaries))
}

func resolveQualityProfile(ctx context.Context, client *api.Client, val string) (int, error) {
	profiles, err := client.QualityProfiles(ctx)
	if err != nil {
		return 0, err
	}
	names := make([]string, len(profiles))
	for i, p := range profiles {
		names[i] = fmt.Sprintf("%s (id %d)", p.Name, p.ID)
	}
	if val == "" {
		val = config.Active().Profile.DefaultQualityProfile // saved default, if any
	}
	if val == "" {
		if len(profiles) == 1 {
			return profiles[0].ID, nil
		}
		return 0, output.ErrorfEnum(2, "ambiguous_quality_profile", names,
			"--quality-profile is required (instance has %d profiles); save one with 'radarr config set default-quality-profile <id>'", len(profiles))
	}
	if id, err := strconv.Atoi(val); err == nil {
		for _, p := range profiles {
			if p.ID == id {
				return id, nil
			}
		}
	}
	for _, p := range profiles {
		if strings.EqualFold(p.Name, val) {
			return p.ID, nil
		}
	}
	return 0, output.ErrorfEnum(9, "bad_quality_profile", names,
		"no quality profile matches %q", val)
}

func resolveRootFolder(ctx context.Context, client *api.Client, val string) (string, error) {
	folders, err := client.RootFolders(ctx)
	if err != nil {
		return "", err
	}
	paths := make([]string, len(folders))
	for i, f := range folders {
		paths[i] = fmt.Sprintf("%s (id %d)", f.Path, f.ID)
	}
	if val == "" {
		val = config.Active().Profile.DefaultRootFolder // saved default, if any
	}
	if val == "" {
		if len(folders) == 1 {
			return folders[0].Path, nil
		}
		return "", output.ErrorfEnum(2, "ambiguous_root_folder", paths,
			"--root-folder is required (instance has %d root folders); save one with 'radarr config set default-root-folder <path>'", len(folders))
	}
	if id, err := strconv.Atoi(val); err == nil {
		for _, f := range folders {
			if f.ID == id {
				return f.Path, nil
			}
		}
	}
	for _, f := range folders {
		if strings.EqualFold(f.Path, val) {
			return f.Path, nil
		}
	}
	return "", output.ErrorfEnum(9, "bad_root_folder", paths,
		"no root folder matches %q", val)
}

func init() {
	movieListCmd.Flags().StringVar(&flagMovieQuery, "query", "", "filter by title substring (case-insensitive)")
	movieListCmd.Flags().BoolVar(&flagMovieMonitored, "monitored", false, "show only monitored movies")
	movieListCmd.Flags().BoolVar(&flagMovieFull, "full", false, "emit complete Radarr movie objects instead of the summary")

	movieAddCmd.Flags().IntSliceVar(&flagAddTMDB, "tmdb-id", nil, "add by TMDB id instead of a title term (repeatable for batch adds)")
	movieAddCmd.Flags().StringVar(&flagAddQualityProf, "quality-profile", "", "quality profile id or name (default: saved config default)")
	movieAddCmd.Flags().StringVar(&flagAddRootFolder, "root-folder", "", "root folder path or id (default: saved config default)")
	movieAddCmd.Flags().StringVar(&flagAddMinAvail, "minimum-availability", "", "when to consider grabbable: "+strings.Join(api.ValidMinimumAvailability, "|"))
	movieAddCmd.Flags().BoolVar(&flagAddMonitored, "monitored", true, "monitor the movie")
	movieAddCmd.Flags().BoolVar(&flagAddSearch, "search", true, "queue a search right after adding")
	movieAddCmd.Flags().BoolVar(&flagAddWait, "wait", false, "block until the search finishes")
	movieAddCmd.Flags().DurationVar(&flagAddWaitTimeout, "wait-timeout", 120*time.Second, "max time to wait when --wait is set")

	movieDeleteCmd.Flags().BoolVar(&flagDeleteFiles, "delete-files", false, "also delete the movie file from disk")

	movieCmd.AddCommand(movieListCmd, movieGetCmd, movieLookupCmd, movieAddCmd, movieDeleteCmd)
	rootCmd.AddCommand(movieCmd)
}
