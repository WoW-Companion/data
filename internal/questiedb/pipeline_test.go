package questiedb

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// quests is a dataset of n quests named "Q<id>", ids 1 to n, with npcs, objects, items and areas.
func questsDataset(n int) *Dataset {
	d := &Dataset{}
	for i := 1; i <= n; i++ {
		d.Quests = append(d.Quests, Quest{ID: int32(i), Name: fmt.Sprintf("Q%d", i), QuestLevel: 10})
		d.NPCs = append(d.NPCs, NPC{ID: int32(i), Name: "N"})
		d.Objects = append(d.Objects, Object{ID: int32(i), Name: "O"})
		d.Items = append(d.Items, Item{ID: int32(i), Name: "I"})
		d.Areas = append(d.Areas, Area{AreaID: int32(i), Zone: "Z"})
	}
	return d
}

func TestReleaseDiff(t *testing.T) {
	prev := questsDataset(100)
	for _, c := range []struct {
		name      string
		mutate    func(d *Dataset)
		changelog int
		want      string // "" passes, else a substring of the failure
	}{
		{"identical", func(d *Dataset) {}, 0, ""},
		{"a normal release", func(d *Dataset) {
			for i := range 10 {
				d.Quests[i].QuestLevel = 11
			}
			d.Quests = append(d.Quests, Quest{ID: 500, Name: "new"})
		}, 0, ""},
		{"60% of quests changed (a misdecode)", func(d *Dataset) {
			for i := range 60 {
				d.Quests[i].Name = "shifted"
			}
		}, 0, "quests: 60 changed"},
		{"60% changed is never explained by a changelog", func(d *Dataset) {
			for i := range 60 {
				d.Quests[i].Name = "shifted"
			}
		}, 1000, "over the 50.0%"},
		{"30% changed, explained by the changelog", func(d *Dataset) {
			for i := range 30 {
				d.Quests[i].QuestLevel = 12
			}
		}, 1, ""},
		{"30% changed, no changelog", func(d *Dataset) {
			for i := range 30 {
				d.Quests[i].QuestLevel = 12
			}
		}, 0, "quests: 30 changed"},
		{"lost 21% of npcs", func(d *Dataset) { d.NPCs = d.NPCs[21:] }, 0, "npcs lost 21 of 100 rows"},
	} {
		cur := questsDataset(100)
		c.mutate(cur)
		d := Diff("2.0.0", "questie-forever-1.0.0", cur, prev, c.changelog, nil)
		got := strings.Join(d.Failures, "; ")
		if (c.want == "") != d.OK() || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s: failures %q, want %q", c.name, got, c.want)
		}
		if c.want != "" && CheckOf(Failed(CheckDiff, d.Err())) != CheckDiff {
			t.Errorf("%s: the error is not tagged as the diff check", c.name)
		}
	}
	d := Diff("2.0.0", "", questsDataset(3), nil, 0, nil)
	if !d.OK() || len(d.Tables) != 0 || !strings.Contains(d.Markdown(), "first release") {
		t.Errorf("first release: %+v", d)
	}
}

func TestReleaseDiffCounts(t *testing.T) {
	prev, cur := questsDataset(10), questsDataset(10)
	cur.Quests = append(cur.Quests[1:], Quest{ID: 99, Name: "added"})
	cur.Quests[0].Name = "changed"
	q := Diff("2", "p", cur, prev, 0, nil).Tables[0]
	if q.Table != "quests" || q.Added != 1 || q.Removed != 1 || q.Changed != 1 || q.Unchanged != 8 || q.ChurnPercent != 20 {
		t.Errorf("quests diff: %+v", q)
	}
	// A column the previous release did not have is listed, not compared.
	cols := Columns{"quests": {"id": true, "name": true}}
	cur = questsDataset(10)
	for i := range cur.Quests {
		cur.Quests[i].QuestLevel = 99
	}
	q = Diff("2", "p", cur, prev, 0, cols).Tables[0]
	if q.Changed != 0 || !slices.Contains(q.NewColumns, "quest_level") {
		t.Errorf("new columns: %+v", q)
	}
}

// packRelease writes the fixture release and packs it like scripts/questie-publish.sh.
func packRelease(t *testing.T) []byte {
	t.Helper()
	dir := t.TempDir()
	up := Upstream{Repository: "r", Tag: "v1.2.3", Commit: strings.Repeat("ab", 20), SourceURL: "https://x", Asset: "a", AssetURL: "https://x",
		AssetSHA256: strings.Repeat("0", 64), Contract: 6, Authors: "A", ContractKnown: true}
	if _, err := Write(filepath.Join(dir, "questie-forever-1.2.3"), mustBuild(t), up, fixtureFS(5), "1.2.3", "2026-12-12T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw, _ := zstd.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	names, _ := filepath.Glob(filepath.Join(dir, "questie-forever-1.2.3", "*"))
	for _, n := range names {
		b, _ := os.ReadFile(n)
		tw.WriteHeader(&tar.Header{Name: "questie-forever-1.2.3/" + filepath.Base(n), Mode: 0o644, Size: int64(len(b)), Typeflag: tar.TypeReg})
		tw.Write(b)
	}
	tw.Close()
	zw.Close()
	return buf.Bytes()
}

func TestReadArchiveDiffsAgainstItself(t *testing.T) {
	prev, cols, err := ReadArchive(packRelease(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(prev.Quests) != 2 || len(prev.NPCs) != 2 || !cols["npcs"]["spawns"] {
		t.Fatalf("read back: %d quests, %d npcs, columns %v", len(prev.Quests), len(prev.NPCs), cols["npcs"])
	}
	d := Diff("1.2.3", "questie-forever-1.2.3", mustBuild(t), prev, 0, cols)
	for _, td := range d.Tables {
		if td.Changed+td.Added+td.Removed != 0 {
			t.Errorf("%s moved against its own archive: %+v", td.Table, td)
		}
	}
	if _, _, err := ReadArchive([]byte("not zstd")); err == nil {
		t.Error("garbage archive: want an error")
	}
}

const releaseJSONText = `{"questiedb": {"producerCommit": "%s", "version": "1.2.3", "contractVersion": %d,
  "minSupportedContract": 1, "plannedMinSupportedContract": 1,
  "artifacts": [{"flavor": "Vanilla", "file": "QuestieDB-1.2.3-Vanilla.zip", "sha256": "%s"},
                {"flavor": "Forever", "file": "QuestieDB-1.2.3-Forever.zip", "sha256": "%s", "bytes": %d}],
  "changelog": [{"category": "quest", "text": "Fix a quest", "commit": "c1"}]}}`

func TestReleaseJSON(t *testing.T) {
	zip := []byte("the forever zip")
	sum := SHA256(zip)
	rj, err := ParseReleaseJSON(fmt.Appendf(nil, releaseJSONText, strings.Repeat("ab", 20), 5, strings.Repeat("1", 64), sum, len(zip)))
	if err != nil {
		t.Fatal(err)
	}
	if err := rj.CheckZip(zip); err != nil {
		t.Errorf("matching zip: %v", err)
	}
	if err := rj.CheckZip([]byte("another zip")); err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Errorf("another zip: %v", err)
	}
	s := rj.Signals("https://x/release.json")
	if s.ContractVersion != 5 || *s.PlannedMinSupportedContract != 1 || s.ForeverSHA256 != sum || len(s.Changelog) != 1 {
		t.Errorf("signals: %+v", s)
	}
	d := mustBuild(t) // the fixture TOC: contract 5, commit abab...
	if err := rj.CheckHeader(d); err != nil {
		t.Errorf("matching header: %v", err)
	}
	d.Contract = 6
	if err := rj.CheckHeader(d); err == nil {
		t.Error("contract 6 in the TOC against 5 in release.json: want an error")
	}
	for name, body := range map[string]string{
		"no contract": `{"questiedb": {"artifacts": [{"flavor": "Forever", "file": "f", "sha256": "` + sum + `"}]}}`,
		"no forever":  fmt.Sprintf(`{"questiedb": {"contractVersion": 6, "artifacts": [{"flavor": "Vanilla", "file": "f", "sha256": "%s"}]}}`, sum),
		"not json":    "<html>",
	} {
		if _, err := ParseReleaseJSON([]byte(body)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestForeverAssetNames(t *testing.T) {
	for _, c := range []struct{ tag, asset string }{
		{"v1.1.13", "QuestieDB-1.1.13-Forever.zip"},
		{"v1.0.6", "QuestieDB-Forever.zip"}, // releases before 1.0.11
		{"preview", "QuestieDB-1.1.13-dev.cca5535-Forever.zip"},
	} {
		r := UpstreamRelease{Tag: c.tag, Assets: []Asset{{Name: "QuestieDB-x-Vanilla.zip"}, {Name: c.asset}, {Name: ReleaseJSONName}}}
		if a, ok := r.ForeverAsset(); !ok || a.Name != c.asset {
			t.Errorf("%s: got %q", c.tag, a.Name)
		}
	}
}

func TestUpstreamSignals(t *testing.T) {
	one, two := 1, 2
	stable := Signals{ContractVersion: 6, MinSupportedContract: &one, PlannedMinSupportedContract: &one}
	if s := UpstreamSignals(stable, stable, []string{"src/api.lua"}); len(s) != 0 {
		t.Errorf("nothing moved: %v", s)
	}
	moved := Signals{ContractVersion: 7, MinSupportedContract: &one, PlannedMinSupportedContract: &two}
	s := UpstreamSignals(stable, moved, []string{"deprecations.lua"})
	if len(s) != 3 || !strings.Contains(s[0], "from 6 to 7") || !strings.Contains(s[1], "plannedMinSupportedContract moves from 1 to 2") {
		t.Errorf("moved: %v", s)
	}
	got := RelevantFiles([]string{"src/corrections/Forever/foreverQuestFixes.lua", "src/l10n/Titan/zhCN.lua", "l10n/x.lua", "generate.lua",
		"src/meta/questMeta.lua", "docs/adr/0017-consumer-contracts-and-deprecation.md", "QuestieDB.toc", "deprecations.lua"})
	want := []string{"QuestieDB.toc", "deprecations.lua", "docs/adr/0017-consumer-contracts-and-deprecation.md", "generate.lua", "src/meta/questMeta.lua"}
	if !slices.Equal(got, want) {
		t.Errorf("relevant files: %v", got)
	}
}

func TestClassifyBackCatalog(t *testing.T) {
	_, below := Build(fixtureFS(3))
	for _, c := range []struct {
		version string
		err     error
		want    string
	}{
		{"1.1.13", nil, BackCatalogPass},
		{"1.0.2", below, BackCatalogUnsupported},
		{"1.0.6", Failed(CheckDecode, formatErr("no Forever npcFlags table")), BackCatalogKnown},
		{"1.1.0", Failed(CheckDecode, formatErr("most quests have no name")), BackCatalogRegression},
		{"1.1.0", Failed(CheckRowCounts, errors.New("count check failed")), BackCatalogRegression},
		{"1.1.0", Failed(CheckDownload, errors.New("HTTP 502")), BackCatalogError},
	} {
		if got := ClassifyBackCatalog(c.version, c.err); got != c.want {
			t.Errorf("%s %v: got %q, want %q", c.version, c.err, got, c.want)
		}
	}
}

func TestReportIssueBody(t *testing.T) {
	r := NewReport(JobPreview)
	if r.NeedsIssue() {
		t.Error("a new report needs no issue")
	}
	contract, planned := 7, 2
	r.Version, r.Tag, r.Contract, r.PlannedMinContract = "1.2.0-dev.abc", "preview", &contract, &planned
	r.UpstreamCommitRange, r.UpstreamFilesChanged = "a...b", []string{"generate.lua"}
	r.Fail(Failed(CheckDecode, formatErr("bad")))
	if r.FailingCheck != CheckDecode || !r.NeedsIssue() {
		t.Errorf("failed report: %+v", r)
	}
	body := r.IssueBody()
	start := strings.Index(body, "```json\n")
	end := strings.LastIndex(body, "\n```")
	var got map[string]any
	if start < 0 || end < start || json.Unmarshal([]byte(body[start+8:end]), &got) != nil {
		t.Fatalf("no JSON block in:\n%s", body)
	}
	for _, k := range []string{"version", "tag", "contract", "planned_min_contract", "error", "failing_check", "upstream_commit_range", "upstream_files_changed"} {
		if _, ok := got[k]; !ok {
			t.Errorf("the JSON block lacks %q", k)
		}
	}
	if got["failing_check"] != "decode" || got["contract"] != float64(7) {
		t.Errorf("JSON block: %v", got)
	}
	g := NewReport(JobStable)
	g.Signals = append(g.Signals, "deprecations.lua changed")
	if !g.NeedsIssue() {
		t.Error("a moved signal needs the issue")
	}
}
