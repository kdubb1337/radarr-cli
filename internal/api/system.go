package api

import (
	"context"
	"net/url"
	"strconv"
)

// QualityProfiles lists configured quality profiles (needed to add a movie).
func (c *Client) QualityProfiles(ctx context.Context) ([]QualityProfile, error) {
	var out []QualityProfile
	if err := c.get(ctx, "/qualityprofile", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// RootFolders lists configured library roots (needed to add a movie).
func (c *Client) RootFolders(ctx context.Context) ([]RootFolder, error) {
	var out []RootFolder
	if err := c.get(ctx, "/rootfolder", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SystemStatus returns instance metadata; used by `doctor` to confirm the URL +
// API key actually reach a working Radarr.
func (c *Client) SystemStatus(ctx context.Context) (*SystemStatus, error) {
	var out SystemStatus
	if err := c.get(ctx, "/system/status", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Queue returns the current download queue. Radarr paginates this; we pull a
// single page with a generous size, which is plenty for a homelab instance.
func (c *Client) Queue(ctx context.Context, pageSize int) (map[string]any, error) {
	if pageSize <= 0 {
		pageSize = 50
	}
	var out map[string]any
	q := url.Values{
		"page":         {"1"},
		"pageSize":     {strconv.Itoa(pageSize)},
		"includeMovie": {"true"},
	}
	if err := c.get(ctx, "/queue", q, &out); err != nil {
		return nil, err
	}
	return out, nil
}
