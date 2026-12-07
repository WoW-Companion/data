package questiedb

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ReleaseAssets are the files a published release must hold; a release missing one is
// incomplete and is replaced.
func ReleaseAssets(version string) []string {
	return []string{Name + "-" + version + ".tar.zst", ManifestFile, LicenseFile, NoticeFile}
}

// Published is one of our own questie-forever releases as GitHub lists it.
type Published struct {
	Tag      string
	Version  string
	Complete bool // every file of ReleaseAssets is attached
	Manifest string
}

type ghRelease struct {
	Tag    string  `json:"tag_name"`
	Draft  bool    `json:"draft"`
	Assets []Asset `json:"assets"`
}

// maxPages bounds how far down the releases list we look for our own releases (100 per page).
const maxPages = 5

// PublishedReleases lists our published questie-forever releases in repo, newest version first.
func (s *Source) PublishedReleases(repo string) ([]Published, error) {
	var out []Published
	for page := 1; page <= maxPages; page++ {
		body, err := s.api().Get(fmt.Sprintf("%s/repos/%s/releases?per_page=100&page=%d", s.API, repo, page))
		if err != nil {
			return nil, err
		}
		var rels []ghRelease
		if err := json.Unmarshal(body, &rels); err != nil {
			return nil, fmt.Errorf("%s releases: %w", repo, err)
		}
		for _, r := range rels {
			ver, ok := strings.CutPrefix(r.Tag, TagPrefix)
			if !ok || r.Draft {
				continue
			}
			if _, ok := parseVersion(ver); !ok {
				continue
			}
			p := Published{Tag: r.Tag, Version: ver, Complete: true}
			names := map[string]string{}
			for _, a := range r.Assets {
				names[a.Name] = a.URL
			}
			for _, need := range ReleaseAssets(ver) {
				if _, ok := names[need]; !ok {
					p.Complete = false
				}
			}
			p.Manifest = names[ManifestFile]
			out = append(out, p)
		}
		if len(rels) < 100 {
			break
		}
	}
	sortPublished(out)
	return out, nil
}

func sortPublished(ps []Published) {
	for i := 1; i < len(ps); i++ {
		for j := i; j > 0 && NewerVersion(ps[j].Version, ps[j-1].Version); j-- {
			ps[j], ps[j-1] = ps[j-1], ps[j]
		}
	}
}

// Find returns the published release of version, if any.
func Find(ps []Published, version string) (Published, bool) {
	for _, p := range ps {
		if p.Version == version {
			return p, true
		}
	}
	return Published{}, false
}

// PreviousManifest reads the manifest of the newest complete release other than version; ok is
// false when there is none (the first release).
func (s *Source) PreviousManifest(repo, version string) (m Manifest, tag string, ok bool, err error) {
	ps, err := s.PublishedReleases(repo)
	if err != nil {
		return m, "", false, err
	}
	for _, p := range ps {
		if p.Version == version || !p.Complete || p.Manifest == "" {
			continue
		}
		b, err := s.Get.Get(p.Manifest)
		if err != nil {
			return m, "", false, fmt.Errorf("previous release %s: %w", p.Tag, err)
		}
		m, err = DecodeManifest(b)
		if err != nil {
			return m, "", false, fmt.Errorf("previous release %s: %w", p.Tag, err)
		}
		return m, p.Tag, true, nil
	}
	return m, "", false, nil
}

// Notes is the release's description: what it is, where it came from, the counts and, with a
// previous release, how they moved.
func Notes(m Manifest, prev *Manifest, prevTag string) string {
	var b strings.Builder
	up := m.Upstream
	fmt.Fprintf(&b, "QuestieDB %s data for WoW: Forever, decoded into Parquet tables. **GPL-3.0**, separate from the `dataset-*` releases and not covered by their CC BY-SA 4.0 licence.\n\n", m.Version)
	fmt.Fprintf(&b, "- Source: [QuestieDB %s](%s), commit `%s`, storage contract %d\n", up.Tag, up.SourceURL, up.Commit, up.Contract)
	fmt.Fprintf(&b, "- Credit: QuestieDB (%s)\n", up.Authors)
	b.WriteString("- Licence: `LICENSE` (GNU GPL version 3), `NOTICE` (credit and source), `QUESTIEDB-LICENSE.md` (QuestieDB's own licensing notes)\n")
	b.WriteString("- Verify: every file in `manifest.json` has a sha256; `wowc-data questie-verify <dir>` checks them\n\n")
	b.WriteString("| table | rows |")
	if prev != nil {
		fmt.Fprintf(&b, " %s |", prevTag)
	}
	b.WriteString("\n|---|---:|")
	if prev != nil {
		b.WriteString("---:|")
	}
	b.WriteString("\n")
	pc := map[string]int{}
	if prev != nil {
		pc = prev.Counts()
	}
	for _, t := range m.Tables {
		name := strings.TrimSuffix(t.Path, ".parquet")
		fmt.Fprintf(&b, "| %s | %d |", name, t.Rows)
		if prev != nil {
			if p, ok := pc[name]; ok {
				fmt.Fprintf(&b, " %d |", p)
			} else {
				b.WriteString(" new |")
			}
		}
		b.WriteString("\n")
	}
	if prev == nil {
		b.WriteString("\nFirst release.\n")
	}
	return b.String()
}
