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

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
)

const claveHash = "auth.password_hash"

// avisoPasswd explica que «maku passwd» ya no cambia la contraseña de las cuentas.
const avisoPasswd = "Aviso: maku passwd ya no cambia la contraseña de ninguna cuenta; solo escribe auth.password_hash, " +
	"que crea la cuenta admin en el primer arranque si no hay cuentas.\n" +
	"Para cambiar una contraseña usá: maku cuenta clave <usuario> --config <archivo>\n"

// passwd implementa «maku passwd»: lee la contraseña, la hashea con bcrypt y
// escribe auth.password_hash en el archivo de configuración. Avisa de que el login
// usa cuentas y remite a «maku cuenta clave».
func passwd(args []string, stdin io.Reader, stderr io.Writer) error {
	fmt.Fprint(stderr, avisoPasswd)
	fs := flag.NewFlagSet("passwd", flag.ContinueOnError)
	ruta := fs.String("config", "", "ruta del archivo de configuración YAML")
	soloStdin := fs.Bool("stdin", false, "leer la contraseña de la entrada estándar")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("interpretando los argumentos: %w", err)
	}
	if *ruta == "" {
		return errors.New("falta --config con el archivo donde guardar el hash")
	}
	var pass string
	if f, ok := stdin.(*os.File); ok && !*soloStdin && term.IsTerminal(int(f.Fd())) {
		p, err := leerContrasenaTerminal(f, stderr)
		if err != nil {
			return err
		}
		pass = p
	} else {
		if !*soloStdin {
			fmt.Fprintln(stderr, "Aviso: la contraseña se verá en pantalla al escribirla.")
			fmt.Fprint(stderr, "Contraseña: ")
		}
		linea, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("leyendo la contraseña: %w", err)
		}
		pass = strings.TrimRight(linea, "\r\n")
	}
	if pass == "" {
		return errors.New("la contraseña no puede estar vacía")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("generando el hash bcrypt: %w", err)
	}
	return escribirHash(*ruta, string(hash))
}

// leerContrasenaTerminal pide la contraseña dos veces sin eco en el terminal f
// y devuelve la primera si ambas lecturas coinciden.
func leerContrasenaTerminal(f *os.File, stderr io.Writer) (string, error) {
	fd := int(f.Fd())
	fmt.Fprint(stderr, "Contraseña nueva: ")
	a, err := term.ReadPassword(fd)
	fmt.Fprintln(stderr)
	if err != nil {
		return "", fmt.Errorf("leyendo la contraseña: %w", err)
	}
	fmt.Fprint(stderr, "Repítela: ")
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(stderr)
	if err != nil {
		return "", fmt.Errorf("leyendo la repetición: %w", err)
	}
	if err := compararLecturas(string(a), string(b)); err != nil {
		return "", err
	}
	return string(a), nil
}

// compararLecturas comprueba que las dos contraseñas tecleadas son iguales.
func compararLecturas(primera, repetida string) error {
	if primera != repetida {
		return errors.New("las contraseñas no coinciden; no se ha cambiado nada")
	}
	return nil
}

// escribirHash sustituye (o añade) la línea auth.password_hash conservando el
// resto del archivo, con escritura atómica y permisos 0600.
func escribirHash(ruta, hash string) error {
	datos, err := os.ReadFile(ruta)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("leyendo %q: %w", ruta, err)
	}
	nueva := claveHash + ": \"" + hash + "\""
	lineas := strings.Split(string(datos), "\n")
	puesta := false
	for i, l := range lineas {
		if k, _, ok := strings.Cut(l, ":"); ok && strings.TrimSpace(k) == claveHash {
			lineas[i], puesta = nueva, true
		}
	}
	salida := strings.Join(lineas, "\n")
	if !puesta {
		if salida != "" && !strings.HasSuffix(salida, "\n") {
			salida += "\n"
		}
		salida += nueva + "\n"
	}
	tmp, err := os.CreateTemp(filepath.Dir(ruta), ".maku-config-*")
	if err != nil {
		return fmt.Errorf("creando el archivo temporal: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(salida); err != nil {
		tmp.Close()
		return fmt.Errorf("escribiendo el archivo temporal: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("fijando permisos: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("cerrando el archivo temporal: %w", err)
	}
	if err := os.Rename(tmp.Name(), ruta); err != nil {
		return fmt.Errorf("reemplazando %q: %w", ruta, err)
	}
	return nil
}
