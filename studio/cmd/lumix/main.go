// Command lumix builds Studio's offline creator library from a local export.
// Run from the repository root: go run ./studio/cmd/lumix <catalog-directory> <zh-CN-directory>
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"hash/fnv"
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
	if len(os.Args) != 3 {
		log.Fatal("usage: lumix <catalog-directory> <zh-CN-directory> | lumix cinema <cube-directory>")
	}
	photos, err := photoSamples()
	if err == nil {
		if os.Args[1] == "cinema" {
			err = buildCinema(os.Args[2], photos)
		} else {
			err = build(os.Args[1], os.Args[2], photos)
		}
	}
	if err != nil {
		log.Fatal(err)
	}
}

func build(root, chineseNotes string, photos [][3]int) error {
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
	// Record only the previous published ID so existing cards keep their
	// selections and separate video grades when the grid changes.
	old, err := film.Community()
	if err != nil {
		return err
	}
	previous := map[string]film.CreatorLook{}
	for _, item := range old {
		previous[item.Code] = item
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
		v, err := bake(path, "", photos)
		if err != nil {
			return err
		}

		if c.Style != v.Base {
			return fmt.Errorf("%s: expected %s, got %s", path, c.Style, v.Base)
		}
		c.Title, c.Creator = strings.TrimSpace(c.Title), strings.TrimSpace(c.Creator)
		// The English export includes the original overview. Match the zh-CN
		// detail export by stable code, e.g. lut_0168.txt.
		zh, err := os.ReadFile(filepath.Join(chineseNotes, c.Code+".txt"))
		if err != nil {
			return err
		}
		c.Overview = strings.TrimSpace(c.Overview)
		c.OverviewZH = strings.TrimSpace(string(zh))
		c.Table = v.Custom.Table
		if prior, ok := previous[c.Code]; ok {
			c.PreviousID = prior.PreviousID
			if prior.PreviousID == 0 && !bytes.Equal(prior.Table, c.Table) {
				r, _ := prior.LUT().CameraRecord()
				h := fnv.New32a()
				h.Write(r.Pack())
				c.PreviousID = h.Sum32()
			}
		}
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

// Group by the creator's primary use, independently of the input Photo Style.
// Reserve Night for low-light shooting and Mono for monochrome output.
// New entries go to Everyday until curated.
func category(code string) film.LUTCategory {
	id, _ := strconv.Atoi(strings.TrimPrefix(code, "lut_"))
	switch id {
	case 22, 26, 42, 57, 59, 60, 72, 112, 116, 128, 174, 184, 187, 190, 194, 195:
		return film.Portrait
	case 5, 7, 10, 11, 12, 13, 28, 31, 45, 55, 62, 76, 79, 103, 104,
		121, 122, 123, 150, 152, 164, 167, 175, 189, 201, 203, 205, 206, 207:
		return film.Landscape
	case 23, 24, 65, 84, 85, 99, 105, 151, 153, 165, 176, 196, 204:
		return film.Mono
	case 14, 15, 30, 39, 70, 71, 114, 154, 161, 170:
		return film.Night
	case 1, 2, 4, 8, 9, 17, 18, 19, 20, 27, 29, 35, 37, 43, 44,
		48, 49, 50, 51, 53, 54, 63, 64, 83, 97, 100, 101, 102, 110,
		111, 113, 117, 124, 127, 130, 131, 132, 133, 134, 135, 137, 138,
		139, 141, 142, 143, 144, 145, 171, 172, 180, 182, 186, 191, 193,
		198, 199, 209:
		return film.Cinematic
	case 6, 21, 32, 34, 36, 38, 40, 46, 58, 66, 67, 68, 69, 77,
		80, 81, 82, 88, 89, 90, 98, 107, 109, 125, 126, 129, 140, 155,
		169, 181:
		return film.Creative
	default:
		return film.Everyday
	}
}
