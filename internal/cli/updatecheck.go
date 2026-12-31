package cli

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/ParallaxNorth/relik/internal/registry"
)

func imageDigestSet(repoDigests []string) map[string]struct{} {
	set := make(map[string]struct{}, len(repoDigests))
	for _, entry := range repoDigests {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if i := strings.LastIndex(entry, "@"); i >= 0 {
			if digest := strings.TrimSpace(entry[i+1:]); digest != "" {
				set[strings.ToLower(digest)] = struct{}{}
			}
			continue
		}
		if strings.HasPrefix(strings.ToLower(entry), "sha256:") {
			set[strings.ToLower(entry)] = struct{}{}
		}
	}
	return set
}

func (a *App) imageUpdateAvailable(ref string) (bool, error) {
	if a.checkImageUpdate != nil {
		return a.checkImageUpdate(ref)
	}
	ref = strings.TrimSpace(ref)
	if ref == "" || ref == "unknown" || strings.Contains(ref, "@") {
		return false, nil
	}
	client, err := a.client()
	if err != nil {
		return false, err
	}
	local := imageDigestSet(client.ImageRepoDigests(ref))
	if len(local) == 0 {
		// Locally built images and clone images have no registry digest to
		// compare against.
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	remote, err := registry.NewClient().Digest(ctx, ref)
	if err != nil {
		return false, err
	}
	_, upToDate := local[strings.ToLower(remote)]
	return !upToDate, nil
}

func (a *App) notifyImageUpdate(refs ...string) {
	if strings.TrimSpace(os.Getenv("RELIK_NO_UPDATE_CHECK")) != "" {
		return
	}
	seen := make(map[string]bool, len(refs))
	for _, ref := range refs {
		ref = strings.TrimSpace(ref)
		if ref == "" || ref == "unknown" || strings.Contains(ref, "@") || seen[ref] {
			continue
		}
		seen[ref] = true
		available, err := a.imageUpdateAvailable(ref)
		if err != nil || !available {
			continue
		}
		a.UI.Warnf("New image available for '%s'. Run 'relik pull %s' to update.", ref, ref)
	}
}
