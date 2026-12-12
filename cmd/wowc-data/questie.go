package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/WoW-Companion/data/internal/questiedb"
)

// The questie-* commands make the separate GPL-3.0 release of QuestieDB's Forever data
// (docs/questie.md). They share nothing with the dataset's build except the Parquet writer.

func writeOutputs(out string) error {
	fmt.Print(out)
	return appendEnvFile("GITHUB_OUTPUT", out)
}

// appendEnvFile appends to the file a GitHub Actions variable names (GITHUB_OUTPUT,
// GITHUB_STEP_SUMMARY); outside Actions it does nothing.
func appendEnvFile(env, s string) error {
	p := os.Getenv(env)
	if p == "" {
		return nil
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(s)
	return err
}

func jsonIndent(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	return append(b, '\n'), err
}

func summary(s string) {
	if err := appendEnvFile("GITHUB_STEP_SUMMARY", s); err != nil {
		fmt.Fprintln(os.Stderr, "step summary:", err)
	}
}

// runURL is this Actions run's page, "" outside Actions.
func runURL() string {
	if os.Getenv("GITHUB_RUN_ID") == "" {
		return ""
	}
	return fmt.Sprintf("%s/%s/actions/runs/%s", os.Getenv("GITHUB_SERVER_URL"), os.Getenv("GITHUB_REPOSITORY"), os.Getenv("GITHUB_RUN_ID"))
}

// writeReport writes <dir>/report-<job>.json and <dir>/issue-<job>.md, which the issue step reads,
// and the outcome to the step summary.
func writeReport(dir string, r *questiedb.Report) {
	r.RunURL = runURL()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "report:", err)
		return
	}
	j, _ := jsonIndent(r)
	for name, body := range map[string][]byte{"report-" + r.Job + ".json": j, "issue-" + r.Job + ".md": []byte(r.IssueBody())} {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "report:", err)
		}
	}
	var b strings.Builder
	if r.OK {
		fmt.Fprintf(&b, "\n**%s job: green**", r.Job)
	} else {
		fmt.Fprintf(&b, "\n**%s job: failed check `%s`**: %s", r.Job, r.FailingCheck, r.Error)
	}
	if r.Version != "" {
		fmt.Fprintf(&b, " (QuestieDB %s", r.Version)
		if r.Contract != nil {
			fmt.Fprintf(&b, ", contract %d", *r.Contract)
		}
		b.WriteString(")")
	}
	b.WriteString("\n\n")
	for _, s := range r.Signals {
		fmt.Fprintf(&b, "- Upstream signal: %s\n", s)
	}
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "- Warning: %s\n", w)
	}
	summary(b.String())
}

// runQuestieCheck asks QuestieDB's releases for its newest stable version and our releases whether
// it is published.
func runQuestieCheck(args []string) error {
	fs := flag.NewFlagSet("questie-check", flag.ExitOnError)
	repo := fs.String("repo", os.Getenv("GITHUB_REPOSITORY"), "owner/name of the releasing repository")
	api := fs.String("api", "https://api.github.com", "GitHub API base URL")
	version := fs.String("version", "", "build this QuestieDB version instead of the newest stable one")
	fs.Parse(args)
	if *repo == "" {
		return fmt.Errorf("questie-check: -repo or GITHUB_REPOSITORY required")
	}
	src := questiedb.NewSource(*api, os.Getenv("GITHUB_TOKEN"))
	up, err := pickRelease(src, *version)
	if err != nil {
		return err
	}
	ps, err := src.PublishedReleases(*repo)
	if err != nil {
		return err
	}
	p, found := questiedb.Find(ps, up.Version())
	publish := !found || !p.Complete
	return writeOutputs(fmt.Sprintf("version=%s\ntag=%s\nupstream_tag=%s\nexists=%t\ncomplete=%t\npublish=%t\n",
		up.Version(), questiedb.Tag(up.Version()), up.Tag, found, found && p.Complete, publish))
}

// pickRelease is the stable release of version, or the newest stable one when version is empty.
func pickRelease(src *questiedb.Source, version string) (questiedb.UpstreamRelease, error) {
	rels, err := src.List(questiedb.UpstreamRepo)
	if err != nil {
		return questiedb.UpstreamRelease{}, err
	}
	if version == "" {
		return questiedb.PickLatest(rels)
	}
	for _, r := range rels {
		if r.Version() == version && !r.Draft && !r.Prerelease {
			if _, ok := r.ForeverAsset(); ok {
				return r, nil
			}
		}
	}
	return questiedb.UpstreamRelease{}, fmt.Errorf("no stable QuestieDB release %s with a Forever zip", version)
}

// previous reads our newest published release other than version and its tables; ok is false
// for the first release or without a repository.
func previous(src *questiedb.Source, repo, version string) (p questiedb.Previous, d *questiedb.Dataset, cols questiedb.Columns, ok bool, err error) {
	if repo == "" {
		fmt.Println("no repository (GITHUB_REPOSITORY): no previous release to check against")
		return p, nil, nil, false, nil
	}
	p, ok, err = src.PreviousRelease(repo, version)
	if err != nil || !ok {
		if err == nil {
			fmt.Println("previous release: none (first release)")
		}
		return p, nil, nil, ok, err
	}
	fmt.Printf("previous release: %s\n", p.Tag)
	d, cols, err = src.ReadPrevious(p)
	return p, d, cols, err == nil, err
}

// checkCandidate runs the counts and the diff against the previous release.
func checkCandidate(c *questiedb.Candidate, p questiedb.Previous, prev *questiedb.Dataset, cols questiedb.Columns) (*questiedb.ReleaseDiff, error) {
	var prevCounts map[string]int
	if prev != nil {
		prevCounts = p.Manifest.Counts()
	}
	return questiedb.CheckAgainst(c, p.Tag, prevCounts, prev, cols)
}

// fillChanged lists the format-relevant upstream files changed between two commits.
func fillChanged(src *questiedb.Source, r *questiedb.Report, base, head string) ([]string, error) {
	if len(base) != 40 || len(head) != 40 || base == head {
		return nil, nil
	}
	r.UpstreamCommitRange = base + "..." + head
	files, err := src.CompareFiles(base, head)
	if err != nil {
		return nil, err
	}
	r.UpstreamFilesChanged = questiedb.RelevantFiles(files)
	return files, nil
}

// runQuestieBuild reads release.json of a QuestieDB release, downloads its Forever zip (checked
// against release.json's sha256), decodes it, checks the counts and the release diff against the
// previous published release and writes the release into <out>/questie-forever-<version>/ with
// diff.json and the notes. It fails, writing no release folder, when any check fails; its report
// (report-stable.json) is written either way.
func runQuestieBuild(args []string) (err error) {
	fs := flag.NewFlagSet("questie-build", flag.ExitOnError)
	repo := fs.String("repo", os.Getenv("GITHUB_REPOSITORY"), "owner/name of the releasing repository: the previous release feeds the counts and the diff; empty skips them")
	api := fs.String("api", "https://api.github.com", "GitHub API base URL")
	version := fs.String("version", "", "QuestieDB version to build (default: the newest stable one)")
	out := fs.String("out", "dist/questie", "output root; files go to <out>/questie-forever-<version>/")
	fs.Parse(args)
	src := questiedb.NewSource(*api, os.Getenv("GITHUB_TOKEN"))
	rep := questiedb.NewReport(questiedb.JobStable)
	var c *questiedb.Candidate
	var p questiedb.Previous
	defer func() {
		if c != nil {
			c.Describe(rep)
		}
		if err != nil {
			rep.Fail(err)
			// The upstream commits since our previous release, for the issue: read even when the
			// failure came before the previous release was.
			if p.Tag == "" && *repo != "" {
				p, _, _ = src.PreviousRelease(*repo, "")
			}
			if c != nil {
				if _, cerr := fillChanged(src, rep, p.Manifest.Upstream.Commit, c.Signals.ProducerCommit); cerr != nil {
					rep.Warnings = append(rep.Warnings, "upstream compare: "+cerr.Error())
				}
			}
		}
		writeReport(*out, rep)
	}()
	up, err := pickRelease(src, *version)
	if err != nil {
		return questiedb.Failed(questiedb.CheckUpstream, err)
	}
	c, err = src.Fetch(up)
	if err != nil {
		return err
	}
	fmt.Printf("QuestieDB %s: release.json contract %d, %d changelog lines; downloaded %s (%s)\n", up.Tag, c.Signals.ContractVersion, len(c.Signals.Changelog), c.Asset.Name, c.ZipSHA256)
	if !c.Data.ContractKnown {
		fmt.Printf("WARNING: contract %d is newer than this decoder was checked against (%d): it publishes only if every check and the release diff pass\n", c.Data.Contract, questiedb.NewestKnownContract)
	}
	p, prev, cols, _, err := previous(src, *repo, up.Version())
	if err != nil {
		return questiedb.Failed(questiedb.CheckUpstream, err)
	}
	diff, err := checkCandidate(c, p, prev, cols)
	if diff != nil {
		fmt.Print(diff.Markdown())
		summary("\n" + diff.Markdown())
	}
	if err != nil {
		return err
	}
	meta, err := questiedb.NewUpstream(up, c.Asset, c.ZipSHA256, c.Data)
	if err != nil {
		return questiedb.Failed(questiedb.CheckDecode, err)
	}
	sig := c.Signals
	meta.ReleaseJSON = &sig
	created := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	dir := filepath.Join(*out, questiedb.Tag(up.Version()))
	if err := os.RemoveAll(dir); err != nil {
		return questiedb.Failed(questiedb.CheckWrite, err)
	}
	m, err := questiedb.Write(dir, c.Data, meta, c.Files, up.Version(), created)
	if err != nil {
		return questiedb.Failed(questiedb.CheckWrite, err)
	}
	if err := questiedb.Verify(dir); err != nil {
		return questiedb.Failed(questiedb.CheckWrite, err)
	}
	var prevManifest *questiedb.Manifest
	if prev != nil {
		prevManifest = &p.Manifest
	}
	dj, err := diff.Encode()
	if err != nil {
		return questiedb.Failed(questiedb.CheckWrite, err)
	}
	base := filepath.Join(*out, questiedb.Tag(up.Version()))
	if err := os.WriteFile(base+"."+questiedb.DiffFile, dj, 0o644); err != nil {
		return questiedb.Failed(questiedb.CheckWrite, err)
	}
	if err := os.WriteFile(base+".notes.md", []byte(questiedb.Notes(m, prevManifest, p.Tag, diff)), 0o644); err != nil {
		return questiedb.Failed(questiedb.CheckWrite, err)
	}
	for _, t := range m.Tables {
		fmt.Printf("%-24s %8d rows\n", t.Path, t.Rows)
	}
	fmt.Printf("QuestieDB %s, commit %s, contract %d (known: %t)\nwrote %s\n", up.Tag, meta.Commit, meta.Contract, meta.ContractKnown, dir)
	return nil
}

// runQuestieCanary decodes upstream's rolling "preview" pre-release (its master branch) with the
// same decoder, checks and diff as the stable release, and publishes nothing. It also compares the
// preview's contract numbers and deprecations.lua with the newest stable release: what moved is a
// signal. Its report (report-preview.json) opens or closes the canary's issue.
func runQuestieCanary(args []string) (err error) {
	fs := flag.NewFlagSet("questie-canary", flag.ExitOnError)
	repo := fs.String("repo", os.Getenv("GITHUB_REPOSITORY"), "owner/name of the releasing repository: the newest published release is the diff's base")
	api := fs.String("api", "https://api.github.com", "GitHub API base URL")
	tag := fs.String("tag", "preview", "upstream pre-release tag to decode")
	out := fs.String("out", "dist/questie", "where report-preview.json and issue-preview.md go")
	fs.Parse(args)
	src := questiedb.NewSource(*api, os.Getenv("GITHUB_TOKEN"))
	rep := questiedb.NewReport(questiedb.JobPreview)
	var c *questiedb.Candidate
	defer func() {
		if c != nil {
			c.Describe(rep)
		}
		if err != nil {
			rep.Fail(err)
		}
		writeReport(*out, rep)
	}()
	rels, err := src.List(questiedb.UpstreamRepo)
	if err != nil {
		return questiedb.Failed(questiedb.CheckUpstream, err)
	}
	var pre *questiedb.UpstreamRelease
	for i := range rels {
		if rels[i].Tag == *tag {
			pre = &rels[i]
		}
	}
	if pre == nil {
		return questiedb.Failed(questiedb.CheckUpstream, fmt.Errorf("no %s release %q", questiedb.UpstreamRepo, *tag))
	}
	stable, err := questiedb.PickLatest(rels)
	if err != nil {
		return questiedb.Failed(questiedb.CheckUpstream, err)
	}
	stableRJ, rjAsset, err := src.ReleaseJSON(stable)
	if err != nil {
		return questiedb.Failed(questiedb.CheckUpstream, err)
	}
	c, err = src.Fetch(*pre)
	// The signals are read even when the decode failed: they may say why.
	changed, cerr := fillChanged(src, rep, stableRJ.QuestieDB.ProducerCommit, c.Signals.ProducerCommit)
	if cerr != nil && err == nil {
		return questiedb.Failed(questiedb.CheckUpstream, fmt.Errorf("upstream compare: %w", cerr))
	}
	if c.Signals.ContractVersion > 0 {
		rep.Signals = append(rep.Signals, questiedb.UpstreamSignals(stableRJ.Signals(rjAsset.URL), c.Signals, changed)...)
	}
	if err != nil {
		return err
	}
	fmt.Printf("preview %s: contract %d against stable %s's %d\n", c.Version(), c.Data.Contract, stable.Tag, stableRJ.Signals("").ContractVersion)
	p, prev, cols, _, err := previous(src, *repo, "")
	if err != nil {
		return questiedb.Failed(questiedb.CheckUpstream, err)
	}
	diff, err := checkCandidate(c, p, prev, cols)
	if diff != nil {
		fmt.Print(diff.Markdown())
		summary("\nPreview " + c.Version() + ": " + diff.Markdown())
	}
	if err != nil {
		return err
	}
	if len(rep.Signals) > 0 {
		fmt.Println("upstream signals:", strings.Join(rep.Signals, "; "))
	}
	fmt.Println("preview decodes and passes every check; nothing is published")
	return nil
}

// runQuestieBackCatalog decodes every stable Forever release from FirstForeverVersion on and
// prints a pass/fail table to the step summary. It publishes nothing. A release of a supported
// contract that fails to decode, other than the ones known never to have decoded, is a
// regression: its report (report-backcatalog.json) opens the back catalog's issue.
func runQuestieBackCatalog(args []string) (err error) {
	fs := flag.NewFlagSet("questie-backcatalog", flag.ExitOnError)
	api := fs.String("api", "https://api.github.com", "GitHub API base URL")
	out := fs.String("out", "dist/questie", "where report-backcatalog.json and issue-backcatalog.md go")
	fs.Parse(args)
	src := questiedb.NewSource(*api, os.Getenv("GITHUB_TOKEN"))
	rep := questiedb.NewReport(questiedb.JobBackCatalog)
	defer func() { writeReport(*out, rep) }()
	rels, err := src.List(questiedb.UpstreamRepo)
	if err != nil {
		rep.Fail(questiedb.Failed(questiedb.CheckUpstream, err))
		return err
	}
	questiedb.SortReleases(rels)
	var b strings.Builder
	b.WriteString("## QuestieDB back catalog\n\n| version | contract | result | detail |\n|---|---:|---|---|\n")
	var regressions, errs []string
	for i := len(rels) - 1; i >= 0; i-- {
		r := rels[i]
		if r.Draft || r.Prerelease || questiedb.NewerVersion(questiedb.FirstForeverVersion, r.Version()) {
			continue
		}
		if _, ok := r.ForeverAsset(); !ok {
			continue
		}
		c, ferr := src.Fetch(r)
		if ferr == nil {
			ferr = questiedb.Failed(questiedb.CheckRowCounts, questiedb.CheckCounts(c.Data.Counts(), nil))
		}
		res := questiedb.ClassifyBackCatalog(r.Version(), ferr)
		contract, detail := "", ""
		if c != nil && c.Signals.ContractVersion > 0 {
			contract = fmt.Sprint(c.Signals.ContractVersion)
		}
		switch res {
		case questiedb.BackCatalogPass:
			detail = fmt.Sprintf("%d quests, %d NPCs", len(c.Data.Quests), len(c.Data.NPCs))
		case questiedb.BackCatalogKnown:
			detail = questiedb.KnownUndecodable[r.Version()]
		default:
			detail = ferr.Error()
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", r.Version(), contract, res, strings.ReplaceAll(detail, "|", "/"))
		fmt.Printf("%-10s contract %-3s %s %s\n", r.Version(), contract, res, detail)
		switch res {
		case questiedb.BackCatalogRegression:
			regressions = append(regressions, fmt.Sprintf("%s (%s: %s)", r.Version(), questiedb.CheckOf(ferr), ferr))
			if rep.Version == "" {
				c.Describe(rep)
			}
		case questiedb.BackCatalogError:
			errs = append(errs, r.Version()+": "+ferr.Error())
		}
	}
	fmt.Fprintf(&b, "\nSupported: contracts %d and up (newest checked: %d).\n", questiedb.MinContract, questiedb.NewestKnownContract)
	summary(b.String())
	if len(regressions) > 0 {
		err = fmt.Errorf("%d release(s) that decoded no longer decode: %s", len(regressions), strings.Join(regressions, "; "))
		rep.Fail(questiedb.Failed(questiedb.CheckBackCatalog, err))
		return err
	}
	if len(errs) > 0 {
		// A release that could not be read is no decode result: the run fails, the issue is not opened.
		return fmt.Errorf("%d release(s) could not be read: %s", len(errs), strings.Join(errs, "; "))
	}
	return nil
}

// runQuestieVerify checks a release directory's manifest and every file it lists.
func runQuestieVerify(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: wowc-data questie-verify <release dir>")
	}
	if err := questiedb.Verify(args[0]); err != nil {
		return err
	}
	fmt.Println("ok:", args[0])
	return nil
}
