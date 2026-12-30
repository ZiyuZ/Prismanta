package release

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ZiyuZ/Prismanta/studio/internal/fileio"
)

//go:embed VERSION
var versionText string

var Version = strings.TrimSpace(versionText)

const File = "G100DLDR.BIN"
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

var buildID = regexp.MustCompile(`^[0-9a-f]{8}$`)

// FirmwareBase removes only our local build metadata. A source hash
// identifies a build but has no ordering within a release.
func FirmwareBase(v string) string {
	base, id, ok := strings.Cut(v, "+dev.")
	if ok && buildID.MatchString(id) && ValidFirmwareVersion(base) {
		return base
	}
	return v
}

func Newer(a, b string) bool {
	return slices.Compare(version(FirmwareBase(a)), version(FirmwareBase(b))) > 0
}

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
	// Development builds append an ID after the compatibility markers.
	marker := []byte("\x00PRISM:DEV1:")
	if _, dev, found := bytes.Cut(rest, marker); found {
		id, extra, terminated := bytes.Cut(dev, []byte{0})
		if !terminated || !buildID.Match(id) || bytes.Contains(extra, marker[1:]) {
			return ""
		}
		return string(name) + "+dev." + string(id)
	}
	return string(name)
}
func BundledFirmware(dir string) ([]byte, error) {
	b, v, err := readImage(filepath.Join(dir, File))
	if err != nil {
		return nil, err
	}
	// A development build can be replaced while Studio is open. A version
	// string alone can be present before the PMFT footer has been copied.
	if FirmwareBase(v) != v {
		n := len(b) - 16
		if n < 8 || string(b[n:n+4]) != "PMFT" || int(binary.LittleEndian.Uint32(b[n+4:])) != n ||
			binary.LittleEndian.Uint32(b[n+8:]) != crc32.ChecksumIEEE(b[:n]) {
			return nil, ErrImage
		}
	}
	return b, nil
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
