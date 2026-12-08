package ui

// UsuarioFila es una fila de la pantalla Admin → Usuarios.
type UsuarioFila struct {
	ID                                  int64
	Usuario, Rol, Estado                string
	Administrar, Solicitar, AutoAprobar bool
	Activa                              bool
	Perfiles                            int
}

// UsuarioEditarVista es el modelo del formulario de edición de una cuenta.
type UsuarioEditarVista struct {
	ID                                  int64
	Usuario, Rol, Error                 string
	Administrar, Solicitar, AutoAprobar bool
	Activa                              bool
}

// NuevaUsuarioFila arma la fila con el texto de estado "activa" o "desactivada".
func NuevaUsuarioFila(usuario, rol string, administrar, solicitar, autoAprobar, activa bool, perfiles int) UsuarioFila {
	estado := "desactivada"
	if activa {
		estado = "activa"
	}
	return UsuarioFila{Usuario: usuario, Rol: rol, Estado: estado, Administrar: administrar, Solicitar: solicitar,
		AutoAprobar: autoAprobar, Activa: activa, Perfiles: perfiles}
}
