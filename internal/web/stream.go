package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/playplan"
	"github.com/PMolina00/maku/internal/session"
)

const caducidadExterno = 12 * time.Hour

type capsJSON struct {
	Video []string `json:"video"`
	Audio []string `json:"audio"`
}

type audioJSON struct {
	Indice  int    `json:"indice"`
	Idioma  string `json:"idioma"`
	Titulo  string `json:"titulo"`
	Accion  string `json:"accion"`
	Canales int    `json:"canales"`
	Codec   string `json:"codec"`
	Defecto bool   `json:"defecto"`
}

type playJSON struct {
	Via     string `json:"via"`
	Motivo  string `json:"motivo"`
	URL     string `json:"url"`
	Externo string `json:"externo"`
	// ExternoCaducaH: validity in hours of the Externo token.
	ExternoCaducaH int         `json:"externo_caduca_h"`
	Duracion       float64     `json:"duracion"`
	Audios         []audioJSON `json:"audios"`
	Subs           []subJSON   `json:"subs"`
	// Optim is only included when the video does not play as-is, a compatible version can be prepared
	// and the account has the "administrar" permission.
	Optim *optimJSON `json:"optim,omitempty"`
}

func conjunto(l []string) map[string]bool {
	m := map[string]bool{}
	for _, s := range l {
		m[s] = true
	}
	return m
}

// registrarStream adds POST /api/play/{fileID} and the /stream/{sid}/... routes (the router enforces the session).
func registrarStream(mux *http.ServeMux, d Deps) {
	sinGestor := func(w http.ResponseWriter, r *http.Request) bool {
		if d.Sesiones == nil {
			http.Error(w, i18n.T(r.Context(), "browse.http.playback_unavailable"), http.StatusServiceUnavailable)
		}
		return d.Sesiones == nil
	}
	fallo := func(w http.ResponseWriter, r *http.Request, err error) {
		switch {
		case errors.Is(err, session.ErrRendition), errors.Is(err, session.ErrFueraDeRango):
			http.NotFound(w, r)
		default:
			d.Logger.Error("streaming", "ruta", r.URL.Path, "error", err)
			http.Error(w, i18n.T(r.Context(), "browse.http.internal"), http.StatusInternalServerError)
		}
	}

	mux.HandleFunc("POST /api/play/{fileID}", func(w http.ResponseWriter, r *http.Request) {
		if sinGestor(w, r) {
			return
		}
		id, err := strconv.ParseInt(r.PathValue("fileID"), 10, 64)
		var c capsJSON
		if err != nil || id <= 0 || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c) != nil {
			http.Error(w, i18n.T(r.Context(), "browse.http.invalid_request"), http.StatusBadRequest)
			return
		}
		f, err := d.Store.ObtenerFile(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		ruta, err := dentroDeRaices(f.Path, d.Raices)
		if err != nil {
			d.Logger.Warn("play rejected", "id", id, "error", err)
			http.NotFound(w, r)
			return
		}
		s, err := d.Sesiones.Abrir(r.Context(), id, ruta, playplan.Caps{Video: conjunto(c.Video), Audio: conjunto(c.Audio)})
		if errors.Is(err, session.ErrNoPreparado) {
			http.Error(w, i18n.T(r.Context(), "browse.http.not_ready"), http.StatusConflict)
			return
		} else if err != nil {
			fallo(w, r, err)
			return
		}
		p := s.Plan()
		rec := "/file/" + strconv.FormatInt(id, 10)
		cuenta, _ := cuentaDe(r)
		out := playJSON{Via: string(p.Via), Motivo: motivoPlan(r.Context(), p.Motivo), Duracion: s.Duracion(), Audios: []audioJSON{}, Subs: pistasSubs(r.Context(), d, id),
			Externo: enlaceExterno(d.ClaveHMAC, id, cuenta.ID, time.Now().Add(caducidadExterno)), ExternoCaducaH: int(caducidadExterno.Hours())}
		if p.Via == playplan.Externo && p.Video >= 0 && d.Optim != nil && puedeOptimizar(r) {
			out.Optim = estadoOptim(d.Optim, id, ruta)
		}
		switch p.Via {
		case playplan.Directo:
			out.URL = rec
		case playplan.HLS:
			out.URL = "/stream/" + s.ID() + "/master.m3u8"
		}
		for i, a := range p.Audios {
			out.Audios = append(out.Audios, audioJSON{i, a.Lang, a.Title, string(a.Accion), a.Canales, a.Codec, a.Default})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})

	// sesion resolves {sid}; if it does not exist it responds 404.
	sesion := func(w http.ResponseWriter, r *http.Request) *session.Sesion {
		if sinGestor(w, r) {
			return nil
		}
		s, ok := d.Sesiones.Sesion(r.PathValue("sid"))
		if !ok {
			http.NotFound(w, r)
			return nil
		}
		return s
	}

	mux.HandleFunc("GET /stream/{sid}/{lista}", func(w http.ResponseWriter, r *http.Request) {
		s := sesion(w, r)
		if s == nil {
			return
		}
		nombre, ok := strings.CutSuffix(r.PathValue("lista"), ".m3u8")
		if !ok {
			http.NotFound(w, r)
			return
		}
		var cuerpo string
		if nombre == "master" {
			a, err := strconv.Atoi(r.URL.Query().Get("a"))
			if err != nil {
				a = -1 // missing or invalid parameter: default track
			}
			cuerpo = s.Master(a)
		} else {
			var err error
			if cuerpo, err = s.Playlist(nombre); err != nil {
				fallo(w, r, err)
				return
			}
		}
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(cuerpo))
	})

	mux.HandleFunc("GET /stream/{sid}/{rend}/{archivo}", func(w http.ResponseWriter, r *http.Request) {
		s := sesion(w, r)
		if s == nil {
			return
		}
		var datos []byte
		var err error
		if a := r.PathValue("archivo"); a == "init.mp4" {
			datos, err = s.Init(r.Context(), r.PathValue("rend"))
		} else if num, ok := strings.CutSuffix(a, ".m4s"); ok {
			n, e := strconv.Atoi(num)
			if e != nil || n < 0 {
				http.NotFound(w, r)
				return
			}
			datos, err = s.Segmento(r.Context(), r.PathValue("rend"), n)
		} else {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			fallo(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Cache-Control", "private, max-age=3600")
		_, _ = w.Write(datos)
	})
}

// motivoPlan translates the plan reason built in playplan/session (English, a small fixed
// set), including the COPY / DIRECT tags; unknown texts are kept as they are.
func motivoPlan(ctx context.Context, m string) string {
	if resto, ok := strings.CutPrefix(m, "compatible version · "); ok {
		return i18n.T(ctx, "browse.reason.compatible", motivoPlan(ctx, resto))
	}
	switch m {
	case "DIRECT":
		return i18n.T(ctx, "browse.reason.direct")
	case "COPY":
		return i18n.T(ctx, "browse.reason.copy")
	}
	if a, ok := strings.CutPrefix(m, "COPY / AUDIO→"); ok {
		return i18n.T(ctx, "browse.reason.copy_audio", a)
	}
	if m == "no video: open in an external player" {
		return i18n.T(ctx, "browse.reason.no_video")
	}
	if c, ok := strings.CutPrefix(m, "video "); ok {
		if c, ok = strings.CutSuffix(c, " not supported: open in an external player"); ok {
			return i18n.T(ctx, "browse.reason.unsupported", c)
		}
	}
	return m
}
