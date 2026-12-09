package ui

// ConexionFila is the status of an external connection; it never carries API keys.
type ConexionFila struct {
	Titulo      string
	Estado      string // "Connected", "Not configured" or "Error"
	URL         string
	Version     string
	UltimoError string
}

// ConexionesVista holds the rows of Admin → Connections and an optional note.
type ConexionesVista struct {
	Filas []ConexionFila
	Nota  string
}
