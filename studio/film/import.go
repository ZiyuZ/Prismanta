package film

import (
	"archive/zip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const maxInput = 128 << 20

var (
	ErrInvalid  = errors.New("invalid LUT")
	ErrEmpty    = errors.New("no .cube files")
	ErrTooLarge = errors.New("LUT import exceeds limit")
)

// Source packs include alternate film scans and calibration charts.
var embeddedTables = sync.OnceValues(func() (map[[32]byte]bool, error) {
	hashes := map[[32]byte]bool{}
	for _, load := range []func() ([]Record, error){lutPack, filmPack} {
		records, err := load()
		if err != nil {
			return nil, err
		}
		for _, r := range records {
			hashes[sha256.Sum256(r.table)] = true
		}
	}
	builtins, err := defaultLooks()
	if err != nil {
		return nil, err
	}
	for _, v := range builtins {
		hashes[v.key()] = true
	}
	return hashes, nil
})

// One import is atomic. Never extract archive paths to disk.
func Import(paths []string) ([]LUT, error) {
	var batch []LUT
	budget := int64(maxInput)
	for _, path := range paths {
		items, err := readPath(path, &budget, maxItems-len(batch))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		batch = append(batch, items...)
	}
	return batch, nil
}

func readPath(path string, budget *int64, limit int) ([]LUT, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || limit <= 0 {
		return nil, ErrTooLarge
	}
	if strings.EqualFold(filepath.Ext(path), ".zip") {
		if info.Size() > maxInput {
			return nil, ErrTooLarge
		}
		archive, err := zip.NewReader(f, info.Size())
		if err != nil {
			return nil, ErrInvalid
		}
		var items []LUT
		for _, file := range archive.File {
			if !strings.EqualFold(filepath.Ext(file.Name), ".cube") || strings.HasPrefix(file.Name, "__MACOSX/") || strings.HasPrefix(filepath.Base(file.Name), "._") {
				continue
			}
			if file.UncompressedSize64 > uint64(*budget) || len(items) >= limit {
				return nil, ErrTooLarge
			}
			input, err := file.Open()
			if err != nil {
				return nil, ErrInvalid
			}
			lut, err := readCube(file.Name, io.LimitReader(input, *budget+1))
			input.Close()
			if err != nil {
				return nil, fmt.Errorf("%s: %w", filepath.Base(file.Name), err)
			}
			*budget -= int64(file.UncompressedSize64)
			items = append(items, lut)
		}
		if len(items) == 0 {
			return nil, ErrEmpty
		}
		return items, nil
	}
	if info.Size() > *budget {
		return nil, ErrTooLarge
	}
	*budget -= info.Size()
	input := io.LimitReader(f, info.Size()+1)
	switch strings.ToLower(filepath.Ext(path)) {
	case ".cube":
		v, err := readCube(path, input)
		if err != nil {
			return nil, err
		}
		return []LUT{v}, nil
	case ".bin", ".nlut":
		if info.Size() > int64(8+size*limit) {
			return nil, ErrTooLarge
		}
		data, err := io.ReadAll(input)
		if err != nil {
			return nil, err
		}
		records, err := decodePack(path, data)
		if err != nil {
			return nil, ErrInvalid
		}
		embedded, err := embeddedTables()
		if err != nil {
			return nil, err
		}
		var items []LUT
		for _, v := range records {
			if !embedded[sha256.Sum256(v.table)] {
				item := custom(v.Name, v.table, v.group == 0x8b)
				if !item.VLog {
					item.Custom.Group = v.group
				}
				items = append(items, item)
			}
		}
		return items, nil
	default:
		return nil, ErrInvalid
	}
}
