package hls

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// caja is an MP4 box inside a buffer: type and start, body and end positions.
type caja struct {
	tipo             string
	ini, cuerpo, fin int
}

// cajas walks the sibling boxes of b. It supports 64-bit sizes; size 0 (to the end)
// is accepted as closing the buffer.
func cajas(b []byte) ([]caja, error) {
	var cs []caja
	for pos := 0; pos < len(b); {
		if len(b)-pos < 8 {
			return nil, fmt.Errorf("truncated box at %d", pos)
		}
		tam, cab := uint64(binary.BigEndian.Uint32(b[pos:])), 8
		switch tam {
		case 1:
			if len(b)-pos < 16 {
				return nil, fmt.Errorf("truncated 64-bit box at %d", pos)
			}
			tam, cab = binary.BigEndian.Uint64(b[pos+8:]), 16
		case 0:
			tam = uint64(len(b) - pos)
		}
		if tam < uint64(cab) || tam > uint64(len(b)-pos) {
			return nil, fmt.Errorf("invalid box size %d at %d", tam, pos)
		}
		cs = append(cs, caja{string(b[pos+4 : pos+8]), pos, pos + cab, pos + int(tam)})
		pos += int(tam)
	}
	return cs, nil
}

// hijos returns the bodies of the sibling boxes of b with the given type (they share memory).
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

// SepararInit splits a self-contained fragmented MP4 into the header (ftyp + moov, in that order) and
// the rest (styp/sidx/moof/mdat...). Both are subslices of mp4: nothing is copied.
func SepararInit(mp4 []byte) (init, resto []byte, err error) {
	cs, err := cajas(mp4)
	if err != nil {
		return nil, nil, fmt.Errorf("split init: %w", err)
	}
	fin, hayMoov := 0, false
	for _, c := range cs {
		if c.tipo != "ftyp" && c.tipo != "moov" {
			continue
		}
		if c.ini != fin {
			return nil, nil, errors.New("split init: ftyp/moov are not contiguous at the start")
		}
		fin, hayMoov = c.fin, hayMoov || c.tipo == "moov"
	}
	if !hayMoov {
		return nil, nil, errors.New("split init: missing moov box")
	}
	return mp4[:fin], mp4[fin:], nil
}

// Timescale reads the track's timescale (moov/trak/mdia/mdhd, versions 0 and 1).
func Timescale(init []byte) (uint32, error) {
	b := init
	for _, tipo := range []string{"moov", "trak", "mdia", "mdhd"} {
		hs, err := hijos(b, tipo)
		if err != nil || len(hs) == 0 {
			return 0, fmt.Errorf("timescale: missing %s box (%v)", tipo, err)
		}
		b = hs[0]
	}
	off := 12 // version 0: version+flags, creation, modification
	if len(b) > 0 && b[0] == 1 {
		off = 20
	}
	if len(b) < off+4 {
		return 0, errors.New("timescale: mdhd too short")
	}
	return binary.BigEndian.Uint32(b[off:]), nil
}

// tfdts returns the bodies of all moof/traf/tfdt boxes of seg (they share memory with seg).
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
			return nil, errors.New("tfdt too short")
		}
	}
	if len(r) == 0 {
		return nil, errors.New("missing tfdt box")
	}
	return r, nil
}

// DesplazarTfdt adds delta (in timescale units) to the baseMediaDecodeTime of every tfdt
// in the segment, in place. In version 0 a result that does not fit in 32 bits is an error and
// nothing is modified.
func DesplazarTfdt(seg []byte, delta int64) error {
	ts, err := tfdts(seg)
	if err != nil {
		return fmt.Errorf("shift tfdt: %w", err)
	}
	nuevos := make([]int64, len(ts))
	for i, t := range ts { // everything is validated before writing anything
		v := int64(binary.BigEndian.Uint32(t[4:]))
		if t[0] == 1 {
			v = int64(binary.BigEndian.Uint64(t[4:]))
		}
		nuevos[i] = v + delta
		if nuevos[i] < 0 {
			return errors.New("shift tfdt: the result would be negative")
		}
		if t[0] == 0 && nuevos[i] > 0xffffffff {
			return errors.New("shift tfdt: version 0 tfdt overflow (32 bits)")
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

// PrimerTfdt returns the baseMediaDecodeTime of the first moof.
func PrimerTfdt(seg []byte) (uint64, error) {
	ts, err := tfdts(seg)
	if err != nil {
		return 0, fmt.Errorf("first tfdt: %w", err)
	}
	if ts[0][0] == 1 {
		return binary.BigEndian.Uint64(ts[0][4:]), nil
	}
	return uint64(binary.BigEndian.Uint32(ts[0][4:])), nil
}

// SoloFragmentos returns a copy of seg with only the moof and mdat boxes, in order:
// it drops ftyp/moov/styp/sidx/mfra. It is an error if there is no moof.
func SoloFragmentos(seg []byte) ([]byte, error) {
	cs, err := cajas(seg)
	if err != nil {
		return nil, fmt.Errorf("fragments only: %w", err)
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
		return nil, errors.New("fragments only: missing moof box")
	}
	return r, nil
}
