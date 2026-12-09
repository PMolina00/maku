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

// avisoPasswd explains that "maku passwd" no longer changes account passwords.
const avisoPasswd = "Warning: maku passwd no longer changes any account password; it only writes auth.password_hash, " +
	"which creates the admin account on first start if there are no accounts.\n" +
	"To change a password use: maku cuenta clave <username> --config <file>\n"

// passwd implements "maku passwd": reads the password, hashes it with bcrypt and
// writes auth.password_hash to the configuration file. It warns that login uses
// accounts and points to "maku cuenta clave".
func passwd(args []string, stdin io.Reader, stderr io.Writer) error {
	fmt.Fprint(stderr, avisoPasswd)
	fs := flag.NewFlagSet("passwd", flag.ContinueOnError)
	ruta := fs.String("config", "", "path to the YAML configuration file")
	soloStdin := fs.Bool("stdin", false, "read the password from standard input")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parsing arguments: %w", err)
	}
	if *ruta == "" {
		return errors.New("missing --config with the file to store the hash in")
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
			fmt.Fprintln(stderr, "Warning: the password will be visible on screen as you type it.")
			fmt.Fprint(stderr, "Password: ")
		}
		linea, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("reading password: %w", err)
		}
		pass = strings.TrimRight(linea, "\r\n")
	}
	if pass == "" {
		return errors.New("the password cannot be empty")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("generating bcrypt hash: %w", err)
	}
	return escribirHash(*ruta, string(hash))
}

// leerContrasenaTerminal asks for the password twice without echo on terminal f
// and returns the first one if both entries match.
func leerContrasenaTerminal(f *os.File, stderr io.Writer) (string, error) {
	fd := int(f.Fd())
	fmt.Fprint(stderr, "New password: ")
	a, err := term.ReadPassword(fd)
	fmt.Fprintln(stderr)
	if err != nil {
		return "", fmt.Errorf("reading password: %w", err)
	}
	fmt.Fprint(stderr, "Repeat it: ")
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(stderr)
	if err != nil {
		return "", fmt.Errorf("reading password confirmation: %w", err)
	}
	if err := compararLecturas(string(a), string(b)); err != nil {
		return "", err
	}
	return string(a), nil
}

// compararLecturas checks that the two typed passwords are equal.
func compararLecturas(primera, repetida string) error {
	if primera != repetida {
		return errors.New("the passwords do not match; nothing was changed")
	}
	return nil
}

// escribirHash replaces (or adds) the auth.password_hash line, keeping the
// rest of the file, with an atomic write and 0600 permissions.
func escribirHash(ruta, hash string) error {
	datos, err := os.ReadFile(ruta)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("reading %q: %w", ruta, err)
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
		return fmt.Errorf("creating temporary file: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(salida); err != nil {
		tmp.Close()
		return fmt.Errorf("writing temporary file: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("setting permissions: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing temporary file: %w", err)
	}
	if err := os.Rename(tmp.Name(), ruta); err != nil {
		return fmt.Errorf("replacing %q: %w", ruta, err)
	}
	return nil
}
