// Package updater replaces the ownship binary with the latest release, verified the way the
// agent verifies its own: an ed25519-signed checksums.txt and a downgrade guard.
package updater

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ownship/cli/internal/version"
)

// Caps every download so a bad URL can't fill the disk before the checksum check.
const maxDownloadBytes = 256 << 20

// ReleasePublicKey is the agent's release key: one key signs both, and it ships in source so a
// source build verifies like an official one.
var ReleasePublicKey = "5uvfn0cZ7/bKfnJ/nRBNox1/fQ7LlPr9B7nS0oq3QZQ="

// ReleaseBaseURL is overridable via -ldflags for self-hosted release buckets.
var ReleaseBaseURL = "https://assets.ownship.dev/cli/releases"

var httpClient = &http.Client{Timeout: 5 * time.Minute}

// ErrNotNewer means the latest release is not newer than this binary.
var ErrNotNewer = errors.New("already on the latest version")

// ErrDevBuild means this binary has no release version to compare.
var ErrDevBuild = errors.New("this is a development build; install a release to update it")

var releaseVersion = regexp.MustCompile(`^v?\d+(\.\d+)*$`)

// Check returns the latest published version and whether it is newer than current.
func Check(ctx context.Context, current string) (string, bool, error) {
	if !releaseVersion.MatchString(current) {
		return "", false, ErrDevBuild
	}
	base, err := latestBase()
	if err != nil {
		return "", false, err
	}
	latest, _, err := latestVersion(ctx, base)
	if err != nil {
		return "", false, err
	}
	return latest, version.Newer(latest, current), nil
}

// Apply installs the latest release over this executable and returns its version. The running
// process keeps the old binary; the next start runs the new one.
func Apply(ctx context.Context, current, goos, goarch string) (string, error) {
	if !releaseVersion.MatchString(current) {
		return "", ErrDevBuild
	}
	base, err := latestBase()
	if err != nil {
		return "", err
	}
	// One read of version.txt, so the version compared is the one whose hash is checked.
	latest, versionSum, err := latestVersion(ctx, base)
	if err != nil {
		return "", err
	}
	if !version.Newer(latest, current) {
		return "", fmt.Errorf("%w (%s)", ErrNotNewer, current)
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	cleanupOld(exe)

	bin := BinaryName(goos, goarch)
	staged := fmt.Sprintf("%s.new.%d", exe, os.Getpid())
	got, err := downloadToFile(ctx, base+"/"+bin, staged)
	if err != nil {
		return "", fmt.Errorf("download %s: %w", bin, permissionHint(err))
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(staged)
		}
	}()

	sums, err := verifiedChecksums(ctx, base)
	if err != nil {
		return "", err
	}
	if err := versionSigned(string(sums), versionSum); err != nil {
		return "", err
	}
	want, err := checksumFor(string(sums), bin)
	if err != nil {
		return "", err
	}
	if got != want {
		return "", fmt.Errorf("checksum mismatch for %s", bin)
	}
	if err := swapIn(exe, staged); err != nil {
		return "", permissionHint(err)
	}
	ok = true
	return latest, nil
}

// BinaryName matches the release objects the Makefile builds.
func BinaryName(goos, goarch string) string {
	name := fmt.Sprintf("cli-%s-%s", goos, goarch)
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

func latestBase() (string, error) {
	base := strings.TrimRight(ReleaseBaseURL, "/") + "/latest"
	if u, err := url.Parse(base); err != nil || u.Scheme != "https" {
		return "", fmt.Errorf("release URL must be https")
	}
	return base, nil
}

// latestVersion reads version.txt and its sha256, which versionSigned checks against checksums.txt.
func latestVersion(ctx context.Context, base string) (string, string, error) {
	data, err := download(ctx, base+"/version.txt", 1<<10)
	if err != nil {
		return "", "", fmt.Errorf("fetch latest version: %w", err)
	}
	v := strings.TrimSpace(string(data))
	if !releaseVersion.MatchString(v) {
		return "", "", fmt.Errorf("unexpected latest version %q", v)
	}
	sum := sha256.Sum256(data)
	return v, hex.EncodeToString(sum[:]), nil
}

// versionSigned refuses an old signed release served under a forged, newer version.txt.
func versionSigned(sums, versionSum string) error {
	if want, err := checksumFor(sums, "version.txt"); err != nil || want != versionSum {
		return fmt.Errorf("version.txt is not covered by the signed checksums")
	}
	return nil
}

// verifiedChecksums fails closed: no key, no signature or a bad one aborts the update.
func verifiedChecksums(ctx context.Context, base string) ([]byte, error) {
	pub, err := releaseKey()
	if err != nil {
		return nil, err
	}
	sums, err := download(ctx, base+"/checksums.txt", 1<<20)
	if err != nil {
		return nil, fmt.Errorf("fetch checksums: %w", err)
	}
	sigB64, err := download(ctx, base+"/checksums.txt.sig", 1<<10)
	if err != nil {
		return nil, fmt.Errorf("fetch checksums signature: %w", err)
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sigB64)))
	if err != nil {
		return nil, fmt.Errorf("bad checksums signature encoding: %w", err)
	}
	if !ed25519.Verify(pub, sums, sig) {
		return nil, fmt.Errorf("checksums signature verification failed")
	}
	return sums, nil
}

func releaseKey() (ed25519.PublicKey, error) {
	if ReleasePublicKey == "" {
		return nil, fmt.Errorf("updates disabled: no release signing key compiled in")
	}
	raw, err := base64.StdEncoding.DecodeString(ReleasePublicKey)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("invalid release public key")
	}
	return ed25519.PublicKey(raw), nil
}

// checksumFor reads a `shasum -a 256` listing.
func checksumFor(sums, bin string) (string, error) {
	for _, line := range strings.Split(sums, "\n") {
		if f := strings.Fields(line); len(f) >= 2 && f[1] == bin {
			return f[0], nil
		}
	}
	return "", fmt.Errorf("no checksum published for %s", bin)
}

// permissionHint says how to retry when the binary sits in a directory the user can't write.
func permissionHint(err error) error {
	if !errors.Is(err, os.ErrPermission) {
		return err
	}
	return fmt.Errorf("%w: %s", err, elevateHint)
}

func download(ctx context.Context, rawURL string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("response exceeds %d bytes", limit)
	}
	return data, nil
}

// downloadToFile streams to dest, returning the hex sha256 of what landed.
func downloadToFile(ctx context.Context, rawURL, dest string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed: %s", resp.Status)
	}
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxDownloadBytes+1))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil && n > maxDownloadBytes {
		err = fmt.Errorf("download exceeds %d bytes", maxDownloadBytes)
	}
	if err != nil {
		_ = os.Remove(dest)
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
