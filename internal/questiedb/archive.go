package questiedb

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/parquet-go/parquet-go"
)

// maxArchive bounds the unpacked size of a published release we read back (the real one is
// about 10 MB).
const maxArchive = 512 << 20

// ReadArchive reads the tables of a published questie-forever-<version>.tar.zst back into a
// Dataset, for the release diff, with the columns each table's file has.
func ReadArchive(b []byte) (*Dataset, Columns, error) {
	zr, err := zstd.NewReader(bytes.NewReader(b), zstd.WithDecoderMaxMemory(maxArchive))
	if err != nil {
		return nil, nil, err
	}
	defer zr.Close()
	files := map[string][]byte{}
	tr := tar.NewReader(io.LimitReader(zr, maxArchive))
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("previous release archive: %w", err)
		}
		name := path.Base(h.Name)
		if h.Typeflag != tar.TypeReg || !strings.HasSuffix(name, ".parquet") {
			continue
		}
		if files[name], err = io.ReadAll(tr); err != nil {
			return nil, nil, err
		}
	}
	d := &Dataset{}
	cols := Columns{}
	var errs []error
	errs = append(errs, readTable(files, "quests", &d.Quests, cols), readTable(files, "npcs", &d.NPCs, cols),
		readTable(files, "objects", &d.Objects, cols), readTable(files, "items", &d.Items, cols), readTable(files, "areas", &d.Areas, cols))
	if err := errors.Join(errs...); err != nil {
		return nil, nil, fmt.Errorf("previous release archive: %w", err)
	}
	return d, cols, nil
}

func readTable[T any](files map[string][]byte, name string, out *[]T, cols Columns) error {
	b, ok := files[name+".parquet"]
	if !ok {
		return fmt.Errorf("no %s.parquet", name)
	}
	f, err := parquet.OpenFile(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return fmt.Errorf("%s.parquet: %w", name, err)
	}
	have := map[string]bool{}
	for _, field := range f.Schema().Fields() {
		have[field.Name()] = true
	}
	cols[name] = have
	rows, err := parquet.Read[T](bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return fmt.Errorf("%s.parquet: %w", name, err)
	}
	*out = rows
	return nil
}
