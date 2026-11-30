package tables

import (
	"strings"
	"testing"
)

func TestBuildAreas(t *testing.T) {
	rows := []Row{
		{"ID": "16724", "ZoneName": "RivergladesKeep", "AreaName_lang": "Farholde Keep", "ContinentID": "0", "ParentAreaID": "16591"},
		{"ID": "16591", "ZoneName": "Riverglades", "AreaName_lang": "Riverglades", "ContinentID": "0", "ParentAreaID": "0"},
		{"ID": "1", "ZoneName": "Dun", "AreaName_lang": "", "ContinentID": "0", "ParentAreaID": "0"},
	}
	asg := []Row{
		{"ID": "9", "UiMapID": "7", "AreaID": "16591"},
		{"ID": "3", "UiMapID": "2548", "AreaID": "16591"},
		{"ID": "4", "UiMapID": "1415", "AreaID": "0"},
	}
	got := BuildAreas(rows, asg)
	if len(got) != 3 || got[0].AreaID != 1 || got[2].AreaID != 16724 {
		t.Fatalf("every row kept, sorted: %+v", got)
	}
	z, sub := got[1], got[2]
	if z.UIMapID == nil || *z.UIMapID != 2548 || z.ParentAreaID != nil || z.ContinentMapID != nil {
		t.Errorf("zone: %+v", z)
	}
	if sub.ParentAreaID == nil || *sub.ParentAreaID != 16591 || sub.UIMapID != nil || sub.Name != "Farholde Keep" {
		t.Errorf("subzone: %+v", sub)
	}
}

func TestCheckForeverPlaces(t *testing.T) {
	maps := []UiMap{{UIMapID: 2548, Name: "Riverglades"}}
	areas := []Area{{AreaID: 16591, Name: "Riverglades"}, {AreaID: 16724, Name: "Farholde Keep"}, {AreaID: 16727, Name: "Powderfuse Port"}}
	inst := []Instance{{MapID: 3039, Name: "Krol'dok Stronghold"}}
	if err := CheckForeverPlaces("1.60.1.71139", maps, areas, inst); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, build, want string
		maps              []UiMap
		areas             []Area
		inst              []Instance
	}{
		{"no zone map", "1.60.1.71139", "ui_maps 2548", nil, areas, inst},
		{"no area", "1.60.1.71037", "areas 16727", maps, areas[:2], inst},
		{"no dungeon", "1.60.1.71139", "instances 3039", maps, areas, nil},
		{"renamed", "1.60.2.1", `"Other"`, maps, []Area{{AreaID: 16591, Name: "Other"}, areas[1], areas[2]}, inst},
	} {
		err := CheckForeverPlaces(c.build, c.maps, c.areas, c.inst)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	for _, b := range []string{"1.60.1.71036", "1.59.9.99999", "b1", ""} {
		if err := CheckForeverPlaces(b, nil, nil, nil); err != nil {
			t.Errorf("%q should not be checked: %v", b, err)
		}
	}
}
