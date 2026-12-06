package tables

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadRealLockpicking(t *testing.T) CuratedLockpicking {
	t.Helper()
	c, err := LoadCuratedLockpicking(filepath.Join("..", "..", "curated", LockpickingFile))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// stepFor returns the main step a faction picks at skill (from <= skill < to).
func stepFor(c CuratedLockpicking, faction string, skill int) (CuratedLockpickStep, bool) {
	for _, s := range c.Steps {
		if s.AlternativeOf == nil && (s.Faction == faction || s.Faction == "both") && s.SkillFrom <= skill && skill < s.SkillTo {
			return s, true
		}
	}
	return CuratedLockpickStep{}, false
}

func TestLockpickingHordeAt91(t *testing.T) {
	c := loadRealLockpicking(t)
	s, ok := stepFor(c, "horde", 91)
	if !ok || s.Zone != "The Barrens" || s.Subzone != "Ratchet" || s.ObjectName != "Buccaneer's Strongbox" {
		t.Fatalf("horde at 91: %+v", s)
	}
	a, ok := stepFor(c, "alliance", 91)
	if !ok || a.Zone != "Redridge Mountains" {
		t.Errorf("alliance at 91: %+v", a)
	}
}

func TestLockpickingBand100To150(t *testing.T) {
	c := loadRealLockpicking(t)
	for _, f := range []string{"horde", "alliance"} {
		s, ok := stepFor(c, f, 100)
		if !ok || s.SkillFrom != 100 || s.SkillTo != 150 || s.Zone != "Ashenvale" || s.Faction != "both" {
			t.Errorf("%s at 100: %+v", f, s)
		}
	}
}

func TestLockpickingCoverage(t *testing.T) {
	c := loadRealLockpicking(t)
	for _, f := range []string{"horde", "alliance"} {
		if gaps, top := LockpickingCoverage(c.Steps, f); len(gaps) > 0 || top != 300 {
			t.Errorf("%s route: gaps %v, reaches %d", f, gaps, top)
		}
	}
	gappy := []CuratedLockpickStep{{Faction: "both", SkillFrom: 1, SkillTo: 100}, {Faction: "horde", SkillFrom: 120, SkillTo: 300}}
	if gaps, top := LockpickingCoverage(gappy, "horde"); len(gaps) != 1 || gaps[0] != "100-120" || top != 300 {
		t.Errorf("gap not reported: %v %d", gaps, top)
	}
}

func TestNoLockpickingProfessionTiers(t *testing.T) {
	c := loadRealRoutes(t)
	for name, p := range c.Professions {
		if strings.EqualFold(name, "Lockpicking") {
			t.Errorf("profession_routes carries %s", name)
		}
		for _, tier := range p.Tiers {
			if strings.Contains(strings.ToLower(tier.Trainer+tier.Note), "lockpicking") {
				t.Errorf("%s tier %s names Lockpicking", name, tier.Tier)
			}
		}
	}
}

func TestLockpickingCapRule(t *testing.T) {
	for level, want := range map[int]int{1: 5, 20: 100, 40: 200, 60: 300, 70: 300} {
		if got := LockpickingSkillCap(level); got != want {
			t.Errorf("cap at level %d = %d, want %d", level, got, want)
		}
	}
	c := loadRealLockpicking(t)
	if len(c.CapCheckpoints) != 4 {
		t.Errorf("cap checkpoints: %+v", c.CapCheckpoints)
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "curated", "professions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	notes, err := ParseCuratedProfessions("professions.yaml", string(raw))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, n := range notes.Rows {
		if n.Section == "rules" && n.Subject == "lockpicking" && strings.Contains(n.Text, "five times the character level") && strings.Contains(n.Text, "300") {
			found = true
		}
	}
	if !found {
		t.Error("no lockpicking cap rule in profession_notes")
	}
	bad := `{"source_url":"u","fetched_at":"t","cap_checkpoints":[{"level":20,"skill":90}],"steps":[{"step":1,"skill_from":1,"skill_to":10,"faction":"both","zone":"z","place_name":"p","object_name":"o"}]}`
	if _, err := ParseCuratedLockpicking("x", []byte(bad)); err == nil || !strings.Contains(err.Error(), "5 x level") {
		t.Errorf("a wrong cap checkpoint was accepted: %v", err)
	}
}

func TestParseCuratedLockpickingRejects(t *testing.T) {
	step := func(extra string) string {
		return `{"source_url":"u","fetched_at":"t","steps":[{"step":1,"skill_from":1,"skill_to":10,"faction":"both","zone":"z","place_name":"p","object_name":"o"` + extra + `}]}`
	}
	for name, raw := range map[string]string{
		"faction":     strings.Replace(step(""), `"both"`, `"neutral"`, 1),
		"range":       strings.Replace(step(""), `"skill_to":10`, `"skill_to":400`, 1),
		"alternative": step(`,"alternative_of":1`),
		"numbering":   strings.Replace(step(""), `"step":1`, `"step":2`, 1),
	} {
		if _, err := ParseCuratedLockpicking("x", []byte(raw)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := ParseCuratedLockpicking("x", []byte(step(""))); err != nil {
		t.Errorf("valid file refused: %v", err)
	}
}

func lockFixture() LockInput {
	return LockInput{
		LockTypes: []Row{{"ID": "1", "Name_lang": "Pick Lock"}, {"ID": "5", "Name_lang": "Open"}},
		Locks: []Row{
			{"ID": "5", "_Index_0": "1", "Skill_0": "1", "Type_0": "2", "_Index_1": "5", "Skill_1": "0", "Type_1": "2"},
			{"ID": "24", "_Index_0": "1", "Skill_0": "70", "Type_0": "2"},
			{"ID": "57", "_Index_0": "5", "Skill_0": "0", "Type_0": "2"},
			{"ID": "319", "_Index_0": "7208", "Skill_0": "0", "Type_0": "1", "_Index_1": "1", "Skill_1": "1", "Type_1": "2"},
			{"ID": "90", "_Index_0": "1", "Skill_0": "225", "Type_0": "2"},
		},
		ItemSparse: []Row{
			{"ID": "16882", "LockID": "5"}, {"ID": "16883", "LockID": "24"},
			{"ID": "7868", "LockID": "57"},                           // opens, not picked: no Pick Lock slot
			{"ID": "7209", "LockID": "319"},                          // a key slot first, a Pick Lock slot second
			{"ID": "1", "LockID": "0"}, {"ID": "9", "LockID": "404"}, // no lock, an unknown lock
			{"ID": "55", "LockID": "5"}, // not in items
		},
		GameObjects: []Row{
			{"ID": "700", "Name_lang": "Dented Footlocker", "TypeID": "3", "PropValue_0": "90"},
			{"ID": "701", "Name_lang": "Wall Sconce", "TypeID": "5", "PropValue_0": "90"},
		},
	}
}

func TestBuildLockRequirements(t *testing.T) {
	items := []Item{{ID: 16882, Name: "Battered Junkbox"}, {ID: 16883, Name: "Worn Junkbox"}, {ID: 7868, Name: "Thieven' Kit"}, {ID: 7209, Name: "Tazan's Satchel"}, {ID: 1, Name: "Rock"}, {ID: 9, Name: "Odd"}}
	got, chests := BuildLockRequirements(lockFixture(), items)
	want := []LockRequirement{
		{"item", 7209, "Tazan's Satchel", 319, 1},
		{"item", 16882, "Battered Junkbox", 5, 1},
		{"item", 16883, "Worn Junkbox", 24, 70},
		{"object", 700, "Dented Footlocker", 90, 225},
	}
	if len(got) != len(want) {
		t.Fatalf("rows: %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if len(chests) != 1 || chests[0].ID != 700 {
		t.Errorf("chests: %+v", chests)
	}
}

func lockpickDataset() ([]UiMap, []Area) {
	i := func(n int32) *int32 { return &n }
	return []UiMap{{UIMapID: 1440, Name: "Ashenvale", Type: "zone", TypeID: 3}, {UIMapID: 1413, Name: "The Barrens", Type: "zone", TypeID: 3}},
		[]Area{
			{AreaID: 331, Name: "Ashenvale", UIMapID: i(1440)},
			{AreaID: 414, Name: "The Zoram Strand", ParentAreaID: i(331)},
			{AreaID: 17, Name: "The Barrens", UIMapID: i(1413)},
			{AreaID: 392, Name: "Ratchet", ParentAreaID: i(17)},
			{AreaID: 900, Name: "Ratchet", ParentAreaID: i(331)}, // same name under another zone
		}
}

func TestBuildLockpickingRoutes(t *testing.T) {
	uiMaps, areas := lockpickDataset()
	alt := 1
	cur := CuratedLockpicking{SourceURL: "u", FetchedAt: "t", Steps: []CuratedLockpickStep{
		{Step: 1, SkillFrom: 1, SkillTo: 100, Faction: "horde", Zone: "The Barrens", Subzone: "Ratchet", PlaceName: "the ship", ObjectName: "Strongbox"},
		{Step: 2, SkillFrom: 100, SkillTo: 150, Faction: "both", Zone: "Ashenvale", Subzone: "Zoram Strand", PlaceName: "Zoram Strand", ObjectName: "Footlocker", PageObjectIDs: []int32{7, 8}, AlternativeOf: &alt, Notes: "n"},
		{Step: 3, SkillFrom: 100, SkillTo: 150, Faction: "both", Zone: "Ashenvale", Subzone: "Nowhere", PlaceName: "x", ObjectName: "Footlocker"},
	}}
	objects := []Object{{ID: 9, Name: "Footlocker"}, {ID: 7, Name: "footlocker"}}
	got, rep, err := BuildLockpickingRoutes(cur, uiMaps, areas, objects)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].ZoneID != 1413 || got[0].SubzoneAreaID == nil || *got[0].SubzoneAreaID != 392 {
		t.Fatalf("step 1: %+v", got[0])
	}
	if got[0].MinLevel != 20 || len(got[0].ObjectIDs) != 0 || got[0].ObjectIDs == nil {
		t.Errorf("step 1 level or ids: %+v", got[0])
	}
	if got[1].SubzoneAreaID == nil || *got[1].SubzoneAreaID != 414 || *got[1].Subzone != "The Zoram Strand" {
		t.Errorf("a leading The was not ignored: %+v", got[1])
	}
	if len(got[1].ObjectIDs) != 2 || got[1].ObjectIDs[0] != 7 || got[1].AlternativeOf == nil || *got[1].AlternativeOf != 1 || got[1].MinLevel != 30 {
		t.Errorf("step 2: %+v", got[1])
	}
	if got[2].Subzone != nil || rep.UnresolvedSubzones != 1 || rep.UnresolvedObjects != 1 || rep.Rows != 3 {
		t.Errorf("report: %+v, step 3 %+v", rep, got[2])
	}
	var guideID bool
	for _, m := range rep.Messages {
		guideID = guideID || strings.Contains(m, "guide's object id 8")
	}
	if !guideID {
		t.Errorf("an object id the dataset lacks was not reported: %v", rep.Messages)
	}
	cur.Steps[0].Zone = "Nowhere Land"
	if _, _, err := BuildLockpickingRoutes(cur, uiMaps, areas, objects); err == nil || !strings.Contains(err.Error(), "Nowhere Land") {
		t.Errorf("an unresolved zone was accepted: %v", err)
	}
}

func TestCheckLockpickingConsistency(t *testing.T) {
	routes := []LockpickingRoute{
		{Step: 1, SkillFrom: 1, SkillTo: 100, ObjectName: "Worn Junkbox"},       // lock needs 70
		{Step: 2, SkillFrom: 65, SkillTo: 100, ObjectName: "Worn Junkbox"},      // within 5
		{Step: 3, SkillFrom: 100, SkillTo: 150, ObjectName: "Other Footlocker"}, // no lock row
	}
	got := CheckLockpickingConsistency(routes, []LockRequirement{{Kind: "item", ID: 16883, Name: "worn junkbox", RequiredSkill: 70}})
	if len(got) != 1 || !strings.Contains(got[0], "step 1") {
		t.Errorf("findings: %v", got)
	}
}
