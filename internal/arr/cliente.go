// Package arr is a minimal Radarr and Sonarr (API v3) client for requesting new titles.
package arr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrYaExiste indicates that the title is already in Radarr or Sonarr.
var ErrYaExiste = errors.New("the title is already in the application")

// ErrNoEncontrado indicates that the application did not find the title.
var ErrNoEncontrado = errors.New("title not found in the application")

// ErrorHTTP is a non-2xx response; it keeps the code and the body for inspection.
type ErrorHTTP struct {
	Codigo  int
	Cuerpo  []byte
	Mensaje string
	Ruta    string
}

func (e *ErrorHTTP) Error() string {
	return fmt.Sprintf("%s responded %d: %s", e.Ruta, e.Codigo, e.Mensaje)
}

// Cliente is the common base of Radarr and Sonarr.
type Cliente struct {
	Base, Clave  string
	HTTP         *http.Client
	Perfil, Raiz string
}

// nuevoCliente strips trailing slashes from the base (with "http://host:7878/" paths would come out as
// "//api/..." and the server redirects to the login) and does not follow redirects: the API never redirects, and a
// redirect (bad key, mistyped base) must show up as an error and not as an HTML page with 200.
func nuevoCliente(base, clave, perfil, raiz string) Cliente {
	return Cliente{Base: strings.TrimRight(base, "/"), Clave: clave, Perfil: perfil, Raiz: raiz,
		HTTP: &http.Client{Timeout: 15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// sinURL strips the URL (which carries the base) from net/http errors.
func sinURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// pedir sends metodo ruta with entrada as JSON (if not nil) and decodes the response into salida (if not nil).
// A non-2xx status returns an *ErrorHTTP with the server message; it never includes the key or the base URL.
func (c *Cliente) pedir(ctx context.Context, metodo, ruta string, entrada, salida any) error {
	var cuerpoReq io.Reader
	if entrada != nil {
		b, err := json.Marshal(entrada)
		if err != nil {
			return fmt.Errorf("encoding request to %s: %w", ruta, err)
		}
		cuerpoReq = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, metodo, c.Base+ruta, cuerpoReq)
	if err != nil {
		return fmt.Errorf("request to %s: %w", ruta, sinURL(err))
	}
	req.Header.Set("X-Api-Key", c.Clave)
	req.Header.Set("Accept", "application/json")
	if entrada != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("request to %s: %w", ruta, sinURL(err))
	}
	defer resp.Body.Close()
	cuerpo, errLeer := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg := strings.TrimSpace(string(cuerpo))
		var m struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(cuerpo, &m) == nil && m.Message != "" {
			msg = m.Message
		}
		return &ErrorHTTP{Codigo: resp.StatusCode, Cuerpo: cuerpo, Mensaje: msg, Ruta: ruta}
	}
	if errLeer != nil {
		return fmt.Errorf("reading response from %s: %w", ruta, sinURL(errLeer))
	}
	if salida != nil {
		if err := json.Unmarshal(cuerpo, salida); err != nil {
			return fmt.Errorf("parsing response from %s: %w", ruta, err)
		}
	}
	return nil
}

// resolverPerfil returns the quality profile id: the first one if nombre is empty, or the one that matches case-insensitively.
func (c *Cliente) resolverPerfil(ctx context.Context, nombre string) (int, error) {
	var perfiles []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}
	if err := c.pedir(ctx, http.MethodGet, "/api/v3/qualityprofile", nil, &perfiles); err != nil {
		return 0, err
	}
	for _, p := range perfiles {
		if nombre == "" || strings.EqualFold(p.Name, nombre) {
			return p.ID, nil
		}
	}
	if nombre == "" {
		return 0, errors.New("no quality profiles configured")
	}
	return 0, fmt.Errorf("quality profile %q not found", nombre)
}

// resolverRaiz returns raiz if given; otherwise the first configured root folder.
func (c *Cliente) resolverRaiz(ctx context.Context, raiz string) (string, error) {
	if raiz != "" {
		return raiz, nil
	}
	var carpetas []struct {
		Path string `json:"path"`
	}
	if err := c.pedir(ctx, http.MethodGet, "/api/v3/rootfolder", nil, &carpetas); err != nil {
		return "", err
	}
	if len(carpetas) == 0 {
		return "", errors.New("no root folders configured")
	}
	return carpetas[0].Path, nil
}

// Comprobar verifies the connection and the key with GET /api/v3/system/status.
func (c *Cliente) Comprobar(ctx context.Context) error {
	return c.pedir(ctx, http.MethodGet, "/api/v3/system/status", nil, nil)
}
