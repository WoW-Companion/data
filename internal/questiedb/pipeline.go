package questiedb

import (
	"errors"
	"fmt"
	"io/fs"
)

// Candidate is one upstream release, read and decoded: release.json first, then the Forever zip
// it names (checked against its sha256), then the decode.
type Candidate struct {
	Release     UpstreamRelease
	ReleaseJSON ReleaseJSON
	Signals     Signals
	Asset       Asset
	ZipSHA256   string
	Files       fs.FS
	Data        *Dataset
}

// Version is the QuestieDB version the release names in release.json ("1.1.13", or
// "1.1.13-dev.cca5535" for the preview).
func (c *Candidate) Version() string { return c.ReleaseJSON.QuestieDB.Version }

// Fetch reads and decodes release r. Each error is tagged with the check it failed (CheckOf). A
// Candidate is returned as far as it got, so a failed decode still reports the contract numbers
// release.json gave.
func (s *Source) Fetch(r UpstreamRelease) (*Candidate, error) {
	c := &Candidate{Release: r}
	rj, rjAsset, err := s.ReleaseJSON(r)
	if err != nil {
		return c, Failed(CheckUpstream, err)
	}
	c.ReleaseJSON, c.Signals = rj, rj.Signals(rjAsset.URL)
	if v, ok := parseVersion(r.Tag); ok && rj.QuestieDB.Version != fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]) {
		return c, Failed(CheckReleaseJSON, fmt.Errorf("release %s: %s says version %q", r.Tag, ReleaseJSONName, rj.QuestieDB.Version))
	}
	zipBytes, a, err := s.Download(r, &rj)
	c.Asset = a
	if err != nil {
		return c, Failed(CheckDownload, err)
	}
	c.ZipSHA256 = SHA256(zipBytes)
	if c.Files, err = OpenZip(zipBytes); err != nil {
		return c, Failed(CheckDecode, err)
	}
	if c.Data, err = Build(c.Files); err != nil {
		return c, Failed(CheckDecode, err)
	}
	if err := rj.CheckHeader(c.Data); err != nil {
		return c, Failed(CheckReleaseJSON, err)
	}
	if got := c.Data.Header["Version"]; got != c.Version() {
		return c, Failed(CheckReleaseJSON, fmt.Errorf("the TOC says version %q but %s says %q", got, ReleaseJSONName, c.Version()))
	}
	return c, nil
}

// Describe fills the report's release fields from what was read.
func (c *Candidate) Describe(r *Report) {
	r.Tag = c.Release.Tag
	r.Version = c.Version()
	if c.Signals.ContractVersion > 0 {
		n := c.Signals.ContractVersion
		r.Contract = &n
	}
	if c.Data != nil {
		n, known := c.Data.Contract, c.Data.ContractKnown
		r.Contract, r.ContractKnown = &n, &known
		if !known {
			r.Warnings = append(r.Warnings, fmt.Sprintf("contract %d is newer than this decoder was checked against (%d): decoded, and published only if every check and the release diff pass", n, NewestKnownContract))
		}
	}
	r.PlannedMinContract = c.Signals.PlannedMinSupportedContract
}

// CheckAgainst runs the publish checks of a decoded release against the previous published one
// (prev nil: the first release): the counts, then the release diff. The diff is returned whenever
// it was computed.
func CheckAgainst(c *Candidate, prevTag string, prevCounts map[string]int, prev *Dataset, prevCols Columns) (*ReleaseDiff, error) {
	if err := CheckCounts(c.Data.Counts(), prevCounts); err != nil {
		return nil, Failed(CheckRowCounts, err)
	}
	d := Diff(c.Version(), prevTag, c.Data, prev, len(c.Signals.Changelog), prevCols)
	return &d, Failed(CheckDiff, d.Err())
}

// UpstreamSignals compares the preview's release.json and changed files with the newest stable
// release's: what moved is a signal for the canary's issue.
func UpstreamSignals(stable, preview Signals, changed []string) []string {
	var out []string
	if stable.ContractVersion != preview.ContractVersion {
		out = append(out, fmt.Sprintf("contractVersion moves from %d to %d", stable.ContractVersion, preview.ContractVersion))
	}
	if a, b := intOr(stable.MinSupportedContract), intOr(preview.MinSupportedContract); a != b {
		out = append(out, fmt.Sprintf("minSupportedContract moves from %s to %s", a, b))
	}
	if a, b := intOr(stable.PlannedMinSupportedContract), intOr(preview.PlannedMinSupportedContract); a != b {
		out = append(out, fmt.Sprintf("plannedMinSupportedContract moves from %s to %s", a, b))
	}
	for _, f := range changed {
		if f == "deprecations.lua" {
			out = append(out, "deprecations.lua changed")
		}
	}
	return out
}

func intOr(p *int) string {
	if p == nil {
		return "unset"
	}
	return fmt.Sprint(*p)
}

// FirstForeverVersion is the first QuestieDB release with a Forever zip; the back catalog starts there.
const FirstForeverVersion = "1.0.2"

// KnownUndecodable are back-catalog releases of a supported contract that never decoded with this
// decoder, and why. They are listed, never raised as a regression.
var KnownUndecodable = map[string]string{
	"1.0.6": "no Forever npcFlags table: the release predates Forever's own NPC flag numbering",
}

// The back catalog's outcome per release.
const (
	BackCatalogPass        = "pass"
	BackCatalogUnsupported = "below supported contracts"
	BackCatalogKnown       = "known not to decode"
	BackCatalogRegression  = "FAILED"
	BackCatalogError       = "error" // the release could not be read (network): not a decode result
)

// ClassifyBackCatalog is a release's back-catalog outcome from its decode error: only a supported
// release that is not known to fail and fails a decode check is a regression.
func ClassifyBackCatalog(version string, err error) string {
	switch {
	case err == nil:
		return BackCatalogPass
	case errors.Is(err, ErrContract):
		return BackCatalogUnsupported
	case KnownUndecodable[version] != "":
		return BackCatalogKnown
	}
	switch CheckOf(err) {
	case CheckUpstream, CheckDownload:
		return BackCatalogError
	}
	return BackCatalogRegression
}
