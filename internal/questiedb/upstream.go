package questiedb

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ReleaseJSONName is the file QuestieDB attaches to every release, preview included: what the
// release holds (each flavor's zip with its sha256), its contract numbers and its changelog. It is
// read before any zip is downloaded.
const ReleaseJSONName = "release.json"

// ReleaseJSON is the part of an upstream release.json this pipeline reads.
type ReleaseJSON struct {
	QuestieDB struct {
		Repository     string `json:"repository"`
		ProducerCommit string `json:"producerCommit"`
		Version        string `json:"version"`
		// ContractVersion is upstream's consumer API contract (GetLibQuestieDB), the same number as
		// the TOC's X-Contract-Version. MinSupportedContract is the oldest consumer contract the
		// release still answers; PlannedMinSupportedContract is the floor it announces next
		// (absent before contract 6).
		ContractVersion             *int             `json:"contractVersion"`
		MinSupportedContract        *int             `json:"minSupportedContract"`
		PlannedMinSupportedContract *int             `json:"plannedMinSupportedContract"`
		Artifacts                   []Artifact       `json:"artifacts"`
		Changelog                   []ChangelogEntry `json:"changelog"`
	} `json:"questiedb"`
}

// Artifact is one flavor's zip as release.json lists it.
type Artifact struct {
	Flavor string `json:"flavor"`
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

// ChangelogEntry is one line of an upstream release's changelog.
type ChangelogEntry struct {
	Category string `json:"category"`
	Text     string `json:"text"`
	Commit   string `json:"commit"`
}

// ParseReleaseJSON reads release.json. It must name a contract and a Forever artifact with a sha256.
func ParseReleaseJSON(b []byte) (ReleaseJSON, error) {
	var r ReleaseJSON
	if err := json.Unmarshal(b, &r); err != nil {
		return r, fmt.Errorf("%s: %w", ReleaseJSONName, err)
	}
	if r.QuestieDB.ContractVersion == nil {
		return r, fmt.Errorf("%s names no contractVersion", ReleaseJSONName)
	}
	a, ok := r.Forever()
	if !ok {
		return r, fmt.Errorf("%s lists no Forever artifact", ReleaseJSONName)
	}
	if len(a.SHA256) != 64 || a.File == "" {
		return r, fmt.Errorf("%s: the Forever artifact has no file name or sha256", ReleaseJSONName)
	}
	return r, nil
}

// Forever is the release's Forever artifact.
func (r ReleaseJSON) Forever() (Artifact, bool) {
	for _, a := range r.QuestieDB.Artifacts {
		if strings.EqualFold(a.Flavor, "Forever") {
			return a, true
		}
	}
	return Artifact{}, false
}

// Signals are what upstream says about a release before its data is read: the contract numbers,
// the producing commit, the Forever zip's sha256 and the changelog. Our manifest keeps them.
type Signals struct {
	ReleaseJSONURL              string           `json:"release_json_url"`
	ProducerCommit              string           `json:"producer_commit"`
	ContractVersion             int              `json:"contract_version"`
	MinSupportedContract        *int             `json:"min_supported_contract,omitempty"`
	PlannedMinSupportedContract *int             `json:"planned_min_supported_contract,omitempty"`
	ForeverSHA256               string           `json:"forever_sha256"`
	Changelog                   []ChangelogEntry `json:"changelog"`
}

// Signals extracts the fields our manifest keeps.
func (r ReleaseJSON) Signals(url string) Signals {
	a, _ := r.Forever()
	q := r.QuestieDB
	s := Signals{ReleaseJSONURL: url, ProducerCommit: q.ProducerCommit, MinSupportedContract: q.MinSupportedContract,
		PlannedMinSupportedContract: q.PlannedMinSupportedContract, ForeverSHA256: strings.ToLower(a.SHA256), Changelog: q.Changelog}
	if q.ContractVersion != nil {
		s.ContractVersion = *q.ContractVersion
	}
	if s.Changelog == nil {
		s.Changelog = []ChangelogEntry{}
	}
	return s
}

// CheckZip verifies the downloaded Forever zip against release.json: its sha256 and, when listed,
// its size.
func (r ReleaseJSON) CheckZip(zipBytes []byte) error {
	a, ok := r.Forever()
	if !ok {
		return fmt.Errorf("%s lists no Forever artifact", ReleaseJSONName)
	}
	if got := SHA256(zipBytes); !strings.EqualFold(got, a.SHA256) {
		return fmt.Errorf("%s: sha256 %s does not match %s's %s", a.File, got, ReleaseJSONName, a.SHA256)
	}
	if a.Bytes > 0 && a.Bytes != int64(len(zipBytes)) {
		return fmt.Errorf("%s: %d bytes, %s says %d", a.File, len(zipBytes), ReleaseJSONName, a.Bytes)
	}
	return nil
}

// CheckHeader compares the decoded TOC with release.json: the same contract number, and the same
// build commit when release.json names one.
func (r ReleaseJSON) CheckHeader(d *Dataset) error {
	if c := r.QuestieDB.ContractVersion; c != nil && *c != d.Contract {
		return fmt.Errorf("%s says contract %d but the TOC says %d", ReleaseJSONName, *c, d.Contract)
	}
	if pc := r.QuestieDB.ProducerCommit; len(pc) == 40 && pc != d.Header["X-BUILD-COMMIT"] {
		return fmt.Errorf("%s names commit %s but the TOC says %s", ReleaseJSONName, pc, d.Header["X-BUILD-COMMIT"])
	}
	return nil
}
