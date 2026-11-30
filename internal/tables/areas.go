package tables

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Area is one row of areas: a client AreaTable row, a zone (no parent) or one of its
// subzones. It names the places the client addresses by area id (UiMapAssignment.AreaID,
// QuestV2 and Questie's area ids) that have no UiMap of their own.
type Area struct {
	AreaID int32 `parquet:"area_id"`
	// Name is the player-facing AreaName_lang; InternalName is the client's ZoneName key.
	Name         string `parquet:"name"`
	InternalName string `parquet:"internal_name"`
	// ParentAreaID is the zone a subzone belongs to; null for a zone.
	ParentAreaID *int32 `parquet:"parent_area_id,optional"`
	// ContinentMapID is AreaTable.ContinentID, the Map the area is on; null when the client
	// leaves it 0 (it does for every Riverglades row).
	ContinentMapID *int32 `parquet:"continent_map_id,optional"`
	// UIMapID is the UiMap of the lowest-id UiMapAssignment that names exactly this area
	// (a zone's own map); null for a subzone or an area no map is assigned to.
	UIMapID *int32 `parquet:"ui_map_id,optional"`
}

// BuildAreas makes one row per AreaTable row, sorted by id, empty names kept. A zero parent,
// zero continent or an area with no UiMapAssignment is stored as null.
func BuildAreas(areaRows, assignments []Row) []Area {
	asg := slices.Clone(assignments)
	slices.SortStableFunc(asg, func(a, b Row) int { return a.int("ID", 0) - b.int("ID", 0) })
	maps := map[int]int{}
	for _, a := range asg {
		if id := a.int("AreaID", 0); id > 0 && a.int("UiMapID", 0) > 0 {
			if _, done := maps[id]; !done {
				maps[id] = a.int("UiMapID", 0)
			}
		}
	}
	out := make([]Area, 0, len(areaRows))
	for _, r := range areaRows {
		id := r.int("ID", 0)
		a := Area{AreaID: int32(id), Name: r["AreaName_lang"], InternalName: r["ZoneName"]}
		if p := r.int("ParentAreaID", 0); p > 0 {
			a.ParentAreaID = ptr(p)
		}
		if c := r.int("ContinentID", 0); c > 0 {
			a.ContinentMapID = ptr(c)
		}
		if m, ok := maps[id]; ok {
			a.UIMapID = ptr(m)
		}
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b Area) int { return int(a.AreaID - b.AreaID) })
	return out
}

// foreverGuard is one place the WoW Forever client is known to hold, by table and id.
type foreverGuard struct {
	table string // ui_maps, areas or instances
	id    int32
	name  string
}

// foreverPlaces are Forever-only places that must be in every build from foreverGuardFrom
// on: the Riverglades zone (uiMap 2548, area 16591), one of its subzones and the Krol'dok
// Stronghold dungeon (Map 3039). A build that lacks one has dropped client data.
var foreverPlaces = []foreverGuard{
	{"ui_maps", 2548, "Riverglades"},
	{"areas", 16591, "Riverglades"},
	{"areas", 16724, "Farholde Keep"},
	{"areas", 16727, "Powderfuse Port"},
	{"instances", 3039, "Krol'dok Stronghold"},
}

// foreverGuardFrom is the first client build the places above are known to be in.
const foreverGuardFrom = "1.60.1.71037"

// buildAtLeast reports whether the dotted numeric build is at least min; a build that is
// not four dotted numbers (a test fixture) is below every min.
func buildAtLeast(build, min string) bool {
	a, b := strings.Split(build, "."), strings.Split(min, ".")
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, err1 := strconv.Atoi(a[i])
		y, err2 := strconv.Atoi(b[i])
		if err1 != nil || err2 != nil {
			return false
		}
		if x != y {
			return x > y
		}
	}
	return true
}

// CheckForeverPlaces fails when a build from foreverGuardFrom on lacks a known Forever
// zone, subzone or dungeon, or holds it under another name. Builds before it, and
// builds whose id is not a dotted number, are not checked.
func CheckForeverPlaces(build string, uiMaps []UiMap, areas []Area, instances []Instance) error {
	if !buildAtLeast(build, foreverGuardFrom) {
		return nil
	}
	have := map[string]map[int32]string{"ui_maps": {}, "areas": {}, "instances": {}}
	for _, u := range uiMaps {
		have["ui_maps"][u.UIMapID] = u.Name
	}
	for _, a := range areas {
		have["areas"][a.AreaID] = a.Name
	}
	for _, i := range instances {
		have["instances"][i.MapID] = i.Name
	}
	var bad []string
	for _, g := range foreverPlaces {
		if n, ok := have[g.table][g.id]; !ok {
			bad = append(bad, fmt.Sprintf("%s %d (%s) is missing", g.table, g.id, g.name))
		} else if n != g.name {
			bad = append(bad, fmt.Sprintf("%s %d is %q, want %q", g.table, g.id, n, g.name))
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("build %s dropped WoW Forever places the client holds: %s", build, strings.Join(bad, "; "))
	}
	return nil
}
