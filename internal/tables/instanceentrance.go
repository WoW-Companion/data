package tables

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// ZoneClient and ZoneObservedUnverified are entrance_zone_source values: the client's own
// entrance position placed on a zone map, and an Everloot-observed zone no client or curated
// data confirms.
const (
	ZoneClient             = "client"
	ZoneObservedUnverified = "observed-unverified"
)

// knownDungeons are dungeons whose entrance the build must place from the client or the
// curated file, never from an observation. Names are compared through instanceKey.
var knownDungeons = []string{"The Drowned City", "Shadowfang Keep", "The Deadmines", "Scarlet Monastery"}

func pct(edge, hi, lo float64) float32 {
	return float32(math.Round((hi-edge)/(hi-lo)*100*100) / 100)
}

// ApplyClientEntrances places each instance's client entrance (the Map row's CorpseMapID and
// Corpse position, a world position) on the zone map that holds it: the map_bounds
// rectangle on the entrance map that contains the point. The client's rectangles are bounding
// boxes that overlap across borders, so where several contain the point the zone in hint
// (the curated zone of that instance, by map id) wins when it is one of them, else the one
// that holds the point deepest (see depth). The position is always the client's. It sets the entrance zone, its
// source (client) and the position as percent of the zone map, and returns how many it
// placed. An entrance outside every rectangle (inside a city's own map, or underwater past
// the coast) is left for the other sources.
func ApplyClientEntrances(instances []Instance, bounds []MapBounds, hint map[int32]int32) int {
	n := 0
	for i := range instances {
		in := &instances[i]
		if in.EntranceMapID == nil || in.EntranceX == nil || in.EntranceY == nil {
			continue
		}
		x, y := float64(*in.EntranceX), float64(*in.EntranceY)
		best := -1
		for j, b := range bounds {
			if b.WorldMapID != *in.EntranceMapID || x < b.WorldMinX || x > b.WorldMaxX || y < b.WorldMinY || y > b.WorldMaxY {
				continue
			}
			switch {
			case best < 0:
				best = j
			case hint[in.MapID] == bounds[best].UIMapID:
			case hint[in.MapID] == b.UIMapID || depth(b, x, y) < depth(bounds[best], x, y):
				best = j
			}
		}
		if best < 0 {
			continue
		}
		b := bounds[best]
		in.EntranceZoneID, in.EntranceZoneName, in.EntranceZoneSource = to(b.UIMapID), to(b.Name), to(ZoneClient)
		in.EntranceZoneX, in.EntranceZoneY = to(pct(y, b.WorldMaxY, b.WorldMinY)), to(pct(x, b.WorldMaxX, b.WorldMinX))
		n++
	}
	return n
}

// depth is how far a point sits from the centre of a zone's rectangle, as a fraction of its
// half-size on the farther axis: 0 at the centre, 1 at the edge.
func depth(b MapBounds, x, y float64) float64 {
	cx, cy := (b.WorldMinX+b.WorldMaxX)/2, (b.WorldMinY+b.WorldMaxY)/2
	return math.Max(math.Abs(x-cx)/((b.WorldMaxX-b.WorldMinX)/2), math.Abs(y-cy)/((b.WorldMaxY-b.WorldMinY)/2))
}

// CheckInstanceEntrances fails when a known dungeon has no entrance zone from the client or
// the curated file, or when The Drowned City's is not on Stranglethorn Vale's map. Builds
// before foreverGuardFrom, which do not hold these dungeons, are not checked.
func CheckInstanceEntrances(build string, instances []Instance) error {
	if !buildAtLeast(build, foreverGuardFrom) {
		return nil
	}
	var bad []string
	for _, want := range knownDungeons {
		i := slices.IndexFunc(instances, func(x Instance) bool { return instanceKey(x.Name) == instanceKey(want) })
		switch {
		case i < 0:
			bad = append(bad, want+": no such instance")
		case instances[i].EntranceZoneSource == nil || (*instances[i].EntranceZoneSource != ZoneClient && *instances[i].EntranceZoneSource != ZoneCurated):
			bad = append(bad, want+": no client entrance")
		case instanceKey(want) == "drowned city" && (instances[i].EntranceZoneName == nil || *instances[i].EntranceZoneName != "Stranglethorn Vale"):
			bad = append(bad, want+": entrance is not on Stranglethorn Vale's map")
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("instance entrances: %s", strings.Join(bad, "; "))
	}
	return nil
}

// UnverifiedEntrances lists, sorted by map id, the instances whose entrance zone is only an
// Everloot observation.
func UnverifiedEntrances(instances []Instance) []string {
	var out []string
	for _, i := range instances {
		if i.EntranceZoneSource != nil && *i.EntranceZoneSource == ZoneObservedUnverified {
			out = append(out, fmt.Sprintf("%s (map %d, %s)", i.Name, i.MapID, *i.EntranceZoneName))
		}
	}
	return out
}
