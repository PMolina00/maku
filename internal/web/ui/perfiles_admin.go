package ui

// PerfilAdminFila is a profile on the manage profiles page.
type PerfilAdminFila struct {
	ID            int64
	Nombre, Color string
}

// PerfilesAdminVista is the model of the manage profiles page.
type PerfilesAdminVista struct {
	Perfiles []PerfilAdminFila
	// Mensaje is the error shown above the list; empty if none.
	Mensaje string
}
