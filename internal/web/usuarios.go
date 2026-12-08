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

// registrarUsuarios añade GET /admin/usuarios (permiso "cuentas").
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

// filasUsuarios devuelve las cuentas ordenadas por usuario sin distinguir mayúsculas.
func filasUsuarios(d Deps) ([]ui.UsuarioFila, error) {
	cuentas, err := d.Store.ListarCuentas()
	if err != nil {
		return nil, fmt.Errorf("listar cuentas: %w", err)
	}
	slices.SortStableFunc(cuentas, func(a, b store.Cuenta) int {
		return strings.Compare(strings.ToLower(a.Usuario), strings.ToLower(b.Usuario))
	})
	filas := make([]ui.UsuarioFila, 0, len(cuentas))
	for _, c := range cuentas {
		perfiles, err := d.Store.PerfilesDe(c.ID)
		if err != nil {
			return nil, fmt.Errorf("perfiles de %s: %w", c.Usuario, err)
		}
		fila := ui.NuevaUsuarioFila(c.Usuario, c.Rol, c.Administrar, c.Solicitar, c.AutoAprobar, c.Activa, len(perfiles))
		fila.ID = c.ID
		filas = append(filas, fila)
	}
	return filas, nil
}

// validarAlta devuelve el mensaje de error (en voseo) del primer campo inválido, o "".
func validarAlta(usuario, clave, rol string) string {
	switch auth.ValidarUsuario(usuario) {
	case auth.ErrUsuarioCaracteres:
		return "El usuario solo puede tener letras sin tildes, números, punto, guion y guion bajo: revisalo."
	case auth.ErrUsuarioLongitud:
		return "El usuario debe tener entre 3 y 32 caracteres: corregilo."
	}
	switch auth.ValidarClave(clave) {
	case auth.ErrClaveCorta:
		return "La clave debe tener al menos 8 caracteres: elegí una más larga."
	case auth.ErrClaveLarga:
		return "La clave puede tener como máximo 72 caracteres: elegí una más corta."
	}
	if rol != "admin" && rol != "usuario" {
		return "El rol debe ser admin o usuario: elegí uno."
	}
	return ""
}

// usuariosPOST crea una cuenta activa con la clave en bcrypt y vuelve a la lista.
func usuariosPOST(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !mismoOrigen(r) {
			http.Error(w, "origen no permitido", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "formulario inválido", http.StatusBadRequest)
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
			errorPagina(w, r, fmt.Errorf("hashear clave: %w", err))
			return
		}
		c.Hash = string(hash)
		if _, err := d.Store.CrearCuenta(c); errors.Is(err, store.ErrUsuarioRepetido) {
			rechazar("Ese usuario ya existe: elegí otro nombre.")
			return
		} else if err != nil {
			errorPagina(w, r, fmt.Errorf("crear cuenta: %w", err))
			return
		}
		http.Redirect(w, r, "/admin/usuarios", http.StatusSeeOther)
	}
}
