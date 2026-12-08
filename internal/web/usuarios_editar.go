package web

import (
	"net/http"
	"strconv"

	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

func init() { registrarRutas(registrarUsuariosEditar) }

// registrarUsuariosEditar añade GET y POST /admin/usuarios/{id} (permiso "cuentas").
func registrarUsuariosEditar(mux *http.ServeMux, d Deps) {
	// cargar lee la cuenta de la ruta; si no existe o falla, responde y devuelve false.
	cargar := func(w http.ResponseWriter, r *http.Request) (store.Cuenta, bool) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, "No existe esa cuenta."))
			return store.Cuenta{}, false
		}
		c, ok, err := d.Store.CuentaPorID(id)
		if err != nil {
			errorPagina(w, r, err)
			return store.Cuenta{}, false
		}
		if !ok {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, "No existe esa cuenta."))
			return store.Cuenta{}, false
		}
		return c, true
	}
	vista := func(c store.Cuenta, msg string) ui.UsuarioEditarVista {
		return ui.UsuarioEditarVista{
			ID: c.ID, Usuario: c.Usuario, Rol: c.Rol, Administrar: c.Administrar, Solicitar: c.Solicitar,
			AutoAprobar: c.AutoAprobar, Activa: c.Activa, Error: msg,
		}
	}

	mux.HandleFunc("GET /admin/usuarios/{id}", exigirPermiso("cuentas", func(w http.ResponseWriter, r *http.Request) {
		if c, ok := cargar(w, r); ok {
			pintar(w, r, http.StatusOK, ui.UsuarioEditar(assets.URLCSS, vista(c, "")))
		}
	}))

	mux.HandleFunc("POST /admin/usuarios/{id}", exigirPermiso("cuentas", func(w http.ResponseWriter, r *http.Request) {
		if !mismoOrigen(r) {
			http.Error(w, "origen no permitido", http.StatusForbidden)
			return
		}
		c, ok := cargar(w, r)
		if !ok {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "formulario inválido", http.StatusBadRequest)
			return
		}
		eraAdminActivo := c.Rol == "admin" && c.Activa
		c.Rol = "usuario"
		if r.PostForm.Get("rol") == "admin" {
			c.Rol = "admin"
		}
		c.Administrar = r.PostForm.Get("administrar") == "1" || c.Rol == "admin"
		c.Solicitar = r.PostForm.Get("solicitar") == "1" || c.Rol == "admin"
		c.AutoAprobar = r.PostForm.Get("auto_aprobar") == "1" || c.Rol == "admin"
		eraActiva := c.Activa
		c.Activa = r.PostForm.Get("activa") == "1"

		if eraAdminActivo && (c.Rol != "admin" || !c.Activa) {
			n, err := d.Store.ContarAdmins()
			if err != nil {
				errorPagina(w, r, err)
				return
			}
			if n <= 1 {
				// Se muestra el estado guardado, no el rechazado.
				orig, _, _ := d.Store.CuentaPorID(c.ID)
				pintar(w, r, http.StatusBadRequest, ui.UsuarioEditar(assets.URLCSS,
					vista(orig, "No podés quitar el rol admin ni desactivar a la última cuenta admin activa.")))
				return
			}
		}
		if err := d.Store.ActualizarCuenta(c); err != nil {
			errorPagina(w, r, err)
			return
		}
		if eraActiva && !c.Activa {
			if err := d.Auth.CerrarSesionesDe(c.ID); err != nil {
				errorPagina(w, r, err)
				return
			}
		}
		http.Redirect(w, r, "/admin/usuarios", http.StatusSeeOther)
	}))
}
