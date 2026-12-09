// Package naming extracts structured metadata (movie/episode type, title,
// year, season, episode, subtitles) from media file names and relative paths.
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

// Base errors for invalid or unrecognised paths.
var (
	ErrRutaVacia    = errors.New("empty path")
	ErrSinNombre    = errors.New("path without a file name")
	ErrNoReconocido = errors.New("unrecognised name pattern")
)

// Tipo says whether the media is a movie or an episode.
type Tipo string

const (
	TipoDesconocido Tipo = ""
	TipoPelicula    Tipo = "pelicula"
	TipoEpisodio    Tipo = "episodio"
)

// Resultado holds the metadata recognised from the path.
type Resultado struct {
	Tipo        Tipo   // "pelicula" or "episodio"
	Titulo      string // Normalised title of the work or series
	Año         int    // Release or production year (0 if not applicable or not detected)
	Temporada   int    // Season number (0 for S00 specials)
	Episodio    int    // First episode number
	EpisodioFin int    // Last episode number for double/multi episodes (0 if single)
	Idioma      string // Language code of an external subtitle (e.g. "es", "spa")
	Forced      bool   // Whether the external subtitle is forced
}

// Regular expressions for episode markers.
// reSxxEyy matches SxxEyy, sxxeyy, S00Exx, SxxEyyEzz, SxxEyy-Ezz, SxxEyy-zz, SxxEyy-SxxEzz.
var reSxxEyy = regexp.MustCompile(`(?i)(?:^|[\s._\-\[(])S(\d{1,2})E(\d{1,3})(?:(?:E|-S\d{1,2}[Ee]|-[Ee]|-)(\d{1,3}))?(?:$|[\s._\-\]\)])`)

// reNxMM matches 1x02, 01x02, 1x01-02, 1x01x02, 1x01-1x02.
var reNxMM = regexp.MustCompile(`(?i)(?:^|[\s._\-\[(])(\d{1,2})[xX](\d{2,3})(?:(?:-\d{1,2}[xX]|-[xX]|[xX]|-)(\d{2,3}))?(?:$|[\s._\-\]\)])`)

// reAnime matches the anime format '[Group] Title - NN (res) [hash]'.
// Group, resolution and hash are discarded; the season stays zero if absent.
var reAnime = regexp.MustCompile(`^\[([^\]]+)\]\s*(.+?)\s*-\s*(\d{1,4})(?:[vV]\d+)?(?:(?:-(\d{1,4}))|(?:[eE](\d{1,4})))?(?:\s*[\(\[].*|\s+.*)?$`)

// reAnimeSinGrupo matches anime without a group and with a trailing resolution or hash: 'Title - NN (1080p) [hash]'.
var reAnimeSinGrupo = regexp.MustCompile(`^(.+?)\s*-\s*(\d{1,4})(?:[vV]\d+)?(?:(?:-(\d{1,4}))|(?:[eE](\d{1,4})))?\s*(?:\((?:1080p|720p|480p|2160p|[^\)]+)\))(?:\s*\[[0-9a-fA-F]{8}\])?$`)

// reGrupoInicial matches a leading bracketed group prefix: '[Group] '.
var reGrupoInicial = regexp.MustCompile(`^\[[^\]]+\]\s*`)

// reEpisodioPrefijo matches prefixes such as E01, Ep02, Episode 03, Episodio 04 in season folders.
var reEpisodioPrefijo = regexp.MustCompile(`(?i)(?:^|[\s._\-\[(])(?:e|ep|episode|episodio|cap|capitulo)\s*(\d{1,3})(?:(?:e|-)(\d{1,3}))?(?:$|[\s._\-\]\)])`)

// reTituloGuionNumero matches episodes like 'Title - 01', '01 - Name', '01-02' or '01' in season folders.
var reTituloGuionNumero = regexp.MustCompile(`^(?:(.+?)\s*-\s*)?(\d{1,3})(?:-(\d{1,3}))?(?:\s*-\s*.*|\s+.*)?$`)

// reAñoParentesis finds a 4-digit year in parentheses: (1999) or (2024).
var reAñoParentesis = regexp.MustCompile(`\((\d{4})\)`)

// reAñoSeparado finds a 4-digit year delimited by dots, underscores or spaces.
// The trailing delimiter is checked by hand so it is not consumed and consecutive years can be found.
var reAñoSeparado = regexp.MustCompile(`(?:^|[\s._\-\[(])(19\d\d|20\d\d)`)

// reEtiquetaTecnica matches technical release-name tags (resolution, source, codec).
var reEtiquetaTecnica = regexp.MustCompile(`(?i)(?:^|[\s._\-\[(])(?:2160p|1080p|720p|480p|bluray|brrip|bdrip|web-?dl|webrip|hdtv|dvdrip|x264|x265|h264|h265|hevc|xvid)(?:$|[\s._\-\]\)])`)

// idiomasISO639_1 maps common 3-letter language codes to ISO 639-1.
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

// añoValido reports whether a year is between 1900 and the current year + 1.
func añoValido(año int) bool {
	return año >= 1900 && año <= time.Now().Year()+1
}

// Expressions that detect season folders.
var (
	reCarpetaTemporadaNum = regexp.MustCompile(`(?i)^(?:season|temporada)\s*(\d+)$`)
	reCarpetaTemporadaS   = regexp.MustCompile(`(?i)^s(\d+)$`)
	reCarpetaEspeciales   = regexp.MustCompile(`(?i)^(?:specials|especiales)$`)
)

// extensionesSubtitulos lists typical external subtitle extensions.
var extensionesSubtitulos = map[string]bool{
	".srt": true,
	".ass": true,
	".vtt": true,
	".sub": true,
}

// extensionesVideo lists typical media container extensions.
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

// Parse analyses a media file path and returns its structured metadata.
// It is a pure function: it does not touch the disk, network or environment.
func Parse(ruta string) (Resultado, error) {
	limpia := strings.TrimSpace(ruta)
	if limpia == "" {
		return Resultado{}, ErrRutaVacia
	}

	// Normalise the path: convert slashes and strip leading ones.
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

	// Extract the extension.
	ext := strings.ToLower(filepath.Ext(nombreArchivo))
	base := nombreArchivo
	if ext != "" {
		base = strings.TrimSuffix(base, filepath.Ext(nombreArchivo))
	}

	var idioma string
	var forced bool

	// Detect external subtitles when the extension is a subtitle one.
	if extensionesSubtitulos[ext] {
		base, idioma, forced = extraerMetadatosSubtitulo(base)
	}

	// 1. Anime format: [Group] Title - NN (res) [hash].
	if res, ok := intentarAnime(rutaSinBarra, base); ok {
		res.Idioma = idioma
		res.Forced = forced
		return res, nil
	}

	// 2. Try the SxxEyy marker.
	if loc := reSxxEyy.FindStringSubmatchIndex(base); loc != nil {
		res, err := construirEpisodio(rutaSinBarra, base, loc)
		if err == nil {
			res.Idioma = idioma
			res.Forced = forced
			return res, nil
		}
	}

	// 3. Try the NxMM marker.
	if loc := reNxMM.FindStringSubmatchIndex(base); loc != nil {
		res, err := construirEpisodio(rutaSinBarra, base, loc)
		if err == nil {
			res.Idioma = idioma
			res.Forced = forced
			return res, nil
		}
	}

	// 4. Episodes in season folders 'Series/Season N/' or 'Series/Temporada N/'.
	if res, ok := intentarEpisodioCarpetaTemporada(rutaSinBarra, base); ok {
		res.Idioma = idioma
		res.Forced = forced
		return res, nil
	}

	// 5. If not an episode, try to recognise it as a movie.
	if res, ok := intentarPelicula(rutaSinBarra, base, ext); ok {
		res.Idioma = idioma
		res.Forced = forced
		return res, nil
	}

	return Resultado{}, ErrNoReconocido
}

// extraerMetadatosSubtitulo splits suffixes such as ".es", ".spa", ".forced" off the base name.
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

// esCodigoIdioma reports whether a string looks like a language code (2 or 3 letters).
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

// extraerInfoCarpetas extracts information from the path's folder hierarchy:
// series title, season (from a Season N / Temporada N folder), whether a
// season folder was found, and the year if present in the series folder name.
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

// buscarTituloEnCarpetas looks for the title in the directory structure when the file name has none.
func buscarTituloEnCarpetas(ruta string) (string, int) {
	titulo, _, _, año := extraerInfoCarpetas(ruta)
	return titulo, año
}

// intentarAnime parses anime-style file names like '[Group] Title - NN (res) [hash]'.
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
	// Absolute numbering ("Title - 03") has no season: it is stored as season 1 so the UI never
	// shows "Season 0" (reserved for specials, S00).
	temporada := 1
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

// intentarEpisodioCarpetaTemporada parses episodes inside 'Season N' or 'Temporada N' folders.
func intentarEpisodioCarpetaTemporada(ruta, base string) (Resultado, bool) {
	carpetaTitulo, carpetaTemporada, tieneTemporada, añoCarpeta := extraerInfoCarpetas(ruta)
	if !tieneTemporada {
		return Resultado{}, false
	}

	// Case A: marker with an E, Ep, Episode or Episodio prefix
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

	// Case B: 'Title - 01', '01 - Name', '01-02' or '01'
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

// construirEpisodio builds the Resultado from the regex match indices.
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

// extraerTituloYAño splits the title from the year when one is present.
func extraerTituloYAño(s string) (string, int) {
	s = strings.Trim(s, " -_.")

	// 1. Year in parentheses: (1999) or (2024).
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

	// 2. Delimited year in the text (e.g. "The.Matrix.1999.1080p").
	// Only when meaningful text precedes the year, so titles like "1917" or "24" are not misread.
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

// intentarPelicula detects whether the path is a movie.
func intentarPelicula(rutaCompleta, base, ext string) (Resultado, bool) {
	esMedio := extensionesVideo[ext] || extensionesSubtitulos[ext]

	// Drop technical release tags (resolution, source, codec, group).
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

// normalizarTitulo replaces dots and underscores with spaces,
// collapses repeated spaces and trims the ends.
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
