package naming

import (
	"errors"
	"os"
	"testing"
)

// TestParse es el test de tabla principal que comprueba los criterios CA-2, CA-3, CA-4,
// CA-5, CA-6, CA-7, CA-8, CA-9, CA-14, CA-15, CA-20 y CA-21 con más de 40 casos reales y límite.
func TestParse(t *testing.T) {
	// Verificar que el test no crea ningún archivo en disco (CA-21).
	entradasAntes, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("leyendo directorio de trabajo antes del test: %v", err)
	}

	casos := []struct {
		nombre      string
		ruta        string
		want        Resultado
		wantErr     bool
		errEsperado error
	}{
		// CA-9: Especiales S00Exx (caso 'Doctor Who S00E03.mkv').
		{
			nombre: "CA-9 caso canónico Doctor Who S00E03",
			ruta:   "Doctor Who S00E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "CA-9 Doctor Who S00E01 especial inicio",
			ruta:   "Doctor Who S00E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-9 Doctor Who s00e10 especial dos digitos",
			ruta:   "Doctor Who s00e10.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  10,
			},
		},

		// CA-20: Normalización de ruta (barra inicial) y título (puntos, guiones bajos, espacios múltiples).
		{
			nombre: "CA-20 barra inicial opcional",
			ruta:   "/Doctor Who S00E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "CA-20 múltiples barras iniciales",
			ruta:   "//series/Doctor Who S00E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "CA-20 título con puntos a espacios",
			ruta:   "Doctor.Who.S00E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "CA-20 título con guiones bajos a espacios",
			ruta:   "Doctor_Who_S00E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "CA-20 título con espacios múltiples",
			ruta:   "Doctor   Who   S00E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "CA-20 mezcla puntos guiones bajos y espacios múltiples",
			ruta:   "Doctor...Who___Special.S00E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who Special",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "CA-20 guión separador antes del marcador",
			ruta:   "Doctor Who - S00E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "CA-20 título con guión interno preservado",
			ruta:   "Spider-Man S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Spider-Man",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-20 abreviatura con punto convertida a espacio",
			ruta:   "Mr. Robot S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Mr Robot",
				Temporada: 1,
				Episodio:  1,
			},
		},

		// CA-14: Títulos numéricos como '24 S01E01' sin año.
		{
			nombre: "CA-14 24 S01E01 con espacio",
			ruta:   "24 S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "24",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-14 24 con barra inicial",
			ruta:   "/24 S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "24",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-14 24.S01E01 con puntos",
			ruta:   "24.S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "24",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-14 24_S01E01 con guión bajo",
			ruta:   "24_S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "24",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-14 24 - S01E01 con guión",
			ruta:   "24 - S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "24",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-14 24 con marcador 1x01",
			ruta:   "24 - 1x01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "24",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-14 24 en estructura de carpetas",
			ruta:   "24/Season 1/24 S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "24",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-14 titulo numerico 300",
			ruta:   "300 S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "300",
				Temporada: 1,
				Episodio:  1,
			},
		},

		// CA-4: Episodios dobles S01E01E02 con episodio_fin.
		{
			nombre: "CA-4 doble episodio S01E01E02",
			ruta:   "Breaking Bad S01E01E02.mkv",
			want: Resultado{
				Tipo:        TipoEpisodio,
				Titulo:      "Breaking Bad",
				Temporada:   1,
				Episodio:    1,
				EpisodioFin: 2,
			},
		},
		{
			nombre: "CA-4 doble episodio con guion S01E01-E02",
			ruta:   "Breaking Bad S01E01-E02.mkv",
			want: Resultado{
				Tipo:        TipoEpisodio,
				Titulo:      "Breaking Bad",
				Temporada:   1,
				Episodio:    1,
				EpisodioFin: 2,
			},
		},
		{
			nombre: "CA-4 doble episodio con guion simple S01E01-02",
			ruta:   "Breaking Bad - S01E01-02.mkv",
			want: Resultado{
				Tipo:        TipoEpisodio,
				Titulo:      "Breaking Bad",
				Temporada:   1,
				Episodio:    1,
				EpisodioFin: 2,
			},
		},
		{
			nombre: "CA-4 doble episodio minusculas s01e01e02",
			ruta:   "Breaking.Bad.s01e01e02.mkv",
			want: Resultado{
				Tipo:        TipoEpisodio,
				Titulo:      "Breaking Bad",
				Temporada:   1,
				Episodio:    1,
				EpisodioFin: 2,
			},
		},
		{
			nombre: "CA-4 doble episodio formato largo S01E01-S01E02",
			ruta:   "Breaking Bad S01E01-S01E02.mkv",
			want: Resultado{
				Tipo:        TipoEpisodio,
				Titulo:      "Breaking Bad",
				Temporada:   1,
				Episodio:    1,
				EpisodioFin: 2,
			},
		},
		{
			nombre: "CA-4 doble episodio temporada alta Lost S03E22E23",
			ruta:   "Lost S03E22E23.mkv",
			want: Resultado{
				Tipo:        TipoEpisodio,
				Titulo:      "Lost",
				Temporada:   3,
				Episodio:    22,
				EpisodioFin: 23,
			},
		},

		// CA-2: Marcador SxxEyy sin distinguir mayúsculas.
		{
			nombre: "CA-2 SxxEyy estandar mayusculas",
			ruta:   "Stranger Things S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Stranger Things",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-2 sxxeyy minusculas",
			ruta:   "Stranger Things s01e01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Stranger Things",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-2 SxxEyy con resolucion 1080p",
			ruta:   "Stranger.Things.S04E09.1080p.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Stranger Things",
				Temporada: 4,
				Episodio:  9,
			},
		},
		{
			nombre: "CA-2 SxxEyy con nombre de episodio tras marcador",
			ruta:   "Doctor Who - S00E03 - A Christmas Carol.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "CA-2 Better Call Saul temporada 6",
			ruta:   "Better Call Saul - S06E13 - Saul Gone.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Better Call Saul",
				Temporada: 6,
				Episodio:  13,
			},
		},

		// CA-3: Marcador NxMM.
		{
			nombre: "CA-3 NxMM basico The Wire 1x02",
			ruta:   "The Wire 1x02.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "The Wire",
				Temporada: 1,
				Episodio:  2,
			},
		},
		{
			nombre: "CA-3 NxMM con barra inicial",
			ruta:   "/The Wire 1x02.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "The Wire",
				Temporada: 1,
				Episodio:  2,
			},
		},
		{
			nombre: "CA-3 NxMM con cero inicial 01x02 y puntos",
			ruta:   "The.Wire.01x02.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "The Wire",
				Temporada: 1,
				Episodio:  2,
			},
		},
		{
			nombre: "CA-3 NxMM con guiones bajos",
			ruta:   "The_Wire_1x02.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "The Wire",
				Temporada: 1,
				Episodio:  2,
			},
		},
		{
			nombre: "CA-3 NxMM con titulo de episodio",
			ruta:   "The Wire - 1x02 - The Detail.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "The Wire",
				Temporada: 1,
				Episodio:  2,
			},
		},
		{
			nombre: "CA-3 NxMM doble episodio 1x01-02",
			ruta:   "The Wire 1x01-02.mkv",
			want: Resultado{
				Tipo:        TipoEpisodio,
				Titulo:      "The Wire",
				Temporada:   1,
				Episodio:    1,
				EpisodioFin: 2,
			},
		},
		{
			nombre: "CA-3 NxMM doble episodio 1x01x02",
			ruta:   "The Wire 1x01x02.mkv",
			want: Resultado{
				Tipo:        TipoEpisodio,
				Titulo:      "The Wire",
				Temporada:   1,
				Episodio:    1,
				EpisodioFin: 2,
			},
		},
		{
			nombre: "CA-3 NxMM doble episodio 1x01-1x02",
			ruta:   "The Wire 1x01-1x02.mkv",
			want: Resultado{
				Tipo:        TipoEpisodio,
				Titulo:      "The Wire",
				Temporada:   1,
				Episodio:    1,
				EpisodioFin: 2,
			},
		},
		{
			nombre: "CA-3 Game of Thrones 7x07",
			ruta:   "Game of Thrones 7x07.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Game of Thrones",
				Temporada: 7,
				Episodio:  7,
			},
		},
		{
			nombre: "CA-3 Chernobyl 1x05",
			ruta:   "Chernobyl 1x05.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Chernobyl",
				Temporada: 1,
				Episodio:  5,
			},
		},

		// Series con año en el título.
		{
			nombre: "Serie con año en parentesis",
			ruta:   "Doctor Who (2005) S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Año:       2005,
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "Serie con año delimitado por puntos",
			ruta:   "Doctor.Who.2005.S02E05.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Año:       2005,
				Temporada: 2,
				Episodio:  5,
			},
		},

		// Películas (con año y sin año).
		{
			nombre: "Pelicula con numero en titulo y año 1917 (2019)",
			ruta:   "1917 (2019).mkv",
			want: Resultado{
				Tipo:   TipoPelicula,
				Titulo: "1917",
				Año:    2019,
			},
		},
		{
			nombre: "Pelicula clasica The Matrix (1999)",
			ruta:   "The Matrix (1999).mkv",
			want: Resultado{
				Tipo:   TipoPelicula,
				Titulo: "The Matrix",
				Año:    1999,
			},
		},
		{
			nombre: "Pelicula en carpeta Inception (2010)",
			ruta:   "Inception (2010)/Inception (2010).mkv",
			want: Resultado{
				Tipo:   TipoPelicula,
				Titulo: "Inception",
				Año:    2010,
			},
		},
		{
			nombre: "Pelicula release escena The.Matrix.1999.1080p.BluRay.x264-GRUPO",
			ruta:   "The.Matrix.1999.1080p.BluRay.x264-GRUPO.mkv",
			want: Resultado{
				Tipo:   TipoPelicula,
				Titulo: "The Matrix",
				Año:    1999,
			},
		},
		{
			nombre: "Pelicula sin año Pulp Fiction.mkv",
			ruta:   "Pulp Fiction.mkv",
			want: Resultado{
				Tipo:   TipoPelicula,
				Titulo: "Pulp Fiction",
				Año:    0,
			},
		},

		// Subtítulos externos con idioma y forced.
		{
			nombre: "Subtitulo externo con idioma .es.srt",
			ruta:   "Doctor Who S00E03.es.srt",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
				Idioma:    "es",
				Forced:    false,
			},
		},
		{
			nombre: "Subtitulo externo forzado .spa.forced.srt",
			ruta:   "Doctor Who S00E03.spa.forced.srt",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
				Idioma:    "es",
				Forced:    true,
			},
		},

		// CA-10 a CA-19: películas y subtítulos externos.
		{
			nombre: "CA-10 pelicula con numero en titulo y año en carpeta",
			ruta:   "Blade Runner 2049 (2017)/Blade Runner 2049 (2017).mkv",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Blade Runner 2049", Año: 2017},
		},
		{
			nombre: "CA-11 release sin año descarta etiquetas",
			ruta:   "Pulp.Fiction.1080p.BluRay.x264-GRUPO.mkv",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Pulp Fiction"},
		},
		{
			nombre: "CA-12 release con año y WEB-DL",
			ruta:   "Dune.2021.2160p.WEB-DL.x265-GRUPO.mkv",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Dune", Año: 2021},
		},
		{
			nombre: "CA-13 titulo numerico seguido de año en release",
			ruta:   "1917.2019.1080p.BluRay.x264-GRUPO.mkv",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "1917", Año: 2019},
		},
		{
			nombre: "CA-16 año limite inferior 1900",
			ruta:   "Roundhay Garden Scene (1900).mkv",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Roundhay Garden Scene", Año: 1900},
		},
		{
			nombre: "CA-16 pelicula clasica 1927",
			ruta:   "Metropolis (1927).avi",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Metropolis", Año: 1927},
		},
		{
			nombre: "CA-17 subtitulo spa de pelicula normalizado a es",
			ruta:   "Inception (2010)/Inception (2010).spa.srt",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Inception", Año: 2010, Idioma: "es"},
		},
		{
			nombre: "CA-17 subtitulo eng forced normalizado a en",
			ruta:   "Inception (2010).eng.forced.srt",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Inception", Año: 2010, Idioma: "en", Forced: true},
		},
		{
			nombre: "CA-18 idioma desconocido se conserva en minusculas",
			ruta:   "Pulp Fiction.XYZ.srt",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Pulp Fiction", Idioma: "xyz"},
		},
		{
			nombre: "CA-19 mp4 sin idioma ni forced",
			ruta:   "Inception (2010).mp4",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Inception", Año: 2010},
		},
		{
			nombre: "CA-19 avi sin idioma ni forced",
			ruta:   "Pulp Fiction.avi",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Pulp Fiction"},
		},
		{
			nombre: "Subtitulo externo forzado sin idioma .forced.srt",
			ruta:   "The Wire 1x02.forced.srt",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "The Wire",
				Temporada: 1,
				Episodio:  2,
				Forced:    true,
			},
		},
		{
			nombre: "Subtitulo externo ASS con idioma .es.ass",
			ruta:   "The Wire - 1x02.es.ass",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "The Wire",
				Temporada: 1,
				Episodio:  2,
				Idioma:    "es",
			},
		},

		// Estructura de carpetas de series.
		{
			nombre: "Ruta en carpeta Season 00",
			ruta:   "Doctor Who/Season 00/Doctor Who S00E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "Titulo extraido de carpeta contenedora Season 1",
			ruta:   "Doctor Who/Season 1/S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "Titulo extraido de carpeta contenedora Temporada 2",
			ruta:   "Serie/Temporada 2/S02E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Serie",
				Temporada: 2,
				Episodio:  3,
			},
		},

		// CA-5: Formato anime '[Grupo] Título - NN (res) [hash]' descartando grupo, resolución y hash.
		{
			nombre: "CA-5 anime canonico con grupo resolucion y hash",
			ruta:   "[Grupo] Título - 05 (1080p) [hash].mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Título",
				Temporada: 0,
				Episodio:  5,
			},
		},
		{
			nombre: "CA-5 anime Erai-raws Shingeki no Kyojin",
			ruta:   "[Erai-raws] Shingeki no Kyojin - 01 (1080p) [ABCD1234].mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Shingeki no Kyojin",
				Temporada: 0,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-5 anime SubsPlease One Piece tres digitos",
			ruta:   "[SubsPlease] One Piece - 1000 (1080p) [5678EFGH].mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "One Piece",
				Temporada: 0,
				Episodio:  1000,
			},
		},
		{
			nombre: "CA-5 anime HorribleSubs Bleach sin hash",
			ruta:   "[HorribleSubs] Bleach - 366 [720p].mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Bleach",
				Temporada: 0,
				Episodio:  366,
			},
		},
		{
			nombre: "CA-5 anime simple sin resolucion ni hash",
			ruta:   "[Grupo] Título - 05.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Título",
				Temporada: 0,
				Episodio:  5,
			},
		},
		{
			nombre: "CA-5 anime doble episodio",
			ruta:   "[Grupo] Título - 01-02 (1080p) [hash].mkv",
			want: Resultado{
				Tipo:        TipoEpisodio,
				Titulo:      "Título",
				Temporada:   0,
				Episodio:    1,
				EpisodioFin: 2,
			},
		},
		{
			nombre: "CA-5 anime version v2",
			ruta:   "[Grupo] Título - 05v2 (1080p) [hash].mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Título",
				Temporada: 0,
				Episodio:  5,
			},
		},
		{
			nombre: "CA-5 anime con año en titulo",
			ruta:   "[Grupo] Título (2020) - 05 (1080p) [hash].mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Título",
				Año:       2020,
				Temporada: 0,
				Episodio:  5,
			},
		},
		{
			nombre: "CA-5 anime con subtitulo externo",
			ruta:   "[Grupo] Título - 05 (1080p) [hash].es.srt",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Título",
				Temporada: 0,
				Episodio:  5,
				Idioma:    "es",
			},
		},
		{
			nombre: "CA-5 anime en carpeta de temporada toma temporada",
			ruta:   "Anime/Season 2/[Grupo] Anime - 05 (1080p) [hash].mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Anime",
				Temporada: 2,
				Episodio:  5,
			},
		},
		{
			nombre: "CA-5 anime con guion en el titulo",
			ruta:   "[SubsPlease] Kaguya-sama - Love is War - 05 (1080p) [1234ABCD].mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Kaguya-sama - Love is War",
				Temporada: 0,
				Episodio:  5,
			},
		},

		// CA-6: 'Título - S01E01 - Nombre del episodio' no extrae el nombre del episodio.
		{
			nombre: "CA-6 Breaking Bad S01E01 Pilot no extrae nombre de episodio",
			ruta:   "Breaking Bad - S01E01 - Pilot.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Breaking Bad",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-6 Game of Thrones S01E01 Winter Is Coming",
			ruta:   "Game of Thrones - S01E01 - Winter Is Coming.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Game of Thrones",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-6 Chernobyl S01E01 nombre con guiones y numeros",
			ruta:   "Chernobyl - S01E01 - 1-23-45.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Chernobyl",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-6 Doctor Who S00E01 The Runaway Bride",
			ruta:   "Doctor Who - S00E01 - The Runaway Bride.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-6 The Sopranos con resolucion tras nombre de episodio",
			ruta:   "The Sopranos - S01E01 - The Sopranos (1080p).mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "The Sopranos",
				Temporada: 1,
				Episodio:  1,
			},
		},

		// CA-7: Carpetas 'Serie/Season N/' toma título y temporada de carpetas.
		{
			nombre: "CA-7 Serie Season 1 con archivo S01E01",
			ruta:   "Dark/Season 1/Dark S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-7 Serie Season 1 archivo sin titulo",
			ruta:   "Dark/Season 1/S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-7 Serie Season 2 archivo sin titulo S02E01",
			ruta:   "Dark/Season 2/S02E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-7 Serie Season 2 archivo solo numero 01",
			ruta:   "Dark/Season 2/01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-7 Serie Season 2 archivo prefijo E01",
			ruta:   "Dark/Season 2/E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-7 Serie Season 2 archivo trae titulo prioridad",
			ruta:   "Dark/Season 2/Dark - 01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-7 Serie Season 2 titulo de archivo tiene prioridad sobre carpeta",
			ruta:   "Otro/Season 2/Dark S02E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-7 Serie Season 2 archivo trae titulo y nombre de episodio",
			ruta:   "Dark/Season 2/Dark - 01 - Secrets.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-7 Serie Season 2 archivo sin titulo con nombre episodio",
			ruta:   "Dark/Season 2/01 - Secrets.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},

		// CA-8: Carpetas 'Serie/Temporada N/' toma título y temporada de carpetas.
		{
			nombre: "CA-8 Serie Temporada 1 con archivo S01E01",
			ruta:   "La Casa de Papel/Temporada 1/La Casa de Papel S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "La Casa de Papel",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-8 Serie Temporada 1 archivo sin titulo S01E01",
			ruta:   "La Casa de Papel/Temporada 1/S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "La Casa de Papel",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-8 Serie Temporada 2 archivo solo numero 01",
			ruta:   "La Casa de Papel/Temporada 2/01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "La Casa de Papel",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-8 Serie Temporada 2 archivo prefijo E01",
			ruta:   "La Casa de Papel/Temporada 2/E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "La Casa de Papel",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-8 Serie Temporada 2 archivo trae titulo y numero",
			ruta:   "La Casa de Papel/Temporada 2/La Casa de Papel - 01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "La Casa de Papel",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-8 Serie Temporada 0 con S00E01",
			ruta:   "La Casa de Papel/Temporada 0/S00E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "La Casa de Papel",
				Temporada: 0,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-8 Serie Temporada 0 con archivo 01",
			ruta:   "La Casa de Papel/Temporada 0/01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "La Casa de Papel",
				Temporada: 0,
				Episodio:  1,
			},
		},

		// CA-9: Caso especifico Doctor Who/Season 0/Doctor Who S00E01.mkv y variantes.
		{
			nombre: "CA-9 caso canónico Doctor Who Season 0 Doctor Who S00E01",
			ruta:   "Doctor Who/Season 0/Doctor Who S00E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-9 Doctor Who Season 0 archivo sin titulo S00E01",
			ruta:   "Doctor Who/Season 0/S00E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-9 Doctor Who Season 0 archivo solo numero 01",
			ruta:   "Doctor Who/Season 0/01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  1,
			},
		},

		// CA-20: /Dark/Season 2/... y Dark/Season 2/... dan el mismo resultado.
		{
			nombre: "CA-20 Dark Season 2 con barra inicial",
			ruta:   "/Dark/Season 2/Dark S02E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-20 Dark Season 2 sin barra inicial mismo resultado",
			ruta:   "Dark/Season 2/Dark S02E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-20 Dark Season 2 sin titulo con barra inicial",
			ruta:   "/Dark/Season 2/S02E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-20 Dark Season 2 solo numero con barra inicial",
			ruta:   "/Dark/Season 2/01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "CA-20 Dark Season 2 solo numero sin barra inicial",
			ruta:   "Dark/Season 2/01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},

		// CA-15: Rutas vacías o sin nombre de archivo (no pánicos, devuelve error).
		{
			nombre:      "CA-15 ruta vacia",
			ruta:        "",
			wantErr:     true,
			errEsperado: ErrRutaVacia,
		},
		{
			nombre:      "CA-15 solo espacios",
			ruta:        "   ",
			wantErr:     true,
			errEsperado: ErrRutaVacia,
		},
		{
			nombre:      "CA-15 barra simple",
			ruta:        "/",
			wantErr:     true,
			errEsperado: ErrSinNombre,
		},
		{
			nombre:      "CA-15 multiples barras",
			ruta:        "///",
			wantErr:     true,
			errEsperado: ErrSinNombre,
		},
		{
			nombre:      "CA-15 barra con espacios",
			ruta:        "/   ",
			wantErr:     true,
			errEsperado: ErrSinNombre,
		},
		{
			nombre:      "CA-15 directorio sin nombre de archivo",
			ruta:        "series/doctor_who/",
			wantErr:     true,
			errEsperado: ErrSinNombre,
		},
		{
			nombre:      "CA-15 punto relativo",
			ruta:        ".",
			wantErr:     true,
			errEsperado: ErrSinNombre,
		},
	}

	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			// Primera llamada
			got1, err1 := Parse(tc.ruta)

			// CA-21: Idempotencia. Dos llamadas con la misma ruta dan resultados idénticos.
			got2, err2 := Parse(tc.ruta)
			if got1 != got2 {
				t.Fatalf("Parse(%q) no es determinista:\nllamada 1 = %+v\nllamada 2 = %+v", tc.ruta, got1, got2)
			}
			if (err1 == nil) != (err2 == nil) {
				t.Fatalf("Parse(%q) estado de error no coincide en segunda llamada:\nerr1 = %v\nerr2 = %v", tc.ruta, err1, err2)
			}

			if tc.wantErr {
				if err1 == nil {
					t.Fatalf("Parse(%q) esperaba error, obtuvo resultado %+v", tc.ruta, got1)
				}
				if tc.errEsperado != nil && !errors.Is(err1, tc.errEsperado) {
					t.Errorf("Parse(%q) error = %v, se esperaba %v", tc.ruta, err1, tc.errEsperado)
				}
				return
			}

			if err1 != nil {
				t.Fatalf("Parse(%q) error inesperado: %v", tc.ruta, err1)
			}

			if got1 != tc.want {
				t.Errorf("Parse(%q) =\n%+v\nse esperaba:\n%+v", tc.ruta, got1, tc.want)
			}

			// Comprobar método Anio() coherente con Año.
			if got1.Anio() != got1.Año {
				t.Errorf("Parse(%q) got.Anio() = %d no coincide con got.Año = %d", tc.ruta, got1.Anio(), got1.Año)
			}
		})
	}

	// CA-21: Comprobar que no se ha creado ningún archivo en disco durante las pruebas.
	entradasDespues, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("leyendo directorio de trabajo tras el test: %v", err)
	}
	if len(entradasAntes) != len(entradasDespues) {
		t.Fatalf("se crearon archivos en el repositorio durante la ejecucion del test: antes=%d, despues=%d",
			len(entradasAntes), len(entradasDespues))
	}
}
