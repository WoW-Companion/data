// Package fetch downloads client tables from wago.tools' CSV export into a local
// cache, once per build, one request at a time.
package fetch

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/WoW-Companion/data/internal/httpget"
)

const (
	BaseURL        = "https://wago.tools"
	Product        = "wowf"
	Credit         = "Blizzard game client data, retrieved via wago.tools"
	LicenseBasis   = "Operator ruling 2026-11-20: client tables retrieved via wago.tools may be used; facts only, no long-form text"
	UserAgent      = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 Safari/605.1.15"
	ProvenanceFile = "provenance.json"
	DefaultBuild   = "1.60.1.71309"
)

// Delay is the pause between two downloads.
var Delay = 2 * time.Second

// Tables are the client tables the pipeline reads.
var Tables = []string{"ItemSparse", "Item", "QuestV2", "QuestLineXQuest", "QuestPOIBlob", "UiMap", "UiMapAssignment", "AreaTable", "Creature", "CreatureDifficulty",
	"TraitNode", "TraitNodeGroup", "TraitNodeGroupXTraitNode", "TraitNodeXTraitNodeEntry", "TraitNodeEntry", "TraitDefinition", "TraitEdge", "TraitCond", "SkillLineXTraitTree", "SkillRaceClassInfo", "ChrClasses", "SpellName",
	"SkillLine", "SkillLineAbility", "Spell", "SpellLevels", "SpellReagents", "SpellEffect",
	"Map", "DungeonEncounter", "MapDifficulty", "ContentTuning", "LFGDungeons",
	"ItemSet", "QuestLine",
	"GameObjects", "Lock", "LockType", "ItemEffect", "ItemXItemEffect",
	"RandPropPoints", "ItemArmorTotal", "ItemArmorQuality", "ItemArmorShield", "ArmorLocation", // item budget tables
	"ItemDamageOneHand", "ItemDamageOneHandCaster", "ItemDamageTwoHand", "ItemDamageTwoHandCaster", "ItemDamageRanged", "ItemDamageThrown", "ItemDamageWand"}

// RandomSuffixBuild is the client build the random suffix tables are read from. wago.tools
// holds no ItemRandomProperties or ItemRandomSuffix for the dataset's build (1.60.1 is past
// the client change that dropped them), so these three tables, and only these, come from the
// newest published build that has them; the enchantment ids they point at belong to that
// build's SpellItemEnchantment, which is read from the same build.
const RandomSuffixBuild = "3.4.3.54261"

// RandomSuffixTables are the client tables read at RandomSuffixBuild.
var RandomSuffixTables = []string{"ItemRandomProperties", "ItemRandomSuffix", "SpellItemEnchantment"}

// Provenance is the record kept beside the cached CSVs and stamped into every built table.
type Provenance struct {
	Source    string   `json:"source"`
	Credit    string   `json:"credit"`
	Product   string   `json:"product"`
	Build     string   `json:"build"`
	Retrieved string   `json:"retrieved"`
	License   string   `json:"license"`
	Tables    []string `json:"tables"`
}

// TableURL is the CSV export URL for a table at a build.
func TableURL(base, table, build string) string {
	return base + "/db2/" + table + "/csv?" + url.Values{"version": {build}}.Encode()
}

// MakeProvenance builds the provenance record with sorted table names.
func MakeProvenance(build, retrieved string, tables []string) Provenance {
	t := slices.Clone(tables)
	slices.Sort(t)
	return Provenance{
		Source: "wago.tools", Credit: Credit, Product: Product, Build: build,
		Retrieved: retrieved, License: LicenseBasis, Tables: t,
	}
}

// Build downloads tables for build into cacheDir/build, skipping files already cached,
// and returns the provenance written beside them.
func Build(baseURL, build, cacheDir string, tables []string) (Provenance, error) {
	raw := filepath.Join(cacheDir, build)
	if err := os.MkdirAll(raw, 0o755); err != nil {
		return Provenance{}, err
	}
	provPath := filepath.Join(raw, ProvenanceFile)
	var prov *Provenance
	if b, err := os.ReadFile(provPath); err == nil {
		prov = new(Provenance)
		if err := json.Unmarshal(b, prov); err != nil {
			return Provenance{}, fmt.Errorf("%s: %w", provPath, err)
		}
	}
	fetched := false
	client := &httpget.Getter{
		Client: &http.Client{Timeout: 120 * time.Second}, UserAgent: UserAgent, Attempts: 4, Base: 15 * time.Second,
		MaxWait: 10 * time.Minute, Budget: 20 * time.Minute, Sleep: time.Sleep,
	}
	for _, t := range tables {
		dest := filepath.Join(raw, t+".csv")
		if _, err := os.Stat(dest); err == nil {
			continue
		}
		if fetched {
			time.Sleep(Delay)
		}
		if err := download(client, TableURL(baseURL, t, build), dest); err != nil {
			return Provenance{}, fmt.Errorf("fetch %s: %w", t, err)
		}
		fetched = true
	}
	if prov == nil || fetched {
		retrieved := time.Now().UTC().Format("2006-01-02T15:04:05Z")
		if prov != nil {
			retrieved = prov.Retrieved
		}
		p := MakeProvenance(build, retrieved, tables)
		prov = &p
		b, _ := json.MarshalIndent(p, "", "  ")
		if err := os.WriteFile(provPath, append(b, '\n'), 0o644); err != nil {
			return Provenance{}, err
		}
	}
	return *prov, nil
}

func download(c *httpget.Getter, u, dest string) error {
	body, err := c.Get(u)
	if err != nil {
		return err
	}
	tmp := dest + ".part"
	if err := os.WriteFile(tmp, body, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

// DerivedFile marks a build whose own client tables wago.tools does not serve yet: it sits
// in the build's cache directory and names the older build the tables were read from.
const DerivedFile = "derived.json"

// Derived is the content of DerivedFile.
type Derived struct {
	SourceBuild string `json:"source_build"`
}

// ReadDerived returns the source build recorded in cacheDir/build, or "" when the build's
// own tables were fetched.
func ReadDerived(cacheDir, build string) (string, error) {
	b, err := os.ReadFile(filepath.Join(cacheDir, build, DerivedFile))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var d Derived
	if err := json.Unmarshal(b, &d); err != nil {
		return "", fmt.Errorf("%s: %w", DerivedFile, err)
	}
	return d.SourceBuild, nil
}

// NotServed reports whether err says wago.tools has no tables for the build (HTTP 400 or
// 404), as opposed to a network or server failure, which must stay a failure.
func NotServed(err error) bool {
	var se *httpget.StatusError
	return errors.As(err, &se) && (se.Status == http.StatusBadRequest || se.Status == http.StatusNotFound)
}

// ListBuilds returns the versions wago.tools lists for product, newest first.
func ListBuilds(baseURL, product string) ([]string, error) {
	g := &httpget.Getter{Client: &http.Client{Timeout: 60 * time.Second}, UserAgent: UserAgent, Attempts: 3, Base: 5 * time.Second,
		MaxWait: time.Minute, Budget: 5 * time.Minute, Sleep: time.Sleep}
	body, err := g.Get(baseURL + "/api/builds")
	if err != nil {
		return nil, err
	}
	return ParseBuilds(body, product)
}

// ParseBuilds reads the /api/builds answer: product to a list of {version, created_at}.
func ParseBuilds(body []byte, product string) ([]string, error) {
	var m map[string][]struct {
		Version   string `json:"version"`
		CreatedAt string `json:"created_at"`
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, fmt.Errorf("wago.tools builds: %w", err)
	}
	list := m[product]
	if len(list) == 0 {
		return nil, fmt.Errorf("wago.tools builds: no builds for product %q", product)
	}
	slices.SortStableFunc(list, func(a, b struct {
		Version   string `json:"version"`
		CreatedAt string `json:"created_at"`
	}) int {
		return strings.Compare(b.CreatedAt, a.CreatedAt)
	})
	out := make([]string, 0, len(list))
	for _, e := range list {
		out = append(out, e.Version)
	}
	return out, nil
}

// OlderBuilds returns the builds listed after build in a newest-first list: the candidates
// a derived dataset can be read from, newest first. When build is not listed it is every
// build.
func OlderBuilds(newestFirst []string, build string) []string {
	out := make([]string, 0, len(newestFirst))
	for _, b := range newestFirst {
		if b != build {
			out = append(out, b)
		}
	}
	if i := slices.Index(newestFirst, build); i >= 0 {
		return slices.Clone(newestFirst[i+1:])
	}
	return out
}

// Resolve fetches the tables of build. When wago.tools does not serve them yet (the build
// is live but its mirror lags) it reads the newest older build that is served instead,
// records that in DerivedFile beside the build's cache, and returns the source build; the
// source is "" when the build's own tables were fetched. A failure that is not "not
// served" is returned as it is.
func Resolve(baseURL, build, cacheDir string, tables []string) (Provenance, string, error) {
	prov, err := Build(baseURL, build, cacheDir, tables)
	marker := filepath.Join(cacheDir, build, DerivedFile)
	if err == nil {
		if rmErr := os.Remove(marker); rmErr != nil && !os.IsNotExist(rmErr) {
			return prov, "", rmErr
		}
		return prov, "", nil
	}
	if !NotServed(err) {
		return Provenance{}, "", err
	}
	listed, lerr := ListBuilds(baseURL, Product)
	if lerr != nil {
		return Provenance{}, "", fmt.Errorf("%w; and the build list is unreadable: %v", err, lerr)
	}
	var last error = err
	for _, src := range OlderBuilds(listed, build) {
		p, serr := Build(baseURL, src, cacheDir, tables)
		if serr != nil {
			if NotServed(serr) {
				last = serr
				continue
			}
			return Provenance{}, "", serr
		}
		b, _ := json.Marshal(Derived{SourceBuild: src})
		if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
			return Provenance{}, "", err
		}
		if err := os.WriteFile(marker, append(b, '\n'), 0o644); err != nil {
			return Provenance{}, "", err
		}
		return p, src, nil
	}
	return Provenance{}, "", fmt.Errorf("no served build to derive %s from: %w", build, last)
}

// TablesServed reports whether wago.tools serves the client tables of build, by asking for
// one small table. Only "not served" answers false; any other failure is an error.
func TablesServed(baseURL, build string) (bool, error) {
	g := &httpget.Getter{Client: &http.Client{Timeout: 60 * time.Second}, UserAgent: UserAgent, Attempts: 3, Base: 5 * time.Second,
		MaxWait: time.Minute, Budget: 5 * time.Minute, Sleep: time.Sleep}
	if _, err := g.Get(TableURL(baseURL, "ChrClasses", build)); err != nil {
		if NotServed(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
