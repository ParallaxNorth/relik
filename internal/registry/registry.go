// Package registry checks container image tags against OCI registries.
package registry

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const manifestAccept = "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"

var challengeParam = regexp.MustCompile(`([A-Za-z][A-Za-z0-9_-]*)=(?:"([^"]*)"|([^,\s]+))`)

// Reference identifies a tagged image on a registry.
type Reference struct {
	Registry   string
	Repository string
	Tag        string
}

// ParseReference splits an image reference into registry, repository, and tag.
// Registry-less references are resolved against Docker Hub.
func ParseReference(raw string) (Reference, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Reference{}, fmt.Errorf("empty image reference")
	}
	if strings.Contains(raw, "@") {
		return Reference{}, fmt.Errorf("digest-pinned references cannot be updated by tag")
	}
	if strings.Contains(raw, "://") {
		return Reference{}, fmt.Errorf("image reference must not include a URL scheme")
	}
	ref := Reference{Tag: "latest"}
	name := raw
	slash := strings.LastIndex(name, "/")
	if colon := strings.LastIndex(name, ":"); colon > slash {
		ref.Tag = name[colon+1:]
		name = name[:colon]
		if ref.Tag == "" {
			return Reference{}, fmt.Errorf("empty image tag")
		}
	}
	parts := strings.Split(name, "/")
	switch {
	case len(parts) == 1:
		ref.Registry = "registry-1.docker.io"
		ref.Repository = "library/" + parts[0]
	case strings.ContainsAny(parts[0], ".:") || parts[0] == "localhost":
		ref.Registry = parts[0]
		ref.Repository = strings.Join(parts[1:], "/")
		switch ref.Registry {
		case "docker.io", "index.docker.io":
			ref.Registry = "registry-1.docker.io"
			if !strings.Contains(ref.Repository, "/") {
				ref.Repository = "library/" + ref.Repository
			}
		}
	default:
		ref.Registry = "registry-1.docker.io"
		ref.Repository = name
	}
	if ref.Registry == "" || ref.Repository == "" {
		return Reference{}, fmt.Errorf("invalid image reference %q", raw)
	}
	return ref, nil
}

// Client queries OCI Distribution registries.
type Client struct {
	HTTP   *http.Client
	Scheme string
}

// NewClient returns a registry client with a short timeout suitable for
// best-effort update checks.
func NewClient() *Client {
	return &Client{
		HTTP:   &http.Client{Timeout: 2 * time.Second},
		Scheme: "https",
	}
}

// Digest returns the current manifest digest for the tag in ref.
func (c *Client) Digest(ctx context.Context, ref string) (string, error) {
	parsed, err := ParseReference(ref)
	if err != nil {
		return "", err
	}
	scheme := c.Scheme
	if scheme == "" {
		scheme = "https"
	}
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	manifestURL := fmt.Sprintf("%s://%s/v2/%s/manifests/%s",
		scheme, parsed.Registry, parsed.Repository, url.PathEscape(parsed.Tag))

	token := ""
	resp, err := c.headManifest(ctx, httpClient, manifestURL, token)
	if err != nil {
		return "", err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		challenge := resp.Header.Get("WWW-Authenticate")
		resp.Body.Close()
		var tokenErr error
		token, tokenErr = c.fetchToken(ctx, httpClient, challenge)
		if tokenErr != nil {
			return "", tokenErr
		}
		resp, err = c.headManifest(ctx, httpClient, manifestURL, token)
		if err != nil {
			return "", err
		}
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return "", fmt.Errorf("registry returned HTTP %s for %s", resp.Status, ref)
	}
	digest := strings.TrimSpace(resp.Header.Get("Docker-Content-Digest"))
	resp.Body.Close()
	if digest != "" {
		return strings.ToLower(digest), nil
	}
	return c.getManifestDigest(ctx, httpClient, manifestURL, token)
}

func (c *Client) getManifestDigest(ctx context.Context, httpClient *http.Client, manifestURL, token string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", manifestAccept)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("registry returned HTTP %s", resp.Status)
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, io.LimitReader(resp.Body, 8<<20)); err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil)), nil
}

func (c *Client) headManifest(ctx context.Context, httpClient *http.Client, manifestURL, token string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, manifestURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", manifestAccept)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return httpClient.Do(req)
}

func (c *Client) fetchToken(ctx context.Context, httpClient *http.Client, challenge string) (string, error) {
	scheme, params, ok := parseChallenge(challenge)
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", fmt.Errorf("unsupported registry authentication challenge")
	}
	realm := params["realm"]
	if realm == "" {
		return "", fmt.Errorf("registry authentication challenge has no realm")
	}
	realmURL, err := url.Parse(realm)
	if err != nil {
		return "", err
	}
	query := realmURL.Query()
	if service := params["service"]; service != "" {
		query.Set("service", service)
	}
	if scope := params["scope"]; scope != "" {
		query.Set("scope", scope)
	}
	realmURL.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, realmURL.String(), nil)
	if err != nil {
		return "", err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("registry token endpoint returned HTTP %s", resp.Status)
	}
	var payload struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", err
	}
	token := payload.Token
	if token == "" {
		token = payload.AccessToken
	}
	if token == "" {
		return "", fmt.Errorf("registry token response did not include a token")
	}
	return token, nil
}

func parseChallenge(header string) (string, map[string]string, bool) {
	header = strings.TrimSpace(header)
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 {
		return "", nil, false
	}
	params := map[string]string{}
	for _, match := range challengeParam.FindAllStringSubmatch(parts[1], -1) {
		value := match[2]
		if value == "" {
			value = match[3]
		}
		params[strings.ToLower(match[1])] = value
	}
	return parts[0], params, true
}
