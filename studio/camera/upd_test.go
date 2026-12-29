package camera

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestAES5KnownAnswerVectors(t *testing.T) {
	zeroIV := make([]byte, 16)

	// NIST FIPS-197 AES-128 (10 rounds)
	k10, _ := hex.DecodeString("000102030405060708090a0b0c0d0e0f")
	pt10, _ := hex.DecodeString("00112233445566778899aabbccddeeff")
	ct10, _ := hex.DecodeString("69c4e0d86a7b0430d8cdb78070b4c55a")

	gotCT, err := aesCBC(pt10, k10, zeroIV, true, 10)
	if err != nil || !bytes.Equal(gotCT, ct10) {
		t.Fatalf("AES-10 enc mismatch: got %x want %x (err=%v)", gotCT, ct10, err)
	}
	gotPT, err := aesCBC(ct10, k10, zeroIV, false, 10)
	if err != nil || !bytes.Equal(gotPT, pt10) {
		t.Fatalf("AES-10 dec mismatch: got %x want %x (err=%v)", gotPT, pt10, err)
	}

	// Physical MC3231 5-round AES-128 block vector
	k5, _ := hex.DecodeString("350481b566d22d5b89dc46775e644622")
	ct5, _ := hex.DecodeString("147069b0d8d7a35b439688d2b8e59278")
	pt5, _ := hex.DecodeString("cd6a60a6c34c6893a76ad12db4d8bdf2")

	gotPT5, err := aesCBC(ct5, k5, zeroIV, false, 5)
	if err != nil || !bytes.Equal(gotPT5, pt5) {
		t.Fatalf("AES-5 dec mismatch: got %x want %x (err=%v)", gotPT5, pt5, err)
	}
	gotCT5, err := aesCBC(pt5, k5, zeroIV, true, 5)
	if err != nil || !bytes.Equal(gotCT5, ct5) {
		t.Fatalf("AES-5 enc mismatch: got %x want %x (err=%v)", gotCT5, ct5, err)
	}

	// Multi-block CBC round-trip
	iv, _ := hex.DecodeString("0102030405060708090a0b0c0d0e0f10")
	msg := bytes.Repeat([]byte("Prismanta-MC3231"), 7)
	enc, err := aesCBC(msg, aes5Key, iv, true, 5)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := aesCBC(enc, aes5Key, iv, false, 5)
	if err != nil || !bytes.Equal(dec, msg) {
		t.Fatalf("multi-block AES-5 round-trip failed: err=%v", err)
	}
}

func TestECDSALittleEndianRoundTrip(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub := ecPubKeyLE(priv.D)
	extent := []byte("MC3231-test-signed-extent-payload")
	sig, err := ecSignLE(priv.D, extent)
	if err != nil {
		t.Fatal(err)
	}
	if !ecVerifyLE(pub, extent, sig) {
		t.Fatal("valid signature rejected")
	}
	extent[5] ^= 0x01
	if ecVerifyLE(pub, extent, sig) {
		t.Fatal("tampered extent accepted")
	}
}

func TestEmbeddedLoaderV1Checksum(t *testing.T) {
	if len(g100dLoaderV1) != 924 {
		t.Fatalf("loader length = %d, want 924", len(g100dLoaderV1))
	}
	sum := sha256.Sum256(g100dLoaderV1)
	const want = "a8b0277d56704b66d4e5be8ba118f65f06677160b54a37c4c238167a6bc18373"
	if got := hex.EncodeToString(sum[:]); got != want {
		t.Fatalf("loader sha256 = %s, want %s", got, want)
	}
}

func TestLocalKeyPersistence(t *testing.T) {
	dir := t.TempDir()
	d1, pub1, err := loadOrCreateLocalKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	d2, pub2, err := loadOrCreateLocalKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	if d1.Cmp(d2) != 0 || !bytes.Equal(pub1, pub2) {
		t.Fatal("local key did not persist across reloads")
	}
}

func TestBuildLocalPackagesEndToEnd(t *testing.T) {
	src := os.Getenv("PRISMANTA_OFFICIAL_ZIP")
	if src == "" {
		t.Skip("set PRISMANTA_OFFICIAL_ZIP to run full 105MB official firmware build audit")
	}
	dir := t.TempDir()
	pkgs, err := BuildLocalPackagesFromFile(dir, src, nil)
	if err != nil {
		t.Fatalf("BuildLocalPackagesFromFile failed: %v", err)
	}
	if len(pkgs.PublicKeyLE) != 64 {
		t.Fatalf("unexpected pubkey len: %d", len(pkgs.PublicKeyLE))
	}
	if err := VerifyPackage(pkgs.LoaderPath, pkgs.LoaderSpec); err != nil {
		t.Fatalf("loader verify failed: %v", err)
	}
	if err := VerifyPackage(pkgs.RestorePath, pkgs.RestoreSpec); err != nil {
		t.Fatalf("restore verify failed: %v", err)
	}
	reloaded, err := LoadLocalPackages(dir)
	if err != nil {
		t.Fatalf("LoadLocalPackages failed: %v", err)
	}
	if !bytes.Equal(reloaded.PublicKeyLE, pkgs.PublicKeyLE) ||
		reloaded.LoaderSpec.SHA256 != pkgs.LoaderSpec.SHA256 ||
		reloaded.RestoreSpec.SHA256 != pkgs.RestoreSpec.SHA256 {
		t.Fatalf("reloaded manifest mismatch")
	}
}

func TestDownloadWithResume(t *testing.T) {
	payload := bytes.Repeat([]byte("PANASONIC-G100D-"), 4096) // 64 KiB
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		rng := r.Header.Get("Range")
		if rng == "" {
			// First request: advertise full Content-Length, then truncate halfway to trigger unexpected EOF.
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload[:len(payload)/2])
			return
		}
		startStr := strings.TrimSuffix(strings.TrimPrefix(rng, "bytes="), "-")
		start, err := strconv.Atoi(startStr)
		if err != nil || start < 0 || start >= len(payload) {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		rem := payload[start:]
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(payload)-1, len(payload)))
		w.Header().Set("Content-Length", strconv.Itoa(len(rem)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(rem)
	}))
	defer srv.Close()

	dst := filepath.Join(t.TempDir(), "G100DV15.zip")
	if err := downloadWithResume(context.Background(), srv.URL, "", dst, nil); err != nil {
		t.Fatalf("downloadWithResume failed: %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected 2 requests (initial + resume), got %d", calls)
	}
	got, err := os.ReadFile(dst)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("resumed file content mismatch (len=%d want=%d err=%v)", len(got), len(payload), err)
	}
}
