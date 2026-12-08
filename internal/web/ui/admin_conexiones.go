package ui

// ConexionFila es el estado de una conexión externa; nunca lleva claves de API.
type ConexionFila struct {
	Titulo      string
	Estado      string // "Conectado", "Sin configurar" o "Error"
	URL         string
	Version     string
	UltimoError string
}

// ConexionesVista son las filas de Admin → Conexiones y, si hace falta, una nota.
type ConexionesVista struct {
	Filas []ConexionFila
	Nota  string
}
