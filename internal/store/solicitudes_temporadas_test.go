package store

import "testing"

func TestTextoTemporadas(t *testing.T) {
	casos := []struct {
		entrada []int
		quiere  string
	}{
		{nil, ""},
		{[]int{}, ""},
		{[]int{0, 3, 3, 1}, "0,1,3"},
	}
	for _, c := range casos {
		if got := textoTemporadas(c.entrada); got != c.quiere {
			t.Errorf("textoTemporadas(%v) = %q, quería %q", c.entrada, got, c.quiere)
		}
	}
}

func TestEscanearSolicitudTemporadasInvalidas(t *testing.T) {
	s := abrirTemp(t)
	c := aceptacionCuenta(s, "ana")
	id := ok(s.CrearSolicitud(aceptacionSol(c, "show", 5, "T")))
	if _, err := s.db.Exec(`UPDATE solicitud SET temporadas = 'x' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SolicitudPorID(id); err == nil {
		t.Error("quería error con temporadas no numéricas")
	}
}
