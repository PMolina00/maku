package ui

// PerfilAdminFila es un perfil en la pantalla de administración de perfiles.
type PerfilAdminFila struct {
	ID            int64
	Nombre, Color string
}

// PerfilesAdminVista es el modelo de la página de administración de perfiles.
type PerfilesAdminVista struct {
	Perfiles []PerfilAdminFila
	// Mensaje es el error a mostrar encima de la lista; vacío si no hay.
	Mensaje string
}
