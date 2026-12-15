package studio

import (
	"strings"
	"testing"
)

func TestMessagesFollowTheUILanguage(t *testing.T) {
	t.Cleanup(func() { setUILanguage("en") })

	if got := msg("Save", "Kaydet"); got != "Save" {
		t.Fatalf("default language: got %q, want %q", got, "Save")
	}
	setUILanguage("tr")
	if got := msg("Save", "Kaydet"); got != "Kaydet" {
		t.Fatalf("Turkish: got %q, want %q", got, "Kaydet")
	}
	setUILanguage("en")
	if got := msg("Save", "Kaydet"); got != "Save" {
		t.Fatalf("restored language: got %q, want %q", got, "Save")
	}
	if got := language(); got != "en" {
		t.Fatalf("language() = %q, want %q", got, "en")
	}
	// An unknown value must not leave the app without a language.
	setUILanguage("fr")
	if got := msg("Save", "Kaydet"); got != "Save" {
		t.Fatalf("unknown language: got %q, want %q", got, "Save")
	}
}

func TestServiceErrorsFollowTheUILanguage(t *testing.T) {
	t.Cleanup(func() { setUILanguage("en") })
	s := &Service{}
	s.store.root = t.TempDir()

	setUILanguage("en")
	if _, err := s.OpenProject("nope"); err == nil || !strings.Contains(err.Error(), "project could not be read") {
		t.Fatalf("English error: %v", err)
	}
	setUILanguage("tr")
	if _, err := s.OpenProject("nope"); err == nil || !strings.Contains(err.Error(), "proje okunamadı") {
		t.Fatalf("Turkish error: %v", err)
	}
}
