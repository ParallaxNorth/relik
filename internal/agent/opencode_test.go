package agent

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeOpenCodeArchive(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range entries {
		if err := tw.WriteHeader(&tar.Header{
			Name: name,
			Mode: 0o755,
			Size: int64(len(body)),
		}); err != nil {
			t.Fatalf("write tar header: %v", err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatalf("write tar body: %v", err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
	return buf.Bytes()
}

func TestOpenCodeArchFromUname(t *testing.T) {
	tests := map[string]string{
		"x86_64":    "x64",
		"amd64":     "x64",
		"aarch64":   "arm64",
		"arm64":     "arm64",
		" x86_64\n": "x64",
	}
	for input, want := range tests {
		got, err := OpenCodeArchFromUname(input)
		if err != nil {
			t.Fatalf("OpenCodeArchFromUname(%q) error: %v", input, err)
		}
		if got != want {
			t.Errorf("OpenCodeArchFromUname(%q) = %q, want %q", input, got, want)
		}
	}
	if _, err := OpenCodeArchFromUname("riscv64"); err == nil {
		t.Error("expected unsupported architecture error")
	}
}

func TestExtractOpenCodeBinary(t *testing.T) {
	archive := makeOpenCodeArchive(t, map[string]string{
		"README.md": "docs",
		"opencode":  "binary-content",
	})
	archivePath := filepath.Join(t.TempDir(), "opencode.tar.gz")
	if err := os.WriteFile(archivePath, archive, 0o644); err != nil {
		t.Fatalf("write archive: %v", err)
	}
	var out bytes.Buffer
	if err := extractOpenCodeBinary(archivePath, &out); err != nil {
		t.Fatalf("extractOpenCodeBinary error: %v", err)
	}
	if out.String() != "binary-content" {
		t.Fatalf("extracted = %q", out.String())
	}

	missing := filepath.Join(t.TempDir(), "missing.tar.gz")
	if err := os.WriteFile(missing, makeOpenCodeArchive(t, map[string]string{
		"package/bin/other": "x",
	}), 0o644); err != nil {
		t.Fatalf("write archive: %v", err)
	}
	if err := extractOpenCodeBinary(missing, &bytes.Buffer{}); err == nil {
		t.Fatal("expected missing binary error")
	}
}

func TestDownloadOpenCodeBinaryVerifiesAndExtracts(t *testing.T) {
	archive := makeOpenCodeArchive(t, map[string]string{
		"package/bin/opencode": "opencode-binary",
	})
	sum := sha256.Sum256(archive)
	wantSHA := hex.EncodeToString(sum[:])
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Write(archive)
	}))
	defer server.Close()

	dest := filepath.Join(t.TempDir(), "cache", "opencode")
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := downloadOpenCodeBinaryFromURL(dest, server.URL, wantSHA); err != nil {
		t.Fatalf("download error: %v", err)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read downloaded binary: %v", err)
	}
	if string(data) != "opencode-binary" {
		t.Fatalf("binary = %q", string(data))
	}
	fi, err := os.Stat(dest)
	if err != nil {
		t.Fatalf("stat binary: %v", err)
	}
	if fi.Mode().Perm() != 0o755 {
		t.Errorf("mode = %o, want 755", fi.Mode().Perm())
	}
	if requests != 1 {
		t.Errorf("requests = %d, want 1", requests)
	}
}

func TestDownloadOpenCodeBinaryChecksumMismatch(t *testing.T) {
	archive := makeOpenCodeArchive(t, map[string]string{
		"package/bin/opencode": "opencode-binary",
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(archive)
	}))
	defer server.Close()

	dest := filepath.Join(t.TempDir(), "opencode")
	err := downloadOpenCodeBinaryFromURL(dest, server.URL, strings.Repeat("0", 64))
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("error = %v, want checksum mismatch", err)
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatalf("dest exists after checksum failure: %v", statErr)
	}
	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(dest), ".opencode-*"))
	if len(leftovers) != 0 {
		t.Fatalf("leftover temp files: %v", leftovers)
	}
}
