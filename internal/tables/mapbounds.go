package tables

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// MapBounds is one row of map_bounds: where a zone map sits in the world. The rectangle is the
// client's UiMapAssignment world rectangle (Region_0/1 and Region_3/4), in game coordinates:
// x runs north to south-pointing-down (larger x is further north) and y east to west (larger
// y is further west), so two zones meet where their rectangles touch.
type MapBounds struct {
	UIMapID int32  `parquet:"ui_map_id"`
	Name    string `parquet:"name"`
	// ContinentUIMapID is the continent-type map above the zone (1415 Eastern Kingdoms, 1414
	// Kalimdor); null when no parent is a continent.
	ContinentUIMapID *int32 `parquet:"continent_ui_map_id,optional"`
	// WorldMapID is the client Map id the rectangle is in (0 Eastern Kingdoms, 1 Kalimdor).
	WorldMapID int32   `parquet:"world_map_id"`
	WorldMinX  float64 `parquet:"world_min_x"`
	WorldMinY  float64 `parquet:"world_min_y"`
	WorldMaxX  float64 `parquet:"world_max_x"`
	WorldMaxY  float64 `parquet:"world_max_y"`
	// The rectangle on the continent map in percent of its width and height, 0 at the left
	// and top edge (west and north), 100 at the right and bottom. Null when the continent map
	// has no assignment on the same world map.
	ContinentLeftPct   *float64 `parquet:"continent_left_pct,optional"`
	ContinentTopPct    *float64 `parquet:"continent_top_pct,optional"`
	ContinentRightPct  *float64 `parquet:"continent_right_pct,optional"`
	ContinentBottomPct *float64 `parquet:"continent_bottom_pct,optional"`
}

type worldRect struct {
	mapID                  int32
	minX, minY, maxX, maxY float64
	ok                     bool
}

func (r Row) finite(key string) (float64, bool) {
	f, err := strconv.ParseFloat(r[key], 64)
	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
}

// rectOf reads an assignment's world rectangle; ok is false when a corner is missing or empty.
func rectOf(a Row) worldRect {
	var v [4]float64
	for i, k := range []string{"Region_0", "Region_1", "Region_3", "Region_4"} {
		f, ok := a.finite(k)
		if !ok {
			return worldRect{}
		}
		v[i] = f
	}
	r := worldRect{mapID: int32(a.int("MapID", 0)), minX: min(v[0], v[2]), maxX: max(v[0], v[2]), minY: min(v[1], v[3]), maxY: max(v[1], v[3])}
	r.ok = r.maxX > r.minX && r.maxY > r.minY
	return r
}

// BuildMapBounds makes one row per zone-type UiMap (Type 3) that has a UiMapAssignment with a
// world rectangle (the lowest-id such assignment), sorted by id. The continent is the nearest
// continent-type (Type 2) ancestor; the percent columns are null without one.
func BuildMapBounds(uiMaps, assignments []Row) []MapBounds {
	asg := slices.Clone(assignments)
	slices.SortStableFunc(asg, func(a, b Row) int { return a.int("ID", 0) - b.int("ID", 0) })
	rect := map[int]worldRect{}
	for _, a := range asg {
		u := a.int("UiMapID", 0)
		if r := rectOf(a); r.ok {
			if _, done := rect[u]; !done {
				rect[u] = r
			}
		}
	}
	byID := map[int]Row{}
	for _, m := range uiMaps {
		byID[m.int("ID", 0)] = m
	}
	var out []MapBounds
	for _, m := range uiMaps {
		id := m.int("ID", 0)
		z, ok := rect[id]
		if m.int("Type", 0) != 3 || !ok {
			continue
		}
		b := MapBounds{UIMapID: int32(id), Name: m["Name_lang"], WorldMapID: z.mapID, WorldMinX: z.minX, WorldMinY: z.minY, WorldMaxX: z.maxX, WorldMaxY: z.maxY}
		if c := continentOf(byID, id); c > 0 {
			b.ContinentUIMapID = ptr(c)
			if cr := rect[c]; cr.ok && cr.mapID == z.mapID {
				pct := func(edge, hi, lo, hiEdge float64) *float64 {
					v := (edge - hiEdge) / (hi - lo) * 100
					v = math.Round(v*1000) / 1000
					return &v
				}
				// Left is west (larger y), top is north (larger x).
				b.ContinentLeftPct = pct(cr.maxY, cr.maxY, cr.minY, z.maxY)
				b.ContinentRightPct = pct(cr.maxY, cr.maxY, cr.minY, z.minY)
				b.ContinentTopPct = pct(cr.maxX, cr.maxX, cr.minX, z.maxX)
				b.ContinentBottomPct = pct(cr.maxX, cr.maxX, cr.minX, z.minX)
			}
		}
		out = append(out, b)
	}
	slices.SortFunc(out, func(a, b MapBounds) int { return int(a.UIMapID - b.UIMapID) })
	return out
}

// continentOf returns the id of the nearest Type 2 ancestor of a UiMap, 0 when none.
func continentOf(byID map[int]Row, id int) int {
	for i := 0; i < 16; i++ {
		p := byID[id].int("ParentUiMapID", 0)
		parent, ok := byID[p]
		if p <= 0 || !ok {
			return 0
		}
		if parent.int("Type", 0) == 2 {
			return p
		}
		id = p
	}
	return 0
}

// CheckMapBounds fails when a zone map on Eastern Kingdoms or Kalimdor (a Type 3 ui_maps row
// whose continent ancestor is assigned to Map 0 or 1) has no map_bounds row.
func CheckMapBounds(uiMaps, assignments []Row, bounds []MapBounds) error {
	have := map[int32]bool{}
	for _, b := range bounds {
		have[b.UIMapID] = true
	}
	byID := map[int]Row{}
	for _, m := range uiMaps {
		byID[m.int("ID", 0)] = m
	}
	world := map[int]bool{}
	for _, a := range assignments {
		if mp := a.int("MapID", 0); mp == 0 || mp == 1 {
			world[a.int("UiMapID", 0)] = true
		}
	}
	var bad []string
	for _, m := range uiMaps {
		id := m.int("ID", 0)
		if m.int("Type", 0) != 3 || have[int32(id)] {
			continue
		}
		if c := continentOf(byID, id); c > 0 && world[c] {
			bad = append(bad, fmt.Sprintf("%d (%s)", id, m["Name_lang"]))
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("zone maps on Eastern Kingdoms or Kalimdor without map_bounds: %s", strings.Join(bad, ", "))
	}
	return nil
}
