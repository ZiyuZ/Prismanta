package camera

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	keyWords      = 32
	loaderHdrSize = 32
	loaderMagic   = 0x4C4D5250 // 'PRML'
	// Thumb-2 BL 0x04C4CB16 -> 0x0533F0A0 (Prismanta Loader v1 entry)
	persistentHookWord = 0xF2C3F2F2 // little-endian halfwords: 0xF2F2, 0xF2C3
	updatePackageName  = "G100DV15.bin"
)

// PackageKind distinguishes the original Panasonic update from locally prepared packages.
type PackageKind string

const (
	PackageLoader   PackageKind = "loader"
	PackageRestore  PackageKind = "restore"
	packageOfficial PackageKind = "official"
)

// PackageSpec pins the exact size and SHA-256 of a verified MC3231 UPD package.
type PackageSpec struct {
	Kind    PackageKind
	Version uint16
	Size    int64
	SHA256  string
}

var panasonicPublicKey = mustDecodeHex(
	"5adc5581e104951f2ab558ee6781be92328021c160742b6c06cf3e71fdfafbe9" +
		"fa0319cedb15aba6116f8d817f0e9666f50a4a81fadddfce727f7fc58d6014cc",
)

func mustDecodeHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 64 {
		panic("invalid public key hex")
	}
	return b
}

type BodyInstallKind string

const (
	BodyUnknown    BodyInstallKind = "unknown"
	BodyStock      BodyInstallKind = "stock"
	BodyRAMTrial   BodyInstallKind = "ram_trial"
	BodyKeyOnly    BodyInstallKind = "key_only"
	BodyPersistent BodyInstallKind = "persistent"
	BodyForeign    BodyInstallKind = "foreign"
)

type BodyState struct {
	Kind          BodyInstallKind
	StockVersion  uint16
	LoaderVersion uint16
	LoaderFlags   uint16
	LoaderCalls   uint32
	LoaderStatus  uint32
	KeyState      string // "stock", "prismanta", "partial", "foreign"
	HookState     string // "stock", "ram_trial", "persistent", "foreign"
}

// CanFactoryRestore reports whether this camera can run the signed restore
// package via the stock PLAYBACK updater to return to stock V1.5.
func (b BodyState) CanFactoryRestore() bool {
	return b.StockVersion == 0x0150 && (b.Kind == BodyPersistent || b.Kind == BodyKeyOnly)
}

// NeedsKeyStaging reports whether the camera still holds the stock verifier
// key and requires RAM public-key staging before running the loader package.
func (b BodyState) NeedsKeyStaging() bool {
	return b.StockVersion == 0x0150 && (b.KeyState == "stock" || b.KeyState == "partial")
}

func classifyKey(cur, targetKey []byte) (todo []int, state string, err error) {
	if len(cur) < 64 {
		return nil, "foreign", ErrActivation
	}
	if bytes.Equal(cur[:64], panasonicPublicKey) {
		todo = make([]int, keyWords)
		for i := range keyWords {
			todo[i] = i
		}
		return todo, "stock", nil
	}
	if len(targetKey) != 64 {
		return nil, "custom", nil
	}
	if bytes.Equal(cur[:64], targetKey) {
		return nil, "prismanta", nil
	}
	for i := range keyWords {
		got := le.Uint16(cur[i*2:])
		stock := le.Uint16(panasonicPublicKey[i*2:])
		want := le.Uint16(targetKey[i*2:])
		if got != stock && got != want {
			return nil, "foreign", ErrActivation
		}
		if got != want {
			todo = append(todo, i)
		}
	}
	return todo, "partial", nil
}

func (s *session) writeKeySlot(i int, targetKey []byte) error {
	if i < 0 || i >= keyWords || len(targetKey) != 64 {
		return ErrActivation
	}
	frame := make([]byte, 16)
	frame[0], frame[3] = 8, 0x9c
	le.PutUint32(frame[4:], uint32(keyBase+2*i))
	le.PutUint16(frame[8:], le.Uint16(targetKey[2*i:]))
	_, err := s.exchange(frame)
	return err
}

func runInspectBody(device transport, pause func(time.Duration), targetKey []byte) (BodyState, error) {
	s := session{transport: device, stageDelay: stageDelay, pause: pause}
	for _, anchor := range []uint32{0x04b181e2, 0x04b60000} {
		if err := s.checkAnchor(anchor); err != nil {
			return BodyState{Kind: BodyUnknown}, err
		}
		pause(writeDelay)
	}
	keyBlk, err := s.block(keyBase)
	if err != nil {
		return BodyState{Kind: BodyUnknown}, err
	}
	pause(writeDelay)
	mountBlk, err := s.block(mountBase)
	if err != nil {
		return BodyState{Kind: BodyUnknown}, err
	}
	pause(writeDelay)
	ldrBlk, err := s.block(loaderBase)
	if err != nil {
		return BodyState{Kind: BodyUnknown}, err
	}

	st := BodyState{StockVersion: 0x0150}
	_, st.KeyState, _ = classifyKey(keyBlk, targetKey)

	hookWord := le.Uint32(mountBlk[:4])
	ramHookWord := uint32(installation[stageWords]) | uint32(installation[stageWords+1])<<16
	switch hookWord {
	case 0xf9edf7ff:
		st.HookState = "stock"
	case ramHookWord:
		st.HookState = "ram_trial"
	case persistentHookWord:
		st.HookState = "persistent"
	default:
		st.HookState = fmt.Sprintf("foreign(0x%08x)", hookWord)
	}

	if len(ldrBlk) >= loaderHdrSize && le.Uint32(ldrBlk[:4]) == loaderMagic {
		st.LoaderVersion = le.Uint16(ldrBlk[4:6])
		st.LoaderFlags = le.Uint16(ldrBlk[6:8])
		st.LoaderCalls = le.Uint32(ldrBlk[12:16])
		st.LoaderStatus = le.Uint32(ldrBlk[16:20])
	}

	switch {
	case (st.KeyState == "prismanta" || st.KeyState == "custom") && st.HookState == "persistent" && st.LoaderVersion > 0:
		st.Kind = BodyPersistent
	case st.KeyState == "prismanta" && st.HookState == "stock":
		st.Kind = BodyKeyOnly
	case st.KeyState == "stock" && st.HookState == "ram_trial":
		st.Kind = BodyRAMTrial
	case st.KeyState == "stock" && st.HookState == "stock":
		st.Kind = BodyStock
	default:
		st.Kind = BodyForeign
	}
	return st, nil
}

func diffKeySlots(cur, targetKey []byte) ([]int, error) {
	if len(cur) < 64 || len(targetKey) != 64 {
		return nil, ErrActivation
	}
	var todo []int
	for i := range keyWords {
		if le.Uint16(cur[i*2:]) != le.Uint16(targetKey[i*2:]) {
			todo = append(todo, i)
		}
	}
	return todo, nil
}

func runStagePublicKey(device transport, pause func(time.Duration), targetKey []byte, report func(Progress)) (Activation, error) {
	return stagePublicKey(device, pause, targetKey, false, report)
}

func runStagePublicKeyForRestore(device transport, pause func(time.Duration), targetKey []byte, report func(Progress)) (Activation, error) {
	return stagePublicKey(device, pause, targetKey, true, report)
}

func stagePublicKey(device transport, pause func(time.Duration), targetKey []byte, allowForeign bool, report func(Progress)) (Activation, error) {
	if len(targetKey) != 64 {
		return Activation{}, ErrActivation
	}
	s := session{transport: device, stageDelay: stageDelay, pause: pause}
	for _, anchor := range []uint32{0x04b181e2, 0x04b60000} {
		if err := s.checkAnchor(anchor); err != nil {
			return Activation{}, err
		}
		pause(writeDelay)
	}
	keyBlk, err := s.block(keyBase)
	if err != nil {
		return Activation{}, err
	}
	var todo []int
	if allowForeign {
		todo, err = diffKeySlots(keyBlk, targetKey)
	} else {
		todo, _, err = classifyKey(keyBlk, targetKey)
	}
	if err != nil {
		return Activation{}, err
	}
	if len(todo) == 0 {
		return Activation{State: Installed, Progress: Progress{keyWords, keyWords}}, nil
	}
	done := keyWords - len(todo)
	pause(writeDelay)
	for j, idx := range todo {
		if err = s.writeKeySlot(idx, targetKey); err != nil {
			return Activation{State: Interrupted}, fmt.Errorf("key word %d/%d: %w", idx+1, keyWords, err)
		}
		if report != nil {
			report(Progress{done + j + 1, keyWords})
		}
		pause(writeDelay)
	}
	keyBlk, err = s.block(keyBase)
	if err != nil {
		return Activation{State: Interrupted}, err
	}
	var left []int
	if allowForeign {
		left, err = diffKeySlots(keyBlk, targetKey)
	} else {
		left, _, err = classifyKey(keyBlk, targetKey)
	}
	if err != nil {
		return Activation{}, err
	}
	if len(left) != 0 {
		return Activation{State: Interrupted}, fmt.Errorf("verified %d/%d key words: %w", keyWords-len(left), keyWords, io.ErrUnexpectedEOF)
	}
	return Activation{State: Installed, Progress: Progress{keyWords, keyWords}}, nil
}

func sha256File(path string) (int64, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

// VerifyPackage checks that path matches the exact pinned size and SHA-256 of spec.
func VerifyPackage(path string, spec PackageSpec) error {
	if spec.Size <= 0 || len(spec.SHA256) != 64 {
		return ErrInvalid
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != spec.Size {
		return ErrInvalid
	}
	n, sum, err := sha256File(path)
	if err != nil {
		return err
	}
	if n != spec.Size || !strings.EqualFold(sum, spec.SHA256) {
		return ErrInvalid
	}
	return nil
}

func checkCameraCardRoot(rootPath string) error {
	dcim, err := os.Stat(filepath.Join(rootPath, "DCIM"))
	if err != nil || !dcim.IsDir() {
		return ErrTarget
	}
	entries, err := os.ReadDir(rootPath)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".upd") {
			return ErrInvalid
		}
	}
	return nil
}

// StagePackage verifies pkgPath against spec and atomically copies it to
// <target>/G100DV15.bin with full read-back SHA-256 verification.
func StagePackage(detect Detector, target Volume, pkgPath string, spec PackageSpec, report func(Progress)) error {
	if target.ReadOnly {
		return ErrReadOnly
	}
	if err := detect.check(target); err != nil {
		return err
	}
	if err := checkCameraCardRoot(target.Root); err != nil {
		return err
	}
	if err := VerifyPackage(pkgPath, spec); err != nil {
		return err
	}
	src, err := os.Open(pkgPath)
	if err != nil {
		return err
	}
	defer src.Close()

	return stageFromReader(detect, target, src, spec, report, os.Rename)
}

func stageFromReader(detect Detector, target Volume, src io.Reader, spec PackageSpec, report func(Progress), publish func(string, string) error) error {
	dstPath := filepath.Join(target.Root, updatePackageName)
	tmp, err := os.CreateTemp(target.Root, updatePackageName+".*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	const chunkBytes = 1024 * 1024
	totalChunks := max(1, int((spec.Size+chunkBytes-1)/chunkBytes))
	buf := make([]byte, chunkBytes)
	h := sha256.New()
	var copied int64
	doneChunks := 0
	for {
		n, rerr := src.Read(buf)
		if n > 0 {
			if _, werr := tmp.Write(buf[:n]); werr != nil {
				_ = tmp.Close()
				return werr
			}
			_, _ = h.Write(buf[:n])
			copied += int64(n)
			if next := min(totalChunks, int((copied+chunkBytes-1)/chunkBytes)); next > doneChunks {
				doneChunks = next
				if report != nil {
					report(Progress{Done: doneChunks, Total: totalChunks})
				}
			}
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			_ = tmp.Close()
			return rerr
		}
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if copied != spec.Size || !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), spec.SHA256) {
		return ErrInvalid
	}
	// Read back from the SD card to confirm physical storage integrity.
	if err := VerifyPackage(tmpPath, spec); err != nil {
		return err
	}
	if err := detect.check(target); err != nil {
		return err
	}
	if err := publish(tmpPath, dstPath); err != nil {
		return err
	}
	cleanup = false
	return detect.check(target)
}

// StageFactoryRestore archives any existing PRISM directory (removing FW.BIN so
// factory restore never depends on Prismanta firmware running) and stages the
// verified restore package (0x0152) at <target>/G100DV15.bin.
func StageFactoryRestore(detect Detector, target Volume, pkgPath string, spec PackageSpec, report func(Progress)) (string, error) {
	if target.ReadOnly {
		return "", ErrReadOnly
	}
	if err := detect.check(target); err != nil {
		return "", err
	}
	if err := checkCameraCardRoot(target.Root); err != nil {
		return "", err
	}
	if err := VerifyPackage(pkgPath, spec); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(target.Root)
	if err != nil {
		return "", err
	}
	defer root.Close()

	var archive string
	if info, err := root.Lstat("PRISM"); err == nil && info.IsDir() {
		archive = "PRISM-backup-" + time.Now().Format("20060102-150405")
		if _, err := root.Lstat(archive); !errors.Is(err, os.ErrNotExist) {
			if err == nil {
				err = os.ErrExist
			}
			return "", err
		}
		if err := root.Rename("PRISM", archive); err != nil {
			return "", err
		}
		if err := root.Remove(archive + "/FW.BIN"); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", errors.Join(err, root.Rename(archive, "PRISM"))
		}
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := StagePackage(detect, target, pkgPath, spec, report); err != nil {
		return archive, err
	}
	return archive, nil
}

// Use the original detector. A reader resolves a drive letter to a volume
// GUID, but the GUID itself is not a valid input to Reader.
func (d *Deployment) CleanStaged() error {
	if !d.StagedPackage || d.detect == nil {
		return ErrTarget
	}
	return CleanStagedPackage(d.detect, d.Target)
}

// A drive letter may change after a reboot. Bind cleanup to the original
// volume and restore package, then recheck the device after the long read.
func CleanRestorePackage(detect Detector, original Volume, spec PackageSpec) error {
	if spec.Kind != PackageRestore {
		return ErrTarget
	}
	return cleanVerifiedPackage(detect, original, spec)
}

func cleanVerifiedPackage(detect Detector, original Volume, spec PackageSpec) error {
	v, err := detect()
	if err != nil {
		return err
	}
	if v.Root == "" || v.Root != original.Root || v.Serial != original.Serial {
		return ErrTarget
	}
	path := filepath.Join(v.Root, updatePackageName)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return ErrInvalid
	}
	if err := VerifyPackage(path, spec); err != nil {
		return err
	}
	return cleanStagedPackage(detect, v, info)
}

// CleanStagedPackage removes a leftover G100DV15.bin from the SD card root.
func CleanStagedPackage(detect Detector, target Volume) error {
	return cleanStagedPackage(detect, target, nil)
}

func cleanStagedPackage(detect Detector, target Volume, verified os.FileInfo) error {
	if target.ReadOnly {
		return ErrReadOnly
	}
	if err := detect.check(target); err != nil {
		return err
	}
	root, err := os.OpenRoot(target.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(updatePackageName)
	if err == nil {
		if !info.Mode().IsRegular() {
			return ErrInvalid
		}
		if verified != nil && (!os.SameFile(verified, info) || verified.Size() != info.Size() || !verified.ModTime().Equal(info.ModTime())) {
			return ErrChanged
		}
		err = root.Remove(updatePackageName)
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
