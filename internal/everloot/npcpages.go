package everloot

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/WoW-Companion/data/internal/names"
)

// The NPC page tool names and places a creature that players reported: "the agreed name,
// the agreed map pins ... A name or pin needs 3 installs agreeing ... No copied spawn
// list" (https://everloot.app/schema/mcp/npc_page.json), one creature per request over
// plain HTTP (OpenAPI getToolsByTool). The client tables of this build hold few creatures,
// so it is how a profession trainer gets a name and a place.
const (
	NpcPagePath  = "/api/tools/npc_page"
	NpcPagesFile = "npc_pages.json"
)

// NpcPin is one agreed place of a creature: a UiMap id and a position on it in percent of
// the map's width and height, with the installs that agree.
type NpcPin struct {
	MapID     int32   `json:"mapId"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Reporters int32   `json:"reporters"`
}

// NpcPage is what the tool answered for one creature: Name is empty and Pins is empty when
// no 3 installs agree.
type NpcPage struct {
	Name string   `json:"name,omitempty"`
	Pins []NpcPin `json:"pins,omitempty"`
}

// NpcPages is the cached answer of the NPC page tool for the creatures asked about, by
// creature id. A creature nothing is agreed on is kept with an empty page, so it is not
// asked again.
type NpcPages struct {
	Retrieved   string            `json:"retrieved"`
	Attribution Attribution       `json:"attribution"`
	Pages       map[int32]NpcPage `json:"pages"`
}

type npcPageAnswer struct {
	Answer struct {
		Page struct {
			NpcID int32    `json:"npcId"`
			Name  *string  `json:"name"`
			Pins  []NpcPin `json:"pins"`
		} `json:"page"`
	} `json:"answer"`
}

// TrainerNpcIDs lists the creature ids that trainer windows name, sorted: the creatures
// whose name and place the NPC page is asked for.
func TrainerNpcIDs(c Corpus) []int32 {
	seen := map[int32]bool{}
	var ids []int32
	for _, r := range c.Trainers {
		if r.TrainerNpcID > 0 && !seen[r.TrainerNpcID] {
			seen[r.TrainerNpcID] = true
			ids = append(ids, r.TrainerNpcID)
		}
	}
	slices.Sort(ids)
	return ids
}

// FetchNpcPages asks the NPC page tool for every id the cache at cacheDir/NpcPagesFile does
// not already hold and writes the union back. A name that is not English is left out and
// counted in DroppedNames. Any failure (a 429 past the retry budget, a bad answer) stops
// the fetch and caches nothing new. Requests are Delay apart.
func FetchNpcPages(baseURL, cacheDir, retrieved string, ids []int32) (NpcPages, error) {
	path := filepath.Join(cacheDir, NpcPagesFile)
	n, err := LoadNpcPages(path)
	if err != nil {
		return n, err
	}
	if n.Pages == nil {
		n.Pages = map[int32]NpcPage{}
	}
	var todo []int32
	for _, id := range ids {
		if _, ok := n.Pages[id]; !ok && id > 0 {
			todo = append(todo, id)
		}
	}
	if len(todo) == 0 {
		return n, nil
	}
	c := newGetter()
	fresh := map[int32]NpcPage{}
	for _, id := range todo {
		time.Sleep(Delay)
		body, err := c.Get(fmt.Sprintf("%s%s?npcId=%s", baseURL, NpcPagePath, url.QueryEscape(fmt.Sprint(id))))
		if err != nil {
			return n, err
		}
		var a npcPageAnswer
		if err := json.Unmarshal(body, &a); err != nil {
			return n, fmt.Errorf("everloot npc page %d: %w", id, err)
		}
		if a.Answer.Page.NpcID != id {
			return n, fmt.Errorf("everloot npc page %d: the answer is for creature %d", id, a.Answer.Page.NpcID)
		}
		var p NpcPage
		if nm := a.Answer.Page.Name; nm != nil && *nm != "" {
			if names.IsEnglish(*nm) {
				p.Name = *nm
			} else {
				DroppedNames.Add(1)
			}
		}
		for _, pin := range a.Answer.Page.Pins {
			if pin.MapID > 0 && pin.X >= 0 && pin.X <= 100 && pin.Y >= 0 && pin.Y <= 100 {
				p.Pins = append(p.Pins, pin)
			}
		}
		fresh[id] = p
	}
	for id, p := range fresh {
		n.Pages[id] = p
	}
	n.Retrieved = retrieved
	n.Attribution = Attribution{Licence: License, Credit: Credit}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return n, err
	}
	b, _ := json.MarshalIndent(n, "", " ")
	return n, os.WriteFile(path, append(b, '\n'), 0o644)
}

// LoadNpcPages reads the cached pages; a missing file is an empty set.
func LoadNpcPages(path string) (NpcPages, error) {
	var n NpcPages
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return n, nil
	}
	if err != nil {
		return n, err
	}
	return n, json.Unmarshal(b, &n)
}

// Names maps creature id to its agreed name; a creature with no agreed name is not in it.
func (n NpcPages) Names() map[int32]string {
	out := map[int32]string{}
	for id, p := range n.Pages {
		if p.Name != "" {
			out[id] = p.Name
		}
	}
	return out
}

// Place is a creature's best agreed pin: the one most installs agree on, the lowest map id
// and then the lowest position on a tie. ok is false when no pin is agreed.
func (n NpcPages) Place(id int32) (pin NpcPin, ok bool) {
	for _, p := range n.Pages[id].Pins {
		if !ok || p.Reporters > pin.Reporters || (p.Reporters == pin.Reporters && (p.MapID < pin.MapID || (p.MapID == pin.MapID && (p.X < pin.X || (p.X == pin.X && p.Y < pin.Y))))) {
			pin, ok = p, true
		}
	}
	return pin, ok
}
