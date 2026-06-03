package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/kdubb1337/radarr-cli/internal/output"
)

// classifyHTTP maps a Radarr error response to a typed exit code + structured
// message. Radarr returns errors in a few shapes:
//   - {"message": "..."}              (most 401/404/500)
//   - [{"errorMessage": "...", ...}]  (400 validation, e.g. "already added")
//   - {"errors": {...}}               (model-state validation)
//
// extractMessage handles all three with a raw-body fallback.
func classifyHTTP(resp *http.Response, body []byte) error {
	msg := extractMessage(body)

	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return output.ErrorfHint(4, "auth",
			"check the API key (Settings → General → Security) and that this profile points at the right instance",
			"Radarr rejected the API key (HTTP %d)%s", resp.StatusCode, suffix(msg))
	case http.StatusNotFound:
		return output.Errorf(3, "not_found", "not found (HTTP 404)%s", suffix(msg))
	case http.StatusConflict:
		return output.Errorf(6, "conflict", "conflict (HTTP 409)%s", suffix(msg))
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return output.Errorf(9, "validation", "Radarr rejected the request (HTTP %d)%s", resp.StatusCode, suffix(msg))
	case http.StatusTooManyRequests:
		hint := "retry after a short delay"
		if ra := resp.Header.Get("Retry-After"); ra != "" {
			hint = "retry after " + ra + "s (Retry-After)"
		}
		return output.ErrorfHint(7, "rate_limited", hint, "rate limited (HTTP 429)%s", suffix(msg))
	}
	if resp.StatusCode >= 500 {
		return output.ErrorfHint(5, "api",
			"upstream error; retry with backoff, then check the Radarr server logs",
			"Radarr server error (HTTP %d)%s", resp.StatusCode, suffix(msg))
	}
	return output.Errorf(5, "api", "unexpected response (HTTP %d)%s", resp.StatusCode, suffix(msg))
}

func suffix(msg string) string {
	if msg == "" {
		return ""
	}
	return ": " + msg
}

func extractMessage(body []byte) string {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return ""
	}

	// {"message": "..."} or {"error": "..."}
	var obj struct {
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(body, &obj) == nil {
		if obj.Message != "" {
			return obj.Message
		}
		if obj.Error != "" {
			return obj.Error
		}
	}

	// [{"errorMessage": "...", "propertyName": "..."}]
	var arr []struct {
		ErrorMessage string `json:"errorMessage"`
		PropertyName string `json:"propertyName"`
	}
	if json.Unmarshal(body, &arr) == nil && len(arr) > 0 {
		parts := make([]string, 0, len(arr))
		for _, e := range arr {
			if e.ErrorMessage == "" {
				continue
			}
			if e.PropertyName != "" {
				parts = append(parts, fmt.Sprintf("%s: %s", e.PropertyName, e.ErrorMessage))
			} else {
				parts = append(parts, e.ErrorMessage)
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, "; ")
		}
	}

	// Fallback: raw body, truncated so we never dump a huge HTML error page.
	if len(trimmed) > 300 {
		trimmed = trimmed[:300] + "…"
	}
	return trimmed
}
