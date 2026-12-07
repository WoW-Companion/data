package questiedb

import (
	"encoding/base64"
	"fmt"
	"math"
	"sort"
	"strings"
	"testing/fstest"
)

// cb encodes v as CBOR: ints, strings, floats, nil, []any and map[any]any (keys sorted).
func cb(v any) []byte {
	head := func(major byte, n uint64) []byte {
		switch {
		case n < 24:
			return []byte{major<<5 | byte(n)}
		case n < 256:
			return []byte{major<<5 | 24, byte(n)}
		case n < 65536:
			return []byte{major<<5 | 25, byte(n >> 8), byte(n)}
		}
		return []byte{major<<5 | 26, byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)}
	}
	switch x := v.(type) {
	case nil:
		return []byte{0xf6}
	case int:
		if x < 0 {
			return head(1, uint64(-1-x))
		}
		return head(0, uint64(x))
	case string:
		return append(head(3, uint64(len(x))), x...)
	case float64:
		b := math.Float64bits(x)
		return []byte{0xfb, byte(b >> 56), byte(b >> 48), byte(b >> 40), byte(b >> 32), byte(b >> 24), byte(b >> 16), byte(b >> 8), byte(b)}
	case []any:
		out := head(4, uint64(len(x)))
		for _, e := range x {
			out = append(out, cb(e)...)
		}
		return out
	case map[any]any:
		keys := make([]any, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return fmt.Sprint(keys[i]) < fmt.Sprint(keys[j]) })
		out := head(5, uint64(len(x)))
		for _, k := range keys {
			out = append(out, cb(k)...)
			out = append(out, cb(x[k])...)
		}
		return out
	}
	panic(fmt.Sprintf("cb: %T", v))
}

func b64(v any) string { return base64.StdEncoding.EncodeToString(cb(v)) }

type kv = map[any]any

// metaText is a meta file: a keys table, then the inverse names table the parser must stop at.
func metaText(keys map[string]int) string {
	var b strings.Builder
	b.WriteString("local meta = {\n  fieldCount = 99,\n  keys = {\n")
	names := make([]string, 0, len(keys))
	for k := range keys {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		fmt.Fprintf(&b, "    -- doc\n    ['%s'] = %d,\n", k, keys[k])
	}
	b.WriteString("  },\n  names = {\n[1]='name', ['decoy'] = 77,\n  },\n}\n")
	return b.String()
}

var (
	questKeys = map[string]int{"name": 1, "startedBy": 2, "finishedBy": 3, "requiredLevel": 4, "questLevel": 5, "requiredRaces": 6,
		"requiredClasses": 7, "objectivesText": 8, "triggerEnd": 9, "objectives": 10, "sourceItemId": 11, "preQuestGroup": 12,
		"preQuestSingle": 13, "childQuests": 14, "exclusiveTo": 16, "zoneOrSort": 17, "requiredSourceItems": 21, "nextQuestInChain": 22,
		"parentQuest": 25, "extraObjectives": 29, "requiredMaxLevel": 32}
	npcKeys    = map[string]int{"name": 1, "minLevel": 4, "maxLevel": 5, "rank": 6, "spawns": 7, "friendlyToFaction": 13, "subName": 14, "npcFlags": 15}
	objectKeys = map[string]int{"name": 1, "spawns": 4}
	itemKeys   = map[string]int{"name": 1, "npcDrops": 2, "objectDrops": 3, "requiredLevel": 10}
)

const expansionsLua = `constants.byExpansion = {
  Classic = {
    npcFlags = { NONE = 0, GOSSIP = 1, QUEST_GIVER = 2, VENDOR = 128, TRAINER = 16 },
  },
  Forever = {
    npcFlags = {
      NONE = 0,
      GOSSIP = 1,
      QUEST_GIVER = 2,
      VENDOR = 4,
      FLIGHT_MASTER = 8,
      TRAINER = 16,
    },
  },
}`

const areaLua = `ZoneDB.private.areaIdToUiMapIdOverride = [[return {
    [0] = 0, -- Existing fail-safe
    [900] = 1426, -- Referenced dungeon area
}]]
ZoneDB.private.areaIdToUiMapId = [[return {
    [1] = 1426, -- Dun Morogh
    [2] = 1436, -- Longshore -> Westfall
}]]
`

const subZoneLua = `ZoneDB.private.subZoneToParentZone = [[return {
    [133] = 1, -- New Tinkertown -> Dun Morogh
}]]
`

const zonesEnumLua = `constants.zoneIDs = {
  DUN_MOROGH = 1,
  NEW_TINKERTOWN = 133,
}`

// gplText is long enough and carries the lines the licence check looks for.
func gplText() string {
	return "# GNU GENERAL PUBLIC LICENSE\n\nVersion 3, 29 June 2007\n\n" + strings.Repeat("The licenses for most software are designed to take away your freedom.\n", 500)
}

// rowLines are the entity lines of the fixture release.
func rowLines() []string {
	spawnMap := kv{12: []any{[]any{10.5, 20.25}, []any{3, 4}}, 1: []any{[]any{50.0, 60.0}}}
	longText := []any{"Collect the things", strings.Repeat("and bring them back. ", 30)}
	longB64 := b64(longText)
	h := len(longB64) / 2
	return []string{
		"## X-Quest-1-S: " + b64(kv{1: "Quest One", 4: 5, 5: 7, 6: 77, 7: 0, 17: 12, 22: 3}),
		"## X-Quest-1-2: " + b64(kv{1: []any{10}}),
		"## X-Quest-1-3: " + b64([]any{[]any{11}, []any{20}}),
		"## X-Quest-1-10: " + b64([]any{[]any{[]any{10, "x"}}, nil, []any{[]any{5001, "item"}}, nil, []any{[]any{[]any{10, 11}, 0, "Credit"}}}),
		"## X-Quest-1-13: " + b64([]any{2}),
		"## X-Quest-1-8: ~2~",
		"## X-Quest-1-8-2: " + longB64[h:],
		"## X-Quest-1-8-1: " + longB64[:h],
		"## X-Quest-2-S: " + b64([]any{"Quest Two", nil, nil, 9, 10}),
		"## X-Quest-2-29: " + b64([]any{[]any{kv{12: []any{[]any{1.5, 2.5}}}, 0, "Use the thing here", 1}}),
		"## X-Npc-10-S: " + b64(kv{1: "Giver", 4: 5, 5: 7, 6: 1, 13: "A", 14: "Sub", 15: 2}),
		"## X-Npc-10-7: " + b64(spawnMap),
		"## X-Npc-11-S: " + b64([]any{"Listed NPC"}),
		"## X-Object-20-S: " + b64(kv{1: "Chest"}),
		"## X-Object-20-4: " + b64(kv{2: []any{[]any{7.0, 8.0}}}),
		"## X-Item-5001-S: " + b64(kv{1: "Item", 10: 3}),
		"## X-Item-5001-2: " + b64([]any{10}),
		"## X-Item-5001-3: " + b64([]any{20}),
		"## X-Quest-99-12: not base64 !",
	}
}

func tocText(contract int, flavor string, lines []string) string {
	hdr := []string{"## Interface: 16001", "# GENERATED", "## Title: QuestieDB", "## Author: Code: Dev Data: Many", "## Version: 1.2.3",
		fmt.Sprintf("## X-Contract-Version: %d", contract), "## X-Flavor: " + flavor, "## X-Mode: baked", "## X-BUILD-COMMIT: " + strings.Repeat("ab", 20), ""}
	return strings.Join(append(hdr, lines...), "\n") + "\n"
}

// fixtureFS is a synthetic Forever release folder.
func fixtureFS(contract int) fstest.MapFS {
	return fstest.MapFS{
		TOCName:                                         {Data: []byte(tocText(contract, "Forever", rowLines()))},
		"src/meta/questMeta.lua":                        {Data: []byte(metaText(questKeys))},
		"src/meta/npcMeta.lua":                          {Data: []byte(metaText(npcKeys))},
		"src/meta/objectMeta.lua":                       {Data: []byte(metaText(objectKeys))},
		"src/meta/itemMeta.lua":                         {Data: []byte(metaText(itemKeys))},
		"src/corrections/enum/expansions.lua":           {Data: []byte(expansionsLua)},
		"src/corrections/enum/zones.lua":                {Data: []byte(zonesEnumLua)},
		"support/Forever/Zones/areaIdToUiMapId.lua":     {Data: []byte(areaLua)},
		"support/Forever/Zones/subZoneToParentZone.lua": {Data: []byte(subZoneLua)},
		"gpl-3.0.md":                                    {Data: []byte(gplText())},
		"LICENSE.md":                                    {Data: []byte("# Licensing\n")},
	}
}
