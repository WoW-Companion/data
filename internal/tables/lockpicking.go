package tables

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
)

// LockpickingFile is the curated Lockpicking route file's name, kept beside
// curated/professions.yaml.
const LockpickingFile = "lockpicking_routes.json"

// LockpickingRoute is one row of lockpicking_routes: one step of the Lockpicking leveling
// path, a place and the lockable object to pick there. Lockpicking has no recipes, materials
// or trainer ranks (its cap is 5 x character level), so a step is a skill range, a place and
// an object, per faction.
type LockpickingRoute struct {
	Step      int16 `parquet:"step"`
	SkillFrom int16 `parquet:"skill_from"`
	SkillTo   int16 `parquet:"skill_to"`
	// MinLevel is the character level at which the step's top is reachable: skill_to / 5,
	// rounded up (the skill cap is 5 x level).
	MinLevel int16 `parquet:"min_level"`
	// Faction is horde, alliance or both.
	Faction string `parquet:"faction,dict"`
	// ZoneID is the ui_maps.ui_map_id of the zone and ZoneName its name.
	ZoneID   int32  `parquet:"zone_id"`
	ZoneName string `parquet:"zone_name,dict"`
	// Subzone is the areas.name of the place's subzone and SubzoneAreaID its areas.area_id;
	// null when no subzone of the zone carries the name.
	Subzone       *string `parquet:"subzone,optional,dict"`
	SubzoneAreaID *int32  `parquet:"subzone_area_id,optional"`
	// PlaceName is the place as the guide names it.
	PlaceName  string  `parquet:"place_name"`
	ObjectName string  `parquet:"object_name,dict"`
	ObjectIDs  []int32 `parquet:"object_ids,list"`
	// AlternativeOf is the step this one is an "or" spot for; null on the main route.
	AlternativeOf *int16  `parquet:"alternative_of,optional"`
	Notes         *string `parquet:"notes,optional"`
	SourceURL     string  `parquet:"source_url,dict"`
	FetchedAt     string  `parquet:"fetched_at,dict"`
}

// CuratedLockpicking is the parsed curated/lockpicking_routes.json: the facts read from the
// guide, by name. BuildLockpickingRoutes resolves the names to dataset ids.
type CuratedLockpicking struct {
	Source         string                `json:"source"`
	SourceURL      string                `json:"source_url"`
	FetchedAt      string                `json:"fetched_at"`
	CapCheckpoints []LockpickingCap      `json:"cap_checkpoints"`
	Steps          []CuratedLockpickStep `json:"steps"`
}

// LockpickingCap is one row of the guide's max-skill-by-level table.
type LockpickingCap struct {
	Level int `json:"level"`
	Skill int `json:"skill"`
}

// CuratedLockpickStep is one step of the curated file. PageObjectIDs are the game object ids
// the guide's links give; the build keeps those the dataset knows.
type CuratedLockpickStep struct {
	Step          int     `json:"step"`
	SkillFrom     int     `json:"skill_from"`
	SkillTo       int     `json:"skill_to"`
	Faction       string  `json:"faction"`
	Zone          string  `json:"zone"`
	Subzone       string  `json:"subzone"`
	PlaceName     string  `json:"place_name"`
	ObjectName    string  `json:"object_name"`
	PageObjectIDs []int32 `json:"page_object_ids"`
	AlternativeOf *int    `json:"alternative_of"`
	Notes         string  `json:"notes"`
}

// LockpickingSkillCap is the Lockpicking skill cap of a character level: 5 x level, up to 300.
func LockpickingSkillCap(level int) int { return min(5*level, 300) }

var lockpickFactions = []string{"horde", "alliance", "both"}

// LoadCuratedLockpicking reads and checks the curated Lockpicking file. A missing file is no
// route (the table builds empty); a malformed one is an error.
func LoadCuratedLockpicking(path string) (CuratedLockpicking, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return CuratedLockpicking{}, nil
	}
	if err != nil {
		return CuratedLockpicking{}, err
	}
	return ParseCuratedLockpicking(path, raw)
}

// ParseCuratedLockpicking parses and checks the file: steps numbered 1..n, a known faction,
// skill ranges inside 1-300, alternative_of naming an earlier main-route step, short notes, and
// cap checkpoints that match the cap rule (5 x level).
func ParseCuratedLockpicking(path string, raw []byte) (CuratedLockpicking, error) {
	var c CuratedLockpicking
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	if c.FetchedAt == "" || c.SourceURL == "" || len(c.Steps) == 0 {
		return c, fmt.Errorf("%s: want source_url, fetched_at and at least one step", path)
	}
	for _, k := range c.CapCheckpoints {
		if k.Skill != LockpickingSkillCap(k.Level) {
			return c, fmt.Errorf("%s: cap checkpoint level %d skill %d breaks the 5 x level rule", path, k.Level, k.Skill)
		}
	}
	for i, s := range c.Steps {
		where := fmt.Sprintf("%s: step %d", path, s.Step)
		switch {
		case s.Step != i+1:
			return c, fmt.Errorf("%s: steps must be numbered 1..n in order (got %d at position %d)", where, s.Step, i+1)
		case !slices.Contains(lockpickFactions, s.Faction):
			return c, fmt.Errorf("%s: unknown faction %q", where, s.Faction)
		case s.SkillFrom < 1 || s.SkillTo > 300 || s.SkillFrom >= s.SkillTo:
			return c, fmt.Errorf("%s: bad skill range %d-%d", where, s.SkillFrom, s.SkillTo)
		case s.Zone == "" || s.PlaceName == "" || s.ObjectName == "":
			return c, fmt.Errorf("%s: want zone, place_name and object_name", where)
		case len(s.Notes) > 300:
			return c, fmt.Errorf("%s: notes are %d characters; keep them short", where, len(s.Notes))
		}
		if s.AlternativeOf != nil {
			a := *s.AlternativeOf
			if a < 1 || a >= s.Step || c.Steps[a-1].AlternativeOf != nil {
				return c, fmt.Errorf("%s: alternative_of %d is not an earlier main-route step", where, a)
			}
		}
	}
	return c, nil
}

// LockpickingCoverage lists, for one faction, the skill ranges 1-300 its main route leaves
// uncovered, as "a-b" strings, and the skill the route reaches. A step for both factions counts
// for each; an alternative never counts. A route with no gap reaches 300.
func LockpickingCoverage(steps []CuratedLockpickStep, faction string) (gaps []string, top int) {
	reach := 1
	for _, s := range steps {
		if s.AlternativeOf != nil || (s.Faction != faction && s.Faction != "both") {
			continue
		}
		if s.SkillFrom > reach {
			gaps = append(gaps, fmt.Sprintf("%d-%d", reach, s.SkillFrom))
		}
		reach = max(reach, s.SkillTo)
	}
	return gaps, reach
}

// Object is a game object of the client tables, by id and name.
type Object struct {
	ID   int32
	Name string
}

// LockpickingReport is what resolving the curated route against the dataset left open.
type LockpickingReport struct {
	Rows, UnresolvedSubzones, UnresolvedObjects int
	Messages                                    []string
}

func (r LockpickingReport) String() string {
	return fmt.Sprintf("lockpicking routes: %d steps, %d subzones and %d objects not found in the dataset", r.Rows, r.UnresolvedSubzones, r.UnresolvedObjects)
}

func trimThe(s string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "the ")
}

// BuildLockpickingRoutes resolves the curated route against the dataset. A zone is the ui_maps
// zone of that name (type 3); one that matches no map, or more than one, is an error: every
// place resolves to a zone. A subzone is the areas row of that name (a leading "The" is
// ignored) whose parent is the zone's own area; an object is the chest-type client game
// objects of that exact name, and any object id the guide's link gives must be one of them.
// An unresolved subzone or object stays null or empty and is reported.
func BuildLockpickingRoutes(c CuratedLockpicking, uiMaps []UiMap, areas []Area, objects []Object) ([]LockpickingRoute, LockpickingReport, error) {
	var rep LockpickingReport
	zones := map[string][]UiMap{}
	for _, u := range uiMaps {
		if u.TypeID == 3 {
			k := strings.ToLower(u.Name)
			zones[k] = append(zones[k], u)
		}
	}
	zoneArea := map[int32]int32{} // ui map -> the zone's own area
	for _, a := range areas {
		if a.UIMapID != nil && a.ParentAreaID == nil {
			if _, ok := zoneArea[*a.UIMapID]; !ok {
				zoneArea[*a.UIMapID] = a.AreaID
			}
		}
	}
	byObject := map[string][]int32{}
	known := map[int32]bool{}
	for _, o := range objects {
		k := strings.ToLower(o.Name)
		byObject[k] = append(byObject[k], o.ID)
		known[o.ID] = true
	}
	var out []LockpickingRoute
	for _, s := range c.Steps {
		zs := zones[strings.ToLower(s.Zone)]
		if len(zs) != 1 {
			return nil, rep, fmt.Errorf("lockpicking step %d: zone %q matches %d zone maps; every place must resolve to one", s.Step, s.Zone, len(zs))
		}
		z := zs[0]
		row := LockpickingRoute{
			Step: int16(s.Step), SkillFrom: int16(s.SkillFrom), SkillTo: int16(s.SkillTo), MinLevel: int16((s.SkillTo + 4) / 5),
			Faction: s.Faction, ZoneID: z.UIMapID, ZoneName: z.Name, PlaceName: s.PlaceName, ObjectName: s.ObjectName,
			ObjectIDs: []int32{}, SourceURL: c.SourceURL, FetchedAt: c.FetchedAt,
		}
		if s.Subzone != "" {
			var hit []Area
			for _, a := range areas {
				if a.ParentAreaID != nil && *a.ParentAreaID == zoneArea[z.UIMapID] && trimThe(a.Name) == trimThe(s.Subzone) {
					hit = append(hit, a)
				}
			}
			if len(hit) == 1 {
				n, id := hit[0].Name, hit[0].AreaID
				row.Subzone, row.SubzoneAreaID = &n, &id
			} else {
				rep.UnresolvedSubzones++
				rep.Messages = append(rep.Messages, fmt.Sprintf("step %d: subzone %q of %s matches %d areas", s.Step, s.Subzone, z.Name, len(hit)))
			}
		}
		ids := slices.Clone(byObject[strings.ToLower(s.ObjectName)])
		for _, id := range s.PageObjectIDs {
			if !known[id] {
				rep.Messages = append(rep.Messages, fmt.Sprintf("step %d: the guide's object id %d (%s) is not a client game object", s.Step, id, s.ObjectName))
			}
		}
		if len(ids) == 0 {
			rep.UnresolvedObjects++
			rep.Messages = append(rep.Messages, fmt.Sprintf("step %d: object %q matches no client game object; object_ids left empty", s.Step, s.ObjectName))
		} else {
			slices.Sort(ids)
			row.ObjectIDs = ids
		}
		if s.AlternativeOf != nil {
			a := int16(*s.AlternativeOf)
			row.AlternativeOf = &a
		}
		if s.Notes != "" {
			n := s.Notes
			row.Notes = &n
		}
		out = append(out, row)
		rep.Rows++
	}
	return out, rep, nil
}

// LockRequirement is one row of lock_requirements: the Lockpicking skill the lock of a
// lockable game object or lockbox item needs.
type LockRequirement struct {
	// Kind is object (a game object) or item (a lockbox or locked container item).
	Kind          string `parquet:"kind,dict"`
	ID            int32  `parquet:"id"`
	Name          string `parquet:"name"`
	LockID        int32  `parquet:"lock_id"`
	RequiredSkill int16  `parquet:"required_skill"`
}

// LockInput holds the client tables a lock requirement is read from.
type LockInput struct {
	ItemSparse  []Row
	GameObjects []Row
	Locks       []Row
	LockTypes   []Row
}

// lockPickName is the client's LockType name of the lock-picking slot of a Lock row.
const lockPickName = "Pick Lock"

// pickSkill returns the skill of the lock's Pick Lock slot (a skill slot, Type_n 2 naming the
// Pick Lock LockType); ok is false when the lock has none.
func pickSkill(lock Row, pickType int) (int, bool) {
	for i := 0; i < 8; i++ {
		n := string(rune('0' + i))
		if lock.int("Type_"+n, 0) == lockBySkill && lock.int("_Index_"+n, 0) == pickType {
			return lock.int("Skill_"+n, 0), true
		}
	}
	return 0, false
}

// BuildLockRequirements returns one row per item (named in items) whose ItemSparse.LockID, and
// per chest-type game object whose PropValue_0, is a Lock with a Pick Lock skill slot, with
// that slot's skill, sorted by kind then id. Nothing else (a name, a zone, a guide's band)
// makes a requirement. The objects are named by their GameObjects row.
func BuildLockRequirements(in LockInput, items []Item) ([]LockRequirement, []Object) {
	pickType := -1
	for _, t := range in.LockTypes {
		if t["Name_lang"] == lockPickName {
			pickType = t.int("ID", -1)
		}
	}
	locks := map[int]Row{}
	for _, l := range in.Locks {
		locks[l.int("ID", 0)] = l
	}
	names := map[int32]string{}
	for _, it := range items {
		names[it.ID] = it.Name
	}
	var out []LockRequirement
	var chests []Object
	for _, r := range in.ItemSparse {
		id, lockID := int32(r.int("ID", 0)), r.int("LockID", 0)
		name, ok := names[id]
		lock, hasLock := locks[lockID]
		if !ok || lockID == 0 || !hasLock {
			continue
		}
		if skill, ok := pickSkill(lock, pickType); ok {
			out = append(out, LockRequirement{Kind: "item", ID: id, Name: name, LockID: int32(lockID), RequiredSkill: int16(skill)})
		}
	}
	for _, g := range in.GameObjects {
		if g.int("TypeID", -1) != gameObjectChest {
			continue
		}
		id := int32(g.int("ID", 0))
		chests = append(chests, Object{ID: id, Name: g["Name_lang"]})
		lockID := g.int("PropValue_0", 0)
		if lock, ok := locks[lockID]; ok {
			if skill, ok := pickSkill(lock, pickType); ok {
				out = append(out, LockRequirement{Kind: "object", ID: id, Name: g["Name_lang"], LockID: int32(lockID), RequiredSkill: int16(skill)})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].ID < out[j].ID
	})
	return out, chests
}

// CheckLockpickingConsistency compares each route step with the lock requirements of the same
// object or item name (case-insensitive): a step whose range starts more than 5 below the
// lock's required skill is a finding. Nothing is changed; the findings are for the report.
func CheckLockpickingConsistency(routes []LockpickingRoute, reqs []LockRequirement) []string {
	by := map[string][]LockRequirement{}
	for _, r := range reqs {
		k := strings.ToLower(r.Name)
		by[k] = append(by[k], r)
	}
	var out []string
	for _, s := range routes {
		for _, r := range by[strings.ToLower(s.ObjectName)] {
			if int(s.SkillFrom) < int(r.RequiredSkill)-5 {
				out = append(out, fmt.Sprintf("step %d (%s, skill %d-%d) starts below the %s %d lock's required skill %d", s.Step, s.ObjectName, s.SkillFrom, s.SkillTo, r.Kind, r.ID, r.RequiredSkill))
			}
		}
	}
	return out
}
