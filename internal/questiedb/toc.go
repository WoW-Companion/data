// Package questiedb decodes the Forever flavor of QuestieDB's published releases
// (https://github.com/Questie/QuestieDB) into normalized tables.
//
// QuestieDB is GPLv3. Everything this package writes from its data is a separate release with its
// own licence, never part of the CC BY-SA dataset (docs/questie.md). The decoder is our own: it
// reads the generated TOC's rows and the data tables of the release as text and never runs or copies
// Questie's Lua.
package questiedb

import (
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// The contracts this decoder reads (the TOC's X-Contract-Version). Upstream's contract number is
// the version of its Lua consumer API (GetLibQuestieDB), not of the baked storage: contract 6 added
// an API and a deprecation layer and left the TOC rows as they were. So the number does not gate
// the decode. MinContract is the oldest contract read (older ones refuse with ErrContract);
// NewestKnownContract is the newest one checked by hand. A newer contract is decoded and published
// only when every check and the release diff pass, and is recorded as not known (contract_known:
// false). A real storage change fails through the decoder's own ErrFormat errors.
const (
	MinContract         = 4
	NewestKnownContract = 6
)

// ErrFormat means the release is not in a format this decoder understands. A scheduled build that
// meets it fails and publishes nothing.
var ErrFormat = errors.New("QuestieDB format not recognised")

// ErrContract is the case of ErrFormat where the contract number is below MinContract.
var ErrContract = fmt.Errorf("%w: unsupported contract", ErrFormat)

// ContractKnown reports whether contract n is one this decoder was checked against.
func ContractKnown(n int) bool { return n >= MinContract && n <= NewestKnownContract }

var (
	// entityLine is the first entity row of a baked TOC ("## X-Quest-12-S: ..."): the header ends there.
	entityLine = regexp.MustCompile(`^##\s*X-(Quest|Npc|Item|Object)-\d`)
	tocField   = regexp.MustCompile(`^##\s*([A-Za-z-]+):\s*(\S.*?)\s*$`)
)

// Header is a TOC's "## Key: value" lines, down to the first entity row.
type Header map[string]string

// ReadHeader reads the header of a baked TOC.
func ReadHeader(r io.Reader) (Header, error) {
	h := Header{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<16), 16<<20)
	for sc.Scan() {
		l := sc.Text()
		if entityLine.MatchString(l) {
			break
		}
		if m := tocField.FindStringSubmatch(l); m != nil {
			h[m[1]] = m[2]
		}
	}
	return h, sc.Err()
}

// Contract checks that the header describes a generated Forever build this decoder reads, and
// returns its contract number. A contract above NewestKnownContract is returned without an error:
// the caller decodes it and lets the checks decide (ContractKnown).
func (h Header) Contract() (int, error) {
	if h["X-Mode"] != "baked" {
		return 0, fmt.Errorf("%w: not a generated (baked) build (X-Mode %q)", ErrFormat, h["X-Mode"])
	}
	if !strings.EqualFold(h["X-Flavor"], "Forever") {
		return 0, fmt.Errorf("%w: flavor %q, expected Forever", ErrFormat, h["X-Flavor"])
	}
	n, err := strconv.Atoi(h["X-Contract-Version"])
	if err != nil {
		return 0, fmt.Errorf("%w: no storage contract number (X-Contract-Version %q)", ErrFormat, h["X-Contract-Version"])
	}
	if n < MinContract {
		return n, fmt.Errorf("%w %d (this decoder reads contracts from %d up)", ErrContract, n, MinContract)
	}
	return n, nil
}

// parseLine splits "## X-<Type>-<id>-<field>[-<chunk>]: <value>". chunk is 0 for a whole value and
// the 1-based part number for one piece of a long value, which a "~N~" head line announces.
func parseLine(l string) (typ string, id int, field string, chunk int, val string, ok bool) {
	colon := strings.Index(l, ": ")
	if !strings.HasPrefix(l, "## X-") || colon < 0 {
		return
	}
	parts := strings.Split(l[5:colon], "-")
	if len(parts) != 3 && len(parts) != 4 {
		return
	}
	id, err := strconv.Atoi(parts[1])
	if err != nil {
		return
	}
	if len(parts) == 4 {
		if chunk, err = strconv.Atoi(parts[3]); err != nil || chunk < 1 {
			return
		}
	}
	return parts[0], id, parts[2], chunk, l[colon+2:], true
}

func decodeField(val string) (any, error) {
	raw, err := base64.StdEncoding.DecodeString(val)
	if err != nil {
		return nil, err
	}
	return decodeCBOR(raw)
}

// Row is one entity: its decoded fields by field number ("S" holds the scalars).
type Row map[string]any

// hasScalars reports whether the row has its scalar field.
func (r Row) hasScalars() bool {
	switch r["S"].(type) {
	case map[any]any, []any:
		return true
	}
	return false
}

// scalar returns scalar field n. A row stores its scalars as a map of the filled fields or, when
// most are filled, as a positional list (field 1 first) with nulls for the empty ones.
func (r Row) scalar(n int64) any {
	switch s := r["S"].(type) {
	case map[any]any:
		return s[n]
	case []any:
		if n >= 1 && int(n) <= len(s) {
			return s[n-1]
		}
	}
	return nil
}

// Rows holds the decoded rows by entity type ("Quest", "Npc", "Object", "Item") and id.
type Rows map[string]map[int]Row

// maxChunks bounds the parts of one long value.
const maxChunks = 4096

// ReadRows decodes the entity rows of a baked TOC. Only fields in wanted[type] are decoded. It
// returns how many values decoded and how many did not (bad base64 or CBOR, or a chunked value
// with parts missing).
func ReadRows(r io.Reader, wanted map[string]map[string]bool) (rows Rows, good, bad int, err error) {
	rows = Rows{"Quest": {}, "Npc": {}, "Object": {}, "Item": {}}
	type key struct {
		typ   string
		id    int
		field string
	}
	type split struct {
		n     int // parts the head announced; 0 until it is seen
		parts map[int]string
	}
	pending := map[key]*split{}
	store := func(k key, val string) {
		v, err := decodeField(val)
		if err != nil {
			bad++
			return
		}
		good++
		tbl := rows[k.typ]
		if tbl[k.id] == nil {
			tbl[k.id] = Row{}
		}
		tbl[k.id][k.field] = v
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		typ, id, field, chunk, val, ok := parseLine(sc.Text())
		if !ok || !wanted[typ][field] {
			continue
		}
		k := key{typ, id, field}
		switch {
		case chunk > 0:
			if chunk > maxChunks {
				bad++
				continue
			}
			s := pending[k]
			if s == nil {
				s = &split{parts: map[int]string{}}
				pending[k] = s
			}
			s.parts[chunk] = val
		case strings.HasPrefix(val, "~") && strings.HasSuffix(val, "~"):
			n, err := strconv.Atoi(strings.Trim(val, "~"))
			if err != nil || n < 1 || n > maxChunks {
				bad++
				continue
			}
			s := pending[k]
			if s == nil {
				s = &split{parts: map[int]string{}}
				pending[k] = s
			}
			s.n = n
		default:
			store(k, val)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, 0, 0, err
	}
	for k, s := range pending {
		var b strings.Builder
		complete := s.n > 0 && len(s.parts) == s.n
		for i := 1; complete && i <= s.n; i++ {
			p, ok := s.parts[i]
			if !ok {
				complete = false
			}
			b.WriteString(p)
		}
		if !complete {
			bad++
			continue
		}
		store(k, b.String())
	}
	return rows, good, bad, nil
}
