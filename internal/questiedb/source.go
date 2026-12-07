package questiedb

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/WoW-Companion/data/internal/httpget"
)

// UpstreamRepo is QuestieDB's public repository; its releases are the only source.
const UpstreamRepo = "Questie/QuestieDB"

// UserAgent names this client to the servers it asks.
const UserAgent = "wowc-data-questie"

// Asset is one downloadable file of an upstream release.
type Asset struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"browser_download_url"`
}

// UpstreamRelease is one GitHub release of QuestieDB.
type UpstreamRelease struct {
	Tag        string  `json:"tag_name"`
	Target     string  `json:"target_commitish"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []Asset `json:"assets"`
}

var versionTag = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)$`)

// Version is the release's version: the tag without its "v".
func (r UpstreamRelease) Version() string { return strings.TrimPrefix(r.Tag, "v") }

// ForeverAssetName is the asset that holds the Forever flavor of a QuestieDB version.
func ForeverAssetName(version string) string { return "QuestieDB-" + version + "-Forever.zip" }

// ForeverAsset is the release's Forever zip.
func (r UpstreamRelease) ForeverAsset() (Asset, bool) {
	for _, a := range r.Assets {
		if a.Name == ForeverAssetName(r.Version()) {
			return a, true
		}
	}
	return Asset{}, false
}

func parseVersion(tag string) (v [3]int, ok bool) {
	m := versionTag.FindStringSubmatch(tag)
	if m == nil {
		return v, false
	}
	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}

// NewerVersion reports whether version a is newer than version b ("1.1.11" against "1.1.10").
func NewerVersion(a, b string) bool {
	va, oka := parseVersion(a)
	vb, okb := parseVersion(b)
	if !oka || !okb {
		return oka && !okb
	}
	for i := range va {
		if va[i] != vb[i] {
			return va[i] > vb[i]
		}
	}
	return false
}

// PickLatest chooses the newest stable release (not a draft or prerelease such as the rolling
// "preview"; a plain version tag) that carries a Forever zip. Releases are ordered by version, not
// by date.
func PickLatest(rels []UpstreamRelease) (UpstreamRelease, error) {
	var best UpstreamRelease
	found := false
	for _, r := range rels {
		if r.Draft || r.Prerelease {
			continue
		}
		if _, ok := parseVersion(r.Tag); !ok {
			continue
		}
		if _, ok := r.ForeverAsset(); !ok {
			continue
		}
		if !found || NewerVersion(r.Version(), best.Version()) {
			best, found = r, true
		}
	}
	if !found {
		return best, fmt.Errorf("no stable %s release with a Forever zip", UpstreamRepo)
	}
	return best, nil
}

// Source reads QuestieDB's public releases and downloads from GitHub.
type Source struct {
	API   string // GitHub API base, https://api.github.com
	Token string // optional: lifts the API's rate limit; sent to the API only, never to downloads
	Get   *httpget.Getter
}

// NewSource is a Source with the retry settings the workflow uses.
func NewSource(api, token string) *Source {
	return &Source{API: api, Token: token, Get: &httpget.Getter{Client: &http.Client{Timeout: 5 * time.Minute}, UserAgent: UserAgent,
		Attempts: 4, Base: 10 * time.Second, MaxWait: 2 * time.Minute, Budget: 10 * time.Minute, Sleep: time.Sleep}}
}

func (s *Source) api() *httpget.Getter {
	g := *s.Get
	g.BearerKey = s.Token
	return &g
}

// List returns the newest releases of repo ("owner/name").
func (s *Source) List(repo string) ([]UpstreamRelease, error) {
	body, err := s.api().Get(s.API + "/repos/" + repo + "/releases?per_page=30")
	if err != nil {
		return nil, err
	}
	var rels []UpstreamRelease
	if err := json.Unmarshal(body, &rels); err != nil {
		return nil, fmt.Errorf("%s releases: %w", repo, err)
	}
	return rels, nil
}

// Latest is the newest stable QuestieDB release with a Forever zip.
func (s *Source) Latest() (UpstreamRelease, error) {
	rels, err := s.List(UpstreamRepo)
	if err != nil {
		return UpstreamRelease{}, err
	}
	return PickLatest(rels)
}

// MaxZip bounds the Forever zip we accept (the real one is about 8 MB).
const MaxZip = 256 << 20

// Download fetches the Forever zip of r.
func (s *Source) Download(r UpstreamRelease) (zipBytes []byte, a Asset, err error) {
	a, ok := r.ForeverAsset()
	if !ok {
		return nil, a, fmt.Errorf("release %s has no %s", r.Tag, ForeverAssetName(r.Version()))
	}
	if a.Size > MaxZip {
		return nil, a, fmt.Errorf("%s is %d bytes, over the %d limit", a.Name, a.Size, MaxZip)
	}
	b, err := s.Get.Get(a.URL)
	if err != nil {
		return nil, a, err
	}
	if len(b) > MaxZip {
		return nil, a, fmt.Errorf("%s is over the %d byte limit", a.Name, MaxZip)
	}
	return b, a, nil
}

// SHA256 is the hex sha256 of b.
func SHA256(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// maxUnpacked bounds the unpacked size of the release (the real one is about 40 MB).
const maxUnpacked = 512 << 20

// OpenZip opens a QuestieDB zip as a file system rooted at the folder that holds
// QuestieDB_Forever.toc (the zip's single top-level folder, "QuestieDB/"). Nothing is written to
// disk. A zip that declares more than maxUnpacked bytes is refused.
func OpenZip(b []byte) (fs.FS, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFormat, err)
	}
	var total uint64
	root := ""
	for _, f := range zr.File {
		total += f.UncompressedSize64
		if total > maxUnpacked {
			return nil, fmt.Errorf("%w: zip unpacks to over %d bytes", ErrFormat, maxUnpacked)
		}
		if name, ok := strings.CutSuffix(f.Name, TOCName); ok && !strings.Contains(strings.TrimSuffix(name, "/"), "/") {
			root = strings.TrimSuffix(name, "/")
		}
	}
	if root == "" {
		for _, f := range zr.File {
			if f.Name == TOCName {
				return zr, nil
			}
		}
		return nil, fmt.Errorf("%w: no %s in the zip", ErrFormat, TOCName)
	}
	return fs.Sub(zr, root)
}

// ReadLimited reads a file of the release, at most max bytes.
func ReadLimited(fsys fs.FS, name string, max int64) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("%s is over %d bytes", name, max)
	}
	return b, nil
}

// SortReleases orders releases newest version first (tags that are not versions last).
func SortReleases(rels []UpstreamRelease) {
	sort.SliceStable(rels, func(i, j int) bool { return NewerVersion(rels[i].Version(), rels[j].Version()) })
}
