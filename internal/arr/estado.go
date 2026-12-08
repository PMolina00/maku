package arr

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// Version devuelve la versión de la aplicación según GET /api/v3/system/status.
func (c *Cliente) Version(ctx context.Context) (string, error) {
	var estado struct {
		Version string `json:"version"`
	}
	if err := c.pedir(ctx, http.MethodGet, "/api/v3/system/status", nil, &estado); err != nil {
		return "", err
	}
	return estado.Version, nil
}

// URLBase devuelve la base sin usuario, contraseña, consulta ni barra final; es apta para mostrar.
func (c *Cliente) URLBase() string {
	u, err := url.Parse(c.Base)
	if err != nil {
		return ""
	}
	u.User, u.RawQuery, u.Fragment = nil, "", ""
	return strings.TrimRight(u.String(), "/")
}
