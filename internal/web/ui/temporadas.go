package ui

import (
	"context"
	"strconv"
	"strings"
)

// TextoTemporadas describes which seasons a request asks for; movies show nothing.
func TextoTemporadas(ctx context.Context, kind string, temporadas []int) string {
	if kind == "movie" {
		return ""
	}
	if len(temporadas) == 0 {
		return tr(ctx, "requests.seasons.full")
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
		return tr(ctx, "requests.seasons.specials")
	case len(nums) == 1 && !especiales:
		return tr(ctx, "requests.seasons.one", nums[0])
	}
	if especiales {
		return tr(ctx, "requests.seasons.many_specials", strings.Join(nums, ", "))
	}
	return tr(ctx, "requests.seasons.many", strings.Join(nums, ", "))
}
