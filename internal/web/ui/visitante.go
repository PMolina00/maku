package ui

import "context"

// Visitante is who views the page: their account, profile and permissions.
type Visitante struct {
	Usuario, Perfil, Color          string
	Administrar, Solicitar, Cuentas bool
}

type claveVisitante struct{}

// ConVisitante returns a derived context that stores the visitor.
func ConVisitante(ctx context.Context, v Visitante) context.Context {
	return context.WithValue(ctx, claveVisitante{}, v)
}

// VisitanteDe returns the visitor from the context, or an empty one if none.
func VisitanteDe(ctx context.Context) Visitante {
	v, _ := ctx.Value(claveVisitante{}).(Visitante)
	return v
}
