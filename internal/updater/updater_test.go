package updater

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// release serves a latest/ directory signed with a fresh key, as the CD job publishes it.
func release(t *testing.T, ver string, bin []byte, tamper bool) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	name := BinaryName("linux", "amd64")
	sum := sha256.Sum256(bin)
	sums := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), name)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(sums)))
	if tamper {
		sums = strings.Replace(sums, hex.EncodeToString(sum[:])[:4], "0000", 1)
	}
	files := map[string]string{"version.txt": ver + "\n", "checksums.txt": sums, "checksums.txt.sig": sig, name: string(bin)}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := files[strings.TrimPrefix(r.URL.Path, "/cli/releases/latest/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	origURL, origKey, origClient := ReleaseBaseURL, ReleasePublicKey, httpClient
	ReleaseBaseURL, ReleasePublicKey, httpClient = srv.URL+"/cli/releases", base64.StdEncoding.EncodeToString(pub), srv.Client()
	t.Cleanup(func() { ReleaseBaseURL, ReleasePublicKey, httpClient = origURL, origKey, origClient })
}

func TestCheckComparesNumerically(t *testing.T) {
	release(t, "1.310", []byte("bin"), false)
	latest, newer, err := Check(t.Context(), "1.99")
	if err != nil || latest != "1.310" || !newer {
		t.Fatalf("Check(1.99) = %q, %v, %v", latest, newer, err)
	}
	if _, newer, _ := Check(t.Context(), "1.310"); newer {
		t.Fatal("the same version is not newer")
	}
}

func TestDevBuildsCannotUpdate(t *testing.T) {
	for _, v := range []string{"dev", "a1b2c3d", "v1.2-dirty"} {
		if _, _, err := Check(t.Context(), v); !errors.Is(err, ErrDevBuild) {
			t.Fatalf("Check(%q) = %v, want ErrDevBuild", v, err)
		}
	}
}

func TestApplyRefusesAnOlderOrEqualRelease(t *testing.T) {
	release(t, "1.200", []byte("bin"), false)
	for _, cur := range []string{"1.200", "1.300"} {
		if _, err := Apply(t.Context(), cur, "linux", "amd64"); !errors.Is(err, ErrNotNewer) {
			t.Fatalf("Apply from %s = %v, want ErrNotNewer", cur, err)
		}
	}
}

func TestVerifiedChecksumsFailsClosed(t *testing.T) {
	release(t, "1.2", []byte("bin"), true)
	base, _ := latestBase()
	if _, err := verifiedChecksums(t.Context(), base); err == nil || !strings.Contains(err.Error(), "signature verification failed") {
		t.Fatalf("tampered checksums = %v", err)
	}
	ReleasePublicKey = ""
	if _, err := verifiedChecksums(t.Context(), base); err == nil || !strings.Contains(err.Error(), "no release signing key") {
		t.Fatalf("missing key = %v", err)
	}
}

func TestSwapInKeepsABackup(t *testing.T) {
	dir := t.TempDir()
	exe, staged := filepath.Join(dir, "ownship"), filepath.Join(dir, "ownship.new")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(staged, []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := swapIn(exe, staged); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "new" {
		t.Fatalf("exe = %q, want new", got)
	}
	if _, err := os.Stat(staged); !os.IsNotExist(err) {
		t.Fatal("the staged file should have moved into place")
	}
}

func TestReleaseKeyShipsInSource(t *testing.T) {
	if _, err := releaseKey(); err != nil {
		t.Fatalf("compiled-in release key is unusable: %v", err)
	}
}

func TestBinaryName(t *testing.T) {
	if BinaryName("windows", "arm64") != "cli-windows-arm64.exe" || BinaryName("darwin", "arm64") != "cli-darwin-arm64" {
		t.Fatal("binary names must match the Makefile's release objects")
	}
}

func TestVersionMustBeSigned(t *testing.T) {
	sums := "aa  agent-linux-amd64\nbb  version.txt\n"
	if err := versionSigned(sums, "bb"); err != nil {
		t.Fatalf("a listed version.txt was refused: %v", err)
	}
	if versionSigned(sums, "cc") == nil {
		t.Fatal("a version.txt that differs from the signed listing was accepted")
	}
	if versionSigned("aa  agent-linux-amd64\n", "bb") == nil {
		t.Fatal("checksums without version.txt were accepted")
	}
}
