package fieldops

import (
	_ "embed"
	"encoding/json"
	"math"
	"slices"
	"strings"
)

//go:embed upstream/regionmap/RegionMapData.json
var regionBytes []byte

var galacticRegions = func() [][][2]int {
	var data struct {
		Rows [][][2]int `json:"regionmap"`
	}
	if err := json.Unmarshal(regionBytes, &data); err != nil || len(data.Rows) != 2048 {
		panic("Invalid embedded galactic region map")
	}
	return data.Rows
}()

// GalacticRegion applies the pinned EliteDangerousRegionMap projection in
// galactic X/Z. Zero denotes a point outside the mapped regions.
func GalacticRegion(coords [3]float64) int {
	x := (coords[0] + 49985) * 83 / 4096
	z := (coords[2] + 24105) * 83 / 4096
	if math.IsNaN(x) || math.IsNaN(z) || x < 0 || z < 0 || x >= 2048 || z >= float64(len(galacticRegions)) {
		return 0
	}
	col := int(x)
	for _, run := range galacticRegions[int(z)] {
		if col < run[0] {
			return run[1]
		}
		col -= run[0]
	}
	return 0
}

func regionMatches(region int, want any) (outcome, string) {
	names, ok := want.([]any)
	if !ok {
		return unknown, "invalid galactic region rule"
	}
	allowed, exact := false, false
	for _, name := range names {
		label := text(name)
		negated := strings.HasPrefix(label, "!")
		regions, ok := pack.RegionMap[strings.TrimPrefix(label, "!")]
		if !ok {
			return unknown, "galactic region group unknown"
		}
		match := slices.Contains(regions, region)
		if negated && match {
			return fail, ""
		}
		if !negated {
			allowed = true
			exact = exact || match
		}
	}
	if allowed && !exact {
		return fail, ""
	}
	return pass, ""
}

func nearNebula(position [3]float64, centres [][3]float64, radius float64) bool {
	for _, centre := range centres {
		x, y, z := position[0]-centre[0], position[1]-centre[1], position[2]-centre[2]
		if x*x+y*y+z*z < radius*radius {
			return true
		}
	}
	return false
}
