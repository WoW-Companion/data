package questiedb

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/parquet-go/parquet-go"
)

func TestDecodeCBOR(t *testing.T) {
	for _, c := range []struct {
		name string
		in   any
		want any
	}{
		{"uint", 300, int64(300)},
		{"negative", -5, int64(-5)},
		{"text", "héllo", "héllo"},
		{"null", nil, nil},
		{"float64", 10.5, 10.5},
		{"array", []any{1, "a", nil}, []any{int64(1), "a", nil}},
		{"map", kv{1: "x", "k": 2}, kv{int64(1): "x", "k": int64(2)}},
	} {
		got, err := decodeCBOR(cb(c.in))
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, %v; want %v", c.name, got, err, c.want)
		}
	}
	if v, _ := decodeCBOR([]byte{0xf9, 0x3c, 0x00}); v != 1.0 {
		t.Errorf("half float 1.0: got %v", v)
	}
	if v, _ := decodeCBOR([]byte{0xfa, 0x3f, 0xc0, 0x00, 0x00}); v != 1.5 {
		t.Errorf("float32 1.5: got %v", v)
	}
	for name, b := range map[string][]byte{"truncated": {0x63, 'a'}, "trailing": {0x01, 0x02}, "tag": {0xc1, 0x01}, "indefinite": {0x9f, 0xff}, "empty": {}} {
		if _, err := decodeCBOR(b); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if _, err := decodeCBOR(bytes.Repeat([]byte{0x81}, 40)); err == nil {
		t.Error("deep nesting: want an error")
	}
}

// TestBuildContracts: one synthetic fixture per supported contract (4, 5, 6) decodes as known; an
// unknown newer contract with valid storage decodes too, marked not known.
func TestBuildContracts(t *testing.T) {
	for _, c := range []struct {
		contract int
		known    bool
	}{{4, true}, {5, true}, {6, true}, {7, false}} {
		d, err := Build(fixtureFS(c.contract))
		if err != nil {
			t.Fatalf("contract %d: %v", c.contract, err)
		}
		if d.Contract != c.contract || d.ContractKnown != c.known {
			t.Errorf("contract %d: got %d, known %t", c.contract, d.Contract, d.ContractKnown)
		}
		if got := d.Counts(); got["quests"] != 2 || got["npcs"] != 2 || got["objects"] != 1 || got["items"] != 1 {
			t.Errorf("contract %d counts: %v", c.contract, got)
		}
	}
}

func TestBuildRows(t *testing.T) {
	d, err := Build(fixtureFS(5))
	if err != nil {
		t.Fatal(err)
	}
	q := d.Quests[0]
	if q.ID != 1 || q.Name != "Quest One" || q.RequiredLevel != 5 || q.QuestLevel != 7 || q.RequiredRaces != 77 {
		t.Errorf("quest scalars: %+v", q)
	}
	if q.ZoneOrSort == nil || *q.ZoneOrSort != 12 || q.NextQuestInChain == nil || *q.NextQuestInChain != 3 || q.ParentQuest != nil {
		t.Errorf("quest links: %+v", q)
	}
	if !slices.Equal(q.StarterNPCs, []int32{10}) || !slices.Equal(q.EnderNPCs, []int32{11}) || !slices.Equal(q.EnderObjects, []int32{20}) || !slices.Equal(q.PreQuestSingle, []int32{2}) {
		t.Errorf("quest refs: %+v", q)
	}
	if !slices.Equal(q.ObjectiveNPCs, []int32{10}) || !slices.Equal(q.ObjectiveItems, []int32{5001}) || len(q.KillCredits) != 1 || q.KillCredits[0].Name != "Credit" {
		t.Errorf("objectives: %+v", q)
	}
	// The chunked value arrived in reverse order and joined whole.
	if !strings.HasPrefix(q.ObjectivesText, "Collect the things and bring them back.") || !strings.HasSuffix(q.ObjectivesText, "back.") {
		t.Errorf("chunked objectives text: %q", q.ObjectivesText)
	}
	q2 := d.Quests[1]
	if q2.Name != "Quest Two" || q2.RequiredLevel != 9 || q2.QuestLevel != 10 { // scalars stored as a positional list
		t.Errorf("positional scalars: %+v", q2)
	}
	if len(q2.AreaObjectives) != 1 || q2.AreaObjectives[0].Kind != "extra" || q2.AreaObjectives[0].Text != "Use the thing here" {
		t.Errorf("area objectives: %+v", q2.AreaObjectives)
	}
	n := d.NPCs[0]
	if n.Name != "Giver" || n.SubName != "Sub" || n.NPCFlags != 2 || n.FriendlyToFaction != "A" || n.Rank != 1 || len(n.Spawns) != 3 {
		t.Errorf("npc: %+v", n)
	}
	// Spawns sort by area, then x; area 1 and 2 have a UI map, so does 12's absence leave it null.
	if s := n.Spawns[0]; s.AreaID != 1 || s.UIMapID == nil || *s.UIMapID != 1426 || s.X != 50 {
		t.Errorf("first spawn: %+v", s)
	}
	if s := n.Spawns[2]; s.AreaID != 12 || s.UIMapID != nil || s.X != 10.5 || s.Y != 20.25 {
		t.Errorf("last spawn: %+v", s)
	}
	if d.NPCs[1].Name != "Listed NPC" || d.Objects[0].Spawns[0].UIMapID == nil || *d.Objects[0].Spawns[0].UIMapID != 1436 {
		t.Errorf("positional npc or object spawns: %+v %+v", d.NPCs[1], d.Objects[0])
	}
	it := d.Items[0]
	if it.Name != "Item" || it.RequiredLevel == nil || *it.RequiredLevel != 3 || !slices.Equal(it.NPCDrops, []int32{10}) || !slices.Equal(it.ObjectDrops, []int32{20}) {
		t.Errorf("item: %+v", it)
	}
	if len(d.NPCFlagBits) != 6 || d.NPCFlagBits[3].Name != "VENDOR" && d.NPCFlagBits[3].Bit != 4 {
		t.Errorf("flag bits (the Forever table, not Classic's): %+v", d.NPCFlagBits)
	}
}

func TestAreas(t *testing.T) {
	d, err := Build(fixtureFS(5))
	if err != nil {
		t.Fatal(err)
	}
	by := map[int32]Area{}
	for _, a := range d.Areas {
		by[a.AreaID] = a
	}
	if a := by[1]; a.Zone != "Dun Morogh" || a.SubZone != "" || a.UIMapID == nil || *a.UIMapID != 1426 || a.ParentAreaID != nil {
		t.Errorf("zone: %+v", a)
	}
	if a := by[2]; a.Zone != "Westfall" || a.SubZone != "Longshore" {
		t.Errorf("subzone named by comment: %+v", a)
	}
	if a := by[133]; a.Zone != "Dun Morogh" || a.SubZone != "New Tinkertown" || a.ParentAreaID == nil || *a.ParentAreaID != 1 || a.UIMapID == nil || *a.UIMapID != 1426 {
		t.Errorf("subzone to parent: %+v", a)
	}
	if _, ok := by[0]; ok {
		t.Error("the fail-safe area 0 is published")
	}
	if a := by[900]; a.UIMapID == nil || *a.UIMapID != 1426 || a.Zone != "" {
		t.Errorf("override-only area: %+v", a)
	}
}

func TestContractGate(t *testing.T) {
	// Below MinContract refuses by number; a non-number refuses as a format error.
	for _, contract := range []int{3, 2} {
		_, err := Build(fixtureFS(contract))
		if !errors.Is(err, ErrContract) || !errors.Is(err, ErrFormat) || !strings.Contains(err.Error(), fmt.Sprintf("contract %d", contract)) {
			t.Errorf("contract %d: %v", contract, err)
		}
	}
	// A newer contract is no refusal: a storage change still fails through the decoder's own checks.
	fsys := fixtureFS(7)
	fsys[TOCName].Data = []byte(tocText(7, "Forever", []string{"## X-Quest-1-S: !!!", "## X-Quest-2-S: ???", "## X-Npc-3-S: @@@"}))
	if _, err := Build(fsys); !errors.Is(err, ErrFormat) || errors.Is(err, ErrContract) {
		t.Errorf("corrupted contract 7: want a decode ErrFormat, got %v", err)
	}
	fsys = fixtureFS(5)
	fsys[TOCName].Data = []byte(tocText(5, "Cata", rowLines()))
	if _, err := Build(fsys); !errors.Is(err, ErrFormat) {
		t.Errorf("another flavor: %v", err)
	}
}

func TestFormatChangesFail(t *testing.T) {
	for name, mutate := range map[string]func(m map[string]string){
		"missing meta file": func(m map[string]string) { m["src/meta/npcMeta.lua"] = "" },
		"missing field": func(m map[string]string) {
			m["src/meta/questMeta.lua"] = strings.Replace(metaText(questKeys), "['startedBy'] = 2,", "", 1)
		},
		"no forever flags": func(m map[string]string) {
			m["src/corrections/enum/expansions.lua"] = strings.Replace(expansionsLua, "Forever", "Other", 1)
		},
		"no area table": func(m map[string]string) { m["support/Forever/Zones/areaIdToUiMapId.lua"] = "-- empty" },
		"not the gpl":   func(m map[string]string) { m["gpl-3.0.md"] = "MIT" },
		"mostly bad values": func(m map[string]string) {
			m[TOCName] = tocText(5, "Forever", []string{"## X-Quest-1-S: !!!", "## X-Quest-2-S: ???"})
		},
		"nameless quests": func(m map[string]string) {
			m[TOCName] = tocText(5, "Forever", []string{"## X-Quest-1-S: " + b64(kv{4: 5}), "## X-Quest-2-S: " + b64(kv{4: 6})})
		},
	} {
		fsys := fixtureFS(5)
		files := map[string]string{}
		for k, f := range fsys {
			files[k] = string(f.Data)
		}
		mutate(files)
		for k, v := range files {
			fsys[k].Data = []byte(v)
		}
		_, err := Build(fsys)
		if name == "not the gpl" {
			_, err = Write(t.TempDir(), mustBuild(t), Upstream{}, fsys, "1.2.3", "2026-01-01T00:00:00Z")
		}
		if !errors.Is(err, ErrFormat) {
			t.Errorf("%s: want ErrFormat, got %v", name, err)
		}
	}
}

func mustBuild(t *testing.T) *Dataset {
	t.Helper()
	d, err := Build(fixtureFS(5))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestCheckCounts(t *testing.T) {
	prev := map[string]int{"quests": 100, "npcs": 200, "objects": 50, "items": 1000}
	ok := func(q, n, o, i int) map[string]int {
		return map[string]int{"quests": q, "npcs": n, "objects": o, "items": i}
	}
	for _, c := range []struct {
		name      string
		cur, prev map[string]int
		want      string // "" for pass, else a substring of the error
	}{
		{"first release", ok(5, 5, 5, 5), nil, ""},
		{"same", ok(100, 200, 50, 1000), prev, ""},
		{"exactly 20% down", ok(80, 160, 40, 800), prev, ""},
		{"growth", ok(500, 900, 90, 5000), prev, ""},
		{"over 20% down", ok(79, 200, 50, 1000), prev, "quests dropped from 100 to 79"},
		{"zero", ok(100, 0, 50, 1000), prev, "npcs has 0 rows"},
		{"zero on first release", ok(5, 5, 0, 5), nil, "objects has 0 rows"},
		{"missing table", map[string]int{"quests": 5}, nil, "npcs has 0 rows"},
		{"two failures", ok(1, 1, 50, 1000), prev, "quests dropped"},
	} {
		err := CheckCounts(c.cur, c.prev)
		if (c.want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
	}
}

func TestWriteManifestAndVerify(t *testing.T) {
	d := mustBuild(t)
	up := Upstream{Repository: "https://github.com/Questie/QuestieDB", Tag: "v1.2.3", Commit: strings.Repeat("ab", 20), SourceURL: "https://github.com/Questie/QuestieDB/tree/v1.2.3",
		Asset: "QuestieDB-1.2.3-Forever.zip", AssetURL: "https://github.com/Questie/QuestieDB/releases/download/v1.2.3/QuestieDB-1.2.3-Forever.zip",
		AssetSHA256: strings.Repeat("0", 64), Contract: 5, Authors: "Code: Dev Data: Many", ContractKnown: true}
	planned := 1
	up.ReleaseJSON = &Signals{ReleaseJSONURL: "https://github.com/Questie/QuestieDB/releases/download/v1.2.3/release.json", ProducerCommit: up.Commit,
		ContractVersion: 5, PlannedMinSupportedContract: &planned, ForeverSHA256: strings.Repeat("0", 64), Changelog: []ChangelogEntry{{"quest", "Fix", "abc"}}}
	dir := t.TempDir()
	m, err := Write(dir, d, up, fixtureFS(5), "1.2.3", "2026-12-07T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	if m.License != "GPL-3.0" || m.Name != "questie-forever" {
		t.Errorf("manifest: %+v", m)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if !strings.Contains(string(b), `"license": "GPL-3.0"`) {
		t.Errorf("manifest.json lacks the licence:\n%s", b)
	}
	for _, tb := range m.Tables {
		if len(tb.Sources) == 0 || tb.Sources[0].License != "GPL-3.0" {
			t.Errorf("table %s sources: %+v", tb.Path, tb.Sources)
		}
	}
	notice, _ := os.ReadFile(filepath.Join(dir, "NOTICE"))
	for _, want := range []string{"Code: Dev Data: Many", up.SourceURL, up.Commit, "GPL-3.0", "CC BY-SA 4.0"} {
		if !strings.Contains(string(notice), want) {
			t.Errorf("NOTICE lacks %q", want)
		}
	}
	if err := Verify(dir); err != nil {
		t.Fatalf("verify: %v", err)
	}
	// The nested spawns survive a Parquet round trip.
	pb, _ := os.ReadFile(filepath.Join(dir, "npcs.parquet"))
	rows, err := parquet.Read[NPC](bytes.NewReader(pb), int64(len(pb)))
	if err != nil || len(rows) != 2 || len(rows[0].Spawns) != 3 || rows[0].Spawns[2].X != 10.5 || rows[0].Spawns[0].UIMapID == nil {
		t.Errorf("npcs round trip: %v %+v", err, rows)
	}
	// A changed file, a changed licence field and a missing NOTICE each fail verification.
	os.WriteFile(filepath.Join(dir, "items.parquet"), []byte("x"), 0o644)
	if err := Verify(dir); err == nil || !strings.Contains(err.Error(), "items.parquet") {
		t.Errorf("tampered table: %v", err)
	}
	if !strings.Contains(string(b), `"contract_known": true`) || !strings.Contains(string(b), `"planned_min_supported_contract": 1`) {
		t.Errorf("manifest.json lacks the contract fields:\n%s", b)
	}
	// A manifest from before contract_known and release_json (the published 1.1.11) still validates:
	// it is the diff's previous release.
	var old map[string]any
	json.Unmarshal(b, &old)
	delete(old["upstream"].(map[string]any), "contract_known")
	delete(old["upstream"].(map[string]any), "release_json")
	ob, _ := json.Marshal(old)
	if _, err := DecodeManifest(ob); err != nil {
		t.Errorf("an older manifest no longer validates: %v", err)
	}
	bad := strings.Replace(string(b), `"license": "GPL-3.0"`, `"license": "CC-BY-SA-4.0"`, 1)
	if _, err := DecodeManifest([]byte(bad)); err == nil {
		t.Error("a manifest with another licence validates")
	}
}

func TestPickLatest(t *testing.T) {
	forever := func(v string) []Asset { return []Asset{{Name: ForeverAssetName(v)}} }
	rels := []UpstreamRelease{
		{Tag: "preview", Prerelease: true, Assets: forever("preview")},
		{Tag: "v1.1.9", Assets: forever("1.1.9")},
		{Tag: "v1.1.11", Assets: forever("1.1.11")},
		{Tag: "v1.1.10", Assets: forever("1.1.10")},
		{Tag: "v1.2.0", Draft: true, Assets: forever("1.2.0")},
		{Tag: "v1.1.12", Assets: []Asset{{Name: "QuestieDB-1.1.12-Vanilla.zip"}}},
	}
	got, err := PickLatest(rels)
	if err != nil || got.Tag != "v1.1.11" {
		t.Errorf("got %v, %v; want v1.1.11 (no draft, preview or release without a Forever zip)", got.Tag, err)
	}
	if _, err := PickLatest(rels[:1]); err == nil {
		t.Error("only a preview: want an error")
	}
	if !NewerVersion("1.1.11", "1.1.9") || NewerVersion("1.1.9", "1.1.11") || NewerVersion("1.1.1", "1.1.1") {
		t.Error("NewerVersion compares numbers, not text")
	}
}

func TestOpenZipRefusesNoTOC(t *testing.T) {
	if _, err := OpenZip([]byte("not a zip")); !errors.Is(err, ErrFormat) {
		t.Errorf("garbage: %v", err)
	}
}

func TestChunkPartMissing(t *testing.T) {
	var lines []string
	for _, l := range rowLines() {
		if !strings.HasPrefix(l, "## X-Quest-1-8-1:") && !strings.Contains(l, "not base64") {
			lines = append(lines, l)
		}
	}
	fsys := fixtureFS(5)
	fsys[TOCName].Data = []byte(tocText(5, "Forever", lines))
	d, err := Build(fsys)
	if err != nil {
		t.Fatal(err) // one lost value in many is under the threshold
	}
	if d.Quests[0].ObjectivesText != "" || d.Quests[0].Name != "Quest One" {
		t.Errorf("an incomplete chunked value must not be half-joined: %+v", d.Quests[0])
	}
}
