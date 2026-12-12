package questiedb

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

// Spawn is a place on an area's map: x and y are percent of the map (0 to 100). AreaID is the key
// QuestieDB stores it under; UIMapID is that area's UI map from the areas table, null when the
// area has none.
type Spawn struct {
	AreaID  int32   `parquet:"area_id"`
	UIMapID *int32  `parquet:"ui_map_id,optional"`
	X       float32 `parquet:"x"`
	Y       float32 `parquet:"y"`
}

// KillCredit is a kill-credit objective: killing any of NPCIDs counts.
type KillCredit struct {
	Name   string  `parquet:"name"`
	NPCIDs []int32 `parquet:"npc_ids,list"`
}

// AreaObjective is an objective with a place on the map and no NPC, object or item behind it.
// Kind is "trigger_end" (the quest's exploration objective) or "extra" (an extra objective).
type AreaObjective struct {
	Kind   string  `parquet:"kind"`
	Text   string  `parquet:"text"`
	Spawns []Spawn `parquet:"spawns,list"`
}

// Quest is one row of quests.
type Quest struct {
	ID                  int32           `parquet:"id"`
	Name                string          `parquet:"name"`
	QuestLevel          int32           `parquet:"quest_level"`
	RequiredLevel       int32           `parquet:"required_level"`
	RequiredMaxLevel    *int32          `parquet:"required_max_level,optional"`
	RequiredRaces       int64           `parquet:"required_races"`
	RequiredClasses     int64           `parquet:"required_classes"`
	ZoneOrSort          *int32          `parquet:"zone_or_sort,optional"`
	StarterNPCs         []int32         `parquet:"starter_npcs,list"`
	StarterObjects      []int32         `parquet:"starter_objects,list"`
	StarterItems        []int32         `parquet:"starter_items,list"`
	EnderNPCs           []int32         `parquet:"ender_npcs,list"`
	EnderObjects        []int32         `parquet:"ender_objects,list"`
	PreQuestSingle      []int32         `parquet:"pre_quest_single,list"`
	PreQuestGroup       []int32         `parquet:"pre_quest_group,list"`
	ExclusiveTo         []int32         `parquet:"exclusive_to,list"`
	NextQuestInChain    *int32          `parquet:"next_quest_in_chain,optional"`
	ParentQuest         *int32          `parquet:"parent_quest,optional"`
	ChildQuests         []int32         `parquet:"child_quests,list"`
	Breadcrumbs         []int32         `parquet:"breadcrumbs,list"`
	BreadcrumbFor       *int32          `parquet:"breadcrumb_for_quest,optional"`
	SourceItemID        *int32          `parquet:"source_item_id,optional"`
	RequiredSourceItems []int32         `parquet:"required_source_items,list"`
	ObjectivesText      string          `parquet:"objectives_text"`
	ObjectiveNPCs       []int32         `parquet:"objective_npcs,list"`
	ObjectiveObjects    []int32         `parquet:"objective_objects,list"`
	ObjectiveItems      []int32         `parquet:"objective_items,list"`
	KillCredits         []KillCredit    `parquet:"kill_credits,list"`
	AreaObjectives      []AreaObjective `parquet:"area_objectives,list"`
}

// NPC is one row of npcs. NPCFlags is the Forever numbering of QuestieDB's npcFlags (see npc_flag_bits).
type NPC struct {
	ID                int32   `parquet:"id"`
	Name              string  `parquet:"name"`
	SubName           string  `parquet:"sub_name"`
	MinLevel          int32   `parquet:"min_level"`
	MaxLevel          int32   `parquet:"max_level"`
	Rank              int32   `parquet:"rank"`
	FriendlyToFaction string  `parquet:"friendly_to_faction"`
	NPCFlags          int64   `parquet:"npc_flags"`
	Spawns            []Spawn `parquet:"spawns,list"`
}

// Object is one row of objects.
type Object struct {
	ID     int32   `parquet:"id"`
	Name   string  `parquet:"name"`
	Spawns []Spawn `parquet:"spawns,list"`
}

// Item is one row of items: where it comes from.
type Item struct {
	ID            int32   `parquet:"id"`
	Name          string  `parquet:"name"`
	RequiredLevel *int32  `parquet:"required_level,optional"`
	NPCDrops      []int32 `parquet:"npc_drops,list"`
	ObjectDrops   []int32 `parquet:"object_drops,list"`
}

// FlagBit is one row of npc_flag_bits: a name of the npcFlags field and its bit in this release.
type FlagBit struct {
	Name string `parquet:"name"`
	Bit  int64  `parquet:"bit"`
}

// Dataset is everything decoded from one release.
type Dataset struct {
	Quests      []Quest
	NPCs        []NPC
	Objects     []Object
	Items       []Item
	Areas       []Area
	NPCFlagBits []FlagBit

	Header        Header
	Contract      int
	ContractKnown bool // Contract is one this decoder was checked against (ContractKnown)
}

// Counts are the row counts the publish guard compares.
func (d *Dataset) Counts() map[string]int {
	return map[string]int{"quests": len(d.Quests), "npcs": len(d.NPCs), "objects": len(d.Objects), "items": len(d.Items),
		"areas": len(d.Areas), "npc_flag_bits": len(d.NPCFlagBits)}
}

// TOCName is the Forever flavor's TOC, which holds the baked rows and the release's metadata.
const TOCName = "QuestieDB_Forever.toc"

// Build decodes the release rooted at fsys (the folder that holds QuestieDB_Forever.toc). It returns
// an error wrapping ErrFormat when the release is not in a format this decoder reads, and never a
// partial dataset.
func Build(fsys fs.FS) (*Dataset, error) {
	f, err := fsys.Open(TOCName)
	if err != nil {
		return nil, fmt.Errorf("%w: no %s", ErrFormat, TOCName)
	}
	h, err := ReadHeader(f)
	f.Close()
	if err != nil {
		return nil, err
	}
	contract, err := h.Contract()
	if err != nil {
		return nil, err
	}
	lay, err := ReadLayout(fsys)
	if err != nil {
		return nil, err
	}
	bits, err := NPCFlagBits(fsys)
	if err != nil {
		return nil, err
	}
	areas, err := ReadAreas(fsys)
	if err != nil {
		return nil, err
	}
	f, err = fsys.Open(TOCName)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows, good, bad, err := ReadRows(f, lay.wantedFields())
	if err != nil {
		return nil, err
	}
	if good == 0 || bad*10 > good+bad {
		return nil, fmt.Errorf("%w: %d values decoded, %d did not", ErrFormat, good, bad)
	}
	ui := map[int]int32{}
	for _, a := range areas {
		if a.UIMapID != nil {
			ui[int(a.AreaID)] = *a.UIMapID
		}
	}
	d := &Dataset{Areas: areas, Header: h, Contract: contract, ContractKnown: ContractKnown(contract)}
	for name, bit := range bits {
		d.NPCFlagBits = append(d.NPCFlagBits, FlagBit{name, int64(bit)})
	}
	slices.SortFunc(d.NPCFlagBits, func(a, b FlagBit) int {
		if a.Bit != b.Bit {
			return int(a.Bit - b.Bit)
		}
		return strings.Compare(a.Name, b.Name)
	})
	named := 0
	for _, id := range sortedIDs(rows["Quest"]) {
		r := rows["Quest"][id]
		if !r.hasScalars() {
			continue
		}
		q := buildQuest(id, r, lay, ui)
		if q.Name != "" {
			named++
		}
		d.Quests = append(d.Quests, q)
	}
	if named*2 < len(d.Quests) {
		return nil, fmt.Errorf("%w: most quests have no name", ErrFormat)
	}
	for _, id := range sortedIDs(rows["Npc"]) {
		if r := rows["Npc"][id]; r.hasScalars() {
			d.NPCs = append(d.NPCs, buildNPC(id, r, lay, ui))
		}
	}
	for _, id := range sortedIDs(rows["Object"]) {
		if r := rows["Object"][id]; r.hasScalars() {
			d.Objects = append(d.Objects, Object{ID: int32(id), Name: text(r.scalar(lay.sc("object", "name"))), Spawns: spawns(r[lay.at("object", "spawns")], ui)})
		}
	}
	for _, id := range sortedIDs(rows["Item"]) {
		if r := rows["Item"][id]; r.hasScalars() {
			d.Items = append(d.Items, Item{ID: int32(id), Name: text(r.scalar(lay.sc("item", "name"))), RequiredLevel: nz(num(r.scalar(lay.sc("item", "requiredLevel")))),
				NPCDrops: ints(r[lay.at("item", "npcDrops")]), ObjectDrops: ints(r[lay.at("item", "objectDrops")])})
		}
	}
	return d, nil
}

func sortedIDs(m map[int]Row) []int {
	ids := make([]int, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func num(v any) int {
	switch x := v.(type) {
	case int64:
		return int(x)
	case float64:
		return int(x)
	}
	return 0
}

func nz(n int) *int32 {
	if n == 0 {
		return nil
	}
	return ptr(n)
}

// mask reads a race or class bitmask: the high bits mark a faction, not a race.
func mask(v any) int64 {
	n, _ := v.(int64)
	return n & 0xFFFFFFFF
}

// ints reads a list of ids; zeros and non-numbers are skipped. It is never nil.
func ints(v any) []int32 {
	out := []int32{}
	a, _ := v.([]any)
	for _, e := range a {
		if n := num(e); n != 0 {
			out = append(out, int32(n))
		}
	}
	return out
}

// slot returns element i (1-based) of a positional list stored as an array or as a map of the
// filled positions.
func slot(v any, i int) any {
	switch x := v.(type) {
	case []any:
		if i-1 < len(x) {
			return x[i-1]
		}
	case map[any]any:
		return x[int64(i)]
	}
	return nil
}

func text(v any) string { s, _ := v.(string); return s }

func asList(v any) []any { a, _ := v.([]any); return a }

// spawns reads {areaId: {{x, y}, ...}} into a stable order: area, then x, then y.
func spawns(v any, ui map[int]int32) []Spawn {
	out := []Spawn{}
	m, _ := v.(map[any]any)
	for k, pts := range m {
		area, ok := k.(int64)
		if !ok {
			continue
		}
		for _, p := range asList(pts) {
			xy := asList(p)
			if len(xy) < 2 {
				continue
			}
			s := Spawn{AreaID: int32(area), X: float32(fnum(xy[0])), Y: float32(fnum(xy[1]))}
			if u, ok := ui[int(area)]; ok {
				s.UIMapID = &u
			}
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b Spawn) int {
		switch {
		case a.AreaID != b.AreaID:
			return int(a.AreaID - b.AreaID)
		case a.X != b.X:
			if a.X < b.X {
				return -1
			}
			return 1
		case a.Y != b.Y:
			if a.Y < b.Y {
				return -1
			}
			return 1
		}
		return 0
	})
	return out
}

func fnum(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	}
	return 0
}

// objectiveText reads the quest log text: a list of lines (or one string), joined by a space.
func objectiveText(v any) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	var parts []string
	for _, e := range asList(v) {
		if t := strings.TrimSpace(text(e)); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, " ")
}

func buildNPC(id int, r Row, l Layout, ui map[int]int32) NPC {
	sc := func(name string) any { return r.scalar(l.sc("npc", name)) }
	return NPC{ID: int32(id), Name: text(sc("name")), SubName: text(sc("subName")), MinLevel: int32(num(sc("minLevel"))), MaxLevel: int32(num(sc("maxLevel"))),
		Rank: int32(num(sc("rank"))), FriendlyToFaction: text(sc("friendlyToFaction")), NPCFlags: int64(num(sc("npcFlags"))),
		Spawns: spawns(r[l.at("npc", "spawns")], ui)}
}

func buildQuest(id int, r Row, l Layout, ui map[int]int32) Quest {
	sc := func(name string) any { return r.scalar(l.sc("quest", name)) }
	field := func(name string) any {
		if f := l.at("quest", name); f != "" {
			return r[f]
		}
		return nil
	}
	q := Quest{ID: int32(id), Name: text(sc("name")), QuestLevel: int32(num(sc("questLevel"))), RequiredLevel: int32(num(sc("requiredLevel"))),
		RequiredMaxLevel: nz(num(sc("requiredMaxLevel"))), RequiredRaces: mask(sc("requiredRaces")), RequiredClasses: mask(sc("requiredClasses")),
		ZoneOrSort: nz(num(sc("zoneOrSort"))), NextQuestInChain: nz(num(sc("nextQuestInChain"))), ParentQuest: nz(num(sc("parentQuest"))),
		BreadcrumbFor: nz(num(sc("breadcrumbForQuestId"))), SourceItemID: nz(num(sc("sourceItemId")))}
	by, fin := field("startedBy"), field("finishedBy")
	q.StarterNPCs, q.StarterObjects, q.StarterItems = ints(slot(by, 1)), ints(slot(by, 2)), ints(slot(by, 3))
	q.EnderNPCs, q.EnderObjects = ints(slot(fin, 1)), ints(slot(fin, 2))
	q.PreQuestSingle, q.PreQuestGroup, q.ExclusiveTo = ints(field("preQuestSingle")), ints(field("preQuestGroup")), ints(field("exclusiveTo"))
	q.ChildQuests, q.Breadcrumbs, q.RequiredSourceItems = ints(field("childQuests")), ints(field("breadcrumbs")), ints(field("requiredSourceItems"))
	q.ObjectivesText = objectiveText(field("objectivesText"))
	q.ObjectiveNPCs, q.ObjectiveObjects, q.ObjectiveItems = []int32{}, []int32{}, []int32{}
	q.KillCredits, q.AreaObjectives = []KillCredit{}, []AreaObjective{}
	if o := field("objectives"); o != nil {
		for _, row := range asList(slot(o, 1)) {
			if n := num(slot(row, 1)); n != 0 {
				q.ObjectiveNPCs = append(q.ObjectiveNPCs, int32(n))
			}
		}
		for _, row := range asList(slot(o, 2)) {
			if n := num(slot(row, 1)); n != 0 {
				q.ObjectiveObjects = append(q.ObjectiveObjects, int32(n))
			}
		}
		for _, row := range asList(slot(o, 3)) {
			if n := num(slot(row, 1)); n != 0 {
				q.ObjectiveItems = append(q.ObjectiveItems, int32(n))
			}
		}
		for _, row := range asList(slot(o, 5)) {
			c := KillCredit{Name: text(slot(row, 3)), NPCIDs: ints(slot(row, 1))}
			if b := num(slot(row, 2)); b != 0 && len(c.NPCIDs) == 0 {
				c.NPCIDs = []int32{int32(b)}
			}
			if len(c.NPCIDs) > 0 {
				q.KillCredits = append(q.KillCredits, c)
			}
		}
	}
	if t := field("triggerEnd"); t != nil {
		if sp := spawns(slot(t, 2), ui); len(sp) > 0 {
			q.AreaObjectives = append(q.AreaObjectives, AreaObjective{Kind: "trigger_end", Text: strings.TrimSpace(text(slot(t, 1))), Spawns: sp})
		}
	}
	for _, e := range asList(field("extraObjectives")) {
		if sp := spawns(slot(e, 1), ui); len(sp) > 0 {
			q.AreaObjectives = append(q.AreaObjectives, AreaObjective{Kind: "extra", Text: strings.TrimSpace(text(slot(e, 3))), Spawns: sp})
		}
	}
	return q
}
