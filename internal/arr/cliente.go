// Package arr es un cliente mínimo de Radarr y Sonarr (API v3) para pedir títulos nuevos.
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

// ErrYaExiste indica que el título ya está en Radarr o Sonarr.
var ErrYaExiste = errors.New("el título ya está en la aplicación")

// ErrNoEncontrado indica que la aplicación no encontró el título.
var ErrNoEncontrado = errors.New("título no encontrado en la aplicación")

// ErrorHTTP es una respuesta no 2xx; conserva el código y el cuerpo para inspeccionarlos.
type ErrorHTTP struct {
	Codigo  int
	Cuerpo  []byte
	Mensaje string
	Ruta    string
}

func (e *ErrorHTTP) Error() string {
	return fmt.Sprintf("%s respondió %d: %s", e.Ruta, e.Codigo, e.Mensaje)
}

// Cliente es la base común de Radarr y Sonarr.
type Cliente struct {
	Base, Clave  string
	HTTP         *http.Client
	Perfil, Raiz string
}

// nuevoCliente quita las barras finales de la base (con "http://host:7878/" las rutas saldrían con
// "//api/..." y el servidor redirige al login) y no sigue redirecciones: la API nunca redirige, y una
// redirección (clave mala, base mal escrita) debe verse como error y no como una página HTML con 200.
func nuevoCliente(base, clave, perfil, raiz string) Cliente {
	return Cliente{Base: strings.TrimRight(base, "/"), Clave: clave, Perfil: perfil, Raiz: raiz,
		HTTP: &http.Client{Timeout: 15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// sinURL quita la URL (que lleva la base) de los errores de net/http.
func sinURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// pedir envía metodo ruta con entrada como JSON (si no es nil) y decodifica la respuesta en salida (si no es nil).
// Un estado no 2xx devuelve un *ErrorHTTP con el mensaje del servidor; nunca incluye la clave ni la URL base.
func (c *Cliente) pedir(ctx context.Context, metodo, ruta string, entrada, salida any) error {
	var cuerpoReq io.Reader
	if entrada != nil {
		b, err := json.Marshal(entrada)
		if err != nil {
			return fmt.Errorf("codificando la petición a %s: %w", ruta, err)
		}
		cuerpoReq = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, metodo, c.Base+ruta, cuerpoReq)
	if err != nil {
		return fmt.Errorf("petición a %s: %w", ruta, sinURL(err))
	}
	req.Header.Set("X-Api-Key", c.Clave)
	req.Header.Set("Accept", "application/json")
	if entrada != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("petición a %s: %w", ruta, sinURL(err))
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
		return fmt.Errorf("leyendo la respuesta de %s: %w", ruta, sinURL(errLeer))
	}
	if salida != nil {
		if err := json.Unmarshal(cuerpo, salida); err != nil {
			return fmt.Errorf("interpretando la respuesta de %s: %w", ruta, err)
		}
	}
	return nil
}

// resolverPerfil devuelve el id del perfil de calidad: el primero si nombre está vacío, o el que coincide sin distinguir mayúsculas.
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
		return 0, errors.New("no hay perfiles de calidad configurados")
	}
	return 0, fmt.Errorf("perfil de calidad %q no encontrado", nombre)
}

// resolverRaiz devuelve raiz si se indica; si no, la primera carpeta raíz configurada.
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
		return "", errors.New("no hay carpetas raíz configuradas")
	}
	return carpetas[0].Path, nil
}

// Comprobar verifica la conexión y la clave con GET /api/v3/system/status.
func (c *Cliente) Comprobar(ctx context.Context) error {
	return c.pedir(ctx, http.MethodGet, "/api/v3/system/status", nil, nil)
}
