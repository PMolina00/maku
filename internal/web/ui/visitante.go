package ui

import "context"

// Visitante es quien mira la página: su cuenta, perfil y permisos.
type Visitante struct {
	Usuario, Perfil, Color          string
	Administrar, Solicitar, Cuentas bool
}

type claveVisitante struct{}

// ConVisitante devuelve un contexto derivado que guarda al visitante.
func ConVisitante(ctx context.Context, v Visitante) context.Context {
	return context.WithValue(ctx, claveVisitante{}, v)
}

// VisitanteDe devuelve el visitante del contexto, o uno vacío si no hay.
func VisitanteDe(ctx context.Context) Visitante {
	v, _ := ctx.Value(claveVisitante{}).(Visitante)
	return v
}
