package hls

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// caja es una caja MP4 dentro de un búfer: tipo y posiciones de inicio, cuerpo y fin.
type caja struct {
	tipo             string
	ini, cuerpo, fin int
}

// cajas recorre las cajas hermanas de b. Soporta tamaño de 64 bits; el tamaño 0 (hasta el final)
// se acepta como cierre del búfer.
func cajas(b []byte) ([]caja, error) {
	var cs []caja
	for pos := 0; pos < len(b); {
		if len(b)-pos < 8 {
			return nil, fmt.Errorf("caja truncada en %d", pos)
		}
		tam, cab := uint64(binary.BigEndian.Uint32(b[pos:])), 8
		switch tam {
		case 1:
			if len(b)-pos < 16 {
				return nil, fmt.Errorf("caja de 64 bits truncada en %d", pos)
			}
			tam, cab = binary.BigEndian.Uint64(b[pos+8:]), 16
		case 0:
			tam = uint64(len(b) - pos)
		}
		if tam < uint64(cab) || tam > uint64(len(b)-pos) {
			return nil, fmt.Errorf("tamaño de caja %d inválido en %d", tam, pos)
		}
		cs = append(cs, caja{string(b[pos+4 : pos+8]), pos, pos + cab, pos + int(tam)})
		pos += int(tam)
	}
	return cs, nil
}

// hijos devuelve los cuerpos de las cajas hermanas de b con el tipo dado (comparten memoria).
func hijos(b []byte, tipo string) ([][]byte, error) {
	cs, err := cajas(b)
	if err != nil {
		return nil, err
	}
	var r [][]byte
	for _, c := range cs {
		if c.tipo == tipo {
			r = append(r, b[c.cuerpo:c.fin])
		}
	}
	return r, nil
}

// SepararInit divide un MP4 fragmentado autónomo en la cabecera (ftyp + moov, en su orden) y el
// resto (styp/sidx/moof/mdat...). Ambos son subrebanadas de mp4: no se copia nada.
func SepararInit(mp4 []byte) (init, resto []byte, err error) {
	cs, err := cajas(mp4)
	if err != nil {
		return nil, nil, fmt.Errorf("separar init: %w", err)
	}
	fin, hayMoov := 0, false
	for _, c := range cs {
		if c.tipo != "ftyp" && c.tipo != "moov" {
			continue
		}
		if c.ini != fin {
			return nil, nil, errors.New("separar init: ftyp/moov no son contiguos al inicio")
		}
		fin, hayMoov = c.fin, hayMoov || c.tipo == "moov"
	}
	if !hayMoov {
		return nil, nil, errors.New("separar init: falta la caja moov")
	}
	return mp4[:fin], mp4[fin:], nil
}

// Timescale lee el timescale de la pista (moov/trak/mdia/mdhd, versiones 0 y 1).
func Timescale(init []byte) (uint32, error) {
	b := init
	for _, tipo := range []string{"moov", "trak", "mdia", "mdhd"} {
		hs, err := hijos(b, tipo)
		if err != nil || len(hs) == 0 {
			return 0, fmt.Errorf("timescale: falta la caja %s (%v)", tipo, err)
		}
		b = hs[0]
	}
	off := 12 // versión 0: version+flags, creación, modificación
	if len(b) > 0 && b[0] == 1 {
		off = 20
	}
	if len(b) < off+4 {
		return 0, errors.New("timescale: mdhd corto")
	}
	return binary.BigEndian.Uint32(b[off:]), nil
}

// tfdts devuelve los cuerpos de todos los moof/traf/tfdt de seg (comparten memoria con seg).
func tfdts(seg []byte) ([][]byte, error) {
	var r [][]byte
	moofs, err := hijos(seg, "moof")
	for i := 0; err == nil && i < len(moofs); i++ {
		var trafs [][]byte
		if trafs, err = hijos(moofs[i], "traf"); err != nil {
			break
		}
		for _, traf := range trafs {
			var ts [][]byte
			if ts, err = hijos(traf, "tfdt"); err != nil {
				break
			}
			r = append(r, ts...)
		}
	}
	if err != nil {
		return nil, err
	}
	for _, t := range r {
		if len(t) < 8 || (t[0] == 1 && len(t) < 12) {
			return nil, errors.New("tfdt corto")
		}
	}
	if len(r) == 0 {
		return nil, errors.New("falta la caja tfdt")
	}
	return r, nil
}

// DesplazarTfdt suma delta (en unidades del timescale) al baseMediaDecodeTime de todos los tfdt
// del segmento, en sitio. En versión 0 un resultado que no cabe en 32 bits es un error y no se
// modifica nada.
func DesplazarTfdt(seg []byte, delta int64) error {
	ts, err := tfdts(seg)
	if err != nil {
		return fmt.Errorf("desplazar tfdt: %w", err)
	}
	nuevos := make([]int64, len(ts))
	for i, t := range ts { // se valida todo antes de escribir nada
		v := int64(binary.BigEndian.Uint32(t[4:]))
		if t[0] == 1 {
			v = int64(binary.BigEndian.Uint64(t[4:]))
		}
		nuevos[i] = v + delta
		if nuevos[i] < 0 {
			return errors.New("desplazar tfdt: el resultado sería negativo")
		}
		if t[0] == 0 && nuevos[i] > 0xffffffff {
			return errors.New("desplazar tfdt: desbordamiento de tfdt versión 0 (32 bits)")
		}
	}
	for i, t := range ts {
		if t[0] == 1 {
			binary.BigEndian.PutUint64(t[4:], uint64(nuevos[i]))
		} else {
			binary.BigEndian.PutUint32(t[4:], uint32(nuevos[i]))
		}
	}
	return nil
}

// PrimerTfdt devuelve el baseMediaDecodeTime del primer moof.
func PrimerTfdt(seg []byte) (uint64, error) {
	ts, err := tfdts(seg)
	if err != nil {
		return 0, fmt.Errorf("primer tfdt: %w", err)
	}
	if ts[0][0] == 1 {
		return binary.BigEndian.Uint64(ts[0][4:]), nil
	}
	return uint64(binary.BigEndian.Uint32(ts[0][4:])), nil
}

// SoloFragmentos devuelve una copia de seg con solo las cajas moof y mdat, en su orden:
// descarta ftyp/moov/styp/sidx/mfra. Es un error que no haya ningún moof.
func SoloFragmentos(seg []byte) ([]byte, error) {
	cs, err := cajas(seg)
	if err != nil {
		return nil, fmt.Errorf("solo fragmentos: %w", err)
	}
	var r []byte
	hayMoof := false
	for _, c := range cs {
		if c.tipo == "moof" || c.tipo == "mdat" {
			r = append(r, seg[c.ini:c.fin]...)
			hayMoof = hayMoof || c.tipo == "moof"
		}
	}
	if !hayMoof {
		return nil, errors.New("solo fragmentos: falta la caja moof")
	}
	return r, nil
}
