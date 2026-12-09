package ui

import "github.com/a-h/templ"

// PerfilTarjeta is a profile that can be picked on "Who's watching?".
type PerfilTarjeta struct {
	ID            int64
	Nombre, Color string
}

// PerfilesVista is the model of the "Who's watching?" page.
type PerfilesVista struct{ Perfiles []PerfilTarjeta }

// estiloColor returns the button background in the profile color, sanitized.
// It is not called with an empty color: templates then emit no style.
func estiloColor(color string) templ.SafeCSS {
	return templ.SanitizeCSS("background", color)
}
