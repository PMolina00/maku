// Package scan recorre las raíces de la biblioteca y sincroniza la base (sin ffprobe).
package scan

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/PMolina00/maku/internal/naming"
	"github.com/PMolina00/maku/internal/store"
)

// Resumen cuenta lo ocurrido en un escaneo.
type Resumen struct{ Nuevos, Actualizados, SinCambios, Borrados, Errores, SinClasificar int }

var extensiones = map[string]bool{".mkv": true, ".mp4": true, ".avi": true, ".m4v": true, ".webm": true}

// Escanear sincroniza la base con el contenido de las raíces. Los errores por archivo
// no abortan: se cuentan en Resumen.Errores. Respeta la cancelación de ctx.
func Escanear(ctx context.Context, st *store.Store, raices []string) (Resumen, error) {
	var r Resumen
	for _, raiz := range raices {
		if err := escanearRaiz(ctx, st, raiz, &r); err != nil {
			return r, err
		}
	}
	if err := st.BorrarHuerfanos(); err != nil {
		return r, err
	}
	return r, nil
}

func escanearRaiz(ctx context.Context, st *store.Store, raiz string, r *Resumen) error {
	lib, err := st.AsegurarLibrary(raiz, "mixta")
	if err != nil {
		return err
	}
	previos, err := st.RutasDeLibrary(lib)
	if err != nil {
		return err
	}
	vistos := map[string]bool{}
	err = filepath.WalkDir(raiz, func(ruta string, d fs.DirEntry, werr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if werr != nil {
			if ruta == raiz {
				return werr // raíz ilegible: abortar sin borrar nada de la base
			}
			r.Errores++
			if d != nil && d.IsDir() && ruta != raiz {
				return fs.SkipDir
			}
			return nil
		}
		if ruta != raiz && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() || !extensiones[strings.ToLower(filepath.Ext(ruta))] {
			return nil
		}
		vistos[ruta] = true
		if err := procesar(st, lib, raiz, ruta, d, r); err != nil {
			r.Errores++
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("recorrer %q: %w", raiz, err)
	}
	// Una raíz sin ningún vídeo cuando antes los había suele ser un NFS sin montar:
	// no se borra nada para no perder la biblioteca.
	if len(vistos) == 0 && len(previos) > 0 {
		return fmt.Errorf("la raíz %q no contiene vídeos pero la base tiene %d: ¿está montada?", raiz, len(previos))
	}
	for id, p := range previos {
		if vistos[p] {
			continue
		}
		if err := st.BorrarFile(id); err != nil {
			return err
		}
		r.Borrados++
	}
	return nil
}

// procesar crea o actualiza el file de un vídeo según su size y mtime.
func procesar(st *store.Store, lib int64, raiz, ruta string, d fs.DirEntry, r *Resumen) error {
	info, err := d.Info()
	if err != nil {
		return fmt.Errorf("leer info de %q: %w", ruta, err)
	}
	size, mtime := info.Size(), info.ModTime().UnixNano()
	// Se parsea la ruta relativa a la raíz para que las carpetas superiores no cuenten.
	rel, err := filepath.Rel(raiz, ruta)
	if err != nil {
		return fmt.Errorf("ruta relativa de %q: %w", ruta, err)
	}
	n, perr := naming.Parse(rel)
	f, ok, err := st.FilePorPath(ruta)
	if err != nil {
		return err
	}
	if ok {
		// Si cambió el reconocimiento del nombre, se rehace el file para no dejar duplicados.
		sinClas, err := st.FileSinClasificar(f.ID)
		if err != nil {
			return err
		}
		if sinClas != (perr != nil) {
			if err := st.BorrarFile(f.ID); err != nil {
				return err
			}
			ok = false
		}
	}
	if ok {
		if f.Size == size && f.Mtime == mtime {
			r.SinCambios++
			return nil
		}
		if err := st.ActualizarFile(f.ID, size, mtime); err != nil {
			return err
		}
		r.Actualizados++
		return nil
	}
	nf := store.File{Path: ruta, Size: size, Mtime: mtime}
	if perr != nil {
		// Nombre no reconocido: entra como película "sin clasificar" para poder reproducirla.
		base := strings.TrimSuffix(filepath.Base(ruta), filepath.Ext(ruta))
		if nf.TitleID, err = st.AsegurarTitleSinClasificar(lib, base, filepath.Base(filepath.Dir(ruta))); err != nil {
			return err
		}
		r.SinClasificar++
	} else if n.Tipo == naming.TipoEpisodio {
		t, err := st.AsegurarTitle(lib, "show", n.Titulo, n.Año)
		if err != nil {
			return err
		}
		se, err := st.AsegurarSeason(t, int64(n.Temporada))
		if err != nil {
			return err
		}
		if nf.EpisodeID, err = st.AsegurarEpisode(se, int64(n.Episodio)); err != nil {
			return err
		}
	} else if nf.TitleID, err = st.AsegurarTitle(lib, "movie", n.Titulo, n.Año); err != nil {
		return err
	}
	if _, err := st.InsertarFile(nf); err != nil {
		return err
	}
	if perr == nil {
		r.Nuevos++
	}
	return nil
}
