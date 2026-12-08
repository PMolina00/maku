// Package naming extrae metadatos estructurados (tipo película/episodio,
// título, año, temporada, episodio, subtítulos) a partir de nombres de archivo
// y rutas relativas multimedia.
package naming

import (
	"errors"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Errores base para rutas no válidas o no reconocidas.
var (
	ErrRutaVacia    = errors.New("ruta vacía")
	ErrSinNombre    = errors.New("ruta sin nombre de archivo")
	ErrNoReconocido = errors.New("patrón de nombre no reconocido")
)

// Tipo indica si el medio es una película o un episodio.
type Tipo string

const (
	TipoDesconocido Tipo = ""
	TipoPelicula    Tipo = "pelicula"
	TipoEpisodio    Tipo = "episodio"
)

// Resultado contiene los metadatos reconocidos de la ruta.
type Resultado struct {
	Tipo        Tipo   // "pelicula" o "episodio"
	Titulo      string // Título normalizado de la obra o serie
	Año         int    // Año de estreno o producción (0 si no aplica o no se detecta)
	Temporada   int    // Número de temporada (0 para especiales S00)
	Episodio    int    // Número de episodio inicial
	EpisodioFin int    // Número de episodio final en episodios dobles/múltiples (0 si simple)
	Idioma      string // Código de idioma de subtítulo externo (ej. "es", "spa")
	Forced      bool   // Indica si el subtítulo externo es forzado
}

// Anio devuelve el año para compatibilidad con código que use identificadores ASCII.
func (r Resultado) Anio() int {
	return r.Año
}

// Expresiones regulares para marcadores de episodio.
// reSxxEyy detecta SxxEyy, sxxeyy, S00Exx, SxxEyyEzz, SxxEyy-Ezz, SxxEyy-zz, SxxEyy-SxxEzz.
var reSxxEyy = regexp.MustCompile(`(?i)(?:^|[\s._\-\[(])S(\d{1,2})E(\d{1,3})(?:(?:E|-S\d{1,2}[Ee]|-[Ee]|-)(\d{1,3}))?(?:$|[\s._\-\]\)])`)

// reNxMM detecta 1x02, 01x02, 1x01-02, 1x01x02, 1x01-1x02.
var reNxMM = regexp.MustCompile(`(?i)(?:^|[\s._\-\[(])(\d{1,2})[xX](\d{2,3})(?:(?:-\d{1,2}[xX]|-[xX]|[xX]|-)(\d{2,3}))?(?:$|[\s._\-\]\)])`)

// reAnime detecta el formato anime '[Grupo] Título - NN (res) [hash]'.
// Descarta grupo, resolución y hash, y deja la temporada en cero si no viene.
var reAnime = regexp.MustCompile(`^\[([^\]]+)\]\s*(.+?)\s*-\s*(\d{1,4})(?:[vV]\d+)?(?:(?:-(\d{1,4}))|(?:[eE](\d{1,4})))?(?:\s*[\(\[].*|\s+.*)?$`)

// reAnimeSinGrupo detecta anime sin grupo con resolución o hash al final: 'Título - NN (1080p) [hash]'.
var reAnimeSinGrupo = regexp.MustCompile(`^(.+?)\s*-\s*(\d{1,4})(?:[vV]\d+)?(?:(?:-(\d{1,4}))|(?:[eE](\d{1,4})))?\s*(?:\((?:1080p|720p|480p|2160p|[^\)]+)\))(?:\s*\[[0-9a-fA-F]{8}\])?$`)

// reGrupoInicial detecta un prefijo de grupo entre corchetes al inicio: '[Grupo] '.
var reGrupoInicial = regexp.MustCompile(`^\[[^\]]+\]\s*`)

// reEpisodioPrefijo detecta prefijos tipo E01, Ep02, Episode 03, Episodio 04 en carpetas de temporada.
var reEpisodioPrefijo = regexp.MustCompile(`(?i)(?:^|[\s._\-\[(])(?:e|ep|episode|episodio|cap|capitulo)\s*(\d{1,3})(?:(?:e|-)(\d{1,3}))?(?:$|[\s._\-\]\)])`)

// reTituloGuionNumero detecta episodios tipo 'Título - 01', '01 - Nombre', '01-02' o '01' en carpetas de temporada.
var reTituloGuionNumero = regexp.MustCompile(`^(?:(.+?)\s*-\s*)?(\d{1,3})(?:-(\d{1,3}))?(?:\s*-\s*.*|\s+.*)?$`)

// reAñoParentesis busca un año de 4 dígitos entre paréntesis: (1999) o (2024).
var reAñoParentesis = regexp.MustCompile(`\((\d{4})\)`)

// reAñoSeparado busca un año de 4 dígitos delimitado por puntos, guiones bajos o espacios.
// El delimitador final se comprueba a mano para no consumirlo y poder hallar años consecutivos.
var reAñoSeparado = regexp.MustCompile(`(?:^|[\s._\-\[(])(19\d\d|20\d\d)`)

// reEtiquetaTecnica detecta etiquetas técnicas de nombres de release (resolución, fuente, códec).
var reEtiquetaTecnica = regexp.MustCompile(`(?i)(?:^|[\s._\-\[(])(?:2160p|1080p|720p|480p|bluray|brrip|bdrip|web-?dl|webrip|hdtv|dvdrip|x264|x265|h264|h265|hevc|xvid)(?:$|[\s._\-\]\)])`)

// idiomasISO639_1 normaliza códigos de idioma de 3 letras habituales a ISO 639-1.
var idiomasISO639_1 = map[string]string{
	"spa": "es",
	"eng": "en",
	"fre": "fr",
	"fra": "fr",
	"ger": "de",
	"deu": "de",
	"ita": "it",
	"por": "pt",
	"jpn": "ja",
	"rus": "ru",
	"chi": "zh",
	"zho": "zh",
	"kor": "ko",
	"cat": "ca",
}

// añoValido indica si un año está entre 1900 y el año actual + 1.
func añoValido(año int) bool {
	return año >= 1900 && año <= time.Now().Year()+1
}

// Expresiones para detectar carpetas de temporada.
var (
	reCarpetaTemporadaNum = regexp.MustCompile(`(?i)^(?:season|temporada)\s*(\d+)$`)
	reCarpetaTemporadaS   = regexp.MustCompile(`(?i)^s(\d+)$`)
	reCarpetaEspeciales   = regexp.MustCompile(`(?i)^(?:specials|especiales)$`)
	reCarpetaTemporada    = regexp.MustCompile(`(?i)^(?:season|temporada|s)\s*\d+$|^specials$|^especiales$`)
)

// extensionesSubtitulos extensiones típicas de subtítulos externos.
var extensionesSubtitulos = map[string]bool{
	".srt": true,
	".ass": true,
	".vtt": true,
	".sub": true,
}

// extensionesVideo extensiones típicas de contenedores multimedia.
var extensionesVideo = map[string]bool{
	".mkv":  true,
	".mp4":  true,
	".avi":  true,
	".mov":  true,
	".wmv":  true,
	".m4v":  true,
	".flv":  true,
	".webm": true,
	".ts":   true,
}

// Parse analiza una ruta de archivo multimedia y devuelve sus metadatos estructurados.
// Es una función pura: no accede al disco, a la red ni al entorno.
func Parse(ruta string) (Resultado, error) {
	limpia := strings.TrimSpace(ruta)
	if limpia == "" {
		return Resultado{}, ErrRutaVacia
	}

	// Normalizar ruta: convertir barras y quitar barras iniciales (CA-20).
	rutaSlash := filepath.ToSlash(limpia)
	if strings.HasSuffix(rutaSlash, "/") {
		return Resultado{}, ErrSinNombre
	}

	rutaSinBarra := strings.TrimLeft(rutaSlash, "/")
	if rutaSinBarra == "" {
		return Resultado{}, ErrSinNombre
	}

	nombreArchivo := filepath.Base(rutaSinBarra)
	if nombreArchivo == "." || nombreArchivo == "/" || nombreArchivo == "" {
		return Resultado{}, ErrSinNombre
	}

	// Extraer extensión.
	ext := strings.ToLower(filepath.Ext(nombreArchivo))
	base := nombreArchivo
	if ext != "" {
		base = strings.TrimSuffix(base, filepath.Ext(nombreArchivo))
	}

	var idioma string
	var forced bool

	// Detectar subtítulos externos si la extensión es de subtítulo.
	if extensionesSubtitulos[ext] {
		base, idioma, forced = extraerMetadatosSubtitulo(base)
	}

	// 1. Formato anime: [Grupo] Título - NN (res) [hash].
	if res, ok := intentarAnime(rutaSinBarra, base); ok {
		res.Idioma = idioma
		res.Forced = forced
		return res, nil
	}

	// 2. Intentar detectar marcador SxxEyy.
	if loc := reSxxEyy.FindStringSubmatchIndex(base); loc != nil {
		res, err := construirEpisodio(rutaSinBarra, base, loc)
		if err == nil {
			res.Idioma = idioma
			res.Forced = forced
			return res, nil
		}
	}

	// 3. Intentar detectar marcador NxMM.
	if loc := reNxMM.FindStringSubmatchIndex(base); loc != nil {
		res, err := construirEpisodio(rutaSinBarra, base, loc)
		if err == nil {
			res.Idioma = idioma
			res.Forced = forced
			return res, nil
		}
	}

	// 4. Episodios en carpetas de temporada 'Serie/Season N/' o 'Serie/Temporada N/'.
	if res, ok := intentarEpisodioCarpetaTemporada(rutaSinBarra, base); ok {
		res.Idioma = idioma
		res.Forced = forced
		return res, nil
	}

	// 5. Si no es episodio, intentar reconocer como película.
	if res, ok := intentarPelicula(rutaSinBarra, base, ext); ok {
		res.Idioma = idioma
		res.Forced = forced
		return res, nil
	}

	return Resultado{}, ErrNoReconocido
}

// extraerMetadatosSubtitulo separa sufijos como ".es", ".spa", ".forced" del nombre base.
func extraerMetadatosSubtitulo(base string) (string, string, bool) {
	var forced bool
	var idioma string

	bBaja := strings.ToLower(base)
	if strings.HasSuffix(bBaja, ".forced") {
		forced = true
		base = base[:len(base)-len(".forced")]
	}

	if idx := strings.LastIndex(base, "."); idx != -1 {
		posible := strings.ToLower(base[idx+1:])
		if esCodigoIdioma(posible) {
			if norm, ok := idiomasISO639_1[posible]; ok {
				posible = norm
			}
			idioma = posible
			base = base[:idx]
		}
	}

	if !forced && strings.HasSuffix(strings.ToLower(base), ".forced") {
		forced = true
		base = base[:len(base)-len(".forced")]
	}

	return base, idioma, forced
}

// esCodigoIdioma comprueba si una cadena parece un código de idioma (2 o 3 letras).
func esCodigoIdioma(s string) bool {
	if len(s) < 2 || len(s) > 3 {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

// extraerInfoCarpetas extrae información de la jerarquía de carpetas de la ruta:
// título de la serie, temporada (si está en carpeta Season N / Temporada N),
// si se detectó carpeta de temporada, y el año si viene en el nombre de la carpeta de la serie.
func extraerInfoCarpetas(ruta string) (carpetaTitulo string, carpetaTemporada int, tieneTemporada bool, año int) {
	dir := filepath.Dir(ruta)
	if dir == "." || dir == "/" || dir == "" {
		return "", 0, false, 0
	}

	baseDir := filepath.Base(dir)
	if m := reCarpetaTemporadaNum.FindStringSubmatch(baseDir); m != nil {
		n, _ := strconv.Atoi(m[1])
		carpetaTemporada = n
		tieneTemporada = true
	} else if m := reCarpetaTemporadaS.FindStringSubmatch(baseDir); m != nil {
		n, _ := strconv.Atoi(m[1])
		carpetaTemporada = n
		tieneTemporada = true
	} else if reCarpetaEspeciales.MatchString(baseDir) {
		carpetaTemporada = 0
		tieneTemporada = true
	}

	if tieneTemporada {
		padre := filepath.Dir(dir)
		if padre != "." && padre != "/" && padre != "" {
			seriesBase := filepath.Base(padre)
			carpetaTitulo, año = extraerTituloYAño(seriesBase)
			carpetaTitulo = normalizarTitulo(carpetaTitulo)
		}
	} else {
		carpetaTitulo, año = extraerTituloYAño(baseDir)
		carpetaTitulo = normalizarTitulo(carpetaTitulo)
	}

	return carpetaTitulo, carpetaTemporada, tieneTemporada, año
}

// buscarTituloEnCarpetas busca el título en la estructura de directorios si el archivo no lo tiene.
func buscarTituloEnCarpetas(ruta string) (string, int) {
	titulo, _, _, año := extraerInfoCarpetas(ruta)
	return titulo, año
}

// intentarAnime analiza nombres de archivo con formato anime tipo '[Grupo] Título - NN (res) [hash]'.
func intentarAnime(ruta, base string) (Resultado, bool) {
	var tituloRaw string
	var strEp string
	var strFin string

	if m := reAnime.FindStringSubmatch(base); m != nil {
		tituloRaw = m[2]
		strEp = m[3]
		if m[4] != "" {
			strFin = m[4]
		} else if m[5] != "" {
			strFin = m[5]
		}
	} else if m := reAnimeSinGrupo.FindStringSubmatch(base); m != nil {
		tituloRaw = m[1]
		strEp = m[2]
		if m[3] != "" {
			strFin = m[3]
		} else if m[4] != "" {
			strFin = m[4]
		}
	} else {
		return Resultado{}, false
	}

	episodio, err := strconv.Atoi(strEp)
	if err != nil {
		return Resultado{}, false
	}

	episodioFin := 0
	if strFin != "" {
		if n, err := strconv.Atoi(strFin); err == nil {
			episodioFin = n
		}
	}

	titulo, año := extraerTituloYAño(tituloRaw)
	titulo = normalizarTitulo(titulo)
	if titulo == "" {
		return Resultado{}, false
	}

	_, carpetaTemporada, tieneTemporada, añoCarpeta := extraerInfoCarpetas(ruta)
	temporada := 0
	if tieneTemporada {
		temporada = carpetaTemporada
	}
	if año == 0 && tieneTemporada {
		año = añoCarpeta
	}

	return Resultado{
		Tipo:        TipoEpisodio,
		Titulo:      titulo,
		Año:         año,
		Temporada:   temporada,
		Episodio:    episodio,
		EpisodioFin: episodioFin,
	}, true
}

// intentarEpisodioCarpetaTemporada analiza episodios en carpetas 'Season N' o 'Temporada N'.
func intentarEpisodioCarpetaTemporada(ruta, base string) (Resultado, bool) {
	carpetaTitulo, carpetaTemporada, tieneTemporada, añoCarpeta := extraerInfoCarpetas(ruta)
	if !tieneTemporada {
		return Resultado{}, false
	}

	// Caso A: marcador con prefijo E, Ep, Episode, Episodio
	if loc := reEpisodioPrefijo.FindStringSubmatchIndex(base); loc != nil {
		strEp := base[loc[2]:loc[3]]
		episodio, err := strconv.Atoi(strEp)
		if err != nil {
			return Resultado{}, false
		}

		episodioFin := 0
		if loc[4] >= 0 && loc[5] >= 0 {
			if n, err := strconv.Atoi(base[loc[4]:loc[5]]); err == nil {
				episodioFin = n
			}
		}

		candidatoTitulo := strings.TrimSpace(base[:loc[0]])
		candidatoTitulo = reGrupoInicial.ReplaceAllString(candidatoTitulo, "")

		var titulo string
		var año int
		if candidatoTitulo != "" {
			titulo, año = extraerTituloYAño(candidatoTitulo)
		} else {
			titulo = carpetaTitulo
			año = añoCarpeta
		}

		titulo = normalizarTitulo(titulo)
		if titulo == "" {
			return Resultado{}, false
		}

		return Resultado{
			Tipo:        TipoEpisodio,
			Titulo:      titulo,
			Año:         año,
			Temporada:   carpetaTemporada,
			Episodio:    episodio,
			EpisodioFin: episodioFin,
		}, true
	}

	// Caso B: formato 'Título - 01', '01 - Nombre', '01-02' o '01'
	if m := reTituloGuionNumero.FindStringSubmatch(base); m != nil {
		strEp := m[2]
		episodio, err := strconv.Atoi(strEp)
		if err != nil {
			return Resultado{}, false
		}

		episodioFin := 0
		if m[3] != "" {
			if n, err := strconv.Atoi(m[3]); err == nil {
				episodioFin = n
			}
		}

		candidatoTitulo := strings.TrimSpace(m[1])
		candidatoTitulo = reGrupoInicial.ReplaceAllString(candidatoTitulo, "")

		var titulo string
		var año int
		if candidatoTitulo != "" {
			titulo, año = extraerTituloYAño(candidatoTitulo)
		} else {
			titulo = carpetaTitulo
			año = añoCarpeta
		}

		titulo = normalizarTitulo(titulo)
		if titulo == "" {
			return Resultado{}, false
		}

		return Resultado{
			Tipo:        TipoEpisodio,
			Titulo:      titulo,
			Año:         año,
			Temporada:   carpetaTemporada,
			Episodio:    episodio,
			EpisodioFin: episodioFin,
		}, true
	}

	return Resultado{}, false
}

// construirEpisodio construye el Resultado a partir de los índices de coincidencia de la regex.
func construirEpisodio(rutaCompleta, base string, loc []int) (Resultado, error) {
	strTemporada := base[loc[2]:loc[3]]
	temporada, err := strconv.Atoi(strTemporada)
	if err != nil {
		return Resultado{}, err
	}

	strEpisodio := base[loc[4]:loc[5]]
	episodio, err := strconv.Atoi(strEpisodio)
	if err != nil {
		return Resultado{}, err
	}

	episodioFin := 0
	if loc[6] >= 0 && loc[7] >= 0 {
		strFin := base[loc[6]:loc[7]]
		if n, err := strconv.Atoi(strFin); err == nil {
			episodioFin = n
		}
	}

	candidatoTitulo := strings.TrimSpace(base[:loc[0]])
	candidatoTitulo = reGrupoInicial.ReplaceAllString(candidatoTitulo, "")

	var titulo string
	var año int

	if candidatoTitulo != "" {
		titulo, año = extraerTituloYAño(candidatoTitulo)
	} else {
		titulo, año = buscarTituloEnCarpetas(rutaCompleta)
	}

	titulo = normalizarTitulo(titulo)
	if titulo == "" {
		return Resultado{}, ErrNoReconocido
	}

	return Resultado{
		Tipo:        TipoEpisodio,
		Titulo:      titulo,
		Año:         año,
		Temporada:   temporada,
		Episodio:    episodio,
		EpisodioFin: episodioFin,
	}, nil
}

// extraerTituloYAño separa el título del año si este está presente.
func extraerTituloYAño(s string) (string, int) {
	s = strings.Trim(s, " -_.")

	// 1. Año en paréntesis: (1999) o (2024).
	if loc := reAñoParentesis.FindStringSubmatchIndex(s); loc != nil {
		añoStr := s[loc[2]:loc[3]]
		if año, err := strconv.Atoi(añoStr); err == nil && añoValido(año) {
			parteAntes := s[:loc[0]]
			parteDespues := s[loc[1]:]
			resto := strings.TrimSpace(parteAntes + " " + parteDespues)
			resto = normalizarTitulo(resto)
			if resto != "" {
				return resto, año
			}
		}
	}

	// 2. Año delimitado en el texto (ej. "The.Matrix.1999.1080p").
	// Solo si hay texto significativo antes del año para no confundir títulos como "1917" o "24".
	for _, loc := range reAñoSeparado.FindAllStringSubmatchIndex(s, -1) {
		fin := loc[3]
		if fin < len(s) && !strings.ContainsRune(" ._-])", rune(s[fin])) {
			continue
		}
		parteAntes := strings.Trim(s[:loc[0]], " -_.")
		if parteAntes == "" {
			continue
		}
		if año, err := strconv.Atoi(s[loc[2]:loc[3]]); err == nil && añoValido(año) {
			return normalizarTitulo(parteAntes), año
		}
	}

	return normalizarTitulo(s), 0
}

// intentarPelicula detecta si la ruta corresponde a una película.
func intentarPelicula(rutaCompleta, base, ext string) (Resultado, bool) {
	esMedio := extensionesVideo[ext] || extensionesSubtitulos[ext]

	// Descartar etiquetas técnicas de release (resolución, fuente, códec, grupo).
	if loc := reEtiquetaTecnica.FindStringIndex(base); loc != nil && strings.Trim(base[:loc[0]], " -_.") != "" {
		base = base[:loc[0]]
	}

	titulo, año := extraerTituloYAño(base)

	if año == 0 {
		dir := filepath.Dir(rutaCompleta)
		if dir != "." && dir != "/" && dir != "" {
			baseDir := filepath.Base(dir)
			if tDir, aDir := extraerTituloYAño(baseDir); aDir > 0 {
				if titulo == "" || normalizarTitulo(baseDir) == titulo {
					titulo = tDir
					año = aDir
				}
			}
		}
	}

	if año > 0 && titulo != "" {
		return Resultado{
			Tipo:   TipoPelicula,
			Titulo: titulo,
			Año:    año,
		}, true
	}

	if esMedio && titulo != "" {
		return Resultado{
			Tipo:   TipoPelicula,
			Titulo: titulo,
			Año:    0,
		}, true
	}

	return Resultado{}, false
}

// normalizarTitulo reemplaza puntos y guiones bajos por espacios,
// colapsa espacios múltiples y recorta extremos.
func normalizarTitulo(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '.' || r == '_' {
			b.WriteByte(' ')
		} else {
			b.WriteRune(r)
		}
	}
	campos := strings.Fields(b.String())
	res := strings.Join(campos, " ")
	res = strings.Trim(res, " -")
	return strings.TrimSpace(res)
}
