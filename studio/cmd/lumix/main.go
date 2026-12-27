// Command lumix builds Studio's offline creator library from a local export.
// Run from the repository root: go run ./studio/cmd/lumix <catalog-directory>
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/internal/fileio"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: lumix <catalog-directory>")
	}
	if err := build(os.Args[1]); err != nil {
		log.Fatal(err)
	}
}

func build(root string) error {
	data, err := os.ReadFile(filepath.Join(root, "catalog.json"))
	if err != nil {
		return err
	}
	var catalog []film.CreatorLook
	if err = json.Unmarshal(data, &catalog); err != nil {
		return err
	}
	// Match stable IDs. Titles and filenames may differ between exports.
	files := map[string]string{}
	err = filepath.WalkDir(filepath.Join(root, "luts"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.EqualFold(filepath.Ext(path), ".cube") {
			code, _, _ := strings.Cut(filepath.Base(filepath.Dir(path)), " - ")
			files[code] = path
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(catalog) == 0 {
		return film.ErrEmpty
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	compatible := 0
	for i := range catalog {
		c := &catalog[i]
		path := files[c.Code]
		if path == "" {
			return fmt.Errorf("missing .cube for %s", c.Code)
		}
		list, err := film.Import([]string{path})
		if err != nil {
			return err
		}
		v := list[0]
		if c.Style != v.Base {
			return fmt.Errorf("%s: expected %s, got %s", path, c.Style, v.Base)
		}
		c.Title, c.Creator = strings.TrimSpace(c.Title), strings.TrimSpace(c.Creator)
		c.Table = v.Custom.Table
		c.Group = category(c.Code)
		if v.Adapted() {
			compatible++
		}
	}
	index, err := z.Create("catalog.json")
	if err != nil {
		return err
	}
	if err = json.NewEncoder(index).Encode(catalog); err != nil {
		return err
	}
	if err = z.Close(); err != nil {
		return err
	}
	const output = "studio/assets/lumix.zip"
	if err = fileio.WriteFile(output, buf.Bytes()); err != nil {
		return err
	}
	fmt.Printf("%s: %d looks (%d with auto-switch), %.1f MiB\n", output, len(catalog), compatible, float64(buf.Len())/(1<<20))
	return nil
}

// Editorial camera groups, independent of the creator's input Photo Style.
// New entries go to Everyday until curated.
func category(code string) film.LUTCategory {
	id, _ := strconv.Atoi(strings.TrimPrefix(code, "lut_"))
	switch id {
	case 23, 24, 50, 51, 65, 99, 105, 126, 151, 153, 165, 176, 196, 204:
		return film.Mono
	case 14, 15, 16, 30, 39, 82, 114, 154, 161, 170, 189:
		return film.Night
	case 1, 2, 4, 8, 9, 17, 18, 19, 20, 27, 29, 37, 43, 44,
		48, 49, 63, 64, 83, 97, 100, 101, 102, 110, 111, 113, 117, 119,
		124, 130, 131, 132, 133, 134, 135, 137, 138, 142, 143, 144, 145, 156,
		158, 159, 160, 186, 199, 209:
		return film.Cinematic
	case 6, 7, 21, 25, 32, 34, 35, 36, 38, 40, 46, 53, 54, 58,
		66, 67, 68, 69, 70, 71, 77, 80, 81, 84, 85, 88, 89, 90,
		96, 98, 107, 109, 125, 127, 129, 140, 141, 155, 171, 172, 181, 182,
		194, 195, 197, 198:
		return film.Creative
	default:
		return film.Everyday
	}
}
