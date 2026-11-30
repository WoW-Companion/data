package tables

import (
	"strings"
	"testing"
)

var (
	testMaps = []Row{
		{"ID": "1415", "Name_lang": "Eastern Kingdoms", "ParentUiMapID": "947", "Type": "2"},
		{"ID": "1431", "Name_lang": "Duskwood", "ParentUiMapID": "1415", "Type": "3"},
		{"ID": "1433", "Name_lang": "Redridge Mountains", "ParentUiMapID": "1415", "Type": "3"},
		{"ID": "310", "Name_lang": "Shadowfang Keep", "ParentUiMapID": "1415", "Type": "4"},
	}
	testAsg = []Row{
		{"ID": "1", "UiMapID": "1415", "MapID": "0", "Region_0": "-16000", "Region_1": "-19200", "Region_3": "7466", "Region_4": "16000"},
		{"ID": "2", "UiMapID": "1431", "MapID": "0", "Region_0": "-11516", "Region_1": "-1866", "Region_3": "-9716", "Region_4": "833"},
		{"ID": "3", "UiMapID": "1433", "MapID": "0", "Region_0": "-8575", "Region_1": "-1681", "Region_3": "-10022", "Region_4": "-3852"},
	}
)

func TestBuildMapBounds(t *testing.T) {
	got := BuildMapBounds(testMaps, testAsg)
	if len(got) != 2 || got[0].UIMapID != 1431 || got[1].UIMapID != 1433 {
		t.Fatalf("zones only, sorted: %+v", got)
	}
	d, r := got[0], got[1]
	if r.WorldMinX != -10022 || r.WorldMaxX != -8575 || r.WorldMinY != -3852 || r.WorldMaxY != -1681 {
		t.Errorf("corners are stored as min and max: %+v", r)
	}
	// Duskwood and Redridge Mountains touch or overlap in both axes.
	if d.WorldMaxX < r.WorldMinX || r.WorldMaxX < d.WorldMinX || d.WorldMaxY < r.WorldMinY || r.WorldMaxY < d.WorldMinY {
		t.Errorf("Duskwood %+v and Redridge %+v should meet", d, r)
	}
	if d.ContinentUIMapID == nil || *d.ContinentUIMapID != 1415 || d.ContinentLeftPct == nil {
		t.Fatalf("continent: %+v", d)
	}
	// y: (16000-833)/35200 = 43.088%; x: (7466+9716)/23466 = 73.2%.
	if v := *d.ContinentLeftPct; v < 43.08 || v > 43.1 {
		t.Errorf("left %v", v)
	}
	if v := *d.ContinentTopPct; v < 73.2 || v > 73.23 {
		t.Errorf("top %v", v)
	}
	if *d.ContinentLeftPct >= *d.ContinentRightPct || *d.ContinentTopPct >= *d.ContinentBottomPct {
		t.Errorf("left<right and top<bottom: %+v", d)
	}
}

func TestCheckMapBounds(t *testing.T) {
	if err := CheckMapBounds(testMaps, testAsg, BuildMapBounds(testMaps, testAsg)); err != nil {
		t.Fatal(err)
	}
	err := CheckMapBounds(testMaps, testAsg, BuildMapBounds(testMaps, testAsg[:2]))
	if err == nil || !strings.Contains(err.Error(), "1433 (Redridge Mountains)") {
		t.Errorf("a zone without bounds: %v", err)
	}
}
