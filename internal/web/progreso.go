package web

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/store"
)

// registrarProgreso adds POST /api/progreso/{fileID} (the router enforces the session).
func registrarProgreso(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("POST /api/progreso/{fileID}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("fileID"), 10, 64)
		if err != nil {
			http.Error(w, i18n.T(r.Context(), "browse.http.invalid_file"), http.StatusBadRequest)
			return
		}
		var cuerpo struct {
			Posicion, Duracion float64
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		if json.NewDecoder(r.Body).Decode(&cuerpo) != nil || !numeroValido(cuerpo.Posicion) || !numeroValido(cuerpo.Duracion) {
			http.Error(w, i18n.T(r.Context(), "browse.http.invalid_body"), http.StatusBadRequest)
			return
		}
		if _, err := st.ObtenerFile(id); errors.Is(err, sql.ErrNoRows) {
			http.Error(w, i18n.T(r.Context(), "browse.http.no_file"), http.StatusNotFound)
			return
		} else if err != nil {
			errorPagina(w, r, err)
			return
		}
		// Without an active profile nothing is saved.
		if perfil, ok := perfilDe(r); ok {
			if err := st.GuardarProgreso(perfil, id, cuerpo.Posicion, cuerpo.Duracion); err != nil {
				errorPagina(w, r, err)
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func numeroValido(f float64) bool { return f >= 0 && !math.IsInf(f, 0) && !math.IsNaN(f) }
