package questiedb

import (
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// The zone tables beside the data: area id to UI map (with the display names in its comments), the
// zone enum (NAME = areaId) and the subzone-to-parent table. They are Lua source read as text, never
// run, and the names in comments and the enum only fill what the tables leave unnamed.

var areaLine = regexp.MustCompile(`^\s*\[(\d+)\]\s*=\s*(\d+),?\s*(?:--\s*(.*?))?\s*$`)

var enumLine = regexp.MustCompile(`^\s*\[?"?([A-Z][A-Z0-9_]*)"?\]?\s*=\s*(\d+)\s*,?`)

var smallWords = map[string]bool{"of": true, "the": true, "and": true, "in": true, "on": true, "to": true, "a": true}

// enumName turns an enum key such as RIVERGLADES_THE_FORBIDDING_SEA into capitalised words with the
// small connectors left lower-case inside.
func enumName(key string) string {
	ws := strings.Split(strings.ToLower(key), "_")
	for i, w := range ws {
		if w == "" || (i > 0 && smallWords[w]) {
			continue
		}
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		ws[i] = string(r)
	}
	return strings.Join(ws, " ")
}

// areaEntry is one "[area] = value, -- comment" line.
type areaEntry struct {
	Value   int
	Comment string
}

// parseAreaTables reads every `= [[return {` section of a zone file: the main table (the section whose
// name has no "Override") and the override table, by area id.
func parseAreaTables(src string) (main, override map[int]areaEntry) {
	main, override = map[int]areaEntry{}, map[int]areaEntry{}
	var cur map[int]areaEntry
	for _, l := range strings.Split(src, "\n") {
		if strings.Contains(l, "= [[") {
			cur = main
			if strings.Contains(l, "Override") {
				cur = override
			}
			continue
		}
		if cur == nil {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(l), "}]]") {
			cur = nil
			continue
		}
		if m := areaLine.FindStringSubmatch(l); m != nil {
			id, _ := strconv.Atoi(m[1])
			v, _ := strconv.Atoi(m[2])
			cur[id] = areaEntry{v, m[3]}
		}
	}
	return main, override
}

// Area is one row of areas.
type Area struct {
	AreaID       int32  `parquet:"area_id"`
	UIMapID      *int32 `parquet:"ui_map_id,optional"`
	Zone         string `parquet:"zone"`
	SubZone      string `parquet:"sub_zone"`
	ParentAreaID *int32 `parquet:"parent_area_id,optional"`
}

// ReadAreas builds the areas table from the release's zone files. It fails with ErrFormat when the
// area table is absent or empty.
func ReadAreas(fsys fs.FS) ([]Area, error) {
	const dir = "support/Forever/Zones/"
	ab, err := fs.ReadFile(fsys, dir+"areaIdToUiMapId.lua")
	if err != nil {
		return nil, formatErr("no " + dir + "areaIdToUiMapId.lua")
	}
	main, override := parseAreaTables(string(ab))
	if len(main) == 0 {
		return nil, formatErr("no areaIdToUiMapId table in the area file")
	}
	parents := map[int]int{}
	if pb, err := fs.ReadFile(fsys, dir+"subZoneToParentZone.lua"); err == nil {
		m, o := parseAreaTables(string(pb))
		for _, t := range []map[int]areaEntry{m, o} {
			for sub, e := range t {
				if sub != e.Value {
					parents[sub] = e.Value
				}
			}
		}
	}
	names := map[int]string{}
	if eb, err := fs.ReadFile(fsys, "src/corrections/enum/zones.lua"); err == nil {
		for _, l := range strings.Split(string(eb), "\n") {
			if m := enumLine.FindStringSubmatch(l); m != nil {
				id, _ := strconv.Atoi(m[2])
				if _, dup := names[id]; !dup {
					names[id] = enumName(m[1])
				}
			}
		}
	}
	return buildAreas(main, override, parents, names), nil
}

// buildAreas joins the tables. A zone is named by its comment, else the enum; a subzone takes its
// parent chain's zone name and UI map when its own are missing.
func buildAreas(main, override map[int]areaEntry, parents map[int]int, names map[int]string) []Area {
	ui := map[int]int{}
	comment := map[int]string{} // display names come from the main table's comments only
	for id, e := range main {
		if e.Comment != "" {
			comment[id] = e.Comment
		}
	}
	for _, t := range []map[int]areaEntry{main, override} {
		for id, e := range t {
			if e.Value > 0 {
				ui[id] = e.Value
			}
		}
	}
	ids := map[int]bool{}
	for _, m := range []map[int]areaEntry{main, override} {
		for id := range m {
			ids[id] = true
		}
	}
	for id := range names {
		ids[id] = true
	}
	for id := range parents {
		ids[id] = true
	}
	root := func(id int) int {
		seen := map[int]bool{}
		for !seen[id] {
			seen[id] = true
			p, ok := parents[id]
			if !ok {
				break
			}
			id = p
		}
		return id
	}
	zoneName := func(id int) string {
		if c, ok := comment[id]; ok {
			if _, z, ok := strings.Cut(c, " -> "); ok {
				return z
			}
			return c
		}
		return names[id]
	}
	list := make([]int, 0, len(ids))
	for id := range ids {
		list = append(list, id)
	}
	sort.Ints(list)
	out := make([]Area, 0, len(list))
	for _, id := range list {
		if id <= 0 {
			continue // the table's fail-safe row
		}
		a := Area{AreaID: int32(id)}
		r := root(id)
		if u := ui[id]; u > 0 {
			a.UIMapID = ptr(u)
		} else if u := ui[r]; u > 0 {
			a.UIMapID = ptr(u)
		}
		if p, ok := parents[id]; ok {
			a.ParentAreaID = ptr(p)
		}
		switch c := comment[id]; {
		case c != "":
			if sub, zone, ok := strings.Cut(c, " -> "); ok {
				a.SubZone, a.Zone = sub, zone
			} else {
				a.Zone = c
			}
		case a.ParentAreaID != nil:
			a.Zone = zoneName(r)
			a.SubZone = strings.TrimSpace(strings.TrimPrefix(names[id], a.Zone))
			if a.SubZone == a.Zone {
				a.SubZone = ""
			}
		default:
			a.Zone = names[id]
		}
		out = append(out, a)
	}
	return out
}

func formatErr(why string) error { return fmt.Errorf("%w: %s", ErrFormat, why) }

func ptr(n int) *int32 { v := int32(n); return &v }
