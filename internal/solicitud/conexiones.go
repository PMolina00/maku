package solicitud

import (
	"context"
	"sync"
	"time"
)

// topeConexion es el tiempo máximo que se espera a cada destino en Conexiones.
const topeConexion = 3 * time.Second

// Conexion es el estado de un destino, sin secretos.
type Conexion struct {
	Nombre, URL, Estado, Version, Error string
}

type conVersion interface {
	Version(ctx context.Context) (string, error)
}

type conURLBase interface {
	URLBase() string
}

// Conexiones devuelve el estado de Radarr y Sonarr, en ese orden, consultándolos en paralelo.
func (s *Servicio) Conexiones(ctx context.Context) []Conexion {
	destinos := []struct {
		nombre string
		dest   Agregador
	}{{"Radarr", s.radarr}, {"Sonarr", s.sonarr}}
	res := make([]Conexion, len(destinos))
	var wg sync.WaitGroup
	for i, d := range destinos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res[i] = consultarConexion(ctx, d.nombre, d.dest)
		}()
	}
	wg.Wait()
	return res
}

func consultarConexion(ctx context.Context, nombre string, dest Agregador) Conexion {
	c := Conexion{Nombre: nombre, Estado: "sin configurar"}
	if dest == nil {
		return c
	}
	if u, ok := dest.(conURLBase); ok {
		c.URL = u.URLBase()
	}
	ctx, cancel := context.WithTimeout(ctx, topeConexion)
	defer cancel()
	var err error
	if v, ok := dest.(conVersion); ok {
		c.Version, err = v.Version(ctx)
	} else {
		err = dest.Comprobar(ctx)
	}
	if err != nil {
		c.Estado, c.Version, c.Error = "error", "", motivoEnvio(nombre, err)
		return c
	}
	c.Estado = "conectado"
	return c
}
