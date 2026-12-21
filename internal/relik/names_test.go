package relik

import (
	"strings"
	"testing"
)

func TestValidateName(t *testing.T) {
	valid := []string{"default", "work", "work_1", "a.b-c", "A123", strings.Repeat("a", 63)}
	for _, name := range valid {
		if err := ValidateName(name); err != nil {
			t.Errorf("ValidateName(%q) = %v, want nil", name, err)
		}
	}

	invalid := []string{"", "-bad", ".bad", "bad/name", "bad name", "bad:name", strings.Repeat("a", 64)}
	for _, name := range invalid {
		if err := ValidateName(name); err == nil {
			t.Errorf("ValidateName(%q) = nil, want error", name)
		}
	}
}

func TestContainerNames(t *testing.T) {
	if got := ContainerName("work"); got != "relik-work" {
		t.Fatalf("ContainerName = %q", got)
	}
	if got := ShortName("relik-work"); got != "work" {
		t.Fatalf("ShortName = %q", got)
	}
	if got := ShortName("other"); got != "other" {
		t.Fatalf("ShortName = %q", got)
	}
	if got := CloneImageRef("work"); got != "relik-clone:work" {
		t.Fatalf("CloneImageRef = %q", got)
	}
	if !IsCloneImageRef("relik-clone:work") || !IsCloneImageRef("localhost/relik-clone:work") {
		t.Fatalf("IsCloneImageRef should accept clone image refs")
	}
	if IsCloneImageRef("kalilinux/kali-rolling:latest") {
		t.Fatalf("IsCloneImageRef should reject non-clone refs")
	}
}
