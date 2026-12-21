package relik

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNoVNCURL(t *testing.T) {
	tests := []struct {
		host, port, want string
	}{
		{"127.0.0.1", "6080", "http://127.0.0.1:6080/vnc.html?autoconnect=true&resize=scale&path=websockify"},
		{"", "49152", "http://127.0.0.1:49152/vnc.html?autoconnect=true&resize=scale&path=websockify"},
		{"0.0.0.0", "49152", "http://127.0.0.1:49152/vnc.html?autoconnect=true&resize=scale&path=websockify"},
		{"::", "49152", "http://127.0.0.1:49152/vnc.html?autoconnect=true&resize=scale&path=websockify"},
		{"::1", "49152", "http://[::1]:49152/vnc.html?autoconnect=true&resize=scale&path=websockify"},
		{"127.0.0.1", "", ""},
	}
	for _, tc := range tests {
		if got := NoVNCURL(tc.host, tc.port); got != tc.want {
			t.Errorf("NoVNCURL(%q, %q) = %q, want %q", tc.host, tc.port, got, tc.want)
		}
	}
}

func TestContainerInfoRoundTrip(t *testing.T) {
	t.Setenv("RELIK_DATA_DIR", filepath.Join(t.TempDir(), "data"))
	path := InfoPath("work")
	info := ContainerInfo{
		Name:    "work",
		Image:   "example/relik:latest",
		Logging: true,
		NoVNC: NoVNCInfo{
			Enabled:  true,
			Host:     "127.0.0.1",
			Port:     "49152",
			URL:      NoVNCURL("127.0.0.1", "49152"),
			Password: "abcdefgh",
		},
		Mounts: []string{"/host/ctf:/CTF:ro"},
	}
	if err := WriteContainerInfo(path, info); err != nil {
		t.Fatalf("WriteContainerInfo error: %v", err)
	}

	if fi, err := os.Stat(path); err != nil {
		t.Fatalf("stat info file: %v", err)
	} else if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Errorf("info file mode = %o, want 600", perm)
	}
	if fi, err := os.Stat(filepath.Dir(path)); err != nil {
		t.Fatalf("stat data dir: %v", err)
	} else if perm := fi.Mode().Perm(); perm != 0o700 {
		t.Errorf("data dir mode = %o, want 700", perm)
	}

	got, err := ReadContainerInfo(path)
	if err != nil {
		t.Fatalf("ReadContainerInfo error: %v", err)
	}
	if got.Container != "relik-work" {
		t.Errorf("Container = %q, want relik-work", got.Container)
	}
	if got.CreatedAt == "" {
		t.Error("CreatedAt was not filled in")
	}
	if got.LogsDir != LogsDir("work") {
		t.Errorf("LogsDir = %q, want %q", got.LogsDir, LogsDir("work"))
	}
	if got.Name != info.Name || got.Image != info.Image || got.Logging != info.Logging {
		t.Errorf("round trip mismatch: got %+v", got)
	}
	if got.NoVNC != info.NoVNC {
		t.Errorf("NoVNC = %+v, want %+v", got.NoVNC, info.NoVNC)
	}
	if len(got.Mounts) != 1 || got.Mounts[0] != info.Mounts[0] {
		t.Errorf("Mounts = %q, want %q", got.Mounts, info.Mounts)
	}

	if err := RemoveContainerInfo(path); err != nil {
		t.Fatalf("RemoveContainerInfo error: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("info file still exists after removal: %v", err)
	}
	if err := RemoveContainerInfo(path); err != nil {
		t.Errorf("RemoveContainerInfo missing file error: %v", err)
	}
}

func TestDataPaths(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "relik-data")
	t.Setenv("RELIK_DATA_DIR", dataDir)
	if got := DataDir(); got != dataDir {
		t.Errorf("DataDir() = %q, want %q", got, dataDir)
	}
	if got := DefaultResourcesDir(); got != filepath.Join(dataDir, "resources") {
		t.Errorf("DefaultResourcesDir() = %q", got)
	}
	if got := BoxDir("work"); got != filepath.Join(dataDir, "work") {
		t.Errorf("BoxDir() = %q", got)
	}
	if got := LogsDir("work"); got != filepath.Join(dataDir, "work", "logs") {
		t.Errorf("LogsDir() = %q", got)
	}
	if got := InfoPath("work"); got != filepath.Join(dataDir, "work", "info.json") {
		t.Errorf("InfoPath() = %q", got)
	}
}

func TestGenerateVNCPassword(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		pw, err := GenerateVNCPassword()
		if err != nil {
			t.Fatalf("GenerateVNCPassword error: %v", err)
		}
		if len(pw) != 8 {
			t.Fatalf("password length = %d, want 8", len(pw))
		}
		for _, r := range pw {
			if !strings.ContainsRune(vncPasswordAlphabet, r) {
				t.Fatalf("password %q contains unexpected character %q", pw, r)
			}
		}
		seen[pw] = true
	}
	if len(seen) < 2 {
		t.Fatalf("GenerateVNCPassword returned the same password repeatedly: %v", seen)
	}
}
