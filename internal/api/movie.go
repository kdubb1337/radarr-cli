package api

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
)

// ListMovies returns every movie in the library.
func (c *Client) ListMovies(ctx context.Context) ([]Movie, error) {
	var out []Movie
	if err := c.get(ctx, "/movie", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetMovie returns one movie by its Radarr id.
func (c *Client) GetMovie(ctx context.Context, id int) (*Movie, error) {
	var out Movie
	if err := c.get(ctx, "/movie/"+strconv.Itoa(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// LookupMovie searches the metadata provider for movies to add. term may be a
// free-text title, "tmdb:NNN", or "imdb:ttNNN". Returns the raw objects so the
// add path can POST them back verbatim (preserving images/titleSlug), plus a
// decoded summary view for display/matching.
func (c *Client) LookupMovie(ctx context.Context, term string) ([]json.RawMessage, []Movie, error) {
	q := url.Values{"term": {term}}
	var raw []json.RawMessage
	if err := c.get(ctx, "/movie/lookup", q, &raw); err != nil {
		return nil, nil, err
	}
	summaries := make([]Movie, 0, len(raw))
	for _, r := range raw {
		var m Movie
		if json.Unmarshal(r, &m) == nil {
			summaries = append(summaries, m)
		}
	}
	return raw, summaries, nil
}

// AddOptions controls what Radarr does when a movie is added.
type AddOptions struct {
	SearchForMovie bool `json:"searchForMovie"` // grab it now via the download client
}

// AddMovieParams are the connection-specific fields layered onto a lookup result.
type AddMovieParams struct {
	QualityProfileID    int
	RootFolderPath      string
	Monitored           bool
	MinimumAvailability string // "" => let Radarr default (announced)
	AddOptions          AddOptions
}

// AddMovie adds a movie from a lookup result. lookupRaw is one element of the
// slice returned by LookupMovie; this merges the connection fields onto it and
// POSTs the whole object, which is the shape Radarr's add endpoint expects.
func (c *Client) AddMovie(ctx context.Context, lookupRaw json.RawMessage, p AddMovieParams) (*Movie, error) {
	body := map[string]any{}
	if err := json.Unmarshal(lookupRaw, &body); err != nil {
		return nil, err
	}
	delete(body, "id") // lookup results carry id:0; let Radarr assign one
	body["qualityProfileId"] = p.QualityProfileID
	body["rootFolderPath"] = p.RootFolderPath
	body["monitored"] = p.Monitored
	if p.MinimumAvailability != "" {
		body["minimumAvailability"] = p.MinimumAvailability
	}
	body["addOptions"] = p.AddOptions

	var out Movie
	if err := c.post(ctx, "/movie", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteMovie removes a movie. deleteFiles also removes the movie file on disk.
func (c *Client) DeleteMovie(ctx context.Context, id int, deleteFiles bool) error {
	q := url.Values{
		"deleteFiles":        {strconv.FormatBool(deleteFiles)},
		"addImportExclusion": {"false"},
	}
	return c.del(ctx, "/movie/"+strconv.Itoa(id), q)
}
