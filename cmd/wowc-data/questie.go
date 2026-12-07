package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/WoW-Companion/data/internal/questiedb"
)

// The questie-* commands make the separate GPL-3.0 release of QuestieDB's Forever data
// (docs/questie.md). They share nothing with the dataset's build except the Parquet writer.

func writeOutputs(out string) error {
	fmt.Print(out)
	p := os.Getenv("GITHUB_OUTPUT")
	if p == "" {
		return nil
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(out)
	return err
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
	var up questiedb.UpstreamRelease
	var err error
	if *version == "" {
		up, err = src.Latest()
	} else {
		up, err = pickVersion(src, *version)
	}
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

func pickVersion(src *questiedb.Source, version string) (questiedb.UpstreamRelease, error) {
	rels, err := src.List(questiedb.UpstreamRepo)
	if err != nil {
		return questiedb.UpstreamRelease{}, err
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

// runQuestieBuild downloads the Forever zip of a QuestieDB release, decodes it and writes the
// release into <out>/questie-forever-<version>/. It fails, writing nothing, on a format it does not
// read and on a count that is zero or fell more than 20% from the previous release.
func runQuestieBuild(args []string) error {
	fs := flag.NewFlagSet("questie-build", flag.ExitOnError)
	repo := fs.String("repo", os.Getenv("GITHUB_REPOSITORY"), "owner/name of the releasing repository: the previous release feeds the count check; empty skips it")
	api := fs.String("api", "https://api.github.com", "GitHub API base URL")
	version := fs.String("version", "", "QuestieDB version to build (default: the newest stable one)")
	out := fs.String("out", "dist/questie", "output root; files go to <out>/questie-forever-<version>/")
	fs.Parse(args)
	src := questiedb.NewSource(*api, os.Getenv("GITHUB_TOKEN"))
	var up questiedb.UpstreamRelease
	var err error
	if *version == "" {
		up, err = src.Latest()
	} else {
		up, err = pickVersion(src, *version)
	}
	if err != nil {
		return err
	}
	zipBytes, asset, err := src.Download(up)
	if err != nil {
		return err
	}
	fmt.Printf("downloaded %s (%d bytes) from %s\n", asset.Name, len(zipBytes), asset.URL)
	files, err := questiedb.OpenZip(zipBytes)
	if err != nil {
		return err
	}
	d, err := questiedb.Build(files)
	if err != nil {
		return err
	}
	created := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	meta, err := questiedb.NewUpstream(up, asset, questiedb.SHA256(zipBytes), d)
	if err != nil {
		return err
	}
	if got := d.Header["Version"]; got != up.Version() {
		return fmt.Errorf("the TOC says version %q but the release is %s", got, up.Version())
	}
	var prev *questiedb.Manifest
	prevTag := ""
	if *repo != "" {
		pm, tag, ok, err := src.PreviousManifest(*repo, up.Version())
		if err != nil {
			return err
		}
		if ok {
			prev, prevTag = &pm, tag
			fmt.Printf("previous release: %s\n", tag)
		} else {
			fmt.Println("previous release: none (first release)")
		}
	} else {
		fmt.Println("no repository (GITHUB_REPOSITORY): the previous release's counts are not checked")
	}
	var prevCounts map[string]int
	if prev != nil {
		prevCounts = prev.Counts()
	}
	if err := questiedb.CheckCounts(d.Counts(), prevCounts); err != nil {
		return err
	}
	dir := filepath.Join(*out, questiedb.Tag(up.Version()))
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	m, err := questiedb.Write(dir, d, meta, files, up.Version(), created)
	if err != nil {
		return err
	}
	if err := questiedb.Verify(dir); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(*out, questiedb.Tag(up.Version())+".notes.md"), []byte(questiedb.Notes(m, prev, prevTag)), 0o644); err != nil {
		return err
	}
	for _, t := range m.Tables {
		fmt.Printf("%-24s %8d rows\n", t.Path, t.Rows)
	}
	fmt.Printf("QuestieDB %s, commit %s, contract %d\nwrote %s\n", up.Tag, meta.Commit, meta.Contract, dir)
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
