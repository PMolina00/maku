package meta

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/PMolina00/maku/internal/store"
)

// borrarImagenes borra <dirImg>/<id>/ (póster, fondo y miniaturas de episodios). La ruta se construye
// solo con el id numérico del título.
func borrarImagenes(dirImg string, titleID int64) error {
	if dirImg == "" || titleID <= 0 {
		return nil
	}
	if err := os.RemoveAll(filepath.Join(dirImg, strconv.FormatInt(titleID, 10))); err != nil {
		return fmt.Errorf("borrando imágenes del título %d: %w", titleID, err)
	}
	return nil
}

// Aplicar identifica a mano el título con el id de TMDB: reemplaza los metadatos, borra las imágenes
// anteriores, descarga las nuevas y vuelve a pedir reparto y episodios. Si TMDB falla, el título queda
// como estaba. Los fallos de imágenes o extras se registran y la pasada automática los reintenta.
func (c *Cliente) Aplicar(ctx context.Context, st *store.Store, dirImg string, t store.Title, tmdbID int64, log *slog.Logger) error {
	m, err := c.Detalle(ctx, t.Kind, tmdbID)
	if err != nil {
		return err
	}
	m.TitleID = t.ID
	if err := borrarImagenes(dirImg, t.ID); err != nil {
		return err
	}
	if err := st.GuardarMeta(m, time.Now()); err != nil {
		return err
	}
	if err := st.ReiniciarExtras(t.ID); err != nil {
		return err
	}
	if err := c.imagenes(ctx, dirImg, m); err != nil {
		log.Warn("metadatos: imágenes de la identificación manual", "titulo", t.Name, "error", err)
	} else if err := st.MarcarImagenes(t.ID); err != nil {
		return err
	} else if err := colorDeArchivo(st, dirImg, t.ID); err != nil {
		log.Warn("metadatos: color del póster", "titulo", t.Name, "error", err)
	}
	if m, err = st.LeerMeta(t.ID); err == nil {
		err = c.extras(ctx, st, dirImg, t, m, log)
	}
	if err != nil && ctx.Err() == nil {
		log.Warn("metadatos: reparto y episodios de la identificación manual", "titulo", t.Name, "error", err)
	}
	return nil
}

// Quitar deja el título sin metadatos ni imágenes y sin reidentificación automática.
func Quitar(st *store.Store, dirImg string, t store.Title) error {
	if err := borrarImagenes(dirImg, t.ID); err != nil {
		return err
	}
	return st.QuitarMeta(t.ID, time.Now())
}
