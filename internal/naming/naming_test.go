package naming

import (
	"errors"
	"os"
	"testing"
)

// TestParse is the main table test: it covers 40+ real-world and edge cases of Parse.
func TestParse(t *testing.T) {
	// Check that the test creates no files on disk.
	entradasAntes, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("reading working directory before the test: %v", err)
	}

	casos := []struct {
		nombre      string
		ruta        string
		want        Resultado
		wantErr     bool
		errEsperado error
	}{
		// S00Exx specials (case 'Doctor Who S00E03.mkv').
		{
			nombre: "caso canónico Doctor Who S00E03",
			ruta:   "Doctor Who S00E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "Doctor Who S00E01 especial inicio",
			ruta:   "Doctor Who S00E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  1,
			},
		},
		{
			nombre: "Doctor Who s00e10 especial dos digitos",
			ruta:   "Doctor Who s00e10.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  10,
			},
		},

		// Path normalisation (leading slash) and title normalisation (dots, underscores, repeated spaces).
		{
			nombre: "barra inicial opcional",
			ruta:   "/Doctor Who S00E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "múltiples barras iniciales",
			ruta:   "//series/Doctor Who S00E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "título con puntos a espacios",
			ruta:   "Doctor.Who.S00E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "título con guiones bajos a espacios",
			ruta:   "Doctor_Who_S00E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "título con espacios múltiples",
			ruta:   "Doctor   Who   S00E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "mezcla puntos guiones bajos y espacios múltiples",
			ruta:   "Doctor...Who___Special.S00E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who Special",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "guión separador antes del marcador",
			ruta:   "Doctor Who - S00E03.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "título con guión interno preservado",
			ruta:   "Spider-Man S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Spider-Man",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "abreviatura con punto convertida a espacio",
			ruta:   "Mr. Robot S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Mr Robot",
				Temporada: 1,
				Episodio:  1,
			},
		},

		// Numeric titles such as '24 S01E01' without a year.
		{
			nombre: "24 S01E01 con espacio",
			ruta:   "24 S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "24",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "24 con barra inicial",
			ruta:   "/24 S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "24",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "24.S01E01 con puntos",
			ruta:   "24.S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "24",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "24_S01E01 con guión bajo",
			ruta:   "24_S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "24",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "24 - S01E01 con guión",
			ruta:   "24 - S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "24",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "24 con marcador 1x01",
			ruta:   "24 - 1x01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "24",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "24 en estructura de carpetas",
			ruta:   "24/Season 1/24 S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "24",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "titulo numerico 300",
			ruta:   "300 S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "300",
				Temporada: 1,
				Episodio:  1,
			},
		},

		// Double episodes S01E01E02 with EpisodioFin.
		{
			nombre: "doble episodio S01E01E02",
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
			nombre: "doble episodio con guion S01E01-E02",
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
			nombre: "doble episodio con guion simple S01E01-02",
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
			nombre: "doble episodio minusculas s01e01e02",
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
			nombre: "doble episodio formato largo S01E01-S01E02",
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
			nombre: "doble episodio temporada alta Lost S03E22E23",
			ruta:   "Lost S03E22E23.mkv",
			want: Resultado{
				Tipo:        TipoEpisodio,
				Titulo:      "Lost",
				Temporada:   3,
				Episodio:    22,
				EpisodioFin: 23,
			},
		},

		// Case-insensitive SxxEyy marker.
		{
			nombre: "SxxEyy estandar mayusculas",
			ruta:   "Stranger Things S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Stranger Things",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "sxxeyy minusculas",
			ruta:   "Stranger Things s01e01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Stranger Things",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "SxxEyy con resolucion 1080p",
			ruta:   "Stranger.Things.S04E09.1080p.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Stranger Things",
				Temporada: 4,
				Episodio:  9,
			},
		},
		{
			nombre: "SxxEyy con nombre de episodio tras marcador",
			ruta:   "Doctor Who - S00E03 - A Christmas Carol.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  3,
			},
		},
		{
			nombre: "Better Call Saul temporada 6",
			ruta:   "Better Call Saul - S06E13 - Saul Gone.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Better Call Saul",
				Temporada: 6,
				Episodio:  13,
			},
		},

		// NxMM marker.
		{
			nombre: "NxMM basico The Wire 1x02",
			ruta:   "The Wire 1x02.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "The Wire",
				Temporada: 1,
				Episodio:  2,
			},
		},
		{
			nombre: "NxMM con barra inicial",
			ruta:   "/The Wire 1x02.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "The Wire",
				Temporada: 1,
				Episodio:  2,
			},
		},
		{
			nombre: "NxMM con cero inicial 01x02 y puntos",
			ruta:   "The.Wire.01x02.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "The Wire",
				Temporada: 1,
				Episodio:  2,
			},
		},
		{
			nombre: "NxMM con guiones bajos",
			ruta:   "The_Wire_1x02.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "The Wire",
				Temporada: 1,
				Episodio:  2,
			},
		},
		{
			nombre: "NxMM con titulo de episodio",
			ruta:   "The Wire - 1x02 - The Detail.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "The Wire",
				Temporada: 1,
				Episodio:  2,
			},
		},
		{
			nombre: "NxMM doble episodio 1x01-02",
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
			nombre: "NxMM doble episodio 1x01x02",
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
			nombre: "NxMM doble episodio 1x01-1x02",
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
			nombre: "Game of Thrones 7x07",
			ruta:   "Game of Thrones 7x07.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Game of Thrones",
				Temporada: 7,
				Episodio:  7,
			},
		},
		{
			nombre: "Chernobyl 1x05",
			ruta:   "Chernobyl 1x05.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Chernobyl",
				Temporada: 1,
				Episodio:  5,
			},
		},

		// Series with a year in the title.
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

		// Movies (with and without a year).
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

		// External subtitles with language and forced flag.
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

		// Movies and external subtitles.
		{
			nombre: "pelicula con numero en titulo y año en carpeta",
			ruta:   "Blade Runner 2049 (2017)/Blade Runner 2049 (2017).mkv",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Blade Runner 2049", Año: 2017},
		},
		{
			nombre: "release sin año descarta etiquetas",
			ruta:   "Pulp.Fiction.1080p.BluRay.x264-GRUPO.mkv",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Pulp Fiction"},
		},
		{
			nombre: "release con año y WEB-DL",
			ruta:   "Dune.2021.2160p.WEB-DL.x265-GRUPO.mkv",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Dune", Año: 2021},
		},
		{
			nombre: "titulo numerico seguido de año en release",
			ruta:   "1917.2019.1080p.BluRay.x264-GRUPO.mkv",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "1917", Año: 2019},
		},
		{
			nombre: "año limite inferior 1900",
			ruta:   "Roundhay Garden Scene (1900).mkv",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Roundhay Garden Scene", Año: 1900},
		},
		{
			nombre: "pelicula clasica 1927",
			ruta:   "Metropolis (1927).avi",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Metropolis", Año: 1927},
		},
		{
			nombre: "subtitulo spa de pelicula normalizado a es",
			ruta:   "Inception (2010)/Inception (2010).spa.srt",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Inception", Año: 2010, Idioma: "es"},
		},
		{
			nombre: "subtitulo eng forced normalizado a en",
			ruta:   "Inception (2010).eng.forced.srt",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Inception", Año: 2010, Idioma: "en", Forced: true},
		},
		{
			nombre: "idioma desconocido se conserva en minusculas",
			ruta:   "Pulp Fiction.XYZ.srt",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Pulp Fiction", Idioma: "xyz"},
		},
		{
			nombre: "mp4 sin idioma ni forced",
			ruta:   "Inception (2010).mp4",
			want:   Resultado{Tipo: TipoPelicula, Titulo: "Inception", Año: 2010},
		},
		{
			nombre: "avi sin idioma ni forced",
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

		// Series folder structure.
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

		// Anime format '[Group] Title - NN (res) [hash]', discarding group, resolution and hash.
		{
			nombre: "anime canonico con grupo resolucion y hash",
			ruta:   "[Grupo] Título - 05 (1080p) [hash].mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Título",
				Temporada: 1,
				Episodio:  5,
			},
		},
		{
			nombre: "anime Erai-raws Shingeki no Kyojin",
			ruta:   "[Erai-raws] Shingeki no Kyojin - 01 (1080p) [ABCD1234].mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Shingeki no Kyojin",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "anime SubsPlease One Piece tres digitos",
			ruta:   "[SubsPlease] One Piece - 1000 (1080p) [5678EFGH].mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "One Piece",
				Temporada: 1,
				Episodio:  1000,
			},
		},
		{
			nombre: "anime HorribleSubs Bleach sin hash",
			ruta:   "[HorribleSubs] Bleach - 366 [720p].mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Bleach",
				Temporada: 1,
				Episodio:  366,
			},
		},
		{
			nombre: "anime simple sin resolucion ni hash",
			ruta:   "[Grupo] Título - 05.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Título",
				Temporada: 1,
				Episodio:  5,
			},
		},
		{
			nombre: "anime doble episodio",
			ruta:   "[Grupo] Título - 01-02 (1080p) [hash].mkv",
			want: Resultado{
				Tipo:        TipoEpisodio,
				Titulo:      "Título",
				Temporada:   1,
				Episodio:    1,
				EpisodioFin: 2,
			},
		},
		{
			nombre: "anime version v2",
			ruta:   "[Grupo] Título - 05v2 (1080p) [hash].mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Título",
				Temporada: 1,
				Episodio:  5,
			},
		},
		{
			nombre: "anime con año en titulo",
			ruta:   "[Grupo] Título (2020) - 05 (1080p) [hash].mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Título",
				Año:       2020,
				Temporada: 1,
				Episodio:  5,
			},
		},
		{
			nombre: "anime con subtitulo externo",
			ruta:   "[Grupo] Título - 05 (1080p) [hash].es.srt",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Título",
				Temporada: 1,
				Episodio:  5,
				Idioma:    "es",
			},
		},
		{
			nombre: "anime en carpeta de temporada toma temporada",
			ruta:   "Anime/Season 2/[Grupo] Anime - 05 (1080p) [hash].mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Anime",
				Temporada: 2,
				Episodio:  5,
			},
		},
		{
			nombre: "anime con guion en el titulo",
			ruta:   "[SubsPlease] Kaguya-sama - Love is War - 05 (1080p) [1234ABCD].mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Kaguya-sama - Love is War",
				Temporada: 1,
				Episodio:  5,
			},
		},

		// 'Title - S01E01 - Episode name' does not extract the episode name.
		{
			nombre: "Breaking Bad S01E01 Pilot no extrae nombre de episodio",
			ruta:   "Breaking Bad - S01E01 - Pilot.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Breaking Bad",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "Game of Thrones S01E01 Winter Is Coming",
			ruta:   "Game of Thrones - S01E01 - Winter Is Coming.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Game of Thrones",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "Chernobyl S01E01 nombre con guiones y numeros",
			ruta:   "Chernobyl - S01E01 - 1-23-45.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Chernobyl",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "Doctor Who S00E01 The Runaway Bride",
			ruta:   "Doctor Who - S00E01 - The Runaway Bride.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  1,
			},
		},
		{
			nombre: "The Sopranos con resolucion tras nombre de episodio",
			ruta:   "The Sopranos - S01E01 - The Sopranos (1080p).mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "The Sopranos",
				Temporada: 1,
				Episodio:  1,
			},
		},

		// 'Series/Season N/' folders supply title and season.
		{
			nombre: "Serie Season 1 con archivo S01E01",
			ruta:   "Dark/Season 1/Dark S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "Serie Season 1 archivo sin titulo",
			ruta:   "Dark/Season 1/S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "Serie Season 2 archivo sin titulo S02E01",
			ruta:   "Dark/Season 2/S02E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "Serie Season 2 archivo solo numero 01",
			ruta:   "Dark/Season 2/01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "Serie Season 2 archivo prefijo E01",
			ruta:   "Dark/Season 2/E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "Serie Season 2 archivo trae titulo prioridad",
			ruta:   "Dark/Season 2/Dark - 01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "Serie Season 2 titulo de archivo tiene prioridad sobre carpeta",
			ruta:   "Otro/Season 2/Dark S02E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "Serie Season 2 archivo trae titulo y nombre de episodio",
			ruta:   "Dark/Season 2/Dark - 01 - Secrets.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "Serie Season 2 archivo sin titulo con nombre episodio",
			ruta:   "Dark/Season 2/01 - Secrets.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},

		// 'Series/Temporada N/' folders supply title and season.
		{
			nombre: "Serie Temporada 1 con archivo S01E01",
			ruta:   "La Casa de Papel/Temporada 1/La Casa de Papel S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "La Casa de Papel",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "Serie Temporada 1 archivo sin titulo S01E01",
			ruta:   "La Casa de Papel/Temporada 1/S01E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "La Casa de Papel",
				Temporada: 1,
				Episodio:  1,
			},
		},
		{
			nombre: "Serie Temporada 2 archivo solo numero 01",
			ruta:   "La Casa de Papel/Temporada 2/01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "La Casa de Papel",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "Serie Temporada 2 archivo prefijo E01",
			ruta:   "La Casa de Papel/Temporada 2/E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "La Casa de Papel",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "Serie Temporada 2 archivo trae titulo y numero",
			ruta:   "La Casa de Papel/Temporada 2/La Casa de Papel - 01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "La Casa de Papel",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "Serie Temporada 0 con S00E01",
			ruta:   "La Casa de Papel/Temporada 0/S00E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "La Casa de Papel",
				Temporada: 0,
				Episodio:  1,
			},
		},
		{
			nombre: "Serie Temporada 0 con archivo 01",
			ruta:   "La Casa de Papel/Temporada 0/01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "La Casa de Papel",
				Temporada: 0,
				Episodio:  1,
			},
		},

		// Specific case Doctor Who/Season 0/Doctor Who S00E01.mkv and variants.
		{
			nombre: "caso canónico Doctor Who Season 0 Doctor Who S00E01",
			ruta:   "Doctor Who/Season 0/Doctor Who S00E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  1,
			},
		},
		{
			nombre: "Doctor Who Season 0 archivo sin titulo S00E01",
			ruta:   "Doctor Who/Season 0/S00E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  1,
			},
		},
		{
			nombre: "Doctor Who Season 0 archivo solo numero 01",
			ruta:   "Doctor Who/Season 0/01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Doctor Who",
				Temporada: 0,
				Episodio:  1,
			},
		},

		// /Dark/Season 2/... and Dark/Season 2/... give the same result.
		{
			nombre: "Dark Season 2 con barra inicial",
			ruta:   "/Dark/Season 2/Dark S02E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "Dark Season 2 sin barra inicial mismo resultado",
			ruta:   "Dark/Season 2/Dark S02E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "Dark Season 2 sin titulo con barra inicial",
			ruta:   "/Dark/Season 2/S02E01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "Dark Season 2 solo numero con barra inicial",
			ruta:   "/Dark/Season 2/01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},
		{
			nombre: "Dark Season 2 solo numero sin barra inicial",
			ruta:   "Dark/Season 2/01.mkv",
			want: Resultado{
				Tipo:      TipoEpisodio,
				Titulo:    "Dark",
				Temporada: 2,
				Episodio:  1,
			},
		},

		// Empty paths or paths without a file name (no panics, returns an error).
		{
			nombre:      "ruta vacia",
			ruta:        "",
			wantErr:     true,
			errEsperado: ErrRutaVacia,
		},
		{
			nombre:      "solo espacios",
			ruta:        "   ",
			wantErr:     true,
			errEsperado: ErrRutaVacia,
		},
		{
			nombre:      "barra simple",
			ruta:        "/",
			wantErr:     true,
			errEsperado: ErrSinNombre,
		},
		{
			nombre:      "multiples barras",
			ruta:        "///",
			wantErr:     true,
			errEsperado: ErrSinNombre,
		},
		{
			nombre:      "barra con espacios",
			ruta:        "/   ",
			wantErr:     true,
			errEsperado: ErrSinNombre,
		},
		{
			nombre:      "directorio sin nombre de archivo",
			ruta:        "series/doctor_who/",
			wantErr:     true,
			errEsperado: ErrSinNombre,
		},
		{
			nombre:      "punto relativo",
			ruta:        ".",
			wantErr:     true,
			errEsperado: ErrSinNombre,
		},
	}

	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			// First call
			got1, err1 := Parse(tc.ruta)

			// Idempotence: two calls with the same path give identical results.
			got2, err2 := Parse(tc.ruta)
			if got1 != got2 {
				t.Fatalf("Parse(%q) is not deterministic:\ncall 1 = %+v\ncall 2 = %+v", tc.ruta, got1, got2)
			}
			if (err1 == nil) != (err2 == nil) {
				t.Fatalf("Parse(%q) error state differs on second call:\nerr1 = %v\nerr2 = %v", tc.ruta, err1, err2)
			}

			if tc.wantErr {
				if err1 == nil {
					t.Fatalf("Parse(%q) expected an error, got result %+v", tc.ruta, got1)
				}
				if tc.errEsperado != nil && !errors.Is(err1, tc.errEsperado) {
					t.Errorf("Parse(%q) error = %v, want %v", tc.ruta, err1, tc.errEsperado)
				}
				return
			}

			if err1 != nil {
				t.Fatalf("Parse(%q) unexpected error: %v", tc.ruta, err1)
			}

			if got1 != tc.want {
				t.Errorf("Parse(%q) =\n%+v\nwant:\n%+v", tc.ruta, got1, tc.want)
			}
		})
	}

	// Check that no file was created on disk during the tests.
	entradasDespues, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("reading working directory after the test: %v", err)
	}
	if len(entradasAntes) != len(entradasDespues) {
		t.Fatalf("files were created in the repository during the test: before=%d, after=%d",
			len(entradasAntes), len(entradasDespues))
	}
}
