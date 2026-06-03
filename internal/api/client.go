// Package api is a thin typed HTTP client for the Radarr v3 API. It holds no
// business logic — commands in internal/cmd import it; nothing else does.
//
// All error paths return *output.CLIError (built via output.Errorf*), which
// writes the structured stderr envelope at construction and carries the typed
// exit code main.go uses. There is intentionally no parallel api error type.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kdubb1337/radarr-cli/internal/config"
	"github.com/kdubb1337/radarr-cli/internal/output"
)

// Client talks to one Radarr instance.
type Client struct {
	baseURL string // scheme + host, no trailing slash, no /api/v3 suffix
	apiKey  string
	http    *http.Client
}

// New builds a client from the resolved profile (see internal/config.Resolve).
// Returns a 4-exit (auth) error when the URL or API key is missing, so agents
// know to run `radarr auth add` rather than retry.
func New() (*Client, error) {
	r := config.Active()
	missing := []string{}
	if r.Profile.URL == "" {
		missing = append(missing, "url")
	}
	if r.Profile.APIKey == "" {
		missing = append(missing, "api_key")
	}
	if len(missing) > 0 {
		return nil, output.ErrorfHint(4, "no_credentials",
			"run: radarr auth add <api-key> --url <base-url>   (or set RADARR_URL / RADARR_API_KEY)",
			"no Radarr connection configured: missing %s", strings.Join(missing, ", "))
	}
	if _, err := url.ParseRequestURI(r.Profile.URL); err != nil {
		return nil, output.Errorf(9, "bad_url",
			"profile URL %q is not a valid URL: %v", r.Profile.URL, err)
	}
	return &Client{
		baseURL: strings.TrimRight(r.Profile.URL, "/"),
		apiKey:  r.Profile.APIKey,
		http:    &http.Client{Timeout: 60 * time.Second},
	}, nil
}

// BaseURL returns the configured instance base URL (no /api/v3 suffix).
func (c *Client) BaseURL() string { return c.baseURL }

// do issues an API request and decodes a JSON response into out (nil to discard
// the body). query and body may be nil.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	u := c.baseURL + "/api/v3" + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}

	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return output.Errorf(1, "marshal", "could not encode request body: %v", err)
		}
		reader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, u, reader)
	if err != nil {
		return output.Errorf(2, "bad_request", "could not build request: %v", err)
	}
	req.Header.Set("X-Api-Key", c.apiKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return classifyTransport(err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return classifyHTTP(resp, raw)
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return output.Errorf(5, "decode", "could not decode %s %s response: %v", method, path, err)
	}
	return nil
}

func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	return c.do(ctx, http.MethodGet, path, query, nil, out)
}

func (c *Client) post(ctx context.Context, path string, body, out any) error {
	return c.do(ctx, http.MethodPost, path, nil, body, out)
}

func (c *Client) del(ctx context.Context, path string, query url.Values) error {
	return c.do(ctx, http.MethodDelete, path, query, nil, nil)
}

func classifyTransport(err error) error {
	msg := err.Error()
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(msg, "context deadline exceeded") || strings.Contains(strings.ToLower(msg), "timeout") {
		return output.ErrorfHint(124, "timeout",
			"the instance may be slow or unreachable; check radarr doctor",
			"request to Radarr timed out: %v", err)
	}
	return output.ErrorfHint(8, "network",
		"check the instance URL is reachable and Radarr is running (radarr doctor)",
		"could not reach Radarr: %v", err)
}
