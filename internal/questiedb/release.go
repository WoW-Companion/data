package questiedb

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/WoW-Companion/data/internal/manifest"
	"github.com/WoW-Companion/data/internal/parquetio"
	"github.com/WoW-Companion/data/schemas"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	// Name is the release family and the manifest's name.
	Name = "questie-forever"
	// TagPrefix starts every release tag: questie-forever-<QuestieDB version>.
	TagPrefix = Name + "-"
	// License is the SPDX-style name the manifest carries.
	License = "GPL-3.0"
	// ManifestFile, LicenseFile, NoticeFile and UpstreamLicenseFile are the files of a release besides its tables.
	ManifestFile        = "manifest.json"
	LicenseFile         = "LICENSE"
	NoticeFile          = "NOTICE"
	UpstreamLicenseFile = "QUESTIEDB-LICENSE.md"
)

// Tag is the release tag for a QuestieDB version.
func Tag(version string) string { return TagPrefix + version }

// Upstream records exactly which QuestieDB release a copy was decoded from.
type Upstream struct {
	Repository  string `json:"repository"`
	Tag         string `json:"tag"`
	Commit      string `json:"commit"`
	SourceURL   string `json:"source_url"`
	Asset       string `json:"asset"`
	AssetURL    string `json:"asset_url"`
	AssetSHA256 string `json:"asset_sha256"`
	Contract    int    `json:"contract"`
	Authors     string `json:"authors"`
	// ContractKnown is false when Contract is newer than the decoder was checked against
	// (NewestKnownContract): the release was published because every check and the diff passed.
	ContractKnown bool `json:"contract_known"`
	// ReleaseJSON is what upstream's release.json said, read before the zip was downloaded.
	ReleaseJSON *Signals `json:"release_json,omitempty"`
}

// File is a non-table file of a release and its hash.
type File struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// Manifest describes one release of the copy.
type Manifest struct {
	Name     string           `json:"name"`
	Version  string           `json:"version"`
	License  string           `json:"license"`
	Created  string           `json:"created"`
	Upstream Upstream         `json:"upstream"`
	Tables   []manifest.Table `json:"tables"`
	Files    []File           `json:"files"`
}

// NewUpstream fills the upstream record from the release, its zip and the decoded header.
func NewUpstream(r UpstreamRelease, a Asset, zipSHA string, d *Dataset) (Upstream, error) {
	commit := d.Header["X-BUILD-COMMIT"]
	if len(commit) != 40 {
		return Upstream{}, fmt.Errorf("%w: the TOC names no build commit (X-BUILD-COMMIT %q)", ErrFormat, commit)
	}
	if len(r.Target) == 40 && r.Target != commit {
		return Upstream{}, fmt.Errorf("release %s targets commit %s but its TOC says %s", r.Tag, r.Target, commit)
	}
	authors := d.Header["Author"]
	if authors == "" {
		return Upstream{}, fmt.Errorf("%w: the TOC has no Author line to credit", ErrFormat)
	}
	return Upstream{Repository: "https://github.com/" + UpstreamRepo, Tag: r.Tag, Commit: commit,
		SourceURL: "https://github.com/" + UpstreamRepo + "/tree/" + r.Tag, Asset: a.Name, AssetURL: a.URL, AssetSHA256: zipSHA,
		Contract: d.Contract, Authors: authors, ContractKnown: d.ContractKnown}, nil
}

// MinCountTables are the tables whose counts block a publish when they are zero or drop sharply.
var MinCountTables = []string{"quests", "npcs", "objects", "items"}

// MaxDropPercent is the largest drop from the previous release a count may show.
const MaxDropPercent = 20

// CheckCounts is the publish guard: each of quests, npcs, objects and items must be above zero and
// must not have dropped by more than MaxDropPercent from the previous release (prev nil: the first
// release). Every failure is named.
func CheckCounts(cur, prev map[string]int) error {
	var bad []string
	for _, t := range MinCountTables {
		n := cur[t]
		if n <= 0 {
			bad = append(bad, fmt.Sprintf("%s has %d rows", t, n))
			continue
		}
		if p := prev[t]; p > 0 && n*100 < p*(100-MaxDropPercent) {
			bad = append(bad, fmt.Sprintf("%s dropped from %d to %d rows (more than %d%%)", t, p, n, MaxDropPercent))
		}
	}
	if len(bad) > 0 {
		return errors.New("count check failed: " + strings.Join(bad, "; "))
	}
	return nil
}

// Counts reads the row counts of a manifest by table name (without ".parquet").
func (m Manifest) Counts() map[string]int {
	out := map[string]int{}
	for _, t := range m.Tables {
		out[strings.TrimSuffix(t.Path, ".parquet")] = int(t.Rows)
	}
	return out
}

func compile() (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemas.QuestieManifest))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	if err := c.AddResource("questie-manifest.schema.json", doc); err != nil {
		return nil, err
	}
	return c.Compile("questie-manifest.schema.json")
}

// Validate checks manifest JSON against the schema.
func Validate(b []byte) error {
	sch, err := compile()
	if err != nil {
		return err
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("manifest is not valid JSON: %w", err)
	}
	if err := sch.Validate(inst); err != nil {
		return fmt.Errorf("manifest: %w", err)
	}
	return nil
}

// Encode validates m and returns its JSON.
func (m Manifest) Encode() ([]byte, error) {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := Validate(b); err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// DecodeManifest parses and validates manifest JSON.
func DecodeManifest(b []byte) (Manifest, error) {
	if err := Validate(b); err != nil {
		return Manifest{}, err
	}
	var m Manifest
	return m, json.Unmarshal(b, &m)
}

// Notice is the text of NOTICE: the credit, the exact upstream source and what we changed.
func Notice(version string, up Upstream) string {
	var b strings.Builder
	fmt.Fprintf(&b, `WoW Companion: QuestieDB data for WoW: Forever, %s

This is a copy of the data of QuestieDB, converted to Parquet tables. It is a separate release
from the WoW Companion dataset and is not covered by that dataset's CC BY-SA 4.0 licence.

Licence
  GNU General Public License, version 3 (GPL-3.0), the text in LICENSE. QuestieDB's own licensing
  notes, as published with that release, are in QUESTIEDB-LICENSE.md. The Questie name and logo are
  not covered and are not used here.

Credit
  QuestieDB, https://github.com/Questie/QuestieDB
  Authors, as the QuestieDB_Forever.toc names them:
    %s

Corresponding source
  QuestieDB %s, the Forever flavor
  Release tag:  %s
  Commit:       %s
  Source:       %s
  Downloaded:   %s
  Asset sha256: %s

What we changed
  The baked rows of QuestieDB_Forever.toc (contract %d) are decoded and written as Parquet
  tables: quests, npcs, objects, items, areas (area id to UI map, subzone to parent zone) and
  npc_flag_bits. Spawn places also carry the UI map of their area. No Lua code of QuestieDB is copied
  or run. The decoder is in https://github.com/WoW-Companion/data (internal/questiedb), and
  docs/questie.md there describes the tables.

Contents of this release
  Everything listed in manifest.json, with a sha256 for each file.
`, version, up.Authors, version, up.Tag, up.Commit, up.SourceURL, up.AssetURL, up.AssetSHA256, up.Contract)
	return b.String()
}

// licenseOK checks that b is the GNU GPL version 3 text.
func licenseOK(b []byte) error {
	s := string(b)
	if !strings.Contains(s, "GNU GENERAL PUBLIC LICENSE") || !strings.Contains(s, "Version 3, 29 June 2007") || len(b) < 30000 {
		return fmt.Errorf("%w: gpl-3.0.md is not the full GNU GPL version 3 text", ErrFormat)
	}
	return nil
}

func sha(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// Write writes the release into dir: the Parquet tables, LICENSE (the GPL v3 text shipped in the
// QuestieDB release), QUESTIEDB-LICENSE.md, NOTICE and manifest.json, and returns the manifest.
func Write(dir string, d *Dataset, up Upstream, src fs.FS, version, created string) (Manifest, error) {
	gpl, err := ReadLimited(src, "gpl-3.0.md", 1<<20)
	if err != nil {
		return Manifest{}, fmt.Errorf("%w: no gpl-3.0.md", ErrFormat)
	}
	if err := licenseOK(gpl); err != nil {
		return Manifest{}, err
	}
	upLicense, err := ReadLimited(src, "LICENSE.md", 1<<20)
	if err != nil {
		return Manifest{}, fmt.Errorf("%w: no LICENSE.md", ErrFormat)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Manifest{}, err
	}
	m := Manifest{Name: Name, Version: version, License: License, Created: created, Upstream: up}
	srcs := []manifest.Source{{Name: "QuestieDB " + up.Tag + " (Forever), " + up.Repository, Version: version, Retrieved: created, License: License}}
	add := func(path string, rows int64, sum string, sort []string) {
		m.Tables = append(m.Tables, manifest.Table{Path: path, Rows: rows, SHA256: sum, SortKeys: sort, Sources: srcs})
	}
	if err := writeTable(dir, "quests.parquet", d.Quests, []string{"id"}, srcs, add); err != nil {
		return Manifest{}, err
	}
	if err := writeTable(dir, "npcs.parquet", d.NPCs, []string{"id"}, srcs, add); err != nil {
		return Manifest{}, err
	}
	if err := writeTable(dir, "objects.parquet", d.Objects, []string{"id"}, srcs, add); err != nil {
		return Manifest{}, err
	}
	if err := writeTable(dir, "items.parquet", d.Items, []string{"id"}, srcs, add); err != nil {
		return Manifest{}, err
	}
	if err := writeTable(dir, "areas.parquet", d.Areas, []string{"area_id"}, srcs, add); err != nil {
		return Manifest{}, err
	}
	if err := writeTable(dir, "npc_flag_bits.parquet", d.NPCFlagBits, []string{"bit"}, srcs, add); err != nil {
		return Manifest{}, err
	}
	for _, f := range []struct {
		name string
		body []byte
	}{{LicenseFile, gpl}, {UpstreamLicenseFile, upLicense}, {NoticeFile, []byte(Notice(version, up))}} {
		if err := os.WriteFile(filepath.Join(dir, f.name), f.body, 0o644); err != nil {
			return Manifest{}, err
		}
		m.Files = append(m.Files, File{f.name, sha(f.body)})
	}
	sort.Slice(m.Files, func(i, j int) bool { return m.Files[i].Path < m.Files[j].Path })
	b, err := m.Encode()
	if err != nil {
		return Manifest{}, err
	}
	return m, os.WriteFile(filepath.Join(dir, ManifestFile), b, 0o644)
}

func writeTable[T any](dir, name string, rows []T, sortKeys []string, srcs []manifest.Source, add func(string, int64, string, []string)) error {
	n, sum, err := parquetio.WriteFile(filepath.Join(dir, name), rows, parquetio.Options{Sort: sortKeys, Bloom: sortKeys[:1], Sources: srcs})
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	add(name, n, sum, sortKeys)
	return nil
}

// Verify validates dir/manifest.json against the schema and recomputes the sha256 of every table and
// file it lists. It also requires license GPL-3.0 and both LICENSE and NOTICE among the files.
func Verify(dir string) error {
	b, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		return err
	}
	m, err := DecodeManifest(b)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	check := func(path, want string) error {
		data, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			return err
		}
		if got := sha(data); got != want {
			return fmt.Errorf("%s: sha256 %s does not match manifest %s", path, got, want)
		}
		have[path] = true
		return nil
	}
	for _, t := range m.Tables {
		if err := check(t.Path, t.SHA256); err != nil {
			return err
		}
	}
	for _, f := range m.Files {
		if err := check(f.Path, f.SHA256); err != nil {
			return err
		}
	}
	for _, need := range []string{LicenseFile, NoticeFile} {
		if !have[need] {
			return fmt.Errorf("manifest does not list %s", need)
		}
	}
	return nil
}
