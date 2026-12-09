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

// borrarImagenes deletes <dirImg>/<id>/ (poster, backdrop and episode thumbnails). The path is built
// only from the numeric title id.
func borrarImagenes(dirImg string, titleID int64) error {
	if dirImg == "" || titleID <= 0 {
		return nil
	}
	if err := os.RemoveAll(filepath.Join(dirImg, strconv.FormatInt(titleID, 10))); err != nil {
		return fmt.Errorf("deleting images of title %d: %w", titleID, err)
	}
	return nil
}

// Aplicar identifies the title by hand with the TMDB id: it replaces the metadata, deletes the previous
// images, downloads the new ones and requests cast and episodes again. If TMDB fails, the title is left
// as it was. Image or extras failures are logged and the automatic pass retries them.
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
		log.Warn("metadata: images from manual identification", "titulo", t.Name, "error", err)
	} else if err := st.MarcarImagenes(t.ID); err != nil {
		return err
	} else if err := colorDeArchivo(st, dirImg, t.ID); err != nil {
		log.Warn("metadata: poster color", "titulo", t.Name, "error", err)
	}
	if m, err = st.LeerMeta(t.ID); err == nil {
		err = c.extras(ctx, st, dirImg, t, m, log)
	}
	if err != nil && ctx.Err() == nil {
		log.Warn("metadata: cast and episodes from manual identification", "titulo", t.Name, "error", err)
	}
	return nil
}

// Quitar leaves the title without metadata or images and without automatic re-identification.
func Quitar(st *store.Store, dirImg string, t store.Title) error {
	if err := borrarImagenes(dirImg, t.ID); err != nil {
		return err
	}
	return st.QuitarMeta(t.ID, time.Now())
}
