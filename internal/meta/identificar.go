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

// descargar baja BaseImg/tam/ruta a dest de forma atómica (tmp + rename), con tope de 5 MB.
func (c *Cliente) descargar(ctx context.Context, tam, ruta, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseImg+"/"+tam+ruta, nil)
	if err != nil {
		return fmt.Errorf("petición de imagen: %w", sinURL(err))
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("descargando imagen: %w", sinURL(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("descargando imagen: respuesta %d", resp.StatusCode)
	}
	datos, err := io.ReadAll(io.LimitReader(resp.Body, maxImagen+1))
	if err != nil {
		return fmt.Errorf("leyendo imagen: %w", sinURL(err))
	}
	if len(datos) > maxImagen {
		return errors.New("la imagen supera los 5 MB")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return fmt.Errorf("creando el directorio de imágenes: %w", err)
	}
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, datos, 0o640); err != nil {
		return fmt.Errorf("escribiendo imagen: %w", err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("renombrando imagen: %w", err)
	}
	return nil
}

// imagenes descarga póster (w342) y fondo (w780) del título a dirImg/<id>/. Una ruta vacía se ignora.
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

// identificar busca y guarda los metadatos de un título; devuelve ErrNoEncontrado si TMDB no lo conoce.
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

// Identificar recorre los títulos pendientes (no los sin clasificar), los identifica en TMDB y
// descarga sus imágenes. Se detiene al cancelarse ctx. Registra un resumen al terminar.
func Identificar(ctx context.Context, st *store.Store, c *Cliente, dirImg string, log *slog.Logger) {
	pend, err := st.TitulosPendientes(time.Now())
	if err != nil {
		log.Error("metadatos: títulos pendientes", "error", err)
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
					log.Error("metadatos", "error", err)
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
				log.Warn("metadatos: error", "titulo", t.Name, "error", err)
			}
		}
	}
	log.Info("metadatos: resumen", "identificados", ident, "no_encontrados", noEnc, "errores", errs)
	CalcularColores(ctx, st, dirImg, log)
	Complementar(ctx, st, c, dirImg, log)
}
