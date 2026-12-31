// Package agent manages AI coding agent harnesses installed inside containers.
package agent

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// OpenCodeVersion is the pinned OpenCode release installed into containers.
const OpenCodeVersion = "2.7.0"

type openCodeAsset struct {
	File   string
	SHA256 string
}

var openCodeAssets = map[string]openCodeAsset{
	"x64": {
		File:   "opencode-linux-x64.tar.gz",
		SHA256: "da3079ad0a80fa2c4c751ac5a14e1d6f7877f2529cbc417a039fe563e7171c60",
	},
	"arm64": {
		File:   "opencode-linux-arm64.tar.gz",
		SHA256: "15ed34ebf68256a86b808ccbd99d32e9ab654186487c06d8199acb662edb498a",
	},
}

const openCodeReleaseBase = "https://github.com/anomalyco/opencode/releases/download/v" + OpenCodeVersion + "/"

// OpenCodeArchFromUname maps a container's `uname -m` output to an OpenCode
// release architecture.
func OpenCodeArchFromUname(uname string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(uname)) {
	case "x86_64", "amd64":
		return "x64", nil
	case "aarch64", "arm64":
		return "arm64", nil
	default:
		return "", fmt.Errorf("unsupported container architecture %q", strings.TrimSpace(uname))
	}
}

// OpenCodeBinaryPath returns the host cache path for the pinned OpenCode binary.
func OpenCodeBinaryPath(dataDir, arch string) string {
	return filepath.Join(dataDir, "agents", "opencode", OpenCodeVersion, arch, "opencode")
}

// EnsureOpenCodeBinary downloads and extracts the pinned OpenCode binary for
// arch into dataDir if it is not already cached. progress is called before a
// download starts.
func EnsureOpenCodeBinary(dataDir, arch string, progress func(url string)) (string, error) {
	asset, ok := openCodeAssets[arch]
	if !ok {
		return "", fmt.Errorf("unsupported OpenCode architecture %q", arch)
	}
	dest := OpenCodeBinaryPath(dataDir, arch)
	if fi, err := os.Stat(dest); err == nil && fi.Mode().IsRegular() && fi.Size() > 0 {
		return dest, nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", fmt.Errorf("create agent cache directory: %w", err)
	}
	if progress != nil {
		progress(openCodeReleaseBase + asset.File)
	}
	if err := downloadOpenCodeBinary(dest, asset); err != nil {
		return "", err
	}
	return dest, nil
}

func downloadOpenCodeBinary(dest string, asset openCodeAsset) error {
	return downloadOpenCodeBinaryFromURL(dest, openCodeReleaseBase+asset.File, asset.SHA256)
}

func downloadOpenCodeBinaryFromURL(dest, url, wantSHA string) error {
	client := &http.Client{Timeout: 15 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("download OpenCode %s: %w", OpenCodeVersion, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download OpenCode %s: HTTP %s", OpenCodeVersion, resp.Status)
	}

	dir := filepath.Dir(dest)
	archive, err := os.CreateTemp(dir, ".opencode-*.tar.gz")
	if err != nil {
		return fmt.Errorf("create temporary archive: %w", err)
	}
	archivePath := archive.Name()
	defer os.Remove(archivePath)

	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(archive, hash), resp.Body); err != nil {
		archive.Close()
		return fmt.Errorf("download OpenCode %s: %w", OpenCodeVersion, err)
	}
	if err := archive.Close(); err != nil {
		return fmt.Errorf("close temporary archive: %w", err)
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	if !strings.EqualFold(sum, wantSHA) {
		return fmt.Errorf("OpenCode %s checksum mismatch: got %s, want %s", OpenCodeVersion, sum, wantSHA)
	}

	tmpBin, err := os.CreateTemp(dir, ".opencode-bin-*")
	if err != nil {
		return fmt.Errorf("create temporary binary: %w", err)
	}
	tmpPath := tmpBin.Name()
	cleanup := func() {
		tmpBin.Close()
		os.Remove(tmpPath)
	}
	if err := extractOpenCodeBinary(archivePath, tmpBin); err != nil {
		cleanup()
		return err
	}
	if err := tmpBin.Chmod(0o755); err != nil {
		cleanup()
		return fmt.Errorf("chmod OpenCode binary: %w", err)
	}
	if err := tmpBin.Close(); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("close OpenCode binary: %w", err)
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("install OpenCode binary: %w", err)
	}
	return nil
}

func extractOpenCodeBinary(archivePath string, out io.Writer) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("open OpenCode archive: %w", err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("read OpenCode archive: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read OpenCode archive: %w", err)
		}
		name := strings.TrimPrefix(hdr.Name, "./")
		if hdr.Typeflag != tar.TypeReg || path.Base(name) != "opencode" {
			continue
		}
		if _, err := io.Copy(out, tr); err != nil {
			return fmt.Errorf("extract OpenCode binary: %w", err)
		}
		return nil
	}
	return fmt.Errorf("OpenCode binary not found in archive")
}
