package camera

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type bodyFixture struct {
	anchors [2]uint16
	key     [64]byte
	mount   [4]byte
	loader  [loaderHdrSize]byte
	reply   []byte
	writes  int
	failAt  int
}

func newBodyFixture() *bodyFixture {
	f := &bodyFixture{anchors: [2]uint16{0x0150, 0x0150}}
	copy(f.key[:], panasonicPublicKey)
	le.PutUint32(f.mount[:], 0xf9edf7ff)
	for i := range f.loader {
		f.loader[i] = 0xff
	}
	return f
}

func testPublicKey(t *testing.T) []byte {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return ecPubKeyLE(priv.D)
}

func (f *bodyFixture) packetSize() int    { return 512 }
func (f *bodyFixture) setup(uint16) error { return nil }
func (f *bodyFixture) send(frame []byte) error {
	f.reply = make([]byte, len(frame)+1)
	f.reply[0] = frame[0]
	addr := le.Uint32(frame[4:])
	switch frame[3] {
	case 0x5c:
		base := addr
		switch base {
		case keyBase &^ 255:
			copy(f.reply[5+(keyBase-base):], f.key[:])
		case mountBase &^ 255:
			copy(f.reply[5+(mountBase-base):], f.mount[:])
		case loaderBase &^ 255:
			copy(f.reply[5+(loaderBase-base):], f.loader[:])
		}
	case 0x9b:
		switch addr {
		case 0x04b181e2:
			le.PutUint16(f.reply[5:], f.anchors[0])
		case 0x04b60000:
			le.PutUint16(f.reply[5:], f.anchors[1])
		}
	case 0x9c:
		f.writes++
		if f.failAt > 0 && f.writes == f.failAt {
			return io.ErrUnexpectedEOF
		}
		if addr < keyBase || addr >= keyBase+64 || (addr-keyBase)%2 != 0 {
			return ErrActivation
		}
		copy(f.key[addr-keyBase:], frame[8:10])
	}
	return nil
}
func (f *bodyFixture) receive(dst []byte, _ int) (int, error) {
	if len(f.reply) == 0 {
		return 0, io.EOF
	}
	n := len(f.reply)
	if len(f.reply) > 1 && len(dst) >= 512 {
		n = 1
	}
	n = min(n, len(dst))
	copy(dst, f.reply[:n])
	f.reply = f.reply[n:]
	return n, nil
}

func TestInspectBodyStates(t *testing.T) {
	noop := func(time.Duration) {}
	pub := testPublicKey(t)

	// Stock
	f := newBodyFixture()
	st, err := runInspectBody(f, noop, pub)
	if err != nil || st.Kind != BodyStock || !st.NeedsKeyStaging() || st.CanFactoryRestore() {
		t.Fatal("stock:", st, err)
	}

	// RAM trial
	le.PutUint16(f.mount[0:], installation[stageWords])
	le.PutUint16(f.mount[2:], installation[stageWords+1])
	st, err = runInspectBody(f, noop, pub)
	if err != nil || st.Kind != BodyRAMTrial || !st.NeedsKeyStaging() || st.CanFactoryRestore() {
		t.Fatal("ram_trial:", st, err)
	}

	// Key only
	copy(f.key[:], pub)
	le.PutUint32(f.mount[:], 0xf9edf7ff)
	st, err = runInspectBody(f, noop, pub)
	if err != nil || st.Kind != BodyKeyOnly || st.NeedsKeyStaging() || !st.CanFactoryRestore() {
		t.Fatal("key_only:", st, err)
	}

	// Persistent Loader v1 (both with matching local key and with nil key)
	le.PutUint32(f.mount[:], persistentHookWord)
	le.PutUint32(f.loader[0:], loaderMagic)
	le.PutUint16(f.loader[4:], 1)
	le.PutUint16(f.loader[6:], 0x0007)
	le.PutUint32(f.loader[12:], 15)
	le.PutUint32(f.loader[16:], 1)
	st, err = runInspectBody(f, noop, pub)
	if err != nil || st.Kind != BodyPersistent || st.LoaderVersion != 1 || st.LoaderFlags != 0x0007 ||
		st.LoaderCalls != 15 || st.LoaderStatus != 1 || !st.CanFactoryRestore() || st.NeedsKeyStaging() {
		t.Fatal("persistent:", st, err)
	}
	stNil, err := runInspectBody(f, noop, nil)
	if err != nil || stNil.Kind != BodyPersistent {
		t.Fatal("persistent without local key:", stNil, err)
	}

	// Foreign key
	f.key[0] ^= 0xff
	st, err = runInspectBody(f, noop, pub)
	if err != nil || st.Kind != BodyForeign || st.CanFactoryRestore() {
		t.Fatal("foreign:", st, err)
	}

	// Wrong stock version anchor
	f.anchors[1] = 0x0151
	if _, err := runInspectBody(f, noop, pub); !errors.Is(err, ErrActivation) {
		t.Fatal("expected anchor error, got:", err)
	}
}

func TestStagePublicKey(t *testing.T) {
	noop := func(time.Duration) {}
	pub := testPublicKey(t)

	// Full 32-halfword staging from stock
	f := newBodyFixture()
	var last Progress
	res, err := runStagePublicKey(f, noop, pub, func(p Progress) { last = p })
	if err != nil || res.State != Installed || f.writes != 32 || last != (Progress{32, 32}) {
		t.Fatal("full stage:", res, f.writes, last, err)
	}
	if !bytes.Equal(f.key[:], pub) {
		t.Fatal("key mismatch after staging")
	}

	// Idempotent when already staged
	f.writes = 0
	res, err = runStagePublicKey(f, noop, pub, nil)
	if err != nil || res.State != Installed || f.writes != 0 {
		t.Fatal("already staged:", res, f.writes, err)
	}

	// Interrupted mid-way and resumed cleanly
	f = newBodyFixture()
	f.failAt = 17
	res, err = runStagePublicKey(f, noop, pub, nil)
	if err == nil || res.State != Interrupted {
		t.Fatal("expected interruption:", res, err)
	}
	f.failAt = 0
	f.writes = 0
	res, err = runStagePublicKey(f, noop, pub, nil)
	if err != nil || res.State != Installed || f.writes != 16 {
		t.Fatal("resume failed:", res, f.writes, err)
	}

	// Foreign key refused without writes
	f = newBodyFixture()
	f.key[0] ^= 0x55
	if _, err := runStagePublicKey(f, noop, pub, nil); !errors.Is(err, ErrActivation) || f.writes != 0 {
		t.Fatal("foreign key must be refused:", f.writes, err)
	}
}

func TestStagePackageAndFactoryRestore(t *testing.T) {
	payload := bytes.Repeat([]byte("MC3231-TEST-PKG!"), 128)
	sum := sha256.Sum256(payload)
	loaderSpec := PackageSpec{Kind: PackageLoader, Version: 0x0151, Size: int64(len(payload)), SHA256: hex.EncodeToString(sum[:])}
	restoreSpec := PackageSpec{Kind: PackageRestore, Version: 0x0152, Size: int64(len(payload)), SHA256: hex.EncodeToString(sum[:])}

	pkgPath := filepath.Join(t.TempDir(), updatePackageName)
	if err := os.WriteFile(pkgPath, payload, 0600); err != nil {
		t.Fatal(err)
	}

	cardRoot := t.TempDir()
	vol := Volume{Root: cardRoot, Serial: 9, Drive: "G:"}
	detect := func() (Volume, error) { return vol, nil }

	// Missing DCIM refused
	if err := StagePackage(detect, vol, pkgPath, loaderSpec, nil); !errors.Is(err, ErrTarget) {
		t.Fatal("expected ErrTarget without DCIM:", err)
	}
	if err := os.Mkdir(filepath.Join(cardRoot, "DCIM"), 0700); err != nil {
		t.Fatal(err)
	}

	// Legacy .upd refused
	legacy := filepath.Join(cardRoot, "MC3231e.upd")
	if err := os.WriteFile(legacy, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := StagePackage(detect, vol, pkgPath, loaderSpec, nil); !errors.Is(err, ErrInvalid) {
		t.Fatal("expected ErrInvalid with legacy .upd:", err)
	}
	_ = os.Remove(legacy)

	// Stage succeeds with progress and clean verification
	var got Progress
	if err := StagePackage(detect, vol, pkgPath, loaderSpec, func(p Progress) { got = p }); err != nil {
		t.Fatal("StagePackage:", err)
	}
	if got.Total == 0 || got.Done != got.Total {
		t.Fatal("bad progress:", got)
	}
	if err := VerifyPackage(filepath.Join(cardRoot, updatePackageName), loaderSpec); err != nil {
		t.Fatal("staged file verify:", err)
	}

	// Clean removes staged package
	if err := CleanStagedPackage(detect, vol); err != nil {
		t.Fatal("CleanStagedPackage:", err)
	}
	if _, err := os.Stat(filepath.Join(cardRoot, updatePackageName)); !os.IsNotExist(err) {
		t.Fatal("package still exists:", err)
	}

	// StageFactoryRestore archives PRISM and removes FW.BIN
	if err := os.MkdirAll(filepath.Join(cardRoot, "PRISM"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cardRoot, "PRISM", "FW.BIN"), []byte("fw"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cardRoot, "PRISM", "INDEX.PMI"), []byte("idx"), 0600); err != nil {
		t.Fatal(err)
	}
	archive, err := StageFactoryRestore(detect, vol, pkgPath, restoreSpec, nil)
	if err != nil || archive == "" {
		t.Fatal("StageFactoryRestore:", archive, err)
	}
	if _, err := os.Stat(filepath.Join(cardRoot, "PRISM")); !os.IsNotExist(err) {
		t.Fatal("PRISM should be archived")
	}
	if _, err := os.Stat(filepath.Join(cardRoot, archive, "FW.BIN")); !os.IsNotExist(err) {
		t.Fatal("archived FW.BIN should be removed")
	}
	if _, err := os.Stat(filepath.Join(cardRoot, archive, "INDEX.PMI")); err != nil {
		t.Fatal("archived INDEX.PMI missing:", err)
	}
	if err := VerifyPackage(filepath.Join(cardRoot, updatePackageName), restoreSpec); err != nil {
		t.Fatal("staged restore package verify:", err)
	}
	original := vol
	vol.Serial++
	if err := CleanRestorePackage(detect, original, restoreSpec); !errors.Is(err, ErrTarget) {
		t.Fatal("accepted a different card", err)
	}
	vol = original
	vol.Drive = "H:"
	bad := restoreSpec
	bad.SHA256 = strings.Repeat("0", 64)
	if err := CleanRestorePackage(detect, original, bad); !errors.Is(err, ErrInvalid) {
		t.Fatal("wrong digest", err)
	}
	file := filepath.Join(cardRoot, updatePackageName)
	if err := VerifyPackage(file, restoreSpec); err != nil {
		t.Fatal("rejected cleanup modified file", err)
	}
	calls := 0
	changed := func() (Volume, error) {
		calls++
		if calls == 2 {
			if err := os.WriteFile(file, []byte("replacement"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		return vol, nil
	}
	if err := CleanRestorePackage(changed, original, restoreSpec); !errors.Is(err, ErrChanged) {
		t.Fatal("accepted modified restore package", err)
	}
	if contents, err := os.ReadFile(file); err != nil || string(contents) != "replacement" {
		t.Fatal("replacement not preserved", err)
	}
	if err := os.WriteFile(file, payload, 0600); err != nil {
		t.Fatal(err)
	}
	if err := CleanRestorePackage(detect, original, restoreSpec); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("restore file left behind", err)
	}
	if err := os.WriteFile(file, payload, 0600); err != nil {
		t.Fatal(err)
	}
	d := &Deployment{Target: vol, detect: detect, CardState: CardState{StagedPackage: true}}
	vol.Serial++
	if err := d.CleanStaged(); !errors.Is(err, ErrTarget) {
		t.Fatal("reader card changed", err)
	}
	vol = d.Target
	if err := d.CleanStaged(); err != nil {
		t.Fatal(err)
	}
}
