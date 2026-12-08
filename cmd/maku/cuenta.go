package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/config"
	"github.com/PMolina00/maku/internal/store"
)

// cuenta despacha «maku cuenta <sub>».
func cuenta(args []string, stdin io.Reader, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("uso: maku cuenta clave <usuario> [--config f] [--stdin]")
	}
	switch args[0] {
	case "clave":
		return cuentaClave(args[1:], stdin, stderr)
	case "crear":
		return cuentaCrear(args[1:], stdin, stderr)
	}
	return fmt.Errorf("subcomando desconocido %q", args[0])
}

// cuentaCrear crea una cuenta; con --admin, con los permisos de administrador.
func cuentaCrear(args []string, stdin io.Reader, stderr io.Writer) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return errors.New("falta el usuario: maku cuenta crear <usuario> [--admin] [--config f] [--stdin]")
	}
	usuario := args[0]
	if err := auth.ValidarUsuario(usuario); err != nil {
		return fmt.Errorf("usuario %q no válido: %w", usuario, err)
	}
	fs := flag.NewFlagSet("cuenta crear", flag.ContinueOnError)
	ruta := fs.String("config", "", "ruta del archivo de configuración YAML")
	soloStdin := fs.Bool("stdin", false, "leer la contraseña de la entrada estándar")
	admin := fs.Bool("admin", false, "crear la cuenta como administrador")
	if err := fs.Parse(args[1:]); err != nil {
		return fmt.Errorf("interpretando los argumentos: %w", err)
	}
	pass, err := leerClave(stdin, stderr, *soloStdin)
	if err != nil {
		return err
	}
	if err := auth.ValidarClave(pass); err != nil {
		return err
	}
	cfg, err := config.Cargar(*ruta)
	if err != nil {
		return fmt.Errorf("cargando la configuración: %w", err)
	}
	st, err := abrirBaseCuenta(cfg.DirDatos)
	if err != nil {
		return err
	}
	defer st.Cerrar()
	hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("generando el hash bcrypt: %w", err)
	}
	c := store.Cuenta{Usuario: usuario, Hash: string(hash), Rol: "usuario", Activa: true, Creada: time.Now().Unix()}
	if *admin {
		c.Rol = "admin"
		c.Administrar, c.Solicitar, c.AutoAprobar = true, true, true
	}
	if _, err := st.CrearCuenta(c); err != nil {
		return fmt.Errorf("creando la cuenta %q: %w", usuario, err)
	}
	return nil
}

// cuentaClave cambia la contraseña de una cuenta y cierra sus sesiones.
func cuentaClave(args []string, stdin io.Reader, stderr io.Writer) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return errors.New("falta el usuario: maku cuenta clave <usuario> [--config f] [--stdin]")
	}
	usuario := args[0]
	fs := flag.NewFlagSet("cuenta clave", flag.ContinueOnError)
	ruta := fs.String("config", "", "ruta del archivo de configuración YAML")
	soloStdin := fs.Bool("stdin", false, "leer la contraseña de la entrada estándar")
	if err := fs.Parse(args[1:]); err != nil {
		return fmt.Errorf("interpretando los argumentos: %w", err)
	}
	pass, err := leerClave(stdin, stderr, *soloStdin)
	if err != nil {
		return err
	}
	if err := auth.ValidarClave(pass); err != nil {
		return err
	}
	cfg, err := config.Cargar(*ruta)
	if err != nil {
		return fmt.Errorf("cargando la configuración: %w", err)
	}
	st, err := abrirBaseCuenta(cfg.DirDatos)
	if err != nil {
		return err
	}
	defer st.Cerrar()
	c, hay, err := st.CuentaPorUsuario(usuario)
	if err != nil {
		return err
	}
	if !hay {
		return fmt.Errorf("la cuenta %q no existe", usuario)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("generando el hash bcrypt: %w", err)
	}
	c.Hash = string(hash)
	if err := st.ActualizarCuenta(c); err != nil {
		return err
	}
	if err := st.BorrarSesionesDeCuenta(c.ID); err != nil {
		return fmt.Errorf("cerrando las sesiones: %w", err)
	}
	return nil
}

// abrirBaseCuenta crea dir_datos si falta (como al arrancar el servidor) y abre la base.
func abrirBaseCuenta(dir string) (*store.Store, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("creando el directorio de datos %q: %w", dir, err)
	}
	st, err := store.Abrir(filepath.Join(dir, "maku.db"))
	if err != nil {
		return nil, fmt.Errorf("abriendo la base de datos: %w", err)
	}
	return st, nil
}

// leerClave lee la contraseña como passwd: sin eco en terminal o la primera
// línea de stdin.
func leerClave(stdin io.Reader, stderr io.Writer, soloStdin bool) (string, error) {
	if f, ok := stdin.(*os.File); ok && !soloStdin && term.IsTerminal(int(f.Fd())) {
		return leerContrasenaTerminal(f, stderr)
	}
	if !soloStdin {
		fmt.Fprintln(stderr, "Aviso: la contraseña se verá en pantalla al escribirla.")
		fmt.Fprint(stderr, "Contraseña: ")
	}
	linea, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("leyendo la contraseña: %w", err)
	}
	return strings.TrimRight(linea, "\r\n"), nil
}
