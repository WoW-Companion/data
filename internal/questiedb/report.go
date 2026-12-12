package questiedb

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
)

// IssueLabel marks the issue a job opens when QuestieDB changed in a way that needs a look. Each
// job keeps one issue (IssueTitle), updated while the job stays red and closed on its next green run.
const IssueLabel = "questie-upstream-change"

// The jobs that report: the daily stable release, the daily preview canary and the weekly back catalog.
const (
	JobStable      = "stable"
	JobPreview     = "preview"
	JobBackCatalog = "backcatalog"
)

// The checks a run can fail, in pipeline order: Report.FailingCheck.
const (
	CheckUpstream    = "upstream"     // listing QuestieDB's releases or reading release.json
	CheckDownload    = "download"     // the Forever zip: download, size, sha256 against release.json
	CheckContract    = "contract"     // a contract below MinContract
	CheckDecode      = "decode"       // the decoder's ErrFormat checks (meta, values-decoded ratio, quest names...)
	CheckReleaseJSON = "release_json" // the TOC against release.json: contract, commit, version
	CheckRowCounts   = "counts"       // a table empty or down more than MaxDropPercent
	CheckDiff        = "diff"         // the release diff's limits
	CheckWrite       = "write"        // writing or verifying the release folder
	CheckBackCatalog = "backcatalog"  // a release that decoded stopped decoding
)

// CheckError is an error tagged with the check that raised it.
type CheckError struct {
	Check string
	Err   error
}

func (e *CheckError) Error() string { return e.Err.Error() }
func (e *CheckError) Unwrap() error { return e.Err }

// Failed tags err with check; nil stays nil. An ErrContract or ErrFormat error is tagged contract
// or decode whatever the step, since those name the cause.
func Failed(check string, err error) error {
	if err == nil {
		return nil
	}
	var ce *CheckError
	if errors.As(err, &ce) {
		return err
	}
	switch {
	case errors.Is(err, ErrContract):
		check = CheckContract
	case errors.Is(err, ErrFormat):
		check = CheckDecode
	}
	return &CheckError{check, err}
}

// CheckOf is the check err was tagged with ("" when untagged).
func CheckOf(err error) string {
	var ce *CheckError
	if errors.As(err, &ce) {
		return ce.Check
	}
	return ""
}

// Report is the outcome of one job's run. Its JSON is the machine-readable block of the
// questie-upstream-change issue.
type Report struct {
	Job                  string   `json:"job"`
	OK                   bool     `json:"ok"`
	Version              string   `json:"version"`
	Tag                  string   `json:"tag"`
	Contract             *int     `json:"contract"`
	ContractKnown        *bool    `json:"contract_known"`
	PlannedMinContract   *int     `json:"planned_min_contract"`
	Error                string   `json:"error"`
	FailingCheck         string   `json:"failing_check"`
	Signals              []string `json:"signals"` // what moved upstream (the canary): opens the issue on a green decode too
	Warnings             []string `json:"warnings"`
	UpstreamCommitRange  string   `json:"upstream_commit_range"`
	UpstreamFilesChanged []string `json:"upstream_files_changed"`
	RunURL               string   `json:"run_url,omitempty"`
}

// NewReport is an empty report of job, green until Fail is called.
func NewReport(job string) *Report {
	return &Report{Job: job, OK: true, Signals: []string{}, Warnings: []string{}, UpstreamFilesChanged: []string{}}
}

// Fail records err and the check it failed.
func (r *Report) Fail(err error) {
	r.OK = false
	r.Error = err.Error()
	r.FailingCheck = CheckOf(err)
}

// NeedsIssue reports whether the job's issue should be open: a failure, or a signal that moved.
func (r *Report) NeedsIssue() bool { return !r.OK || len(r.Signals) > 0 }

// IssueTitle is the title of the job's issue; the issue script finds the open one by it and the label.
func IssueTitle(job string) string { return "QuestieDB upstream change (" + job + " job)" }

// IssueBody is the issue's text: a summary, then the report as a fenced JSON block.
func (r *Report) IssueBody() string {
	var b strings.Builder
	switch r.Job {
	case JobPreview:
		b.WriteString("The daily canary decoded QuestieDB's `preview` build (its master branch) and found something to look at before it reaches a stable release. The canary never publishes.\n\n")
	case JobBackCatalog:
		b.WriteString("The weekly back-catalog run found a QuestieDB release that used to decode and no longer does.\n\n")
	default:
		b.WriteString("The daily `questie` run did not publish QuestieDB's newest stable release; the previous `questie-forever-*` release stays current.\n\n")
	}
	if !r.OK {
		fmt.Fprintf(&b, "- **Failed check:** `%s`\n- **Error:** %s\n", r.FailingCheck, r.Error)
	}
	for _, s := range r.Signals {
		fmt.Fprintf(&b, "- **Upstream signal:** %s\n", s)
	}
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "- **Warning:** %s\n", w)
	}
	if r.Version != "" {
		fmt.Fprintf(&b, "- **QuestieDB:** %s (tag `%s`)", r.Version, r.Tag)
		if r.Contract != nil {
			fmt.Fprintf(&b, ", contract %d", *r.Contract)
		}
		b.WriteString("\n")
	}
	if r.UpstreamCommitRange != "" {
		fmt.Fprintf(&b, "- **Upstream commits:** https://github.com/%s/compare/%s\n", UpstreamRepo, r.UpstreamCommitRange)
	}
	if r.RunURL != "" {
		fmt.Fprintf(&b, "- **Run:** %s\n", r.RunURL)
	}
	b.WriteString("\nThis issue is updated while the job stays red and closed by its next green run. What each field means: `docs/questie.md`, \"The upstream-change issue\".\n\n```json\n")
	j, _ := json.MarshalIndent(r, "", "  ")
	b.Write(j)
	b.WriteString("\n```\n")
	return b.String()
}

// FormatRelevant reports whether an upstream file's change can bear on the decoder: the generator,
// the deprecation list, the library and meta code (not the data corrections or translations), the ADRs, the
// storage-format doc and the TOC templates.
func FormatRelevant(p string) bool {
	switch {
	case p == "generate.lua", p == "deprecations.lua", p == "docs/storage-format.md", path.Ext(p) == ".toc":
		return true
	case strings.HasPrefix(p, "generator/"), strings.HasPrefix(p, "docs/adr/"):
		return true
	case strings.HasPrefix(p, "src/") && !strings.HasPrefix(p, "src/corrections/") && !strings.HasPrefix(p, "src/l10n/"):
		return true
	}
	return false
}

// maxFilesListed bounds upstream_files_changed.
const maxFilesListed = 50

// RelevantFiles keeps the files FormatRelevant names, sorted, at most maxFilesListed.
func RelevantFiles(files []string) []string {
	out := []string{}
	for _, f := range files {
		if FormatRelevant(f) {
			out = append(out, f)
		}
	}
	sort.Strings(out)
	if len(out) > maxFilesListed {
		out = append(out[:maxFilesListed], fmt.Sprintf("... and %d more", len(out)-maxFilesListed))
	}
	return out
}

// CompareFiles lists the files changed upstream between two commits (GitHub's compare API).
func (s *Source) CompareFiles(base, head string) ([]string, error) {
	body, err := s.api().Get(fmt.Sprintf("%s/repos/%s/compare/%s...%s", s.API, UpstreamRepo, base, head))
	if err != nil {
		return nil, err
	}
	var c struct {
		Files []struct {
			Filename string `json:"filename"`
		} `json:"files"`
	}
	if err := json.Unmarshal(body, &c); err != nil {
		return nil, fmt.Errorf("compare %s...%s: %w", base, head, err)
	}
	out := make([]string, 0, len(c.Files))
	for _, f := range c.Files {
		out = append(out, f.Filename)
	}
	return out, nil
}
