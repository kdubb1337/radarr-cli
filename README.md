# radarr

Agent-native CLI for a self-hosted [Radarr](https://radarr.video) instance (the movie PVR / *arr app). Lists the movies in your library, adds new ones, and triggers searches to grab missing movies — built so an AI agent can drive it: typed exit codes, JSON-by-default when piped, `--dry-run` on every mutation, and structured error envelopes.

## Install

```
brew install kdubb1337/tap/radarr
# or
go install github.com/kdubb1337/radarr-cli/cmd/radarr@latest
```

## Getting an API key

Radarr is self-hosted, so you need two things: the instance's **base URL** (e.g. `http://localhost:7878`) and its **API key**.

1. Open your Radarr web UI.
2. Go to **Settings → General → Security**.
3. Copy the **API Key** (a 32-character hex string, no prefix). Click *Regenerate* if you want a fresh one — note that invalidates the old key everywhere.

## Quick start

```
radarr auth add <api-key> --url http://localhost:7878   # persist to the "default" profile
radarr doctor                                           # verify it reaches Radarr
radarr movie list --json
```

Or use environment variables instead of a saved profile:

```
export RADARR_URL=http://localhost:7878
export RADARR_API_KEY=<your-api-key>
radarr doctor
```

Multiple instances (e.g. a 4K box alongside a 1080p one):

```
radarr auth add <key> --url http://localhost:7878 --profile 4k
radarr profile use 4k
radarr --profile default movie list       # per-call override
```

Precedence: `--profile` flag > `RADARR_URL`/`RADARR_API_KEY` env > active profile > `default`.

## What it does

```
radarr movie list                       # what's in the library
radarr movie lookup "dune part two"      # find a movie to add (by title / tmdb:NNN / imdb:ttNNN)
radarr movie add "dune part two"         # add + start searching for it
radarr movie get 12 --json               # full detail for one movie
radarr search movie 12 --wait            # search for a specific movie
radarr search missing --wait             # whole-library missing-movie sweep
radarr queue list                        # active downloads
radarr qualityprofile list               # ids/names for `movie add`
radarr rootfolder list
```

Every mutation supports `--dry-run`; `movie delete` also requires `--force`.

## Output rules

- stdout = data, stderr = humans
- Auto-JSON when piped; `--human` forces tables in a pipe
- `--compact` for high-gravity fields only; `--select` for explicit projection
- Exit codes: `0` ok, `2` usage, `3` not-found, `4` auth, `5` api, `6` conflict, `7` rate-limit, `8` network, `9` validation, `124` timeout

See `radarr agent-context` for the full schema.

## For agents

A bundled `SKILL.md` ships with the binary. Install it into your agent of choice:

```
radarr skill install claude            # ~/.claude/skills/radarr
radarr skill install claude codex      # multiple
radarr skill install --all             # every known agent
radarr skill install --dir ~/custom    # custom path
radarr skill install claude --mode=copy --force
```

Known targets: `claude` (`~/.claude/skills`), `codex` (`~/.codex/skills`), `gemini` (`~/.gemini/skills`), `openhands` (`~/.openhands/microagents`), `agents` (`~/.agents/skills`, the cross-agent universal path).

Default mode is `symlink` so edits to the source SKILL.md propagate instantly. Pass `--mode=copy` for a snapshot install. Check status with `radarr skill list`; remove with `radarr skill uninstall <agent>`.

To find the source path of the bundled skill:

```
radarr skill path
```

Or read it directly at `skills/radarr/SKILL.md` in this repo.

## Development

```
make tools     # install pinned dev tools
make           # build
make ci        # fmt + lint + test + build
```

See `AGENTS.md` for the full contributor guide.
