package ui

// CuentaVista is the model of the "My account" page.
type CuentaVista struct {
	Usuario, Rol, Mensaje               string
	Administrar, Solicitar, AutoAprobar bool
}
