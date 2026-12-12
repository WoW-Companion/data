package questiedb

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"reflect"
	"sort"
	"strings"
)

// The release diff compares a decoded release with the last published one, table by table and row
// by id. A misdecode shows as most rows "changed" (a field read from the wrong place) or "removed";
// a normal release changes a few per cent (docs/questie.md, "The release diff").
const (
	// MaxRemovedPercent: a table may lose at most this share of the previous release's rows.
	MaxRemovedPercent = 20
	// MaxChurnPercent: changed plus removed rows may be at most this share of the previous rows...
	MaxChurnPercent = 25
	// ...plus ChurnRowsPerChangelogEntry rows for each line of the release's changelog...
	ChurnRowsPerChangelogEntry = 50
	// ...and never more than MaxExplainedChurnPercent, whatever the changelog says.
	MaxExplainedChurnPercent = 50
	// MinChurnRows: below this many changed plus removed rows the churn limit does not apply (a tiny
	// table, such as a fixture's).
	MinChurnRows = 10
)

// DiffTables are the tables the diff compares (npc_flag_bits, a handful of rows, is not compared).
var DiffTables = []string{"quests", "npcs", "objects", "items", "areas"}

// TableDiff is how one table moved between two releases.
type TableDiff struct {
	Table     string `json:"table"`
	Previous  int    `json:"previous"`
	Current   int    `json:"current"`
	Added     int    `json:"added"`
	Removed   int    `json:"removed"`
	Changed   int    `json:"changed"`
	Unchanged int    `json:"unchanged"`
	// RemovedPercent and ChurnPercent ((changed + removed) / previous) are what the limits test.
	RemovedPercent float64 `json:"removed_percent"`
	ChurnPercent   float64 `json:"churn_percent"`
	// ChurnLimitPercent is the churn this table was allowed, with the changelog's allowance.
	ChurnLimitPercent float64 `json:"churn_limit_percent"`
	// NewColumns are columns the previous release did not have; they are not compared.
	NewColumns []string `json:"new_columns,omitempty"`
}

// ReleaseDiff is the diff of a release against the previous published one (diff.json).
type ReleaseDiff struct {
	Version          string      `json:"version"`
	Previous         string      `json:"previous"` // the previous release's tag; "" for the first release
	ChangelogEntries int         `json:"changelog_entries"`
	Tables           []TableDiff `json:"tables"`
	Failures         []string    `json:"failures"`
}

// OK reports whether the diff passed its limits.
func (d ReleaseDiff) OK() bool { return len(d.Failures) == 0 }

// Err is the diff's failure as an error, nil when it passed.
func (d ReleaseDiff) Err() error {
	if d.OK() {
		return nil
	}
	return fmt.Errorf("release diff failed against %s: %s", d.Previous, strings.Join(d.Failures, "; "))
}

// Columns names, by table, the columns a previous release's files have; nil means every column.
type Columns map[string]map[string]bool

// Diff compares cur with prev (nil: the first release) and applies the limits. changelog is the
// number of lines in the release's changelog; prevCols restricts the comparison to the columns
// the previous release had.
func Diff(version, prevTag string, cur, prev *Dataset, changelog int, prevCols Columns) ReleaseDiff {
	d := ReleaseDiff{Version: version, Previous: prevTag, ChangelogEntries: changelog, Tables: []TableDiff{}, Failures: []string{}}
	if prev == nil {
		return d
	}
	pairs := map[string][2]any{"quests": {cur.Quests, prev.Quests}, "npcs": {cur.NPCs, prev.NPCs},
		"objects": {cur.Objects, prev.Objects}, "items": {cur.Items, prev.Items}, "areas": {cur.Areas, prev.Areas}}
	for _, name := range DiffTables {
		p := pairs[name]
		td := diffRows(name, p[0], p[1], prevCols[name])
		limit(&td, changelog)
		d.Tables = append(d.Tables, td)
		if td.RemovedPercent > MaxRemovedPercent {
			d.Failures = append(d.Failures, fmt.Sprintf("%s lost %d of %d rows (%.1f%%, over %d%%)", name, td.Removed, td.Previous, td.RemovedPercent, MaxRemovedPercent))
		}
		if td.Changed+td.Removed >= MinChurnRows && td.ChurnPercent > td.ChurnLimitPercent {
			d.Failures = append(d.Failures, fmt.Sprintf("%s: %d changed and %d removed of %d rows (%.1f%%, over the %.1f%% that %d changelog lines allow)",
				name, td.Changed, td.Removed, td.Previous, td.ChurnPercent, td.ChurnLimitPercent, changelog))
		}
	}
	return d
}

// limit fills the shares and the churn limit: MaxChurnPercent, plus ChurnRowsPerChangelogEntry
// rows a changelog line, capped at MaxExplainedChurnPercent.
func limit(td *TableDiff, changelog int) {
	td.ChurnLimitPercent = MaxChurnPercent
	if td.Previous == 0 {
		return
	}
	td.RemovedPercent = pct(td.Removed, td.Previous)
	td.ChurnPercent = pct(td.Changed+td.Removed, td.Previous)
	td.ChurnLimitPercent = min(float64(MaxChurnPercent)+pct(changelog*ChurnRowsPerChangelogEntry, td.Previous), MaxExplainedChurnPercent)
}

func pct(n, of int) float64 { return float64(int(float64(n)*1000/float64(of)+0.5)) / 10 }

// diffRows compares two slices of the same row type by their first field (the key). Rows are
// compared on the columns in cols (nil: all); columns of the current type that cols lacks are
// reported as new.
func diffRows(name string, cur, prev any, cols map[string]bool) TableDiff {
	cv, pv := reflect.ValueOf(cur), reflect.ValueOf(prev)
	fields, newCols := comparedFields(cv.Type().Elem(), cols)
	td := TableDiff{Table: name, Previous: pv.Len(), Current: cv.Len(), NewColumns: newCols}
	before := make(map[int64]uint64, pv.Len())
	for i := 0; i < pv.Len(); i++ {
		r := pv.Index(i)
		before[r.Field(0).Int()] = fingerprint(r, fields)
	}
	seen := make(map[int64]bool, cv.Len())
	for i := 0; i < cv.Len(); i++ {
		r := cv.Index(i)
		id := r.Field(0).Int()
		seen[id] = true
		old, ok := before[id]
		switch {
		case !ok:
			td.Added++
		case old != fingerprint(r, fields):
			td.Changed++
		default:
			td.Unchanged++
		}
	}
	for id := range before {
		if !seen[id] {
			td.Removed++
		}
	}
	return td
}

// column is a struct field's Parquet column name.
func column(f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("parquet"), ",")
	return name
}

func comparedFields(t reflect.Type, cols map[string]bool) (idx []int, newCols []string) {
	for i := 0; i < t.NumField(); i++ {
		c := column(t.Field(i))
		if cols != nil && !cols[c] {
			newCols = append(newCols, c)
			continue
		}
		idx = append(idx, i)
	}
	return idx, newCols
}

func fingerprint(r reflect.Value, fields []int) uint64 {
	h := fnv.New64a()
	for _, i := range fields {
		b, _ := json.Marshal(r.Field(i).Interface())
		h.Write(b)
		h.Write([]byte{0})
	}
	return h.Sum64()
}

// Markdown is the diff as a table for the release notes and the step summary.
func (d ReleaseDiff) Markdown() string {
	var b strings.Builder
	if d.Previous == "" {
		b.WriteString("Release diff: none, this is the first release.\n")
		return b.String()
	}
	fmt.Fprintf(&b, "Release diff against `%s` (%d changelog lines upstream):\n\n", d.Previous, d.ChangelogEntries)
	b.WriteString("| table | previous | now | added | removed | changed | unchanged | changed+removed | limit |\n|---|---:|---:|---:|---:|---:|---:|---:|---:|\n")
	for _, t := range d.Tables {
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d | %d | %d | %.1f%% | %.1f%% |\n", t.Table, t.Previous, t.Current, t.Added, t.Removed, t.Changed, t.Unchanged, t.ChurnPercent, t.ChurnLimitPercent)
	}
	var newCols []string
	for _, t := range d.Tables {
		for _, c := range t.NewColumns {
			newCols = append(newCols, t.Table+"."+c)
		}
	}
	if len(newCols) > 0 {
		sort.Strings(newCols)
		fmt.Fprintf(&b, "\nNot compared (new since %s): %s\n", d.Previous, strings.Join(newCols, ", "))
	}
	if !d.OK() {
		b.WriteString("\n**Failed:** " + strings.Join(d.Failures, "; ") + "\n")
	}
	return b.String()
}

// Encode is diff.json.
func (d ReleaseDiff) Encode() ([]byte, error) {
	b, err := json.MarshalIndent(d, "", "  ")
	return append(b, '\n'), err
}
