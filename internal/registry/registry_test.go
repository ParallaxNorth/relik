package registry

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseReference(t *testing.T) {
	tests := []struct {
		ref      string
		registry string
		repo     string
		tag      string
	}{
		{"ghcr.io/parallaxnorth/relik:latest", "ghcr.io", "parallaxnorth/relik", "latest"},
		{"ghcr.io/parallaxnorth/relik", "ghcr.io", "parallaxnorth/relik", "latest"},
		{"ubuntu:24.04", "registry-1.docker.io", "library/ubuntu", "24.04"},
		{"docker.io/example/app:v1", "registry-1.docker.io", "example/app", "v1"},
		{"localhost:5000/team/app:dev", "localhost:5000", "team/app", "dev"},
	}
	for _, tc := range tests {
		got, err := ParseReference(tc.ref)
		if err != nil {
			t.Fatalf("ParseReference(%q) error: %v", tc.ref, err)
		}
		if got.Registry != tc.registry || got.Repository != tc.repo || got.Tag != tc.tag {
			t.Errorf("ParseReference(%q) = %+v, want %s %s %s",
				tc.ref, got, tc.registry, tc.repo, tc.tag)
		}
	}
	for _, ref := range []string{"", "ghcr.io/x/y@sha256:abc", "https://ghcr.io/x/y:tag"} {
		if _, err := ParseReference(ref); err == nil {
			t.Errorf("ParseReference(%q) succeeded, want error", ref)
		}
	}
}

func TestDigestWithBearerAuth(t *testing.T) {
	const digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			if r.URL.Query().Get("service") != "registry.test" ||
				r.URL.Query().Get("scope") != "repository:team/app:pull" {
				http.Error(w, "bad token query", http.StatusBadRequest)
				return
			}
			fmt.Fprint(w, `{"token":"secret-token"}`)
		case "/v2/team/app/manifests/v1":
			if r.Method != http.MethodHead {
				http.Error(w, "method", http.StatusMethodNotAllowed)
				return
			}
			if r.Header.Get("Authorization") != "Bearer secret-token" {
				w.Header().Set("WWW-Authenticate",
					fmt.Sprintf(`Bearer realm="%s/token",service="registry.test",scope="repository:team/app:pull"`, server.URL))
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if !strings.Contains(r.Header.Get("Accept"), "application/vnd.oci.image.index.v1+json") {
				http.Error(w, "missing accept", http.StatusBadRequest)
				return
			}
			w.Header().Set("Docker-Content-Digest", digest)
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "http://")
	client := &Client{HTTP: server.Client(), Scheme: "http"}
	got, err := client.Digest(context.Background(), host+"/team/app:v1")
	if err != nil {
		t.Fatalf("Digest error: %v", err)
	}
	if got != digest {
		t.Fatalf("Digest = %q, want %q", got, digest)
	}
}

func TestDigestFallsBackToHashingManifestBody(t *testing.T) {
	const body = `{"schemaVersion":2}`
	sum := sha256.Sum256([]byte(body))
	want := "sha256:" + hex.EncodeToString(sum[:])
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.URL.Path == "/v2/app/manifests/latest" {
			fmt.Fprint(w, body)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "http://")
	client := &Client{HTTP: server.Client(), Scheme: "http"}
	got, err := client.Digest(context.Background(), host+"/app:latest")
	if err != nil {
		t.Fatalf("Digest error: %v", err)
	}
	if got != want {
		t.Fatalf("Digest = %q, want %q", got, want)
	}
}

func TestDigestHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "http://")
	client := &Client{HTTP: server.Client(), Scheme: "http"}
	if _, err := client.Digest(context.Background(), host+"/team/app:v1"); err == nil {
		t.Fatal("expected error for missing manifest")
	}
}
