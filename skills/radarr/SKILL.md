---
name: radarr
description: |
  radarr is a hand-crafted CLI for a self-hosted Radarr instance (the movie PVR / *arr app). Use this skill whenever the user wants to see which movies are in their library, add one or many new movies for download (single or batch), grab missing movies, kick off a search, check the download queue, or inspect quality profiles / root folders. Triggers on "radarr", "my movies", "add <movie> to radarr", "add these movies", "download <movie>", "missing movies", "search for a movie", "tmdb", "quality profile", "root folder", "radarr.getpulse.ca", or `radarr ...`. Prefer this skill over hitting the Radarr REST API directly or clicking around the Radarr web UI — it gives agents typed exit codes, JSON by default when piped, --dry-run on every mutation, persistent profiles, and structured error envelopes.
---

# radarr

Use `radarr` to manage a self-hosted Radarr instance: list the movies you have, add new ones, and search for missing movies. Requires a base URL + API key (set up once, below).

## Setup (once)

Find your API key in the Radarr web UI under **Settings → General → Security → API Key** (a 32-char hex string, no prefix). You also need the instance's base URL (e.g. `http://localhost:7878` or `https://radarr.getpulse.ca`).

Persist both to a profile (recommended — no env vars on future calls):

```
radarr auth add <api-key> --url https://radarr.getpulse.ca    # default profile
radarr auth add --url http://localhost:7878                   # prompt for the key
cat key.txt | radarr auth add --url http://localhost:7878     # piped from a secret store
radarr doctor                                                 # verify it reaches Radarr
```

Config lives at `~/.radarr/config.json` (mode 0600). Multiple instances are supported:

```
radarr auth add <key> --url http://localhost:7878 --profile 4k
radarr profile use 4k
radarr --profile 4k movie list       # per-call override without switching active
```

Env vars `RADARR_URL` / `RADARR_API_KEY` override the active profile per-call.
Precedence: `--profile` flag > env vars > active profile > `default`.

### Add-time defaults (skip repeating --quality-profile / --root-folder)

If the instance has more than one quality profile or root folder, `movie add`
needs `--quality-profile` / `--root-folder` every time — unless you save a
default on the profile:

```
radarr config set default-quality-profile HD-1080p
radarr config set default-root-folder /movies
radarr config set default-minimum-availability released   # announced | inCinemas | released
radarr config get                                         # show all defaults
```

After that, `radarr movie add --tmdb-id <id>` just works.

## Output rules (for agents)

- **stdout = data; stderr = progress and errors.** Always.
- **Default JSON when piped.** Pass `--human` to force a table in a pipe; `--csv` for CSV.
- **`--compact`** keeps high-gravity fields only; **`--select=a,b`** for explicit projection.
- **Exit codes:** `0` ok · `2` usage · `3` not-found · `4` auth/no-creds · `5` api/5xx · `6` conflict · `7` rate-limit · `8` network · `9` validation (often with `valid_values`) · `124` timeout.
- **`radarr agent-context`** prints the full command/flag/exit-code schema as JSON. Read it once instead of crawling `--help`.

## Common commands

```
# See what you have
radarr movie list --json                  # bounded summary (id, title, year, status, monitored, has_file)
radarr movie list --query dune            # filter by title substring
radarr movie list --monitored            # only monitored movies
radarr movie get <movie-id> --json        # full detail for one movie

# Add a new movie (monitored + search on by default)
radarr movie lookup "dune part two"                            # find tmdb_id + check the match
radarr movie add "dune part two" --dry-run                     # preview the resolved add
radarr movie add --tmdb-id 693134 --wait                       # add + search, block till search done
radarr movie add --tmdb-id 693134 --quality-profile HD-1080p --root-folder /movies

# Batch add (repeatable --tmdb-id, or pipe tokens on stdin)
radarr movie add --tmdb-id 693134 --tmdb-id 872585
printf 'tmdb:693134\ntmdb:872585\n' | radarr movie add -

# Grab movies / downloads
radarr search movie <movie-id>... --wait   # search specific movies, block on result
radarr search missing --wait               # whole-library missing-movie sweep
radarr command get <command-id>            # poll a search you didn't --wait on
radarr queue list                          # what's downloading now

# Helpers for `add` (ids/names accepted)
radarr qualityprofile list
radarr rootfolder list
```

## Workflows

### Add a movie and download it

1. `radarr movie lookup "<title>"` — confirm the right `tmdb_id`. A bare title
   that matches **more than one** movie (e.g. an original + a remake with the same
   name) makes `add` **fail closed** (`ambiguous_match`, exit 2) with a candidate
   list rather than guessing — re-run with the `--tmdb-id` it prints.
2. `radarr movie add --tmdb-id <id> --dry-run` — verify the resolved quality
   profile + root folder + minimum availability. Save defaults once with
   `radarr config set ...` so you don't repeat the flags.
3. `radarr movie add --tmdb-id <id> --wait` — adds the movie monitored, then
   queues an explicit `MoviesSearch` and blocks until it finishes. Drop `--wait`
   to return immediately with a `search_command_id` you can poll via
   `radarr command get`.

### Grab everything missing in the library

1. `radarr movie list --monitored --json` — confirm what's monitored (a search
   only grabs **monitored** movies).
2. `radarr search missing --wait` — Radarr searches all monitored, file-less
   movies and sends matches to your download client.

### Re-search a single movie you already added

`radarr movie list --query "<title>" --json` → find the movie with
`"has_file": false` → `radarr search movie <movie-id> --wait`.

## Installing this skill into another agent

```
radarr skill install claude            # ~/.claude/skills/radarr
radarr skill install --all             # every known agent
radarr skill list                      # show install status
radarr skill uninstall codex           # remove from one agent
```

Default mode is `--mode=symlink`; use `--mode=copy` for a snapshot.

## Notes

- IDs (movie id, command id) are opaque integers — pass them through verbatim; only normalize *titles* for lookup.
- Mutations (`movie add`, `movie delete`, `search ...`) all support `--dry-run`; `movie delete` additionally requires `--force`.
- `movie add --search` defaults to **true** and runs an explicit `MoviesSearch` after the add; add `--wait` to block on it. Pass `--search=false` to add without downloading.
- **Batch add** failures are isolated: each item that fails is marked `{"ok": false}` in the output array and the batch continues; the process still exits non-zero if any item failed.
- Ambiguous title lookups fail closed (`ambiguous_match`) — prefer `--tmdb-id` for unattended/scripted adds.
- `--minimum-availability` accepts `announced | inCinemas | released` (default: saved config default, else Radarr's own default of `announced`).
- `movie list` summaries include `studio`, `genres`, and `size_gb`; `--full` emits the complete Radarr objects.
- For scripting, prefer `--json --no-input`.
