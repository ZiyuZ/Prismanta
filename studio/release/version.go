package release

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ZiyuZ/Prismanta/studio/internal/fileio"
)

const Studio = "0.2.0-beta.1"
const File = "G100DLDR.BIN"
const Cache = ".prismanta-firmware"
const MaxImageSize = 0x70000 // G100D loader region.

var versionRE = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})(?:-(alpha|beta|rc)\.(0|[1-9][0-9]{0,5}))?$`)

func version(v string) []int {
	m := versionRE.FindStringSubmatch(v)
	if m == nil {
		return nil
	}
	var result []int
	for _, s := range m[1:] {
		n, _ := strconv.Atoi(s)
		if i := slices.Index([]string{"alpha", "beta", "rc", ""}, s); i >= 0 {
			n = i
		}
		result = append(result, n)
	}
	return result
}
func Newer(a, b string) bool { return slices.Compare(version(a), version(b)) > 0 }

var ErrImage = errors.New("invalid G100D Prismanta firmware")

func ValidFirmwareVersion(s string) bool { return version(s) != nil && !strings.Contains(s, "-") }
func Firmware(data []byte) string {
	if len(data) > MaxImageSize || !bytes.HasPrefix(data, []byte("G100")) {
		return ""
	}
	prefix := []byte("Prismanta v")
	_, tail, ok := bytes.Cut(data, prefix)
	if !ok {
		return ""
	}
	name, rest, ok := bytes.Cut(tail, []byte{0})
	if !ok || !bytes.HasPrefix(rest, []byte("PRISM:LIB3\x00")) || !ValidFirmwareVersion(string(name)) || bytes.Contains(rest, prefix) {
		return ""
	}
	return string(name)
}
func Preferred(dir string) ([]byte, error) {
	var best []byte
	var bestVersion string
	for _, path := range []string{filepath.Join(dir, File), filepath.Join(dir, Cache, File)} {
		if b, v, err := readImage(path); err == nil && Newer(v, bestVersion) {
			best, bestVersion = b, v
		}
	}
	if best == nil {
		return nil, ErrImage
	}
	return best, nil
}
func ReadFirmware(path string) ([]byte, error) {
	b, _, err := readImage(path)
	return b, err
}
func readImage(path string) ([]byte, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	b, err := fileio.ReadLimit(f, MaxImageSize, ErrImage)
	if err != nil {
		return nil, "", err
	}
	v := Firmware(b)
	if v == "" {
		return nil, "", ErrImage
	}
	return b, v, nil
}
