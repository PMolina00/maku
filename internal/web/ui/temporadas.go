package ui

import (
	"strconv"
	"strings"
)

// TextoTemporadas describe qué temporadas pide una solicitud; las películas no muestran nada.
func TextoTemporadas(kind string, temporadas []int) string {
	if kind == "movie" {
		return ""
	}
	if len(temporadas) == 0 {
		return "Serie completa"
	}
	var nums []string
	especiales := false
	for _, t := range temporadas {
		if t == 0 {
			especiales = true
			continue
		}
		nums = append(nums, strconv.Itoa(t))
	}
	switch {
	case len(nums) == 0:
		return "Especiales"
	case len(nums) == 1 && !especiales:
		return "Temporada " + nums[0]
	}
	texto := "Temporadas " + strings.Join(nums, ", ")
	if especiales {
		texto += " y especiales"
	}
	return texto
}
