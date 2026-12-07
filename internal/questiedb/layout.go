package questiedb

import (
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Layout is the field numbering of a release: which numbered field of a quest, NPC, object or item
// row holds which named value. The numbers are read from the release's own src/meta/*Meta.lua files
// (a name-to-number table), never kept here as the truth: a build moves fields around. A meta file
// or a field this decoder needs that the release lacks is a format change, not something to guess.
type Layout map[string]map[string]int

var metaFiles = map[string]string{"quest": "questMeta.lua", "npc": "npcMeta.lua", "object": "objectMeta.lua", "item": "itemMeta.lua"}

// required are the fields each table's rows cannot be read without.
var required = map[string][]string{
	"quest": {"name", "startedBy", "finishedBy", "requiredLevel", "questLevel", "requiredRaces", "requiredClasses",
		"objectivesText", "objectives", "preQuestGroup", "preQuestSingle", "exclusiveTo", "zoneOrSort", "nextQuestInChain", "parentQuest"},
	"npc":    {"name", "spawns", "minLevel", "maxLevel", "rank", "npcFlags"},
	"object": {"name", "spawns"},
	"item":   {"name", "npcDrops", "objectDrops"},
}

var metaKey = regexp.MustCompile(`^\s*\[\s*['"]([A-Za-z_][A-Za-z0-9_]*)['"]\s*\]\s*=\s*(\d+)\s*,?\s*(?:--.*)?$`)

// parseMeta reads the `keys = { ['name'] = N, ... }` table of a meta file as text; the file is never
// run. It stops at the `names = {` table that follows, which only inverts it.
func parseMeta(src string) map[string]int {
	out := map[string]int{}
	inKeys := false
	for _, l := range strings.Split(src, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "keys") && strings.Contains(t, "= {"):
			inKeys = true
		case inKeys && strings.HasPrefix(t, "names") && strings.Contains(t, "= {"):
			return out
		case inKeys:
			if m := metaKey.FindStringSubmatch(l); m != nil {
				if n, _ := strconv.Atoi(m[2]); n > 0 {
					if _, dup := out[m[1]]; !dup {
						out[m[1]] = n
					}
				}
			}
		}
	}
	return out
}

// ReadLayout reads the key maps of the release rooted at fsys.
func ReadLayout(fsys fs.FS) (Layout, error) {
	l := Layout{}
	for tbl, file := range metaFiles {
		b, err := fs.ReadFile(fsys, "src/meta/"+file)
		if err != nil {
			return nil, fmt.Errorf("%w: no src/meta/%s", ErrFormat, file)
		}
		m := parseMeta(string(b))
		var missing []string
		for _, f := range required[tbl] {
			if m[f] == 0 {
				missing = append(missing, f)
			}
		}
		if len(missing) > 0 {
			sort.Strings(missing)
			return nil, fmt.Errorf("%w: src/meta/%s has no field %s", ErrFormat, file, strings.Join(missing, ", "))
		}
		l[tbl] = m
	}
	return l, nil
}

// at is the field number of name in table tbl as the row key, "" when the layout does not have it.
func (l Layout) at(tbl, name string) string {
	if n, ok := l[tbl][name]; ok {
		return strconv.Itoa(n)
	}
	return ""
}

// sc is the scalar-map key of name in table tbl (0 when absent: no scalar has that number).
func (l Layout) sc(tbl, name string) int64 { return int64(l[tbl][name]) }

// wantedFields are the fields decoded, by row type: "S" holds every scalar, the rest are lists.
func (l Layout) wantedFields() map[string]map[string]bool {
	w := map[string]map[string]bool{"Quest": {"S": true}, "Npc": {"S": true}, "Object": {"S": true}, "Item": {"S": true}}
	add := func(typ, tbl string, names ...string) {
		for _, n := range names {
			if f := l.at(tbl, n); f != "" {
				w[typ][f] = true
			}
		}
	}
	add("Quest", "quest", "startedBy", "finishedBy", "objectivesText", "triggerEnd", "objectives", "preQuestGroup",
		"preQuestSingle", "exclusiveTo", "extraObjectives", "requiredSourceItems", "childQuests", "breadcrumbs")
	add("Npc", "npc", "spawns")
	add("Object", "object", "spawns")
	add("Item", "item", "npcDrops", "objectDrops")
	return w
}

// NPCFlagBits reads the Forever npcFlags table (flag name to bit) from src/corrections/enum/expansions.lua.
func NPCFlagBits(fsys fs.FS) (map[string]int, error) {
	b, err := fs.ReadFile(fsys, "src/corrections/enum/expansions.lua")
	if err != nil {
		return nil, fmt.Errorf("%w: no src/corrections/enum/expansions.lua", ErrFormat)
	}
	src := string(b)
	i := forEnum.FindStringIndex(src)
	if i == nil {
		return nil, fmt.Errorf("%w: no Forever table in expansions.lua", ErrFormat)
	}
	j := npcFlagsOpen.FindStringIndex(src[i[1]:])
	if j == nil {
		return nil, fmt.Errorf("%w: no Forever npcFlags table in expansions.lua", ErrFormat)
	}
	body := src[i[1]+j[1]:]
	if end := strings.Index(body, "}"); end >= 0 {
		body = body[:end]
	}
	bits := map[string]int{}
	for _, m := range flagLine.FindAllStringSubmatch(body, -1) {
		n, err := strconv.ParseInt(m[2], 0, 64)
		if err != nil {
			continue
		}
		bits[m[1]] = int(n)
	}
	if bits["GOSSIP"] == 0 || bits["QUEST_GIVER"] == 0 || bits["VENDOR"] == 0 || bits["TRAINER"] == 0 {
		return nil, fmt.Errorf("%w: the Forever npcFlags table lacks GOSSIP, QUEST_GIVER, VENDOR or TRAINER", ErrFormat)
	}
	return bits, nil
}

var (
	forEnum      = regexp.MustCompile(`(?m)^\s*Forever\s*=\s*\{`)
	npcFlagsOpen = regexp.MustCompile(`npcFlags\s*=\s*\{`)
	flagLine     = regexp.MustCompile(`\b([A-Z][A-Z0-9_]*)\s*=\s*(0[xX][0-9a-fA-F]+|\d+)`)
)
