package auth

import (
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/store"
)

func nuevo(t *testing.T) *Auth {
	t.Helper()
	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("secreto"), bcrypt.MinCost)
	return Nuevo(string(h), st)
}

func TestSesionValidaCaducaYSeCierra(t *testing.T) {
	a := nuevo(t)
	tok, _, err := a.NuevaSesion()
	if err != nil || !a.Valida(tok) {
		t.Fatalf("freshly created session not valid: %v", err)
	}
	ahora := time.Now()
	a.ahora = func() time.Time { return ahora.Add(DuracionSesion + time.Second) }
	if a.Valida(tok) {
		t.Fatal("the expired session must be invalid")
	}
	a.ahora = time.Now
	_ = a.CerrarSesion(tok)
	if a.Valida(tok) {
		t.Fatal("the closed session must be invalid")
	}
}

func TestSesionCaducadaNoEsValida(t *testing.T) {
	a := nuevo(t)
	tok, _, err := a.NuevaSesion()
	if err != nil {
		t.Fatal(err)
	}
	a.ahora = func() time.Time { return time.Now().Add(DuracionSesion + time.Second) }
	if _, _, ok := a.Sesion(tok); ok {
		t.Fatal("the expired session must be invalid")
	}
}

func TestSembrarSinHashNoCreaNada(t *testing.T) {
	a := nuevo(t)
	a.hash = nil
	if err := a.Sembrar(); err != nil {
		t.Fatal(err)
	}
	if cs, err := a.st.ListarCuentas(); err != nil || len(cs) != 0 {
		t.Fatalf("accounts = %+v, %v; want none", cs, err)
	}
}

func TestHashSenueloSeGeneraUnaVez(t *testing.T) {
	a := nuevo(t)
	h1, h2 := a.hashSenuelo(), a.hashSenuelo()
	if string(h1) != string(h2) {
		t.Fatal("the decoy hash must be generated only once")
	}
	if c, err := bcrypt.Cost(h1); err != nil || c != bcrypt.DefaultCost {
		t.Fatalf("cost = %d, %v; want the default", c, err)
	}
}

func TestCerrarSesionesDeDevuelveElErrorEnvuelto(t *testing.T) {
	a := nuevo(t)
	a.st.Cerrar()
	if err := a.CerrarSesionesDe(1); err == nil {
		t.Fatal("with the store closed it must return an error")
	}
}

func TestLimiteDeIntentos(t *testing.T) {
	a := nuevo(t)
	ahora := time.Now()
	a.ahora = func() time.Time { return ahora }
	for i := 0; i < maxIntentos; i++ {
		if !a.PermitirIntento("1.2.3.4") {
			t.Fatalf("attempt %d rejected", i)
		}
	}
	if a.PermitirIntento("1.2.3.4") || !a.PermitirIntento("5.6.7.8") {
		t.Fatal("the limit must be per IP")
	}
	ahora = ahora.Add(ventanaLogin)
	if !a.PermitirIntento("1.2.3.4") {
		t.Fatal("after the minute it must be allowed again")
	}
}
