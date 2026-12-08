package ui

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/a-h/templ"
)

func renderPantalla(t *testing.T, c templ.Component) string {
	t.Helper()
	var sb strings.Builder
	ctx := ConVisitante(context.Background(), Visitante{Usuario: "ana"})
	if err := c.Render(ctx, &sb); err != nil {
		t.Fatal(err)
	}
	return sb.String()
}

// CA-1, CA-4: cada botón de perfil conserva su style con el color de su perfil.
func TestPerfilesBotonConservaColor(t *testing.T) {
	v := PerfilesVista{Perfiles: []PerfilTarjeta{{ID: 1, Nombre: "Ana", Color: "#ff0000"}, {ID: 2, Nombre: "Leo", Color: "#0000ff"}}}
	html := renderPantalla(t, Perfiles("", v))
	botones := regexp.MustCompile(`<button[^>]*mk-perfil-btn[^>]*>`).FindAllString(html, -1)
	if len(botones) != 2 {
		t.Fatalf("botones mk-perfil-btn = %d, quiero 2", len(botones))
	}
	estilo := regexp.MustCompile(`style="([^"]*)"`)
	var estilos []string
	for i, b := range botones {
		m := estilo.FindStringSubmatch(b)
		if m == nil || !strings.Contains(m[1], v.Perfiles[i].Color) {
			t.Errorf("botón %d sin el color %s: %s", i, v.Perfiles[i].Color, b)
		}
		if m != nil {
			estilos = append(estilos, m[1])
		}
	}
	if len(estilos) == 2 && estilos[0] == estilos[1] {
		t.Errorf("los dos botones tienen el mismo style: %s", estilos[0])
	}
}

// CA-2, CA-7: cada pantalla lleva las clases que le tocan.
func TestPantallasLlevanSusClases(t *testing.T) {
	fila := NuevaUsuarioFila("ana", "admin", true, true, false, true, 1)
	casos := []struct {
		nombre string
		c      templ.Component
		clases []string
	}{
		{"perfiles", Perfiles("", PerfilesVista{Perfiles: []PerfilTarjeta{{ID: 1, Nombre: "Ana", Color: "#ff0000"}}}), []string{"mk-perfiles", "mk-perfil", "mk-perfil-btn"}},
		{"perfiles_admin", PerfilesAdmin("", PerfilesAdminVista{Perfiles: []PerfilAdminFila{{ID: 1, Nombre: "Ana", Color: "#ff0000"}}}), []string{"mk-form", "mk-perfil-edicion"}},
		{"usuarios", AdminUsuarios("", []UsuarioFila{fila}), []string{"mk-tabla"}}, // sin mk-form: el formulario se mudó a AdminUsuarioNuevo
		{"usuario_nuevo", AdminUsuarioNuevo("", "", "", ""), []string{"mk-form"}},
		{"usuario_editar", UsuarioEditar("", UsuarioEditarVista{ID: 1, Usuario: "ana", Rol: "admin"}), []string{"mk-form"}},
		{"cuenta", Cuenta("", CuentaVista{Usuario: "ana", Rol: "admin"}), []string{"mk-form"}},
		{"solicitar", SolicitarPagina("", SolicitarVista{Q: "x", Resultados: []ResultadoSolicitar{{TMDBID: 1, Kind: "movie", Titulo: "T"}}}), []string{"mk-sol-lista", "mk-sol-res"}},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			html := renderPantalla(t, c.c)
			for _, cl := range c.clases {
				if !regexp.MustCompile(`class="[^"]*\b` + cl + `\b[^"]*"`).MatchString(html) {
					t.Errorf("falta la clase %s", cl)
				}
			}
		})
	}
}
