package camera

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	OfficialDownloadURL = "https://av.jpn.support.panasonic.com/support/share2/eww/com/dsc/fts/zip/G100DV15.zip"
	OfficialPageURL     = "https://av.jpn.support.panasonic.com/support/global/cs/dsc/download/fts/dl/g100d.html"
	OfficialV15Size     = 105410048
	OfficialV15SHA256   = "2a1045c810f6a443de738130c271cde133b268138ffde2187abe22e660d7e750"

	updPubKeyOff = 0x7B2C32
	updHookOff   = 0x1CCB16
	updCaveOff   = 0x8BF080
)

var (
	aes5Key        = mustDecodeHex16("7afcaf5f1961803f2001d6728bd9c95c")
	stockHookBytes = []byte{0xff, 0xf7, 0xed, 0xf9}
	loaderHookByte = []byte{0xf2, 0xf2, 0xc3, 0xf2} // Thumb-2 BL 0x04C4CB16 -> 0x0533F0A0
)

func mustDecodeHex16(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 16 {
		panic("invalid hex16")
	}
	return b
}

// LocalPackages describes the locally generated, machine-specific persistence
// and factory-restore UPD packages built from the official Panasonic V1.5 file.
type LocalPackages struct {
	PublicKeyLE []byte
	LoaderPath  string
	RestorePath string
	LoaderSpec  PackageSpec
	RestoreSpec PackageSpec
}

type localKeyFile struct {
	Curve       string `json:"curve"`
	D           string `json:"d"`
	PublicKeyLE string `json:"public_bytes_le"`
}

type localManifest struct {
	Model          string `json:"model"`
	BaseVersion    string `json:"base_version"`
	RestoreVersion string `json:"restore_version"`
	PublicKeyLE    string `json:"public_bytes_le"`
	LoaderSHA      string `json:"loader_sha256"`
	RestoreSHA     string `json:"restore_sha256"`
	Size           int64  `json:"size"`
}

func reverseBytes(in []byte) []byte {
	out := make([]byte, len(in))
	for i := range in {
		out[len(in)-1-i] = in[i]
	}
	return out
}

func bigIntFromLE(b []byte) *big.Int {
	return new(big.Int).SetBytes(reverseBytes(b))
}

func bigIntToLE32(v *big.Int) []byte {
	be := make([]byte, 32)
	v.FillBytes(be)
	return reverseBytes(be)
}

func ecPubKeyLE(d *big.Int) []byte {
	x, y := elliptic.P256().ScalarBaseMult(d.Bytes())
	out := make([]byte, 64)
	copy(out[:32], bigIntToLE32(x))
	copy(out[32:], bigIntToLE32(y))
	return out
}

func updSignedExtent(fw []byte) ([]byte, error) {
	if len(fw) < 0x300 {
		return nil, ErrInvalid
	}
	cnt := int(binary.LittleEndian.Uint32(fw[0x2E8:]))
	end := 0x2A0 + 0x4C + cnt*0x5C
	if cnt <= 0 || cnt > 128 || end > len(fw) {
		return nil, ErrInvalid
	}
	return fw[0x2A0:end], nil
}

// Panasonic MC3231 interprets the SHA-256 digest, public key (X||Y), and
// signature (r||s) in little-endian 32-byte words over NIST P-256.
func ecSignLE(d *big.Int, extent []byte) ([]byte, error) {
	curve := elliptic.P256()
	n := curve.Params().N
	sum := sha256.Sum256(extent)
	e := bigIntFromLE(sum[:])

	for range 32 {
		priv, err := ecdsa.GenerateKey(curve, rand.Reader)
		if err != nil {
			return nil, err
		}
		k := priv.D
		rx, _ := curve.ScalarBaseMult(k.Bytes())
		r := new(big.Int).Mod(rx, n)
		if r.Sign() == 0 {
			continue
		}
		kInv := new(big.Int).ModInverse(k, n)
		if kInv == nil {
			continue
		}
		// s = k^-1 * (e + r*d) mod n
		s := new(big.Int).Mul(r, d)
		s.Add(s, e)
		s.Mul(s, kInv)
		s.Mod(s, n)
		if s.Sign() == 0 {
			continue
		}
		sig := make([]byte, 64)
		copy(sig[:32], bigIntToLE32(r))
		copy(sig[32:], bigIntToLE32(s))
		return sig, nil
	}
	return nil, errors.New("ecdsa sign failed")
}

func ecVerifyLE(pubLE, extent, sigLE []byte) bool {
	if len(pubLE) != 64 || len(sigLE) != 64 {
		return false
	}
	curve := elliptic.P256()
	n := curve.Params().N
	qx := bigIntFromLE(pubLE[:32])
	qy := bigIntFromLE(pubLE[32:])
	if !curve.IsOnCurve(qx, qy) {
		return false
	}
	r := bigIntFromLE(sigLE[:32])
	s := bigIntFromLE(sigLE[32:])
	if r.Sign() <= 0 || r.Cmp(n) >= 0 || s.Sign() <= 0 || s.Cmp(n) >= 0 {
		return false
	}
	sum := sha256.Sum256(extent)
	e := bigIntFromLE(sum[:])
	w := new(big.Int).ModInverse(s, n)
	if w == nil {
		return false
	}
	u1 := new(big.Int).Mul(e, w)
	u1.Mod(u1, n)
	u2 := new(big.Int).Mul(r, w)
	u2.Mod(u2, n)
	x1, y1 := curve.ScalarBaseMult(u1.Bytes())
	x2, y2 := curve.ScalarMult(qx, qy, u2.Bytes())
	x, _ := curve.Add(x1, y1, x2, y2)
	if x == nil {
		return false
	}
	return new(big.Int).Mod(x, n).Cmp(r) == 0
}

func loadOrCreateLocalKey(persistDir string) (*big.Int, []byte, error) {
	if err := os.MkdirAll(persistDir, 0700); err != nil {
		return nil, nil, err
	}
	keyPath := filepath.Join(persistDir, "body_key.json")
	if raw, err := os.ReadFile(keyPath); err == nil {
		var kf localKeyFile
		if json.Unmarshal(raw, &kf) == nil && len(kf.D) == 64 {
			if dBytes, decErr := hex.DecodeString(kf.D); decErr == nil && len(dBytes) == 32 {
				d := new(big.Int).SetBytes(dBytes)
				n := elliptic.P256().Params().N
				if d.Sign() > 0 && d.Cmp(n) < 0 {
					return d, ecPubKeyLE(d), nil
				}
			}
		}
	}
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	d := priv.D
	pub := ecPubKeyLE(d)
	dBE := make([]byte, 32)
	d.FillBytes(dBE)
	kf := localKeyFile{
		Curve:       "P-256",
		D:           hex.EncodeToString(dBE),
		PublicKeyLE: hex.EncodeToString(pub),
	}
	data, err := json.MarshalIndent(kf, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	if err := os.WriteFile(keyPath, append(data, '\n'), 0600); err != nil {
		return nil, nil, err
	}
	return d, pub, nil
}

// HasLocalKey reports whether this machine already has a locally generated
// persistence signing key (meaning it likely installed Prismanta before).
func HasLocalKey(baseDir string) bool {
	if baseDir == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(baseDir, "persistence", "body_key.json"))
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}

// LoadLocalPackages returns the cached locally-built persistence and restore
// packages if they exist and match their local manifest.
func LoadLocalPackages(baseDir string) (*LocalPackages, error) {
	if baseDir == "" {
		return nil, os.ErrNotExist
	}
	pDir := filepath.Join(baseDir, "persistence")
	raw, err := os.ReadFile(filepath.Join(pDir, "manifest.json"))
	if err != nil {
		return nil, err
	}
	var m localManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	pub, err := hex.DecodeString(m.PublicKeyLE)
	if err != nil || len(pub) != 64 || m.Size != OfficialV15Size || m.RestoreVersion != "0x0153" || len(m.LoaderSHA) != 64 || len(m.RestoreSHA) != 64 {
		return nil, ErrInvalid
	}
	loaderPath := filepath.Join(pDir, "loader", updatePackageName)
	restorePath := filepath.Join(pDir, "restore", updatePackageName)
	for _, p := range []string{loaderPath, restorePath} {
		info, statErr := os.Stat(p)
		if statErr != nil || !info.Mode().IsRegular() || info.Size() != OfficialV15Size {
			return nil, os.ErrNotExist
		}
	}
	return &LocalPackages{
		PublicKeyLE: pub,
		LoaderPath:  loaderPath,
		RestorePath: restorePath,
		LoaderSpec:  PackageSpec{Kind: PackageLoader, Version: 0x0151, Size: m.Size, SHA256: m.LoaderSHA},
		RestoreSpec: PackageSpec{Kind: PackageRestore, Version: 0x0153, Size: m.Size, SHA256: m.RestoreSHA},
	}, nil
}

// DownloadOfficialFirmware streams the official Panasonic G100D V1.5 ZIP to
// dstPath with HTTP Range resume and automatic retry on transient EOF/resets.
// Progress is reported in KiB to keep Progress.Done/Total in int.
func DownloadOfficialFirmware(ctx context.Context, dstPath string, report func(Progress)) error {
	return downloadWithResume(ctx, OfficialDownloadURL, OfficialPageURL, dstPath, report)
}

func parseContentRangeTotal(hdr string) int64 {
	// Format: "bytes start-end/total"
	slash := strings.LastIndexByte(hdr, '/')
	if slash < 0 {
		return -1
	}
	v, err := strconv.ParseInt(strings.TrimSpace(hdr[slash+1:]), 10, 64)
	if err != nil || v <= 0 {
		return -1
	}
	return v
}

func downloadWithResume(ctx context.Context, rawURL, referer, dstPath string, report func(Progress)) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0700); err != nil {
		return err
	}
	tmpPath := dstPath + ".part"
	client := &http.Client{Timeout: 0}

	var totalBytes int64
	const maxStalledRetries = 5
	stalledRetries := 0

	for {
		var offset int64
		if info, err := os.Stat(tmpPath); err == nil && info.Mode().IsRegular() {
			offset = info.Size()
		}
		if totalBytes > 0 && offset == totalBytes {
			break
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)")
		if referer != "" {
			req.Header.Set("Referer", referer)
		}
		if offset > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		}

		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			stalledRetries++
			if stalledRetries > maxStalledRetries {
				return err
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
				continue
			}
		}

		var f *os.File
		var expectedTotal int64
		switch resp.StatusCode {
		case http.StatusPartialContent:
			hdr := resp.Header.Get("Content-Range")
			expectedTotal = parseContentRangeTotal(hdr)
			if expectedTotal <= offset || hdr != fmt.Sprintf("bytes %d-%d/%d", offset, expectedTotal-1, expectedTotal) ||
				(resp.ContentLength >= 0 && resp.ContentLength != expectedTotal-offset) ||
				(totalBytes > 0 && totalBytes != expectedTotal) {
				resp.Body.Close()
				return ErrInvalid
			}
			f, err = os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		case http.StatusOK:
			offset = 0
			expectedTotal = resp.ContentLength
			f, err = os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
		case http.StatusRequestedRangeNotSatisfiable:
			t := parseContentRangeTotal(resp.Header.Get("Content-Range"))
			resp.Body.Close()
			if t > 0 && offset == t {
				totalBytes = t
				break
			}
			_ = os.Remove(tmpPath)
			continue
		default:
			code := resp.StatusCode
			resp.Body.Close()
			return fmt.Errorf("download failed: HTTP %d", code)
		}
		if totalBytes > 0 && offset == totalBytes {
			break
		}
		if err != nil {
			resp.Body.Close()
			return err
		}
		if expectedTotal > 0 {
			totalBytes = expectedTotal
		}

		totalKiB := int(max(0, totalBytes/1024))
		buf := make([]byte, 256*1024)
		done := offset
		startOffset := offset
		lastEmit := time.Time{}
		if report != nil && done > 0 {
			report(Progress{Done: int(done / 1024), Total: totalKiB})
		}

		var readErr error
		for {
			n, rerr := resp.Body.Read(buf)
			if n > 0 {
				if _, werr := f.Write(buf[:n]); werr != nil {
					_ = f.Close()
					resp.Body.Close()
					return werr
				}
				done += int64(n)
				if report != nil && (time.Since(lastEmit) >= 80*time.Millisecond || rerr != nil) {
					lastEmit = time.Now()
					report(Progress{Done: int(done / 1024), Total: totalKiB})
				}
			}
			if errors.Is(rerr, io.EOF) {
				break
			}
			if rerr != nil {
				readErr = rerr
				break
			}
		}
		_ = f.Close()
		resp.Body.Close()

		if ctx.Err() != nil {
			return ctx.Err()
		}
		if readErr == nil && (totalBytes <= 0 || done >= totalBytes) {
			totalBytes = done
			break
		}
		if done > startOffset {
			// Made forward progress before drop: reset stalled retry budget and resume immediately.
			stalledRetries = 0
		} else {
			stalledRetries++
			if stalledRetries > maxStalledRetries {
				if readErr != nil {
					return readErr
				}
				return io.ErrUnexpectedEOF
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(800 * time.Millisecond):
		}
	}

	if err := os.Rename(tmpPath, dstPath); err != nil {
		return err
	}
	if report != nil {
		totalKiB := int(max(0, totalBytes/1024))
		report(Progress{Done: totalKiB, Total: totalKiB})
	}
	return nil
}

func readOfficialFirmwareBytes(srcPath string) ([]byte, error) {
	if strings.EqualFold(filepath.Ext(srcPath), ".zip") {
		zr, err := zip.OpenReader(srcPath)
		if err != nil {
			return nil, ErrInvalid
		}
		defer zr.Close()
		for _, f := range zr.File {
			if strings.EqualFold(filepath.Base(f.Name), updatePackageName) {
				if f.UncompressedSize64 != OfficialV15Size {
					return nil, ErrInvalid
				}
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				data, err := io.ReadAll(io.LimitReader(rc, OfficialV15Size+1))
				if err != nil {
					return nil, err
				}
				return data, nil
			}
		}
		return nil, ErrInvalid
	}
	info, err := os.Stat(srcPath)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() != OfficialV15Size {
		return nil, ErrInvalid
	}
	return os.ReadFile(srcPath)
}

func findProgramPartition(fw []byte) (recAt, progOff, progSize int, recSHA, progIV []byte, err error) {
	if len(fw) < 0x300 {
		return 0, 0, 0, nil, nil, ErrInvalid
	}
	cnt := int(binary.LittleEndian.Uint32(fw[0x2E8:]))
	if cnt <= 0 || cnt > 128 {
		return 0, 0, 0, nil, nil, ErrInvalid
	}
	for i := range cnt {
		at := 0x2EC + i*0x5C
		if at+0x5C > len(fw) {
			return 0, 0, 0, nil, nil, ErrInvalid
		}
		nameBytes := fw[at : at+12]
		if idx := bytes.IndexByte(nameBytes, 0); idx >= 0 {
			nameBytes = nameBytes[:idx]
		}
		if string(nameBytes) == "program" {
			rel := int(binary.LittleEndian.Uint32(fw[at+12:]))
			size := int(binary.LittleEndian.Uint32(fw[at+16:]))
			flags := binary.LittleEndian.Uint32(fw[at+24:])
			off := rel + 512
			if flags != 3 || off < 512 || size <= 0 || size%16 != 0 || off+size > len(fw) {
				return 0, 0, 0, nil, nil, ErrInvalid
			}
			return at, off, size, fw[at+28 : at+60], fw[at+60 : at+76], nil
		}
	}
	return 0, 0, 0, nil, nil, ErrInvalid
}

type updPatch struct {
	off  int
	data []byte
}

func buildUPDContainer(official, plainProg []byte, privD *big.Int, pubLE []byte, version uint16, patches []updPatch) ([]byte, []byte, error) {
	fw := make([]byte, len(official))
	copy(fw, official)

	recAt, progOff, progSize, _, progIV, err := findProgramPartition(official)
	if err != nil || len(plainProg) != progSize {
		return nil, nil, ErrInvalid
	}

	origV1 := binary.LittleEndian.Uint16(official[0x1C:])
	origV2 := binary.LittleEndian.Uint16(official[0x1E:])
	newV2 := uint16(origV2 + (version - origV1))
	binary.LittleEndian.PutUint16(fw[0x1C:], version)
	binary.LittleEndian.PutUint16(fw[0x1E:], newV2)
	binary.LittleEndian.PutUint16(fw[0x2BC:], version)
	binary.LittleEndian.PutUint16(fw[0x2BE:], newV2)

	var newPlain []byte
	if len(patches) > 0 {
		newPlain = make([]byte, len(plainProg))
		copy(newPlain, plainProg)
		first := progSize
		for _, p := range patches {
			if p.off < 0 || p.off+len(p.data) > progSize {
				return nil, nil, ErrInvalid
			}
			copy(newPlain[p.off:], p.data)
			if p.off < first {
				first = p.off
			}
		}
		sum := sha256.Sum256(newPlain)
		copy(fw[recAt+28:recAt+60], sum[:])
		b := (first / 16) * 16
		origCT := official[progOff : progOff+progSize]
		var iv []byte
		if b == 0 {
			iv = progIV
		} else {
			iv = origCT[b-16 : b]
		}
		encTail, encErr := aesCBC(newPlain[b:], aes5Key, iv, true, 5)
		if encErr != nil {
			return nil, nil, encErr
		}
		copy(fw[progOff+b:progOff+progSize], encTail)
	} else {
		newPlain = plainProg
	}

	extent, err := updSignedExtent(fw)
	if err != nil {
		return nil, nil, err
	}
	sig, err := ecSignLE(privD, extent)
	if err != nil {
		return nil, nil, err
	}
	if !ecVerifyLE(pubLE, extent, sig) {
		return nil, nil, ErrInvalid
	}
	copy(fw[0x220:0x260], sig)
	binary.LittleEndian.PutUint32(fw[0x40:], crc32.ChecksumIEEE(fw[512:]))
	return fw, newPlain, nil
}

func auditUPDContainer(pkg, officialPlain, expectedPlain, pubLE []byte, expectedDiff int) (string, error) {
	if len(pkg) != OfficialV15Size {
		return "", ErrInvalid
	}
	if binary.LittleEndian.Uint32(pkg[0x40:]) != crc32.ChecksumIEEE(pkg[512:]) {
		return "", ErrInvalid
	}
	if !bytes.Equal(pkg[:0x40], pkg[0x2A0:0x2E0]) {
		return "", ErrInvalid
	}
	extent, err := updSignedExtent(pkg)
	if err != nil || !ecVerifyLE(pubLE, extent, pkg[0x220:0x260]) {
		return "", ErrInvalid
	}
	_, progOff, progSize, recSHA, progIV, err := findProgramPartition(pkg)
	if err != nil {
		return "", err
	}
	dec, err := aesCBC(pkg[progOff:progOff+progSize], aes5Key, progIV, false, 5)
	if err != nil || !bytes.Equal(dec, expectedPlain) {
		return "", ErrInvalid
	}
	decSum := sha256.Sum256(dec)
	if !bytes.Equal(decSum[:], recSHA) {
		return "", ErrInvalid
	}
	diff := 0
	for i := range officialPlain {
		if officialPlain[i] != dec[i] {
			diff++
		}
	}
	if diff != expectedDiff {
		return "", fmt.Errorf("unexpected program diff: %d != %d: %w", diff, expectedDiff, ErrInvalid)
	}
	pkgSum := sha256.Sum256(pkg)
	return hex.EncodeToString(pkgSum[:]), nil
}

func writeFileAtomic(dst string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// BuildLocalPackagesFromFile verifies the official Panasonic G100D V1.5 file
// (either G100DV15.zip or extracted G100DV15.bin), generates a machine-local
// ECDSA P-256 keypair if needed, builds and self-audits both the single-step
// persistent loader (0x0151) and factory restore (0x0153) packages, and caches
// them under <baseDir>/persistence/.
func BuildLocalPackagesFromFile(baseDir, srcPath string, report func(Progress)) (*LocalPackages, error) {
	if baseDir == "" {
		return nil, ErrInvalid
	}
	emit := func(done int) {
		if report != nil {
			report(Progress{Done: done, Total: 100})
		}
	}
	emit(5)
	official, err := readOfficialFirmwareBytes(srcPath)
	if err != nil {
		return nil, err
	}
	emit(18)
	sum := sha256.Sum256(official)
	if len(official) != OfficialV15Size || !strings.EqualFold(hex.EncodeToString(sum[:]), OfficialV15SHA256) {
		return nil, ErrInvalid
	}
	extent, err := updSignedExtent(official)
	if err != nil || !ecVerifyLE(panasonicPublicKey, extent, official[0x220:0x260]) {
		return nil, ErrInvalid
	}
	emit(28)

	_, progOff, progSize, recSHA, progIV, err := findProgramPartition(official)
	if err != nil {
		return nil, err
	}
	plainProg, err := aesCBC(official[progOff:progOff+progSize], aes5Key, progIV, false, 5)
	if err != nil {
		return nil, err
	}
	progSum := sha256.Sum256(plainProg)
	if !bytes.Equal(progSum[:], recSHA) {
		return nil, ErrInvalid
	}
	if !bytes.Equal(plainProg[updPubKeyOff:updPubKeyOff+64], panasonicPublicKey) ||
		!bytes.Equal(plainProg[updHookOff:updHookOff+4], stockHookBytes) {
		return nil, ErrInvalid
	}
	for _, b := range plainProg[updCaveOff : updCaveOff+len(g100dLoaderV1)] {
		if b != 0xFF {
			return nil, ErrInvalid
		}
	}
	emit(46)

	pDir := filepath.Join(baseDir, "persistence")
	privD, pubLE, err := loadOrCreateLocalKey(pDir)
	if err != nil {
		return nil, err
	}

	patches := []updPatch{
		{off: updPubKeyOff, data: pubLE},
		{off: updCaveOff, data: g100dLoaderV1},
		{off: updHookOff, data: loaderHookByte},
	}
	expectedDiff := 0
	for _, p := range patches {
		for i, b := range p.data {
			if plainProg[p.off+i] != b {
				expectedDiff++
			}
		}
	}

	loaderPkg, loaderPlain, err := buildUPDContainer(official, plainProg, privD, pubLE, 0x0151, patches)
	if err != nil {
		return nil, err
	}
	emit(66)
	loaderSHA, err := auditUPDContainer(loaderPkg, plainProg, loaderPlain, pubLE, expectedDiff)
	if err != nil {
		return nil, err
	}
	emit(78)

	restorePkg, restorePlain, err := buildUPDContainer(official, plainProg, privD, pubLE, 0x0153, nil)
	if err != nil {
		return nil, err
	}
	restoreSHA, err := auditUPDContainer(restorePkg, plainProg, restorePlain, pubLE, 0)
	if err != nil {
		return nil, err
	}
	emit(88)

	loaderPath := filepath.Join(pDir, "loader", updatePackageName)
	restorePath := filepath.Join(pDir, "restore", updatePackageName)
	if err := writeFileAtomic(loaderPath, loaderPkg); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(restorePath, restorePkg); err != nil {
		return nil, err
	}
	m := localManifest{
		Model:          "MC3231",
		BaseVersion:    "0x0150",
		RestoreVersion: "0x0153",
		PublicKeyLE:    hex.EncodeToString(pubLE),
		LoaderSHA:      loaderSHA,
		RestoreSHA:     restoreSHA,
		Size:           OfficialV15Size,
	}
	mBytes, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := writeFileAtomic(filepath.Join(pDir, "manifest.json"), append(mBytes, '\n')); err != nil {
		return nil, err
	}
	emit(100)
	return &LocalPackages{
		PublicKeyLE: pubLE,
		LoaderPath:  loaderPath,
		RestorePath: restorePath,
		LoaderSpec:  PackageSpec{Kind: PackageLoader, Version: 0x0151, Size: OfficialV15Size, SHA256: loaderSHA},
		RestoreSpec: PackageSpec{Kind: PackageRestore, Version: 0x0153, Size: OfficialV15Size, SHA256: restoreSHA},
	}, nil
}
