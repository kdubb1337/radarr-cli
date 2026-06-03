# Changelog

## Unreleased

- Initial release: agent-native CLI for a self-hosted Radarr instance, ported
  from the sibling `sonarr` CLI with the domain model swapped to movies.
- feat(cli): `movie list/get/lookup/add/delete` against the Radarr `/api/v3`
  `/movie` endpoints.
- feat(cli): `movie add` fails closed on an ambiguous title match with a
  `--tmdb-id` candidate list, instead of silently picking the first result.
- feat(cli): `movie add` queues an explicit `MoviesSearch` after adding, with
  `--wait` / `--wait-timeout`; `--minimum-availability` controls grab timing.
- feat(cli): batch `movie add` via repeatable `--tmdb-id` or `-` stdin; per-item
  failures are isolated and reported without aborting the batch.
- feat(cli): `search movie` / `search missing`, `command get`, `queue list`,
  `qualityprofile list`, `rootfolder list`.
- feat(cli): `config set/get/unset` for per-profile add defaults
  (`default-quality-profile`, `default-root-folder`, `default-minimum-availability`).
