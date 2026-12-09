package arr

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// Version returns the application version according to GET /api/v3/system/status.
func (c *Cliente) Version(ctx context.Context) (string, error) {
	var estado struct {
		Version string `json:"version"`
	}
	if err := c.pedir(ctx, http.MethodGet, "/api/v3/system/status", nil, &estado); err != nil {
		return "", err
	}
	return estado.Version, nil
}

// URLBase returns the base without user, password, query or trailing slash; it is safe to display.
func (c *Cliente) URLBase() string {
	u, err := url.Parse(c.Base)
	if err != nil {
		return ""
	}
	u.User, u.RawQuery, u.Fragment = nil, "", ""
	return strings.TrimRight(u.String(), "/")
}
