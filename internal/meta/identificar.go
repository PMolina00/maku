package meta

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/PMolina00/maku/internal/store"
)

const maxImagen = 5 << 20

// descargar downloads BaseImg/tam/ruta to dest atomically (tmp + rename), capped at 5 MB.
func (c *Cliente) descargar(ctx context.Context, tam, ruta, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseImg+"/"+tam+ruta, nil)
	if err != nil {
		return fmt.Errorf("image request: %w", sinURL(err))
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("downloading image: %w", sinURL(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("downloading image: response %d", resp.StatusCode)
	}
	datos, err := io.ReadAll(io.LimitReader(resp.Body, maxImagen+1))
	if err != nil {
		return fmt.Errorf("reading image: %w", sinURL(err))
	}
	if len(datos) > maxImagen {
		return errors.New("the image exceeds 5 MB")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return fmt.Errorf("creating the images directory: %w", err)
	}
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, datos, 0o640); err != nil {
		return fmt.Errorf("writing image: %w", err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("renaming image: %w", err)
	}
	return nil
}

// imagenes downloads the poster (w342) and backdrop (w780) of the title to dirImg/<id>/. An empty path is ignored.
func (c *Cliente) imagenes(ctx context.Context, dirImg string, m store.Meta) error {
	dir := filepath.Join(dirImg, strconv.FormatInt(m.TitleID, 10))
	var primero error
	for _, i := range []struct{ tam, ruta, nombre string }{{"w342", m.PosterPath, "poster.jpg"}, {"w780", m.FondoPath, "fondo.jpg"}} {
		if i.ruta == "" {
			continue
		}
		if err := c.descargar(ctx, i.tam, i.ruta, filepath.Join(dir, i.nombre)); err != nil && primero == nil {
			primero = err
		}
	}
	return primero
}

// identificar looks up and stores the metadata of a title; it returns ErrNoEncontrado if TMDB does not know it.
func (c *Cliente) identificar(ctx context.Context, st *store.Store, t store.Title) (store.Meta, error) {
	id, err := c.Buscar(ctx, t.Kind, t.Name, t.Year)
	if err != nil {
		return store.Meta{}, err
	}
	m, err := c.Detalle(ctx, t.Kind, id)
	if err != nil {
		return m, err
	}
	m.TitleID = t.ID
	return m, st.GuardarMeta(m, time.Now())
}

// Identificar walks the pending titles (not the unclassified ones), identifies them on TMDB and
// downloads their images. It stops when ctx is canceled. It logs a summary when done.
func Identificar(ctx context.Context, st *store.Store, c *Cliente, dirImg string, log *slog.Logger) {
	pend, err := st.TitulosPendientes(time.Now())
	if err != nil {
		log.Error("metadata: pending titles", "error", err)
		return
	}
	var ident, noEnc, errs int
	for _, t := range pend {
		if ctx.Err() != nil {
			break
		}
		m, err := st.LeerMeta(t.ID)
		if err == nil && m.Estado != store.MetaIdentificado {
			m, err = c.identificar(ctx, st, t)
			if errors.Is(err, ErrNoEncontrado) {
				if err := st.MarcarNoEncontrado(t.ID, time.Now()); err != nil {
					log.Error("metadata", "error", err)
				}
				noEnc++
				continue
			}
			if err == nil {
				ident++
			}
		}
		if err == nil {
			if err = c.imagenes(ctx, dirImg, m); err == nil {
				err = st.MarcarImagenes(t.ID)
			}
		}
		if err != nil {
			errs++
			if ctx.Err() == nil {
				log.Warn("metadata: error", "titulo", t.Name, "error", err)
			}
		}
	}
	log.Info("metadata: summary", "identificados", ident, "no_encontrados", noEnc, "errores", errs)
	CalcularColores(ctx, st, dirImg, log)
	Complementar(ctx, st, c, dirImg, log)
}
