package ui

import (
	"strconv"
	"strings"
)

// TextoTemporadas describes which seasons a request asks for; movies show nothing.
func TextoTemporadas(kind string, temporadas []int) string {
	if kind == "movie" {
		return ""
	}
	if len(temporadas) == 0 {
		return "Full series"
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
		return "Specials"
	case len(nums) == 1 && !especiales:
		return "Season " + nums[0]
	}
	texto := "Seasons " + strings.Join(nums, ", ")
	if especiales {
		texto += " and specials"
	}
	return texto
}
