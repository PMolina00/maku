package ui

// CuentaVista es el modelo de la pantalla "Mi cuenta".
type CuentaVista struct {
	Usuario, Rol, Mensaje               string
	Administrar, Solicitar, AutoAprobar bool
}
