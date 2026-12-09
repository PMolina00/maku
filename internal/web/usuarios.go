package web

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

func init() { registrarRutas(registrarUsuarios) }

// registrarUsuarios adds GET /admin/usuarios ("cuentas" permission).
func registrarUsuarios(mux *http.ServeMux, d Deps) {
	mux.HandleFunc("GET /admin/usuarios", exigirPermiso("cuentas", func(w http.ResponseWriter, r *http.Request) {
		filas, err := filasUsuarios(d)
		if err != nil {
			errorPagina(w, r, err)
			return
		}
		pintar(w, r, http.StatusOK, ui.AdminUsuarios(assets.URLCSS, filas))
	}))
	mux.HandleFunc("POST /admin/usuarios", exigirPermiso("cuentas", usuariosPOST(d)))
}

// filasUsuarios returns the accounts sorted by username, case-insensitively.
func filasUsuarios(d Deps) ([]ui.UsuarioFila, error) {
	cuentas, err := d.Store.ListarCuentas()
	if err != nil {
		return nil, fmt.Errorf("listing accounts: %w", err)
	}
	slices.SortStableFunc(cuentas, func(a, b store.Cuenta) int {
		return strings.Compare(strings.ToLower(a.Usuario), strings.ToLower(b.Usuario))
	})
	filas := make([]ui.UsuarioFila, 0, len(cuentas))
	for _, c := range cuentas {
		perfiles, err := d.Store.PerfilesDe(c.ID)
		if err != nil {
			return nil, fmt.Errorf("profiles of %s: %w", c.Usuario, err)
		}
		fila := ui.NuevaUsuarioFila(c.Usuario, c.Rol, c.Administrar, c.Solicitar, c.AutoAprobar, c.Activa, len(perfiles))
		fila.ID = c.ID
		filas = append(filas, fila)
	}
	return filas, nil
}

// validarAlta returns the error message for the first invalid field, or "".
func validarAlta(usuario, clave, rol string) string {
	switch auth.ValidarUsuario(usuario) {
	case auth.ErrUsuarioCaracteres:
		return "The username can only contain unaccented letters, digits, dot, hyphen and underscore."
	case auth.ErrUsuarioLongitud:
		return "The username must be between 3 and 32 characters."
	}
	switch auth.ValidarClave(clave) {
	case auth.ErrClaveCorta:
		return "The password must be at least 8 characters: choose a longer one."
	case auth.ErrClaveLarga:
		return "The password can be at most 72 characters: choose a shorter one."
	}
	if rol != "admin" && rol != "usuario" {
		return "The role must be admin or usuario: choose one."
	}
	return ""
}

// usuariosPOST creates an active account with a bcrypt password and returns to the list.
func usuariosPOST(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !mismoOrigen(r) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}
		rechazar := func(msg string) {
			pintar(w, r, http.StatusBadRequest, ui.AdminUsuarioNuevo(assets.URLCSS, msg, r.PostForm.Get("usuario"), r.PostForm.Get("rol")))
		}
		if msg := validarAlta(r.PostForm.Get("usuario"), r.PostForm.Get("clave"), r.PostForm.Get("rol")); msg != "" {
			rechazar(msg)
			return
		}
		c := store.Cuenta{
			Usuario:     r.PostForm.Get("usuario"),
			Rol:         r.PostForm.Get("rol"),
			Administrar: r.PostForm.Get("administrar") != "",
			Solicitar:   r.PostForm.Get("solicitar") != "",
			AutoAprobar: r.PostForm.Get("auto_aprobar") != "",
			Activa:      true,
			Creada:      time.Now().Unix(),
		}
		if c.Rol == "admin" {
			c.Administrar, c.Solicitar, c.AutoAprobar = true, true, true
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(r.PostForm.Get("clave")), bcrypt.DefaultCost)
		if err != nil {
			errorPagina(w, r, fmt.Errorf("hashing password: %w", err))
			return
		}
		c.Hash = string(hash)
		if _, err := d.Store.CrearCuenta(c); errors.Is(err, store.ErrUsuarioRepetido) {
			rechazar("That username already exists: choose another one.")
			return
		} else if err != nil {
			errorPagina(w, r, fmt.Errorf("creating account: %w", err))
			return
		}
		http.Redirect(w, r, "/admin/usuarios", http.StatusSeeOther)
	}
}
