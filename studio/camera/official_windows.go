package camera

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// An official upgrade never builds a loader or a restore package.
type OfficialFirmware struct{ data []byte }

var ErrUpdatePresent = errors.New("another firmware file is present on the card")

func officialSpec() PackageSpec {
	return PackageSpec{Kind: packageOfficial, Size: OfficialV15Size, SHA256: OfficialV15SHA256}
}

func ReadOfficialFirmware(path string) (*OfficialFirmware, error) {
	data, err := readOfficialFirmwareBytes(path)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	if len(data) != OfficialV15Size || hex.EncodeToString(sum[:]) != OfficialV15SHA256 {
		return nil, ErrInvalid
	}
	return &OfficialFirmware{data}, nil
}

func (fw *OfficialFirmware) Stage(detect Detector, card Volume, report func(Progress)) error {
	if fw == nil || len(fw.data) != OfficialV15Size {
		return ErrInvalid
	}
	if card.ReadOnly {
		return ErrReadOnly
	}
	if err := detect.check(card); err != nil {
		return err
	}
	if err := checkCameraCardRoot(card.Root); err != nil {
		return err
	}
	entries, err := os.ReadDir(card.Root)
	if err != nil {
		return err
	}
	for _, e := range entries {
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".bin", ".lin":
			return ErrUpdatePresent
		}
	}
	return stageFromReader(detect, card, bytes.NewReader(fw.data), officialSpec(), report, moveOfficial)
}

func CleanOfficialPackage(detect Detector, card Volume) error {
	return cleanVerifiedPackage(detect, card, officialSpec())
}
