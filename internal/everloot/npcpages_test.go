package everloot

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

func npcPageServer(calls *atomic.Int32) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.URL.Query().Get("npcId") {
		case "4605":
			fmt.Fprint(w, `{"answer":{"page":{"npcId":4605,"name":"Basil Frye","pins":[{"mapId":1458,"x":60,"y":28.7,"reporters":3},{"mapId":1458,"x":150,"y":1,"reporters":9}]}}}`)
		case "6":
			fmt.Fprint(w, `{"answer":{"page":{"npcId":6,"name":"Müller Éric","pins":[]}}}`) // not English
		case "1386":
			fmt.Fprint(w, `{"answer":{"page":{"npcId":1386,"name":null,"pins":[]}}}`)
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
}

func TestFetchNpcPages(t *testing.T) {
	Delay = time.Millisecond
	var calls atomic.Int32
	srv := npcPageServer(&calls)
	defer srv.Close()
	dir := t.TempDir()
	got, err := FetchNpcPages(srv.URL, dir, "now", []int32{4605, 1386, 6})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Names(), map[int32]string{4605: "Basil Frye"}) {
		t.Fatalf("names %v", got.Names())
	}
	if pin, ok := got.Place(4605); !ok || pin.MapID != 1458 || pin.X != 60 || pin.Y != 28.7 {
		t.Errorf("a pin off the map (x 150) is dropped, the other kept: %+v %v", pin, ok)
	}
	if _, ok := got.Place(1386); ok {
		t.Error("a creature nothing is agreed on has no place")
	}
	// A second call asks only for ids the cache does not hold; one with nothing agreed is cached too.
	calls.Store(0)
	again, err := FetchNpcPages(srv.URL, dir, "later", []int32{4605, 1386, 6})
	if err != nil || calls.Load() != 0 || again.Names()[4605] != "Basil Frye" {
		t.Fatalf("cache not used: %d calls, %v, %+v", calls.Load(), err, again)
	}
}

func TestFetchNpcPagesStopsOnFailure(t *testing.T) {
	Delay = time.Millisecond
	var calls atomic.Int32
	srv := npcPageServer(&calls)
	defer srv.Close()
	dir := t.TempDir()
	if _, err := FetchNpcPages(srv.URL, dir, "now", []int32{4605, 5}); err == nil {
		t.Fatal("a 403 must fail the fetch")
	}
	if n, _ := LoadNpcPages(dir + "/" + NpcPagesFile); len(n.Pages) != 0 {
		t.Errorf("nothing partial cached: %+v", n)
	}
}

func TestPlaceTieBreak(t *testing.T) {
	n := NpcPages{Pages: map[int32]NpcPage{1: {Pins: []NpcPin{{MapID: 9, X: 1, Y: 1, Reporters: 3}, {MapID: 7, X: 5, Y: 5, Reporters: 3}, {MapID: 8, X: 0, Y: 0, Reporters: 2}}}}}
	if pin, _ := n.Place(1); pin.MapID != 7 {
		t.Errorf("most reporters, then lowest map: %+v", pin)
	}
}

func TestTrainerNpcIDs(t *testing.T) {
	got := TrainerNpcIDs(Corpus{Trainers: []TrainerRecord{{TrainerNpcID: 9}, {TrainerNpcID: 3}, {TrainerNpcID: 9}, {TrainerNpcID: 0}}})
	if !reflect.DeepEqual(got, []int32{3, 9}) {
		t.Errorf("got %v", got)
	}
}
