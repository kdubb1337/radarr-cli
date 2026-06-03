package api

import (
	"context"
	"strconv"
)

// PostCommand triggers a Radarr command (search, refresh, etc.) and returns the
// queued command object. body must include at least {"name": "<CommandName>"}.
func (c *Client) PostCommand(ctx context.Context, body map[string]any) (*Command, error) {
	var out Command
	if err := c.post(ctx, "/command", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetCommand polls a command's status by id (used for --wait).
func (c *Client) GetCommand(ctx context.Context, id int) (*Command, error) {
	var out Command
	if err := c.get(ctx, "/command/"+strconv.Itoa(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// MoviesSearch searches for releases of a specific set of movies by id and sends
// any matches to the download client. Each movie must already be added + monitored.
func (c *Client) MoviesSearch(ctx context.Context, movieIDs []int) (*Command, error) {
	return c.PostCommand(ctx, map[string]any{"name": "MoviesSearch", "movieIds": movieIDs})
}

// MissingMoviesSearch searches for all monitored, missing movies across the
// whole library.
func (c *Client) MissingMoviesSearch(ctx context.Context) (*Command, error) {
	return c.PostCommand(ctx, map[string]any{"name": "MissingMoviesSearch"})
}
