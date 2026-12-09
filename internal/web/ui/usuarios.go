package ui

import "context"

// UsuarioFila is a row of the Admin → Users page.
type UsuarioFila struct {
	ID                                  int64
	Usuario, Rol, Estado                string
	Administrar, Solicitar, AutoAprobar bool
	Activa                              bool
	Perfiles                            int
}

// UsuarioEditarVista is the model of the account edit form.
type UsuarioEditarVista struct {
	ID                                  int64
	Usuario, Rol, Error                 string
	Administrar, Solicitar, AutoAprobar bool
	Activa                              bool
}

// NuevaUsuarioFila builds the row with the status text "active" or "disabled".
func NuevaUsuarioFila(usuario, rol string, administrar, solicitar, autoAprobar, activa bool, perfiles int) UsuarioFila {
	estado := "disabled"
	if activa {
		estado = "active"
	}
	return UsuarioFila{Usuario: usuario, Rol: rol, Estado: estado, Administrar: administrar, Solicitar: solicitar,
		AutoAprobar: autoAprobar, Activa: activa, Perfiles: perfiles}
}

// rolTexto is the display label of a role; the stored value stays "admin" or "usuario".
func rolTexto(ctx context.Context, rol string) string {
	switch rol {
	case "admin", "usuario":
		return tr(ctx, "admin.role."+rol)
	}
	return rol
}

// estadoTexto is the status label of an account.
func estadoTexto(ctx context.Context, activa bool) string {
	if activa {
		return tr(ctx, "admin.status.active")
	}
	return tr(ctx, "admin.status.disabled")
}
