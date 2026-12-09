package meta

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"path/filepath"
	"strconv"
	"time"

	"github.com/PMolina00/maku/internal/store"
)

const maxReparto = 8

// Reparto returns the first cast members of the movie (kind "movie") or series ("show").
func (c *Cliente) Reparto(ctx context.Context, kind string, id int64) ([]store.Actor, error) {
	ruta := "/3/movie/" + strconv.FormatInt(id, 10) + "/credits"
	if kind == "show" {
		ruta = "/3/tv/" + strconv.FormatInt(id, 10) + "/aggregate_credits"
	}
	cuerpo, err := c.get(ctx, ruta, url.Values{"language": {c.Idioma}})
	if err != nil {
		return nil, err
	}
	var r struct {
		Cast []struct {
			Name      string `json:"name"`
			Character string `json:"character"`
			Roles     []struct {
				Character string `json:"character"`
			} `json:"roles"`
		} `json:"cast"`
	}
	if err := json.Unmarshal(cuerpo, &r); err != nil {
		return nil, fmt.Errorf("parsing credits from TMDB: %w", err)
	}
	out := []store.Actor{}
	for _, x := range r.Cast {
		if x.Name == "" || len(out) >= maxReparto {
			continue
		}
		p := x.Character
		if p == "" && len(x.Roles) > 0 {
			p = x.Roles[0].Character
		}
		out = append(out, store.Actor{Nombre: x.Name, Personaje: p})
	}
	return out, nil
}

// episodioTMDB is an episode of a TMDB season.
type episodioTMDB struct {
	Numero    int64  `json:"episode_number"`
	Nombre    string `json:"name"`
	Resumen   string `json:"overview"`
	Fecha     string `json:"air_date"`
	Minutos   int    `json:"runtime"`
	StillPath string `json:"still_path"`
}

func (c *Cliente) temporada(ctx context.Context, id, n int64, idioma string) ([]episodioTMDB, error) {
	cuerpo, err := c.get(ctx, fmt.Sprintf("/3/tv/%d/season/%d", id, n), url.Values{"language": {idioma}})
	if err != nil {
		return nil, err
	}
	var r struct {
		Episodes []episodioTMDB `json:"episodes"`
	}
	if err := json.Unmarshal(cuerpo, &r); err != nil {
		return nil, fmt.Errorf("parsing season from TMDB: %w", err)
	}
	return r.Episodes, nil
}

// Temporada requests the episodes of season n; if any has no description it fills it in with en-US.
func (c *Cliente) Temporada(ctx context.Context, id, n int64) ([]episodioTMDB, error) {
	eps, err := c.temporada(ctx, id, n, c.Idioma)
	if err != nil || c.Idioma == "en-US" {
		return eps, err
	}
	falta := false
	for _, e := range eps {
		falta = falta || e.Resumen == ""
	}
	if !falta {
		return eps, nil
	}
	en, err := c.temporada(ctx, id, n, "en-US")
	if err != nil {
		return eps, nil
	}
	for i := range eps {
		for _, x := range en {
			if x.Numero == eps[i].Numero && eps[i].Resumen == "" {
				eps[i].Resumen = x.Resumen
			}
		}
	}
	return eps, nil
}

// extras stores the cast and episode data of an identified title.
func (c *Cliente) extras(ctx context.Context, st *store.Store, dirImg string, t store.Title, m store.Meta, log *slog.Logger) error {
	ahora := time.Now()
	if !m.ExtrasListas && m.ExtraIntento.Before(ahora.Add(-7*24*time.Hour)) {
		rep, err := c.Reparto(ctx, t.Kind, m.TmdbID)
		if err == nil {
			err = st.GuardarReparto(t.ID, rep, ahora)
		}
		if err != nil {
			if ctx.Err() == nil {
				_ = st.MarcarExtraIntentado(t.ID, ahora)
			}
			return err
		}
	}
	if t.Kind != "show" {
		return nil
	}
	temps, err := st.TemporadasPendientes(t.ID, ahora)
	if err != nil {
		return err
	}
	for _, n := range temps {
		eps, err := c.Temporada(ctx, m.TmdbID, n)
		if err != nil && !errors.Is(err, ErrNoEncontrado) {
			return err
		}
		for _, e := range eps {
			em := store.EpisodioMeta{Titulo: e.Nombre, Descripcion: e.Resumen, Fecha: e.Fecha, Minutos: e.Minutos}
			if e.StillPath != "" {
				dest := filepath.Join(dirImg, strconv.FormatInt(t.ID, 10), "ep", fmt.Sprintf("%dx%d.jpg", n, e.Numero))
				if err := c.descargar(ctx, "w300", e.StillPath, dest); err != nil {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					log.Warn("metadata: episode thumbnail", "titulo", t.Name, "temporada", n, "episodio", e.Numero, "error", err)
				} else {
					em.Miniatura = true
				}
			}
			if err := st.GuardarEpisodio(t.ID, n, e.Numero, em, time.Now()); err != nil {
				return err
			}
		}
		if err := st.MarcarTemporadaIntentada(t.ID, n, time.Now()); err != nil {
			return err
		}
	}
	return nil
}

// Complementar requests the cast and episode data for already identified titles that
// lack them. It stops when ctx is canceled.
func Complementar(ctx context.Context, st *store.Store, c *Cliente, dirImg string, log *slog.Logger) {
	pend, err := st.TitulosConExtras(time.Now())
	if err != nil {
		log.Error("metadata: titles with pending data", "error", err)
		return
	}
	var ok, errs int
	for _, t := range pend {
		if ctx.Err() != nil {
			break
		}
		m, err := st.LeerMeta(t.ID)
		if err == nil {
			err = c.extras(ctx, st, dirImg, t, m, log)
		}
		if err != nil {
			errs++
			if ctx.Err() == nil {
				log.Warn("metadata: cast and episodes", "titulo", t.Name, "error", err)
			}
			continue
		}
		ok++
	}
	if len(pend) > 0 {
		log.Info("metadata: cast and episodes", "completados", ok, "errores", errs)
	}
}
