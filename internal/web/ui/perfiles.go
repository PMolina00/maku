package ui

import "github.com/a-h/templ"

// PerfilTarjeta es un perfil que se puede elegir en "¿Quién mira?".
type PerfilTarjeta struct {
	ID            int64
	Nombre, Color string
}

// PerfilesVista es el modelo de la pantalla "¿Quién mira?".
type PerfilesVista struct{ Perfiles []PerfilTarjeta }

// estiloColor devuelve el fondo del botón con el color del perfil, saneado.
// Con color vacío no se llama: las plantillas no emiten style.
func estiloColor(color string) templ.SafeCSS {
	return templ.SanitizeCSS("background", color)
}
