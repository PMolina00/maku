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

func TestVerificarContrasena(t *testing.T) {
	a := nuevo(t)
	if !a.Verificar("secreto") || a.Verificar("otra") {
		t.Fatal("verificación de contraseña incorrecta")
	}
	if Nuevo("", nil).Verificar("") {
		t.Fatal("sin hash no debe aceptarse nada")
	}
}

func TestSesionValidaCaducaYSeCierra(t *testing.T) {
	a := nuevo(t)
	tok, _, err := a.NuevaSesion()
	if err != nil || !a.Valida(tok) {
		t.Fatalf("sesión recién creada no válida: %v", err)
	}
	ahora := time.Now()
	a.ahora = func() time.Time { return ahora.Add(DuracionSesion + time.Second) }
	if a.Valida(tok) {
		t.Fatal("la sesión caducada debe ser inválida")
	}
	a.ahora = time.Now
	_ = a.CerrarSesion(tok)
	if a.Valida(tok) {
		t.Fatal("la sesión cerrada debe ser inválida")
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
		t.Fatal("la sesión caducada debe ser inválida")
	}
}

func TestSembrarSinHashNoCreaNada(t *testing.T) {
	a := nuevo(t)
	a.hash = nil
	if err := a.Sembrar(); err != nil {
		t.Fatal(err)
	}
	if cs, err := a.st.ListarCuentas(); err != nil || len(cs) != 0 {
		t.Fatalf("cuentas = %+v, %v; quería ninguna", cs, err)
	}
}

func TestHashSenueloSeGeneraUnaVez(t *testing.T) {
	a := nuevo(t)
	h1, h2 := a.hashSenuelo(), a.hashSenuelo()
	if string(h1) != string(h2) {
		t.Fatal("el señuelo debe generarse una sola vez")
	}
	if c, err := bcrypt.Cost(h1); err != nil || c != bcrypt.DefaultCost {
		t.Fatalf("coste = %d, %v; quería el de por defecto", c, err)
	}
}

func TestCerrarSesionesDeDevuelveElErrorEnvuelto(t *testing.T) {
	a := nuevo(t)
	a.st.Cerrar()
	if err := a.CerrarSesionesDe(1); err == nil {
		t.Fatal("con el almacén cerrado debe devolver error")
	}
}

func TestLimiteDeIntentos(t *testing.T) {
	a := nuevo(t)
	ahora := time.Now()
	a.ahora = func() time.Time { return ahora }
	for i := 0; i < maxIntentos; i++ {
		if !a.PermitirIntento("1.2.3.4") {
			t.Fatalf("intento %d rechazado", i)
		}
	}
	if a.PermitirIntento("1.2.3.4") || !a.PermitirIntento("5.6.7.8") {
		t.Fatal("el límite debe ser por IP")
	}
	ahora = ahora.Add(ventanaLogin)
	if !a.PermitirIntento("1.2.3.4") {
		t.Fatal("pasado el minuto debe permitirse de nuevo")
	}
}
