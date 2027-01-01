package film

import (
	"archive/zip"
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

// A camera export may include the same film scans as the built-in library.
var embeddedTables = sync.OnceValues(func() (map[string]bool, error) {
	tables := map[string]bool{}
	records, err := filmPack()
	if err != nil {
		return nil, err
	}
	for _, r := range records {
		tables[string(r.table)] = true
	}
	return tables, nil
})

// One import is atomic. Never extract archive paths to disk.
func Import(paths []string) ([]LUT, error) {
	var batch []LUT
	budget := int64(maxInput)
	for _, path := range paths {
		items, err := readPath(path, &budget, MaxLibraryItems-len(batch))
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
			// The official bundle also contains HDR and cinema display transforms.
			if strings.HasPrefix(file.Name, "ARRI_LogC3_v1-2-1_LUT_Package/LUTs/") && arri709(filepath.Base(file.Name)) == "" {
				continue
			}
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
			if v.base != 0 || !embedded[string(v.table)] {
				items = append(items, v.asLUT())
			}
		}
		return items, nil
	default:
		return nil, ErrInvalid
	}
}
